"""Optional, single-fixture test market for the isolated V007 test origin."""
import json
import os
from datetime import datetime, timedelta
from pathlib import Path
from secrets import SystemRandom
from tempfile import NamedTemporaryFile

import m0
import public_matches
import reference
import strategy_service


MARKER = Path("/tmp/test-market.json")


def enable():
    """Create the marker once. Restarting the origin preserves teams and quotes."""
    if MARKER.is_file():
        return json.loads(MARKER.read_bytes())
    rng = SystemRandom()
    home, away = rng.sample(('星帆', '霜原', '云塔', '鸣沙', '晴湾', '月岬'), 2)
    odds = [rng.randint(134, 162) / 100, rng.randint(355, 430) / 100, rng.randint(465, 660) / 100]
    if rng.getrandbits(1):
        odds.reverse()
    spec = dict(home='测试·'+home, away='测试·'+away, odds=odds, offset=rng.randrange(4000))
    MARKER.parent.mkdir(parents=True, exist_ok=True)
    with NamedTemporaryFile(mode='w', encoding='utf8', dir=MARKER.parent) as temp:
        json.dump(spec, temp, ensure_ascii=False)
        temp.flush()
        try:
            os.link(temp.name, MARKER)
        except FileExistsError:
            pass  # Another process finished setup first.
    return json.loads(MARKER.read_bytes())


def disable():
    """The next publication will omit the test fixture."""
    MARKER.unlink(missing_ok=True)


def _test_prices(probabilities):
    # Secondary test prices come from the same score model as the primary market.
    return [round(min(999.0, max(1.01, .90 / p)), 2) for p in probabilities]


def _fixture(spec, today, index, mid, stamp):
    day = today.date().isoformat()
    midnight = today.replace(hour=0, minute=0, second=0, microsecond=0) + timedelta(days=1)
    kickoff = midnight + timedelta(minutes=10)
    spf = spec['odds']
    handicap = -1 if spf[0] < spf[2] else 1
    probabilities = reference.power_probs(spf)
    grid = reference.distribution(*reference.rates(probabilities), handicap)
    prices = dict(spf=spf, rq=_test_prices(grid['rawRq']), ttg=_test_prices(grid['goals']),
                  crs=_test_prices([grid['scoreProbs'][label] for label in reference.CRS]),
                  hafu=_test_prices([grid['halfFull'][label] for label in reference.HALF]))
    plays = dict.fromkeys(prices, True)
    row = dict(id=mid, no='测试001', league='仅供测试', home=spec['home'], away=spec['away'],
               day=day, date=kickoff.date().isoformat(), time=kickoff.strftime('%H:%M'),
               source='测试生成 · 虚拟盘口', selling=True, saleEnd=midnight.isoformat(),
               quoted=plays, single=plays, passPlays=dict.fromkeys(plays, False),
               odds=spf, prices=prices, hcap=handicap, at=stamp)
    # Use the original M0 probability code without invoking any forecast archive.
    row['ai'] = m0.project(row, dict(probs=probabilities))
    row['ai'].update(basis='live', issuedAt=stamp, engineName='M0 · 仅供测试')
    row['ai']['reasons'][0] = '依据测试盘口的三项 SP 进行幂法去水，仅供功能测试。'
    match = public_matches._match(row, mid, index, stamp)
    match.update(testOnly=True, stage='虚拟盘口')
    match['meta'].update(testOnly=True, officialRQ=False)
    strategy_service.attach_sources({'matches':[match]}, {'fixtures':{'matches':[row]}}, stamp)
    return match


def _without_test_market(feed):
    if 'testMarketId' not in feed['feed']:
        return feed
    metadata = dict(feed['feed'])
    metadata.pop('testMarketId')
    metadata.pop('testCapturedAt')
    metadata['revision'] = metadata['revision'].split(':test:')[0]
    return dict(feed, matches=[m for m in feed['matches'] if not m.get('testOnly')], feed=metadata)


def with_test_market(feed, now_ms):
    """Overlay a single test fixture without changing the official feed's clocks."""
    try:
        spec = json.loads(MARKER.read_bytes())
    except FileNotFoundError:
        return _without_test_market(feed)
    today = datetime.fromtimestamp(now_ms / 1000, public_matches.BJ)
    day = today.date().isoformat()
    days = list(feed['days'])
    index = next((i for i, item in enumerate(days) if item['date'] == day), len(days))
    if index == len(days):
        days.append(dict(date=day, label=f'{today.month}月{today.day}日',
                         wd='周'+'一二三四五六日'[today.weekday()]))
    matches = [m for m in feed['matches'] if not m.get('testOnly')]
    used = {m['id'] for m in matches}
    # Change the id with the Beijing competition day to separate review history.
    mid = 8000 + (today.toordinal() + spec['offset']) % 4000
    while mid in used:
        mid += 4000
    stamp = now_ms // 60000 * 60000
    fixture = _fixture(spec, today, index, mid, stamp)
    metadata = dict(feed['feed'], testCapturedAt=stamp, testMarketId=mid)
    revision = str(metadata.get('revision', '')).split(':test:')[0]
    metadata['revision'] = f'{revision}:test:{mid}:{stamp}'
    return dict(feed, days=days, matches=[fixture, *matches], feed=metadata)


def for_transactions(feed):
    """Only the isolated test market can use the test clock for sale validation."""
    metadata = feed['feed']
    if 'testMarketId' not in metadata:
        return feed
    matches = [m for m in feed['matches'] if m.get('testOnly') or m.get('settled')
               or m.get('meta', {}).get('voided')]
    return dict(feed, matches=matches,
                feed=dict(metadata, capturedAt=metadata['testCapturedAt'], failed=False))


def has_test_leg(body,feed):
    mid=feed.get('feed',{}).get('testMarketId')
    legs=body.get('legs')
    return mid is not None and isinstance(legs,list) and any(
        isinstance(leg,dict) and leg.get('m')==mid for leg in legs)


def strategy_feed(feed,day,now):
    if not feed.get('feed',{}).get('testMarketId'):
        return feed
    import local_ledger
    import strategy_service
    if strategy_service.fresh(feed,now) and any(
        not m.get('testOnly') and m.get('matchDate')==day and local_ledger.real_sale(m,now)
        and strategy_service.valid_model(m,now) for m in feed['matches']
    ):
        return feed
    return for_transactions(feed)


def release_pending(db,now,active_day=None):
    # Expiring a test fixture cancels its pending virtual tickets. Never settle
    # the test fixture using a generated score or a similarly named real match.
    import local_ledger
    local_ledger.init(db)
    for row in db.execute("SELECT uid,id,bet FROM local_tickets WHERE json_extract(bet,'$.status')='pending'").fetchall():
        ticket=json.loads(row['bet'])
        legs=ticket.get('legs') or []
        if not legs or not all(leg.get('no')=='测试001' and leg.get('matchDate')!=active_day
                and leg.get('homeName','').startswith('测试·') and leg.get('awayName','').startswith('测试·')
                for leg in legs):
            continue
        ticket.update(status='cancelled',settledAt=now,payout=0)
        db.execute('UPDATE local_tickets SET bet=?,visible=0 WHERE uid=? AND id=?',
                   (local_ledger.packed(ticket),row['uid'],row['id']))
