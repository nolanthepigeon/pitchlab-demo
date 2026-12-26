"""Local subscription orders. Payment integration is intentionally unconfigured.

HTTP can create, resume and report a payment. Only trusted server code may
call settle after independently verifying the merchant's receipt.
"""
import hashlib
import json
import re
import secrets
import sqlite3
import time
from datetime import date, datetime, timedelta, timezone
from decimal import Decimal

import client_api
import local_accounts

import sandbox_orders

TEST_CHECKOUT = True
TEST_CREATE = '/api/test/checkout'
CREATE = '/api/pay/orders'
ACTION = re.compile(r'/api/orders/(WY[A-F0-9]{16})/(resume|review)')
CST = timezone(timedelta(hours=8))
FIELDS = ('name', 'cycleType', 'price', 'validDays', 'points', 'tierId', 'evalCredits')
SCHEMA = """
CREATE TABLE IF NOT EXISTS member_orders (
    id TEXT PRIMARY KEY, uid TEXT NOT NULL REFERENCES local_users(id),
    channel TEXT NOT NULL, amount_fen INTEGER NOT NULL CHECK (amount_fen > 0),
    details TEXT NOT NULL, created INTEGER NOT NULL,
    promo INTEGER NOT NULL, status TEXT NOT NULL DEFAULT 'pending'
        CHECK (status IN ('pending','review','rejected','paid')),
    receipt BLOB UNIQUE, processed INTEGER,
    CHECK ((status='paid') = (receipt IS NOT NULL))
)
"""


class Refused(Exception):
    def __init__(self, message, status=400):
        super().__init__(message)
        self.status = status


def matches(path):
    return (TEST_CHECKOUT and path == TEST_CREATE) or path == CREATE or bool(ACTION.fullmatch(path))


def _init(db):
    # execute, not executescript: keep the write lock acquired by connect().
    db.execute(SCHEMA)
    db.execute('CREATE INDEX IF NOT EXISTS member_user ON member_orders(uid, created)')
    db.execute("""CREATE UNIQUE INDEX IF NOT EXISTS member_one_promo ON member_orders(uid)
                  WHERE promo=1 AND status!='rejected'""")


def _fen(value):
    if not re.fullmatch(r'[0-9]{1,13}(?:\.[0-9]{1,2})?', str(value)):
        raise Refused('金额格式错误')
    result = int(Decimal(str(value)) * 100)
    if result <= 0:
        raise Refused('金额应大于零')
    return result


def checkout(order):
    """Future merchant integration: provide the verified channel's checkout
    data (qrImageUrl or payUrl and optional message) for this order ID.
    Never mark the order paid in this method.
    """
    raise Refused('收款服务尚未配置，暂时无法下单', 503)


def _snapshot(item):
    """Freeze the purchased rights at their actual terms."""
    day_cost = client_api.UI['cfg']['dayCost']
    return dict(packageId=item['id'], packageName=item['name'],
                type=item['cycleType'], validDays=item['validDays'],
                tierId=item['tierId'], points=item['points'],
                evalCredits=item['evalCredits'],
                strategyUses=item.get('strategyUses', item['points'] // day_cost),
                dataDays=item.get('dataDays', item['validDays']),
                systemReport=item.get('systemReport', False),
                strategyEvalPerDay=item.get('strategyEvalPerDay', 0))


def _terms(body):
    if not isinstance(body, dict) or set(body) != {'channel', 'packageId', 'type', 'quote'}:
        raise Refused('订单参数无效')
    if not isinstance(body['channel'], str) or body['channel'] not in ('wx', 'ali'):
        raise Refused('不支持该支付方式')
    cfg = client_api.UI['cfg']
    item = next((p for p in client_api.UI['packages'] if p['id'] == body['packageId']
                 and p.get('enabled')), None)
    if body['packageId'] == '' and body['type'] == 'eval_single':
        item = dict(id='eval_single', name='方案评估会员 · 单次', cycleType='eval_single',
                    price=cfg['singleEvalPrice'], validDays=0, points=0, tierId='', evalCredits=1)
    quote = body['quote']
    if not item or body['type'] != item['cycleType'] or not isinstance(quote, dict):
        raise Refused('所选套餐已变更，请重新选择', 409)
    terms = {k: item[k] for k in FIELDS}
    if item['cycleType'] in ('pass', 'promo_pass'):
        terms['dayCost'] = cfg['dayCost']
        if 'unlockDate' in quote:
            day = quote['unlockDate']
            try:
                if not isinstance(day, str) or date.fromisoformat(day).isoformat() != day:
                    raise ValueError
            except ValueError:
                raise Refused('请选择有效的竞彩日')
            terms['unlockDate'] = day
    if terms != quote or any(isinstance(n, bool) for n in quote.values()):
        raise Refused('套餐内容或价格已变更，请重新选择', 409)
    return {**_snapshot(item), 'unlockDate': terms.get('unlockDate', '')}, _fen(item['price'])


def _record(row):
    order = json.loads(row['details'])
    order.update(id=row['id'], uid=row['uid'], status=row['status'], at=row['created'],
                 channel=row['channel'], amount=row['amount_fen'] / 100,
                 live=True)
    if row['processed']:
        order['processedAt'] = row['processed']
    if order['status'] == 'paid':
        order['paidAt'] = row['processed']
    return order


def _has_table(db, table):
    return bool(db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name=?",
                           (table,)).fetchone())


def _trial_grant(db, uid):
    if not _has_table(db, 'member_grants'):
        return False
    for row in db.execute('SELECT package_id,details FROM member_grants WHERE uid=?', (uid,)):
        if row['package_id'] == 'pkg_promo_1' or json.loads(row['details']).get('type') == 'promo_pass':
            return True
    return False


def _create(db, body, user):
    details, amount = _terms(body)
    channel = body['channel']
    promo = details['type'] == 'promo_pass' or details['packageId'] == 'pkg_promo_1'
    uid = user['id']
    if promo:
        if _trial_grant(db, uid):
            raise Refused('体验卡每账号限享一次，该账号已享用', 409)
        old = db.execute("""SELECT status FROM member_orders WHERE uid=? AND promo=1
                            AND status!='rejected'""", (uid,)).fetchone()
        if old:
            raise Refused('体验卡每账号限享一次，该账号已享用' if old['status'] == 'paid'
                          else '体验卡已有订单，请在订单记录中查看进度', 409)
    oid = 'WY' + secrets.token_hex(8).upper()
    details['name'] = user['name']
    db.execute("""INSERT INTO member_orders(id,uid,channel,amount_fen,details,created,promo)
                  VALUES(?,?,?,?,?,?,?)""", (oid, uid, channel, amount,
                  json.dumps(details, ensure_ascii=False), time.time_ns() // 1000000, int(promo)))
    return oid


def handle(path, body, user):
    if not user or not user.get('id') or user['id'] == 'guest':
        return 401, dict(ok=False, msg='请先登录')
    try:
        with local_accounts.connect(write=True) as db:
            if path == TEST_CREATE:
                return 200, dict(ok=True, order=sandbox_orders.create(db, body, user))
            _init(db)
            if path == CREATE:
                oid = _create(db, body, user)
            else:
                action = ACTION.fullmatch(path)
                if not action or body:
                    raise Refused('请求无效', 403)
                oid, operation = action.groups()
                if operation == 'review':
                    db.execute("""UPDATE member_orders SET status='review'
                                  WHERE id=? AND uid=? AND status='pending'""", (oid, user['id']))
            row = db.execute('SELECT * FROM member_orders WHERE id=? AND uid=?',
                             (oid, user['id'])).fetchone()
            if not row:
                raise Refused('未找到订单', 404)
            result = dict(ok=True, order=_record(row))
            if row['status'] == 'pending':
                info = checkout(dict(result['order']))
                if not info or not (info.get('qrImageUrl') or info.get('payUrl')):
                    raise Refused('收款服务暂不可用', 503)
                result['checkout'] = {k: info[k] for k in ('qrImageUrl', 'payUrl', 'message') if info.get(k)}
            return 200, result
    except Refused as error:
        return error.status, dict(ok=False, msg=str(error))
    except sqlite3.Error:
        return 503, dict(ok=False, msg='订单服务暂不可用，请先核实订单状态')


def grant_package(phone, package_id):
    """Provision an entitlement through trusted local administration."""
    package = next((p for p in client_api.UI['packages']
                    if p['id'] == package_id and p.get('enabled')), None)
    if not package:
        raise Refused('未找到有效套餐', 404)
    rights = _snapshot(package)
    with local_accounts.connect(write=True) as db:
        row = db.execute('SELECT id FROM local_users WHERE phone=?', (phone,)).fetchone()
        if not row:
            raise Refused('未找到本地账户', 404)
        db.execute("""CREATE TABLE IF NOT EXISTS member_grants (
            uid TEXT NOT NULL REFERENCES local_users(id),
            package_id TEXT NOT NULL, details TEXT NOT NULL, granted_at INTEGER NOT NULL,
            PRIMARY KEY(uid, package_id))""")
        if rights['type'] == 'promo_pass':
            if _trial_grant(db, row['id']):
                return
            if (_has_table(db, 'member_orders') and
                db.execute("SELECT 1 FROM member_orders WHERE uid=? AND promo=1 AND status!='rejected'",
                           (row['id'],)).fetchone()):
                raise Refused('体验卡已有订单，请先核对订单状态', 409)
        db.execute("""INSERT OR IGNORE INTO member_grants VALUES(?,?,?,?)""",
                   (row['id'], package_id, json.dumps(rights, ensure_ascii=False),
                    time.time_ns() // 1000000))


def _orders(db, uid):
    if not _has_table(db, 'member_orders'):
        return []
    return [_record(row) for row in db.execute(
        'SELECT * FROM member_orders WHERE uid=? ORDER BY created DESC', (uid,))]


def entitlements(db, uid, now=None):
    """Return confirmed purchases and direct grants, excluding pending orders."""
    now = time.time_ns() // 1000000 if now is None else now
    rights = [{**order, 'key': order['id'], 'at': order['paidAt']}
              for order in _orders(db, uid) + sandbox_orders.history(db, uid)
              if order['status'] == 'paid' and order['paidAt'] <= now]
    if _has_table(db, 'member_grants'):
        rights.extend({**json.loads(row['details']), 'key': 'grant:' + row['package_id'],
                       'at': row['granted_at']}
                      for row in db.execute(
                          'SELECT package_id,details,granted_at FROM member_grants WHERE uid=? AND granted_at<=?',
                          (uid, now)))
    rights.sort(key=lambda right: (right['at'], right['key']))
    return rights


def strategy_entitlements(db, uid, now=None, *, rights=None):
    """Stable sources for FIFO strategy-use accounting in the ledger transaction."""
    now = time.time_ns() // 1000000 if now is None else now
    rights = entitlements(db, uid, now) if rights is None else rights
    cost = client_api.UI['cfg']['dayCost']
    result = []
    for right in rights:
        if right['type'] not in ('pass', 'promo_pass'):
            # A historical purchase may explicitly include strategy uses.
            # Do not turn a data membership's duration into strategy access.
            if right.get('points', 0) <= 0:
                continue
        uses = right.get('strategyUses', right.get('points', 0) // cost)
        if uses > 0:
            result.append(dict(id=right['key'], kind='trial' if right['type'] == 'promo_pass' else 'strategy',
                               uses=int(uses), at=right['at'],
                               dailyEval=right['type']=='pass' and right.get('strategyEvalPerDay',1)>0))
    if _has_table(db, 'local_trial_outcomes'):
        trial_ids = {item['id'] for item in result if item['kind'] == 'trial'}
        for row in db.execute("""SELECT trial_id,gifted_uses,created_at FROM local_trial_outcomes
                                 WHERE uid=? AND gifted_uses>0 AND created_at<=?""", (uid, now)):
            if row['trial_id'] in trial_ids:
                result.append(dict(id='trial-bonus:' + row['trial_id'], kind='trial_bonus',
                                   uses=row['gifted_uses'], at=row['created_at']))
    return sorted(result, key=lambda item: (item['at'], item['id']))


def evaluation_entitlements(db, uid, now=None, *, rights=None):
    """Long-term evaluation balances; per-day strategy evaluations are separate."""
    rights = entitlements(db, uid, now) if rights is None else rights
    usage = {}
    if _has_table(db, 'local_evaluations'):
        usage = {(row['bucket'], row['entitlement_id']): row['used']
                 for row in db.execute("""SELECT bucket,entitlement_id,count(*) AS used
                                         FROM local_evaluations WHERE uid=?
                                         AND bucket IN ('trial','self','legacy')
                                         GROUP BY bucket,entitlement_id""", (uid,))}
    result = []
    for right in rights:
        uses = right.get('evalCredits', 0)
        if uses <= 0:
            continue
        if right['type'] == 'promo_pass':
            kind = 'trial'
        elif right['type'] in ('eval_pack', 'eval_single'):
            kind = 'self'
        else:
            # Preserve long-term evaluations explicitly awarded before this policy.
            # The administrator's old test authorizations follow the new product
            # rules, without rewriting or deleting their saved grant records.
            if right['key'].startswith('grant:'):
                continue
            kind = 'legacy'
        used = usage.get((kind, right['key']), 0)
        result.append(dict(id=right['key'], kind=kind, uses=int(uses),
                           remaining=max(0, int(uses) - used), at=right['at']))
    return result


def _date_label(value):
    return value.isoformat() if value != date.min else ''


def attach_user(db, user, now=None):
    """Calculate independent rights inside the caller's database transaction.

    Strategy totals are gross grants. The ledger deducts explicitly unlocked
    days once, after calling this function.
    """
    now = time.time_ns() // 1000000 if now is None else now
    today = datetime.fromtimestamp(now / 1000, CST).date()
    uid = user['id']
    rights = entitlements(db, uid, now)
    strategies = strategy_entitlements(db, uid, now, rights=rights)
    evaluations = evaluation_entitlements(db, uid, now, rights=rights)
    base = next(t for t in client_api.UI['tiers'] if t.get('isDefault'))
    tiers = {t['id']: t for t in client_api.UI['tiers']}
    trial_until = paid_data_until = date.min
    trial_purchased = False
    for right in rights:
        start = datetime.fromtimestamp(right['at'] / 1000, CST).date()
        if right['type'] == 'promo_pass':
            if not trial_purchased:
                trial_until = start + timedelta(days=right.get('dataDays', 5))
            trial_purchased = True
        else:
            data_days = right.get('dataDays', right.get('validDays', 0))
            if data_days > 0 and right['type'] not in ('pass', 'eval_single', 'eval_pack'):
                # Paid data terms extend only other paid data terms.
                paid_data_until = max(paid_data_until, start) + timedelta(days=data_days)
    data_until = max(trial_until, paid_data_until)
    data_active = data_until > today
    paid_data_active = paid_data_until > today
    trial_data_active = trial_until > today
    paid_strategy = sum(item['uses'] for item in strategies if item['kind'] == 'strategy')
    trial_base = sum(item['uses'] for item in strategies if item['kind'] == 'trial')
    trial_bonus = sum(item['uses'] for item in strategies if item['kind'] == 'trial_bonus')
    total = paid_strategy + trial_base + trial_bonus
    trial_eval = sum(item['uses'] for item in evaluations if item['kind'] == 'trial')
    legacy_eval = sum(item['uses'] for item in evaluations if item['kind'] == 'legacy')
    custom_eval = sum(item['uses'] for item in evaluations if item['kind'] == 'self')
    self_eval = custom_eval + legacy_eval
    trial_remaining = sum(item['remaining'] for item in evaluations if item['kind'] == 'trial')
    self_remaining = sum(item['remaining'] for item in evaluations if item['kind'] in ('self','legacy'))
    tier = tiers['tier_vip'] if total else tiers['tier_data'] if data_active else base
    daily_eval = any(item.get('dailyEval') for item in strategies)
    permissions = dict(
        canViewAiAnalysis=bool(total), canUseAutoRecommend=bool(total),
        canViewPaidData=data_active, canViewGossip=data_active,
        canViewBias=data_active, canUseLiveIntel=data_active,
        canUsePlanEvaluate=bool(daily_eval or trial_eval or self_eval),
    )
    tier_name = ('策略会员' if paid_strategy else '试用会员' if trial_purchased else tier['name'])
    if not total and not data_active and self_eval:
        tier_name = '方案评估会员'
    current = dict(user)
    report_ids = {right['key'] for right in rights if right.get('systemReport') and right['type']=='pass'}
    report_dates = []
    if report_ids and 'entitlement_id' in {r['name'] for r in db.execute('PRAGMA table_info(local_unlocked_days)')}:
        sandbox_orders.init_days(db)
        report_dates = [r['date'] for r in db.execute(
            "SELECT date,entitlement_id FROM active_days WHERE uid=? AND entitlement_kind='strategy' ORDER BY date",
            (uid,)) if r['entitlement_id'] in report_ids]
    current.update(systemReportDates=report_dates, points=total * client_api.UI['cfg']['dayCost'],
                   strategyTotal=total, trialStrategyTotal=trial_base + trial_bonus,
                   trialBaseStrategyTotal=trial_base, trialBonusTotal=trial_bonus,
                   paidStrategyTotal=paid_strategy,
                   trialPurchased=trial_purchased, trialDataUntil=_date_label(trial_until),
                   paidDataUntil=_date_label(paid_data_until),
                   dataUntil=_date_label(data_until), subUntil=_date_label(data_until),
                   dataSubscription=data_active, paidDataSubscription=paid_data_active,
                   trialDataSubscription=trial_data_active, fullSubscription=False,
                   evalCredits=self_remaining + trial_remaining, evalSelfTotal=self_eval,
                   evalTrialTotal=trial_eval, evalLegacyTotal=legacy_eval,
                   evalSelfRemaining=self_remaining, evalTrialRemaining=trial_remaining,
                   evalPurchasedRemaining=sum(item['remaining'] for item in evaluations if item['kind']=='self'),
                   evalStrategyRemaining=0, evalDailyLimit=0, evalFreeRemaining=0,
                   strategyEvalPerDay=int(daily_eval),
                   rechargeCount=sum(1 for order in rights if order.get('status') == 'paid' and not order.get('testOnly')),
                   tierId=tier['id'], tierName=tier_name, tierBadgeColor=tier['badgeColor'],
                   permissions=permissions, level=2 if data_active else int(bool(total)),
                   passTierId='tier_vip' if total else '',
                   baseTierId='tier_data' if data_active else base['id'])
    return current


def attach(response):
    key = 'user' if response.get('user') else 'me'
    user = response.get(key)
    if not response.get('ok') or not user or user.get('id') in (None, 'guest'):
        return response
    with local_accounts.connect() as db:
        orders = _orders(db, user['id'])
        test_orders = sandbox_orders.history(db, user['id'])
        current = attach_user(db, user)
    for seq, order in enumerate(sorted((o for o in orders if o['status'] == 'paid'),
                                       key=lambda o: (o['paidAt'], o['id'])), 1):
        order['seq'] = seq
    orders.extend(test_orders)
    orders.sort(key=lambda item: item['at'], reverse=True)
    return {**response, key: current, 'orders': orders}


def settle(order_id, channel, amount, transaction_id):
    """Server-only entry point AFTER verification of a real merchant receipt.

    amount is the verified amount in yuan. A repeated notification for the
    same receipt returns the already-paid order. No public HTTP route may
    call this function with unverified fields supplied by a client.
    """
    if not isinstance(transaction_id, str) or not transaction_id.strip() or len(transaction_id) > 256:
        raise Refused('缺少有效的交易流水')
    if not isinstance(order_id, str) or not order_id:
        raise Refused('缺少订单号')
    receipt = hashlib.sha256(transaction_id.strip().encode()).digest()
    try:
        with local_accounts.connect(write=True) as db:
            _init(db)
            row = db.execute('SELECT * FROM member_orders WHERE id=?', (order_id,)).fetchone()
            if not row:
                raise Refused('未找到订单', 404)
            if channel != row['channel'] or _fen(amount) != row['amount_fen']:
                raise Refused('到账渠道或金额与订单不符', 409)
            if row['status'] == 'paid' and row['receipt'] == receipt:
                return _record(row)
            if row['status'] not in ('pending', 'review'):
                raise Refused('该订单已处理', 409)
            db.execute("""UPDATE member_orders SET status='paid',receipt=?,processed=?
                          WHERE id=? AND status IN ('pending','review')""",
                       (receipt, time.time_ns() // 1000000, order_id))
            return _record(db.execute('SELECT * FROM member_orders WHERE id=?', (order_id,)).fetchone())
    except sqlite3.IntegrityError:
        raise Refused('该交易流水已处理', 409)
