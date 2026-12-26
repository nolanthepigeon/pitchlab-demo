"""Transactional strategy-use attribution and trial settlement.

A day costs one strategy use. Trial recovery is based only on confirmed virtual
settlement of verified system plans tied to the original trial entitlement.
"""

import json
import math
from decimal import Decimal, ROUND_HALF_UP

import member_orders
from sandbox_orders import is_test_source, init_days, debit_table

TRIAL_USES = 5
TRIAL_GIFT_USES = 3


def init(db):
    db.execute("""CREATE TABLE IF NOT EXISTS local_trial_outcomes (
        uid TEXT NOT NULL, trial_id TEXT NOT NULL, net_fen INTEGER NOT NULL,
        verdict TEXT NOT NULL CHECK (verdict IN ('profit','gift')),
        gifted_uses INTEGER NOT NULL CHECK (gifted_uses>=0),
        created_at INTEGER NOT NULL, acknowledged_at INTEGER,
        PRIMARY KEY(uid,trial_id))""")
    columns = {row['name'] for row in db.execute('PRAGMA table_info(local_unlocked_days)')}
    for name, kind in (
        ('entitlement_id', 'TEXT'),
        ('entitlement_kind', 'TEXT'),
        ('unlocked_at', 'INTEGER'),
        ('fixture_snapshot', 'TEXT'),
        ('ended_at', 'INTEGER'),
    ):
        if name not in columns:
            db.execute(f'ALTER TABLE local_unlocked_days ADD COLUMN {name} {kind}')
    init_days(db)


def strategy_state(db, uid, now):
    """One paid strategy day is one use, irrespective of the old display unit.

    Legacy positive-cost rows have no recorded receipt attribution. Reserve
    their uses against the actual entitlement balances in chronological order
    without relabelling old tickets as followed trial strategies.
    """
    entitlements = member_orders.strategy_entitlements(db, uid, now)
    entitlements = sorted((dict(item) for item in entitlements), key=lambda item: (item['at'], item['id']))
    by_id = {item['id']: item for item in entitlements}
    used = {item['id']: 0 for item in entitlements}
    sources = {}
    unassigned = []
    days = db.execute("SELECT * FROM active_days WHERE uid=? ORDER BY date,entitlement_id LIKE 'TEST%' DESC", (uid,)).fetchall()
    for row in days:
        source = row['entitlement_id']
        item = by_id.get(source)
        if item and row['entitlement_kind'] == item['kind']:
            used[source] += 1
            sources[row['date']] = {'entitlementId': source, 'kind': item['kind']}
        elif row['cost'] > 0:
            unassigned.append(row['date'])
        else:
            sources[row['date']] = {'kind': 'legacy', 'legacy': True}
    for day in unassigned:
        item = next((item for item in entitlements if item['uses'] > used[item['id']]), None)
        source = {'kind': 'legacy', 'legacy': True}
        if item:
            used[item['id']] += 1
            source.update(entitlementId=item['id'], accountingKind=item['kind'])
        sources[day] = source
    remaining = {item['id']: max(0, item['uses'] - used[item['id']]) for item in entitlements}
    total = {kind: sum(item['uses'] for item in entitlements if item['kind'] == kind)
             for kind in ('trial', 'strategy', 'trial_bonus')}
    balances = {kind: sum(remaining[item['id']] for item in entitlements if item['kind'] == kind)
                for kind in total}
    return dict(items=entitlements, used=used, remaining=remaining,
                total=total, balances=balances, sources=sources,
                days=list({row['date']:row for row in days}.values()),
                next=min((item for item in entitlements if remaining[item['id']] > 0),
                         key=lambda item: not is_test_source(item['id']), default=None))


def fixture_identity(match):
    key = dict(matchDate=match['matchDate'], no=match['no'],
               homeName=match['homeName'], awayName=match['awayName'])
    mid = match.get('meta', {}).get('fid500')
    if mid:
        key['fid500'] = str(mid)
    return key


def record_unlock(db, uid, day, cost, source, feed, now):
    snapshot = None
    if source['kind'] == 'trial':
        snapshot = json.dumps([fixture_identity(match) for match in feed['matches']
                               if match['matchDate'] == day and not match.get('isDemo')], ensure_ascii=False)
    db.execute(f"""INSERT INTO {debit_table(source["id"])}
        (uid,date,cost,entitlement_id,entitlement_kind,unlocked_at,fixture_snapshot)
        VALUES (?,?,?,?,?,?,?)""",
        (uid, day, cost, source['id'], source['kind'], now, snapshot))


def _confirmed(match, now):
    from local_ledger import score, timestamp
    if match is None:
        return False
    if match.get('meta', {}).get('voided') is True:
        return True
    kickoff = timestamp(match.get('koIso'))
    return (kickoff is not None and kickoff <= now and match.get('resultCalibrated') is True
            and score(match.get('ft')))


def _update_ended_days(db, uid, trial_days, feed, now):
    """Require every captured trial-day fixture to finish or be cancelled.

    Keep each fixture's confirmed closure proof when the fixture drops out
    of a later feed. Include newly published fixtures before completing the
    trial, so a temporary partial feed cannot be mistaken for a full result.
    """
    from local_ledger import matching_fixture
    matches = feed.get('matches', [])
    for row in trial_days:
        day_matches = [match for match in matches if match.get('matchDate') == row['date']
                       and not match.get('isDemo')]
        snapshot = json.loads(row['fixture_snapshot'] or '[]')
        if row['ended_at'] is not None:
            for identity in snapshot:
                identity.setdefault('confirmedAt', row['ended_at'])
        for match in day_matches:
            if not any(matching_fixture(identity,[match]) for identity in snapshot):
                snapshot.append(fixture_identity(match))
        for identity in snapshot:
            observed = matching_fixture(identity, day_matches)
            if observed is not None:
                if _confirmed(observed, now):
                    identity.setdefault('confirmedAt',now)
                else:
                    identity.pop('confirmedAt',None)
        closed = bool(snapshot) and all(0 < identity.get('confirmedAt',0) <= now for identity in snapshot)
        ended_at = (row['ended_at'] or now) if closed else None
        stored = json.dumps(snapshot,ensure_ascii=False)
        if stored != row['fixture_snapshot'] or ended_at != row['ended_at']:
            db.execute(f'UPDATE {debit_table(row["entitlement_id"])} SET fixture_snapshot=?,ended_at=? WHERE uid=? AND date=?',
                       (stored, ended_at, uid, row['date']))


def _fen(value):
    if type(value) not in (int, float) or not math.isfinite(value):
        return None
    return int((Decimal(str(value))*100).quantize(Decimal('1'), rounding=ROUND_HALF_UP))


def evaluate(db, uid, records, feed, now):
    """Create at most one outcome and one recovery grant per original trial."""
    pending = db.execute("""SELECT DISTINCT entitlement_id FROM active_days
        WHERE uid=? AND entitlement_kind='trial' AND entitlement_id IS NOT NULL
        AND NOT EXISTS (
            SELECT 1 FROM active_trials o
            WHERE o.uid=active_days.uid AND o.trial_id=active_days.entitlement_id
        )""", (uid,)).fetchall()
    if not pending:
        return
    entitlement_ids = {item['id'] for item in member_orders.strategy_entitlements(db, uid, now)
                       if item['kind'] == 'trial' and item['uses'] == TRIAL_USES}
    for trial in pending:
        trial_id = trial['entitlement_id']
        if trial_id not in entitlement_ids:
            continue
        days = db.execute("""SELECT * FROM active_days
            WHERE uid=? AND entitlement_id=? AND entitlement_kind='trial'""", (uid, trial_id)).fetchall()
        _update_ended_days(db, uid, days, feed, now)
        if len(days) != TRIAL_USES:
            continue
        finished = db.execute("""SELECT COUNT(*) FROM active_days
            WHERE uid=? AND entitlement_id=? AND entitlement_kind='trial' AND ended_at IS NOT NULL""",
            (uid, trial_id)).fetchone()[0]
        if finished != TRIAL_USES:
            continue
        # Only a server-verified, actually submitted plan with recorded
        # original trial-day provenance counts. A removed display plan remains
        # in the real wallet; a cancelled unopened ticket does not count.
        trial_days = {row['date'] for row in days}
        bets = [bet for _, bet in records if
                bet.get('strategyEntitlementId') == trial_id
                and bet.get('strategyEntitlementKind') == 'trial'
                and bet.get('strategyDate') in trial_days
                and bet.get('source') in ('match', 'daily')
                and bet.get('status') != 'cancelled']
        net = 0
        for bet in bets:
            if bet.get('status') not in ('won', 'lost', 'even'):
                break
            payout = _fen(bet.get('payout'))
            stake = _fen(bet.get('stake'))
            if payout is None or stake is None:
                break
            net += payout-stake
        else:
            verdict = 'profit' if net > 0 else 'gift'
            gift = 0 if net > 0 else TRIAL_GIFT_USES
            db.execute("""INSERT OR IGNORE INTO local_trial_outcomes
                (uid,trial_id,net_fen,verdict,gifted_uses,created_at)
                VALUES(?,?,?,?,?,?)""", (uid, trial_id, net, verdict, gift, now))


def pending_messages(db, uid):
    messages = []
    for row in db.execute("""SELECT * FROM active_trials WHERE uid=?
                             AND acknowledged_at IS NULL ORDER BY created_at,trial_id""", (uid,)):
        amount = row['net_fen']/100
        if row['verdict'] == 'profit':
            key = 'trialWin'
            title = '试用会员已结束'
            body = f"本次跟随试用策略的虚拟净盈利为 ¥{amount:,.2f}。欢迎选购策略会员，继续使用赛事优选策略。"
        else:
            key = 'trialGift'
            title = '试用策略权益已赠送'
            body = (f"本次试用策略虚拟净收益为 {'-' if amount < 0 else ''}¥{abs(amount):,.2f}。"
                    f"系统已为您自动赠送 {row['gifted_uses']} 次策略权益，您可继续使用。")
        messages.append(dict(id='trial:'+row['trial_id'], trialId=row['trial_id'], key=key,
                             title=title, body=body, virtualProfit=amount,
                             giftedUses=row['gifted_uses']))
    return messages


def acknowledge(db, uid, now, message_id=None):
    pending = db.execute("""SELECT trial_id FROM active_trials WHERE uid=?
                             AND acknowledged_at IS NULL ORDER BY created_at,trial_id LIMIT 1""",
                         (uid,)).fetchone()
    if not pending:
        return False
    if message_id is not None and message_id != 'trial:' + pending['trial_id']:
        return False
    return db.execute("""UPDATE local_trial_outcomes SET acknowledged_at=?
        WHERE uid=? AND trial_id=? AND acknowledged_at IS NULL""",
        (now, uid, pending['trial_id'])).rowcount == 1
