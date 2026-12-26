"""Persistent, local virtual tickets using only acquired prices and confirmed results."""
import calendar
import json
import math
import secrets
import sqlite3
import time
from datetime import datetime, timezone, timedelta
from decimal import Decimal
from itertools import combinations, product

import client_api
import local_accounts
import member_orders
import reference
import trial_rewards

BJ = timezone(timedelta(hours=8))
PATHS = {'/api/plans/place', '/api/plans/delete', '/api/day/settle', '/api/day/unlock', '/api/inbox/pop'}
PASS_LIMIT = {'spf': 8, 'rq': 8, 'ttg': 6, 'crs': 4, 'hafu': 4}
LENGTH = {'spf': 3, 'rq': 3, 'ttg': 8, 'crs': 31, 'hafu': 9}
MAX_MULT, MAX_STAKE, MAX_NOTES = 50, 6000, 5000


class Invalid(Exception):
    def __init__(self, message, status=400):
        super().__init__(message)
        self.status = status


def init(db):
    db.execute("""CREATE TABLE IF NOT EXISTS local_tickets (
        uid TEXT NOT NULL, id TEXT NOT NULL, plan_id TEXT NOT NULL,
        request_id TEXT NOT NULL, request TEXT NOT NULL, bet TEXT NOT NULL,
        visible INTEGER NOT NULL DEFAULT 1,
        PRIMARY KEY(uid,id), UNIQUE(uid,plan_id), UNIQUE(uid,request_id))""")
    db.execute("""CREATE TABLE IF NOT EXISTS local_unlocked_days (
        uid TEXT NOT NULL, date TEXT NOT NULL, cost INTEGER NOT NULL,
        PRIMARY KEY(uid,date))""")
    trial_rewards.init(db)


def packed(value):
    return json.dumps(value, ensure_ascii=False, separators=(',', ':'), allow_nan=False, sort_keys=True)


def now_ms():
    return int(time.time() * 1000)


def date_at(at):
    return datetime.fromtimestamp(at / 1000, BJ).date()


def timestamp(value):
    try:
        stamp = datetime.fromisoformat(value)
        if stamp.tzinfo is None:
            return None
        return int(stamp.timestamp() * 1000)
    except (TypeError, ValueError, OverflowError):
        return None


def real_sale(match, now):
    meta = match.get('meta') or {}
    cutoff = timestamp(meta.get('saleEnd'))
    kickoff = timestamp(match.get('koIso'))
    return (not match.get('isDemo') and not match.get('settled') and
            not match.get('resultCalibrated') and not meta.get('voided') and
            meta.get('saleOpen') is True and meta.get('saleStatus') == 'open' and
            kickoff is not None and now < kickoff and
            (cutoff is None or now < cutoff))


def current_date(feed, now):
    today = date_at(now).isoformat()
    dates = sorted({m['matchDate'] for m in feed.get('matches', []) if real_sale(m, now)})
    return dates[0] if dates else today


def score(value):
    return isinstance(value, list) and len(value) == 2 and all(type(x) is int and x >= 0 for x in value)


def matching_fixture(leg, matches):
    fid = leg.get('fid500')
    for match in matches:
        if fid:
            if str(match.get('meta', {}).get('fid500', '')) != fid:
                continue
        elif (match.get('matchDate'), match.get('no')) != (leg.get('matchDate'), leg.get('no')):
            continue
        if (leg.get('homeName'), leg.get('awayName')) == (match.get('homeName'), match.get('awayName')):
            return match
    return None


def can_cancel(leg, matches, now):
    match = matching_fixture(leg, matches)
    if not match or match.get('settled') or match.get('resultCalibrated'):
        return False
    meta = match.get('meta') or {}
    kickoff = timestamp(match.get('koIso'))
    return (kickoff is not None and now < kickoff and not meta.get('voided')
            and not meta.get('liveScore')
            and meta.get('liveStatus','未开赛') in ('','未开赛'))


def outcome(leg):
    h, a = leg['ft']
    def direction(home, away):
        return 0 if home > away else 1 if home == away else 2
    play = leg['play']
    if play == 'spf':
        return direction(h, a)
    if play == 'rq':
        return direction(h + leg['hcap'], a)
    if play == 'ttg':
        return min(7, h + a)
    if play == 'hafu':
        return direction(*leg['ht']) * 3 + direction(h, a)
    label = f'{h}:{a}'
    return reference.CRS.index(label) if label in reference.CRS else (12, 17, 30)[direction(h, a)]


def prize_fen(units, prices):
    # Same two-yuan fixed-prize rule as the existing browser calculator:
    # truncate to mills, round ties to even in cents, cap a single note.
    if not prices:
        return 200 * units
    mills = Decimal(2000)
    for sp in prices:
        mills *= Decimal(str(sp))
    cents, digit = divmod(int(mills), 10)
    if digit > 5 or digit == 5 and cents % 2:
        cents += 1
    n = len(prices)
    limit = 1000000 if n >= 6 else 500000 if n >= 4 else 200000 if n >= 2 else 100000
    return min(cents, limit * 100) * units


def note_units(legs, indices, multiple):
    return legs[indices[0]].get('mult', multiple) if len(indices) == 1 else multiple


def resolve_bet(bet, matches, now):
    if bet['status'] != 'pending':
        return False
    changed = False
    for leg in bet['legs']:
        if leg.get('settled'):
            continue
        match = matching_fixture(leg, matches)
        if not match:
            continue
        kickoff = timestamp(match.get('koIso'))
        if match.get('meta', {}).get('voided') is True:
            leg.update(settled=True, voided=True, ft=None, ht=None)
            changed = True
        elif (kickoff is not None and kickoff <= now and match.get('resultCalibrated') is True
              and score(match.get('ft'))):
            if leg['play'] == 'hafu' and not (match.get('htKnown') and score(match.get('ht'))):
                continue
            leg.update(settled=True, voided=False, ft=match['ft'],
                       ht=match['ht'] if match.get('htKnown') and score(match.get('ht')) else None)
            changed = True
    if all(leg.get('settled') for leg in bet['legs']):
        cents = 0
        legs = bet['legs']
        for indices in bet['notes']:
            active = [legs[i] for i in indices if not legs[i]['voided']]
            if all(outcome(leg) == leg['opt'] for leg in active):
                cents += prize_fen(note_units(legs, indices, bet['multiple']), [l['sp'] for l in active])
        stake_fen = bet['stake'] * 100
        bet.update(payout=cents / 100, status='won' if cents > stake_fen else 'lost' if cents < stake_fen else 'even',
                   settledAt=now)
        changed = True
    return changed


def rows(db, uid, feed, now):
    result = []
    for row in db.execute('SELECT * FROM local_tickets WHERE uid=? ORDER BY rowid', (uid,)).fetchall():
        bet = json.loads(row['bet'])
        if resolve_bet(bet, feed.get('matches', []), now):
            db.execute('UPDATE local_tickets SET bet=? WHERE uid=? AND id=?',
                       (packed(bet), uid, bet['id']))
        result.append((row, bet))
    return result


def settle_all(feed):
    with local_accounts.connect(write=True) as db:
        init(db)
        now = now_ms()
        import strategy_history
        strategy_history.for_user(db, feed, None, now)
        users = db.execute("""SELECT uid FROM local_tickets WHERE json_extract(bet,'$.status')='pending'
            UNION SELECT uid FROM active_days d WHERE entitlement_kind='trial'
            AND NOT EXISTS (SELECT 1 FROM local_trial_outcomes o
                            WHERE o.uid=d.uid AND o.trial_id=d.entitlement_id)""").fetchall()
        for row in users:
            records = rows(db, row['uid'], feed, now)
            trial_rewards.evaluate(db, row['uid'], records, feed, now)


def risk_profile(p):
    profile = local_accounts.effective_profile(p)
    if not profile:
        return None, .03, False
    return profile['risk'], profile['cap'], profile['sensitive']


def budget_bounds(user, bets, now):
    # Port the existing dailyFunds + ComputeStakeBounds rules for virtual tickets.
    profile = user.get('profile') or {}
    initial = float(user.get('initial') or 0)
    if not profile:
        return dict(bounds=dict(hardCap=0, targetBase=0), cap=0, exposure={}, available=0, remaining=0)
    current = date_at(now)
    active = [b for b in bets if b['status'] != 'cancelled']
    closed = sorted((b for b in active if b['status'] != 'pending'), key=lambda b: b['settledAt'])
    net = peak = initial
    for b in closed:
        net += b['payout'] - b['stake']
        peak = max(peak, net)
    held = sum(b['stake'] for b in active if b['status'] == 'pending')
    available = net - held
    exposure = {}
    for b in active:
        if b['status'] == 'pending':
            for mid in {leg['m'] for leg in b['legs']}:
                exposure[mid] = exposure.get(mid, 0) + b['stake']
    spent = [(date_at(b['at']), b['stake']) for b in active]
    month = sum(s for d,s in spent if (d.year,d.month) == (current.year,current.month))
    today = sum(s for d,s in spent if d == current)
    used = len({d for d,s in spent if s > 0 and d < current and (d.year,d.month) == (current.year,current.month)})
    budget = profile['budget']
    base = max(0, min(net, budget))
    risk, risk_cap, sensitive = risk_profile(profile)
    cap = base * risk_cap
    cfg = client_api.UI['cfg']
    freq = profile.get('freq')
    fun = profile.get('fundType') == 'fun'
    days = calendar.monthrange(current.year,current.month)[1]
    visits = {'low':8,'mid':(days*4+6)//7,'high':days}[freq] if fun else 0
    planned = budget/visits if fun else base*(.0175 if freq == 'high' else .0275)
    risk_mult = .65 if sensitive else .85 if risk == '保守' else 1.15 if risk == '激进' else 1
    target = planned * risk_mult * (cfg.get('defaultStakePct') or 3)/3
    if fun:
        target = min(target, planned)
    elif risk == '激进':
        target = min(target, base*.045)
    risk_limit = base * min(risk_cap, (cfg.get('smallBankrollCapPct') or 20)/100 if fun else .08)
    target = min(risk_limit,target)
    if fun and month > today:
        target = min(target, max(0,budget-(month-today))/max(1,visits-used))
    drawdown = (peak-net)/peak if peak > 0 else 0
    tightened = drawdown*100 >= (cfg.get('tighten') or 10)
    if tightened:
        target *= .7
    remaining = min(available,cap,budget-today)
    if fun:
        remaining = min(remaining, budget-month)
    drawdown_limit = profile.get('drawdown') or cfg.get('defaultDrawdown') or 12
    if drawdown < 1:
        reserve = math.ceil(math.nextafter(round(peak*100)*(100-drawdown_limit)/100,-math.inf))
        remaining = min(remaining,(round(available*100)-reserve)/100)
    remaining = max(0, math.floor(math.nextafter(remaining*100,math.inf))/100)
    hard = max(0, min(remaining,risk_limit-today))
    target_base = max(0,min(hard,target-today))
    return dict(bounds=dict(targetBase=target_base,hardCap=hard,tightened=tightened),
                cap=cap,exposure=exposure,available=available,remaining=remaining,held=held,today=today,month=month,
                singleMult=min(MAX_MULT,int(target_base//2)),pairMult=min(MAX_MULT,int(target_base//4)))


def public_user(db, user, records, feed, now):
    trial_rewards.evaluate(db, user['id'], records, feed, now)
    result = member_orders.attach_user(db, user, now)
    strategy = trial_rewards.strategy_state(db, user['id'], now)
    bets = [bet for row,bet in records]
    plans = []
    for row, bet in records:
        if not row['visible']:
            continue
        plan = {k:bet[k] for k in ('epoch','day','at','legs','passes','multiple','count','stake','maxPrize','source','isPriority') if k in bet}
        plan.update(id=row['plan_id'], betId=bet['id'])
        plans.append(plan)
    unlocked = [r['date'] for r in strategy['days']]
    initial = user.get('initial',0)
    low = total = initial
    for b in sorted((b for b in bets if b['status'] not in ('pending','cancelled')), key=lambda b:b['settledAt']):
        total += b['payout']-b['stake']
        low = min(low,total)
    balances = strategy['balances']
    trial_remaining = balances['trial'] + balances['trial_bonus']
    paid_remaining = balances['strategy']
    remaining = trial_remaining + paid_remaining
    result.update(bets=bets,plans=list(reversed(plans)),low=low,
                  currentDate=current_date(feed,now),unlockedDates=unlocked,
                  points=remaining*client_api.UI['cfg']['dayCost'],
                  strategyUses=remaining,trialStrategyUses=trial_remaining,
                  trialBonusUses=balances['trial_bonus'],paidStrategyUses=paid_remaining,
                  strategySources=strategy['sources'],inbox=trial_rewards.pending_messages(db,user['id']),
                  sizing=budget_bounds(result,bets,now))
    evaluated_days = set()
    if db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='local_evaluations'").fetchone():
        evaluated_days = {row['day'] for row in db.execute(
            "SELECT DISTINCT day FROM local_evaluations WHERE uid=? AND bucket='strategy'", (user['id'],))}
    included = {item['id'] for item in strategy['items'] if item.get('dailyEval')}
    evaluation_days = {day: int(day not in evaluated_days and source.get('entitlementId') in included)
                       for day, source in strategy['sources'].items()
                       if source['kind'] == 'strategy' or source.get('accountingKind') == 'strategy'}
    result.update(evalStrategyByDate=evaluation_days,
                  evalStrategyRemaining=evaluation_days.get(result['currentDate'], 0))
    # Finishing the trial does not cancel independent data or evaluation
    # rights. Old unlocked strategy dates remain accessible for review.
    if (result['trialPurchased'] and not result['paidStrategyTotal']
            and not trial_remaining and not result['trialDataSubscription']):
        outcome = db.execute('SELECT 1 FROM active_trials WHERE uid=?', (user['id'],)).fetchone()
        if outcome:
            tiers = {tier['id']: tier for tier in client_api.UI['tiers']}
            tier = tiers['tier_data'] if result['dataSubscription'] else next(
                tier for tier in tiers.values() if tier.get('isDefault'))
            result.update(tierName='方案评估会员' if not result['dataSubscription'] and result['evalSelfRemaining']
                          else tier['name'], tierId=tier['id'], tierBadgeColor=tier['badgeColor'])
    if (result.get('profile') and result['currentDate'] in unlocked
            and result['permissions']['canUseAutoRecommend']):
        import strategy_service
        result['dailyDecision'] = strategy_service.decision(result,feed,result['currentDate'],now)
    else:
        result['dailyDecision'] = None
    import strategy_history
    result['strategyHistory'] = strategy_history.for_user(db, feed, result['dailyDecision'], now)
    return result


def attach(response, feed):
    key = 'user' if response.get('user') else 'me'
    user = response.get(key)
    if not response.get('ok') or not user:
        return response
    now = now_ms()
    with local_accounts.connect(write=True) as db:
        init(db)
        records = rows(db,user['id'],feed,now)
        return {**response,key:public_user(db,user,records,feed,now)}


def prepare(body, feed, now):
    legs = body.get('legs')
    passes = body.get('passes')
    mult = body.get('multiple')
    if (not isinstance(legs,list) or not 1 <= len(legs) <= MAX_NOTES or
        not isinstance(passes,list) or not passes or any(not isinstance(p,str) for p in passes) or
        len(set(passes)) != len(passes) or type(mult) is not int or not 1 <= mult <= MAX_MULT):
        raise Invalid('请核对投注选项、过关方式与倍数')
    matches = {m['id']:m for m in feed['matches']}
    groups, selected, seen = {}, [], set()
    for leg in legs:
        if not isinstance(leg,dict) or type(leg.get('m')) is not int or type(leg.get('opt')) is not int:
            raise Invalid('赛事选项无效')
        mid, play, opt = leg['m'],leg.get('play'),leg['opt']
        match = matches.get(mid)
        if not isinstance(play,str) or play not in LENGTH or not 0 <= opt < LENGTH[play]:
            raise Invalid('玩法或选项无效')
        if (mid, play, opt) in seen:
            raise Invalid('同一选项不能重复')
        seen.add((mid, play, opt))
        if not match or not real_sale(match,now):
            raise Invalid('赛事已停售或销售状态待确认，请刷新后核对',409)
        meta = match['meta']
        quotes = match.get('odds',{}).get(play,[])
        if (meta.get('quotedPlays',{}).get(play) is not True or meta.get('salePlays',{}).get(play) is not True
              or len(quotes) != LENGTH[play] or any(not isinstance(v,(int,float)) or v<=1 for v in quotes)):
            raise Invalid('玩法暂无有效报价',409)
        sp = quotes[opt]
        if type(leg.get('sp')) not in (int,float) or sp != leg['sp']:
            raise Invalid('赔率已更新，请重新核对',409)
        if 'single' in passes and meta.get('singlePlays',{}).get(play) is not True:
            raise Invalid('该玩法不可单关')
        if any(p!='single' for p in passes) and meta.get('passPlays',{}).get(play) is not True:
            raise Invalid('该玩法不可过关')
        item = {k:match[k] for k in ('home','away','homeName','awayName','no','matchDate','koIso')}
        item.update(m=mid,play=play,opt=opt,sp=sp,quoted=True,perUnitPrize=True)
        if meta.get('fid500'):
            item['fid500'] = str(meta['fid500'])
        if play=='rq':
            if type(leg.get('hcap')) is not int or leg['hcap'] != match.get('hcap') or not leg['hcap']:
                raise Invalid('原让球报价已变化，请重新核对',409)
            item['hcap'] = leg['hcap']
        if 'mult' in leg:
            if 'single' not in passes or type(leg['mult']) is not int or not 1<=leg['mult']<=MAX_MULT:
                raise Invalid('单关分注倍数无效')
            item['mult']=leg['mult']
        groups.setdefault(mid,[]).append(len(selected))
        selected.append(item)
    limit = min(PASS_LIMIT[l['play']] for l in selected)
    notes=[]
    stake=0
    maxprize=0
    for p in passes:
        if p=='single':
            combos=([i] for i in range(len(selected)))
        else:
            if len(p)!=3 or p[1:]!='x1' or p[0] not in '2345678':
                raise Invalid('过关方式无效')
            size=int(p[0])
            if size>min(limit,len(groups)):
                raise Invalid('过关场次不足或超出玩法上限')
            combos=(list(comb) for g in combinations(groups.values(),size) for comb in product(*g))
        for note in combos:
            units=note_units(selected,note,mult)
            stake+=2*units
            if stake>MAX_STAKE or len(notes)>=MAX_NOTES:
                raise Invalid('单票超过原有额度或注数上限')
            notes.append(note)
            maxprize+=prize_fen(units,[selected[i]['sp'] for i in note])
    if not notes:
        raise Invalid('请选择有效方案')
    return selected,notes,stake,maxprize/100


def handle(path, body, account, feed):
    if not account:
        return 401,dict(ok=False,msg='请先登录')
    owner = member_orders.attach(dict(ok=True,user=account))
    user = owner['user']
    uid=user['id']
    now=now_ms()
    try:
        with local_accounts.connect(write=True) as db:
            init(db)
            records=rows(db,uid,feed,now)
            trial_rewards.evaluate(db,uid,records,feed,now)
            user=member_orders.attach_user(db,user,now)
            extra={}
            if path=='/api/plans/place':
                if not user.get('profile'):
                    raise Invalid('请先完善个人风控档案',403)
                if body.get('reportVersions'):
                    raise Invalid('当前未取得可核验的优选方案，请重新核对',409)
                source=body.get('source')
                if source not in (None,'custom','match','daily') or (
                    body.get('isPriority') is True and source not in (None,'daily')
                ):
                    raise Invalid('方案来源无效')
                if body.get('isPriority') is True:
                    source='daily'
                source=source or 'custom'
                req=body.get('requestId')
                if not isinstance(req,str) or not req or len(req)>128:
                    raise Invalid('确认请求无效')
                existing=next(((row,b) for row,b in records if row['request_id']==req),None)
                if existing:
                    if existing[0]['request']!=packed(body):
                        raise Invalid('该确认已处理，请核对清单',409)
                    bet=existing[1]
                else:
                    legs,notes,stake,maxprize=prepare(body,feed,now)
                    bounds=budget_bounds(user,[b for _,b in records],now)
                    hard=min([bounds['bounds']['hardCap']]+[bounds['cap']-bounds['exposure'].get(l['m'],0) for l in legs])
                    if stake>hard+.0001 or stake>bounds['available']+.0001:
                        raise Invalid('超出当前可用虚拟额度，请核对余额和待结清单')
                    provenance={}
                    if source in ('daily','match'):
                        dates={leg['matchDate'] for leg in legs}
                        if len(dates)!=1:
                            raise Invalid('当前未取得可核验的优选方案，请重新核对',409)
                        day=next(iter(dates))
                        view=public_user(db,user,records,feed,now)
                        entitlement=view['strategySources'].get(day)
                        if not entitlement or not view['permissions']['canUseAutoRecommend']:
                            raise Invalid('当前未取得可核验的优选方案，请重新核对',409)
                        import strategy_service
                        if not strategy_service.verify_plan(
                            view,feed,legs,body['passes'],body['multiple'],source,now,body.get('strategyToken')
                        ):
                            raise Invalid('当前未取得可核验的优选方案，请重新核对',409)
                        # Two mutually exclusive singles cannot both pay out.
                        if (body['passes']==['single'] and len(legs)==2
                                and len({(leg['m'],leg['play']) for leg in legs})==1):
                            maxprize=max(prize_fen(note_units(legs,note,body['multiple']),
                                                  [legs[note[0]]['sp']]) for note in notes)/100
                        provenance=dict(strategyDate=day,
                                        strategyEntitlementId=entitlement.get('entitlementId'),
                                        strategyEntitlementKind=entitlement['kind'])
                    bet=dict(id='b'+secrets.token_hex(12),epoch=0,day=next((m['day'] for m in feed['matches'] if m['id']==legs[0]['m']),0),
                             at=now,kind='plan',legs=legs,notes=notes,passes=body['passes'],multiple=body['multiple'],
                             count=len(notes),stake=stake,maxPrize=maxprize,odds=round(maxprize/stake,2),
                             source=source,isPriority=source=='daily',status='pending',payout=0,settledAt=0,
                             **provenance)
                    db.execute('INSERT INTO local_tickets(uid,id,plan_id,request_id,request,bet) VALUES(?,?,?,?,?,?)',
                               (uid,bet['id'],'p'+secrets.token_hex(12),req,packed(body),packed(bet)))
                extra.update(bet=bet,count=bet['count'],total=bet['stake'])
            elif path=='/api/plans/delete':
                ids=body.get('ids')
                if not isinstance(ids,list) or not ids or not all(isinstance(i,str) for i in ids):
                    raise Invalid('请选择清单记录')
                count=refunded=0
                for row,bet in records:
                    if row['plan_id'] not in ids or not row['visible']:
                        continue
                    # Only revoke an unstarted ticket. Otherwise
                    # remove the display plan and retain the underlying ledger.
                    if bet['status']=='pending' and all(
                        can_cancel(l,feed['matches'],now) for l in bet['legs']):
                        bet.update(status='cancelled',settledAt=now,payout=0)
                        refunded+=bet['stake']
                    db.execute('UPDATE local_tickets SET visible=0,bet=? WHERE uid=? AND id=?',
                               (packed(bet),uid,bet['id']))
                    count+=1
                extra.update(count=count,refunded=refunded)
            elif path=='/api/day/unlock':
                day=body.get('date')
                cost=client_api.UI['cfg']['dayCost']
                if body.get('dayCost')!=cost:
                    raise Invalid('分析次数配置已更新，请重新确认',409)
                prior=db.execute('SELECT 1 FROM active_days WHERE uid=? AND date=?',(uid,day)).fetchone()
                if not prior:
                    if day!=current_date(feed,now) or not any(m['matchDate']==day and real_sale(m,now) for m in feed['matches']):
                        raise Invalid('该竞彩日暂无可开启的研判',409)
                    strategy=trial_rewards.strategy_state(db,uid,now)
                    if not strategy['next']:
                        raise Invalid('可用分析次数不足',402)
                    if not user.get('permissions',{}).get('canViewAiAnalysis',False):
                        raise Invalid('当前套餐未开通赛事研判',403)
                    from strategy_service import fresh, valid_model
                    import test_market
                    offers = test_market.strategy_feed(feed,day,now)
                    if not fresh(offers,now) or not any(
                        m['matchDate']==day and real_sale(m,now) and valid_model(m,now)
                        for m in offers['matches']
                    ):
                        raise Invalid('等待真实赛前概率更新后再开启，未使用策略次数',409)
                    trial_rewards.record_unlock(db,uid,day,cost,strategy['next'],feed,now)
            elif path=='/api/inbox/pop':
                extra['popped']=trial_rewards.acknowledge(db,uid,now,body.get('id'))
            elif path!='/api/day/settle':
                raise Invalid('请求无效',404)
            records=rows(db,uid,feed,now)
            return 200,{**owner,**extra,'user':public_user(db,user,records,feed,now)}
    except Invalid as err:
        return err.status,dict(ok=False,msg=str(err))
    except sqlite3.Error:
        return 503,dict(ok=False,msg='本机虚拟账户服务暂不可用，请稍后核对记录')
