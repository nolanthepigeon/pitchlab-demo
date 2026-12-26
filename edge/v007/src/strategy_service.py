"""Current, server-issued M0 strategies for the opened competition day."""
import hashlib
import hmac
import secrets
from math import floor, isfinite

import local_ledger as ledger
import reference

KEY = None  # assigned from the Worker secret before serving
MAX_SOURCE_AGE = 180000


def fresh(feed, now):
    stamp = feed.get('feed', {}).get('capturedAt')
    return (type(stamp) in (int, float) and 0 <= now - stamp <= MAX_SOURCE_AGE
            and not feed['feed'].get('failed'))


def signature(legs, passes, multiple):
    canonical = []
    for leg in legs:
        item = {k:leg[k] for k in ('m','play','opt')}
        item['sp'] = float(leg['sp'])
        if leg['play']=='rq':
            item['hcap'] = leg.get('hcap')
        if 'mult' in leg:
            item['mult'] = leg['mult']
        canonical.append(item)
    return [sorted(canonical,key=lambda leg:(leg['m'],leg['play'],leg['opt'])), sorted(passes), multiple]


def attach_sources(feed, doc, now):
    # The mathematical M0 module and its recorded forecast remain unchanged.
    # Expose the actual model input timestamp, not the whole-feed timestamp.
    raw = doc['fixtures']['matches']
    for match, row in zip(feed['matches'], raw):
        ai = row.get('ai') or {}
        meta = match['meta'].get('analysis')
        if meta and ai.get('algorithm') == 'M0-v1':
            meta.update(algorithm=ai['algorithm'], sourceAt=ai.get('sourceAt'),
                        asOf=ai.get('issuedAt') or now, basis=ai.get('basis'))
    return feed


def valid_model(match, now, play='spf'):
    meta = match['meta'].get('analysis') or {}
    source = meta.get('sourceAt')
    issued = meta.get('asOf')
    if (meta.get('algorithm') != 'M0-v1' or meta.get('basis') not in ('locked','live')
            or meta.get('method') not in ('M0','crs') or type(source) is not int or type(issued) is not int
            or not 0 < source <= issued <= now or now-source > MAX_SOURCE_AGE):
        return False
    model = match.get('model',{}).get('model',{})
    odds = match.get('odds',{})
    if (len(model.get('spf') or []) != 3 or
            not all(type(p) in (int,float) and isfinite(p) and 0 <= p <= 1 for p in model['spf']) or
            (meta['method']=='M0' and not reference.valid(odds.get('spf'))) or
            (play=='rq' and not reference.valid(odds.get('rq')))):
        return False
    expected = reference.power_probs(odds['spf']) if meta['method']=='M0' else reference.score_proxy(odds.get('crs'))
    if not expected or any(abs(p-q)>1e-6 for p,q in zip(model['spf'],expected)):
        return False
    if play == 'rq':
        expected = reference.power_probs(odds['rq'])
        return bool(expected and len(model.get('rq') or [])==3 and all(
            type(p) in (int,float) and abs(p-q)<=1e-6 for p,q in zip(model['rq'],expected)))
    return True


def token(user, day, source, legs, passes, multiple):
    content = ledger.packed([user['id'], day, source, signature(legs, passes, multiple)])
    return hmac.new(KEY, content.encode(), hashlib.sha256).hexdigest()


def market_picks(match, now, play):
    """Current M0 options, in descending probability within one quoted market."""
    meta = match['meta']
    size = ledger.LENGTH.get(play)
    odds = match.get('odds', {}).get(play) or []
    probs = match.get('model', {}).get('model', {}).get(play) or []
    if (not size or not ledger.real_sale(match, now)
            or not meta.get('salePlays', {}).get(play) or not meta.get('quotedPlays', {}).get(play)
            or len(odds) != size or len(probs) != size
            or any(type(v) not in (int,float) or not isfinite(v) or v <= 1 for v in odds)
            or any(type(p) not in (int,float) or not isfinite(p) or not 0 <= p <= 1 for p in probs)
            or (play == 'rq' and (type(match.get('hcap')) is not int or not match['hcap']))
            or not valid_model(match, now, play)):
        return []
    # Match the normalization and finite-tail tolerances in m0_evaluation.
    total = sum(probs)
    if abs(total-1) > (.05 if play == 'hafu' else .001):
        return []
    options = []
    for i in sorted(range(size), key=probs.__getitem__, reverse=True):
        pick = dict(m=match['id'], play=play, opt=i, sp=odds[i], quoted=True, prob=probs[i]/total)
        if play == 'rq':
            pick['hcap'] = match['hcap']
        if play == 'spf':
            pick['reason'] = meta['analysis'].get('reason', 'M0 赛前概率')
        options.append(pick)
    return options


def _budget(user, picks):
    sizing = user.get('sizing') or {}
    bounds = sizing.get('bounds', {})
    return min(bounds.get('targetBase', 0), bounds.get('hardCap', 0), sizing.get('available', 0),
               *(sizing.get('cap', 0) - sizing.get('exposure', {}).get(p['m'], 0) for p in picks))


def plan(user, day, source, picks):
    """One or two independent single bets on one market, or two different fixtures."""
    if not 1 <= len(picks) <= 2:
        return None
    cross = len({p['m'] for p in picks}) == 2
    if cross and source != 'daily':
        return None
    if not cross and (len({p['play'] for p in picks}) != 1 or
                      len({p['opt'] for p in picks}) != len(picks)):
        return None
    count = 1 if cross else len(picks)
    mult = min(ledger.MAX_MULT, floor(_budget(user, picks) / (2 * count)))
    if mult < 1:
        return None
    stake = 2 * mult * count
    # Different fixtures follow M0's conditional independence convention.
    # Within a market the selected outcomes are mutually exclusive.
    if cross:
        cases = [(ledger.prize_fen(mult, [p['sp'] for p in picks]), picks[0]['prob']*picks[1]['prob'])]
    else:
        cases = [(ledger.prize_fen(mult, [p['sp']]), p['prob']) for p in picks]
    if any(prize <= stake*100 for prize, _ in cases):
        return None
    hit = min(1., sum(prob for _,prob in cases))
    loss = 1 - hit
    profile = user.get('profile') or {}
    limits = profile.get('riskLimits', {}).get(profile.get('risk'), {})
    if any(limits.get(k) is not None and loss > limits[k] for k in ('maxFullLoss','maxLossRate')):
        return None
    legs = [{k: p[k] for k in ('m','play','opt','sp','quoted','hcap') if k in p} for p in picks]
    passes = ['2x1' if cross else 'single']
    payout = {0:loss}
    for cents, mass in cases:
        payout[cents] = payout.get(cents, 0.) + mass
    return dict(legs=legs, passes=passes, mult=mult, noteCount=count, stake=stake,
                maxPrize=max(payout)/100, minHitPrize=min(c for c,_ in cases)/100,
                hit=hit, profit=hit, flat=0, loss=loss, fullLoss=loss, partialLoss=0,
                maxLoss=stake, ev=sum(c*p for c,p in cases)/100-stake, known=True,
                outcomes=[dict(prize=c/100,prob=p) for c,p in sorted(payout.items())],
                strategyToken=token(user,day,source,legs,passes,mult))


def _choices(user, match, now):
    """Find eligible single alternatives and the best pass leg for a fixture."""
    singles = []
    pass_pick = None
    meta = match['meta']
    for play in ledger.LENGTH:
        single = meta.get('singlePlays',{}).get(play) is True
        passing = meta.get('passPlays',{}).get(play) is True
        if not single and not passing:
            continue
        options = market_picks(match, now, play)
        if not options or _budget(user, options[:1]) < 2:
            continue
        top = options[0]
        if top['prob'] > .5:
            if single:
                singles.append([top])
            if passing and (not pass_pick or top['prob'] > pass_pick['prob']):
                pass_pick = top
        if single:
            # With two equal independent single stakes each winning option
            # must cover both stakes. Do not count a net loss as a success.
            split = [p for p in options if ledger.prize_fen(1, [p['sp']]) > 400][:2]
            if len(split) == 2 and sum(p['prob'] for p in split) > .5:
                singles.append(split)
    singles.sort(key=lambda picks: (-sum(p['prob'] for p in picks),len(picks)))
    return singles, pass_pick


def decision(user, feed, day, now):
    if feed.get('feed',{}).get('testMarketId'):
        import test_market
        feed = test_market.strategy_feed(feed,day,now)
    matches = [m for m in feed['matches'] if m['matchDate'] == day and ledger.real_sale(m, now)]
    base = dict(day=day, risk=ledger.risk_profile(user['profile'])[0] if user.get('profile') else None, focus=[],
                openCount=len(matches), matches={}, budget=user.get('sizing'), plan=None)
    if not matches:
        return dict(base, status='closed', headline='当日暂无开售赛事')
    if not fresh(feed, now):
        return dict(base, status='data', headline='等待实时赛程数据更新')
    if day not in user.get('strategySources', {}):
        return dict(base, status='data', headline='请开启当日赛事研判')
    best, focus = None, []
    pairs = []
    for match in sorted(matches, key=lambda item: (item['no'],item['id'])):
        mid = str(match['id'])
        options, passing = _choices(user, match, now)
        if passing:
            pairs.append(passing)
        for picks in options:
            selected = plan(user, day, 'match', picks)
            if selected:
                base['matches'][mid] = dict(status='recommend', day=day, risk=base['risk'],
                    headline='本场优选', focus=picks, plan=selected)
                if not best or selected['hit'] > best['hit']:
                    best, focus = selected, picks
                break
        if mid not in base['matches']:
            base['matches'][mid] = dict(status='observation', day=day, risk=base['risk'],
                headline='暂无符合条件的本场优选', reason='当前 M0 概率、销售方式或风控额度未满足优选条件')
    # One eligible leg per fixture. The two largest probabilities maximize
    # the product. A tie favors the standalone match.
    pairs.sort(key=lambda p: -p['prob'])
    if len(pairs) >= 2:
        combo = plan(user,day,'daily',pairs[:2])
        if combo and (not best or combo['hit'] > best['hit']):
            best, focus = combo, pairs[:2]
    if best:
        daily = plan(user, day, 'daily', focus)
        return dict(base, status='recommend', headline='今日最佳策略', focus=focus, plan=daily)
    return dict(base, status='risk', headline='暂无符合条件的当日策略')


def verify_plan(user, feed, legs, passes, multiple, source, now, supplied):
    dates = {leg['matchDate'] for leg in legs}
    if (source not in ('match', 'daily') or len(dates) != 1
            or not isinstance(supplied, str) or len(supplied) != 64):
        return False
    day = next(iter(dates))
    if day not in user.get('strategySources', {}) or not fresh(feed, now):
        return False
    current = decision(user, feed, day, now)
    if source == 'match':
        if passes != ['single'] or len({leg['m'] for leg in legs}) != 1:
            return False
        current = current['matches'].get(str(legs[0]['m']), {})
    selected = current.get('plan')
    if not selected or signature(legs, passes, multiple) != signature(selected['legs'], selected['passes'], selected['mult']):
        return False
    return hmac.compare_digest(supplied, token(user, day, source, legs, passes, multiple))
