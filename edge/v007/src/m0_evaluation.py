"""Quantify virtual plans using the current M0 marginals and actual quoted prizes."""
from collections import defaultdict
from itertools import product
from math import floor, isfinite, prod

import local_ledger as ledger
import reference

MAX_STATES = 120000
TOL = 1e-5


def probability(match, leg):
    probs = match.get('model', {}).get('model', {}).get(leg['play']) or []
    if len(probs) != ledger.LENGTH[leg['play']] or not all(
        isinstance(p, (float, int)) and isfinite(p) and 0 <= p <= 1 for p in probs
    ) or abs(sum(probs)-1) > (.05 if leg['play']=='hafu' else .001):
        raise ledger.Invalid('该玩法暂无完整 M0 概率，评估未扣次数', 409)
    return probs[leg['opt']] / sum(probs)


def options(home, away, half, hcap):
    sign = reference.sign(home-away)
    label = f'{home}:{away}'
    return dict(spf=sign, rq=reference.sign(home-away+(hcap or 0)), ttg=min(7, home+away),
                crs=reference.CRS.index(label) if label in reference.CRS else (12, 17, 30)[sign],
                hafu=half*3+sign)


def match_cases(match, indices, legs, probabilities):
    """Feasible winning masks. A None mass denotes an unidentifiable joint."""
    plays = {legs[i]['play'] for i in indices}
    if len(plays) == 1:
        cases = [(1 << i, probabilities[i]) for i in indices]
        rest = 1 - sum(p for _, p in cases)
        if rest > TOL:
            cases.append((0, rest))
        return cases
    hcap = match.get('hcap') or 0
    extent = max(10, abs(hcap)+8)
    masks = set()
    for h in range(extent+1):
        for a in range(extent+1):
            for half in ([1]+([0] if h else [])+([2] if a else [])):
                opts = options(h, a, half, hcap)
                masks.add(sum(1 << i for i in indices if opts[legs[i]['play']] == legs[i]['opt']))
    model = match.get('model', {}).get('model', {})
    if plays <= {'crs', 'ttg'} and not model.get('marketGoals') and model.get('grid'):
        exact = defaultdict(float)
        for h,row in enumerate(model['grid']):
            for a,p in enumerate(row):
                opts = options(h,a,1,hcap)
                exact[sum(1 << i for i in indices if opts[legs[i]['play']] == legs[i]['opt'])] += p
        if abs(sum(exact.values())-1) < TOL and all(
            abs(sum(p for mask,p in exact.items() if mask & (1 << i))-probabilities[i]) < TOL
            for i in indices
        ):
            return list(exact.items())
    # Linear marginal equations can determine some cross-market distributions.
    # Only accept a fully determined, non-negative solution.
    masks = sorted(masks)
    equations = [[1.0]*len(masks)+[1.0]]+[
        [float(bool(mask & (1 << i))) for mask in masks]+[probabilities[i]] for i in indices]
    rank = 0
    pivots = []
    for col in range(len(masks)):
        pivot = next((r for r in range(rank,len(equations)) if abs(equations[r][col])>TOL),None)
        if pivot is None:
            continue
        equations[rank],equations[pivot] = equations[pivot],equations[rank]
        scale = equations[rank][col]
        equations[rank] = [v/scale for v in equations[rank]]
        for r,row in enumerate(equations):
            if r != rank and abs(row[col]) > TOL:
                equations[r] = [v-row[col]*w for v,w in zip(row,equations[rank])]
        pivots.append(col)
        rank += 1
        if rank == len(equations):
            break
    if rank == len(masks):
        values = [equations[r][-1] for r in range(rank)]
        if (all(-TOL <= v <= 1+TOL for v in values) and abs(sum(values)-1)<TOL
            and all(abs(sum(v for mask,v in zip(masks,values) if mask & (1<<i))-probabilities[i])<TOL for i in indices)):
            return [(mask, max(0,v)) for mask,v in zip(masks,values)]
    return [(mask,None) for mask in masks]


def estimate(user, feed, legs, notes, stake, multiple, now):
    matches = {m['id']:m for m in feed['matches']}
    groups = defaultdict(list)
    probabilities = []
    for i, leg in enumerate(legs):
        groups[leg['m']].append(i)
        probabilities.append(probability(matches[leg['m']], leg))
    scenarios = [match_cases(matches[mid], indices, legs, probabilities) for mid,indices in groups.items()]
    prizes = [(sum(1<<i for i in note), ledger.prize_fen(ledger.note_units(legs,note,multiple),
               [legs[i]['sp'] for i in note])) for note in notes]
    # Each note selects at most one option from any fixture. Conditional match
    # independence gives its expected payout even if within-fixture joint is unknown.
    ev = sum(prize*prod(probabilities[i] for i in note) for (_,prize),note in zip(prizes, notes))/100-stake
    estimated_max = sum(v for _,v in prizes)/100
    exact = all(p is not None for cases in scenarios for _,p in cases)
    if exact and prod(len(cases) for cases in scenarios) <= min(MAX_STATES, 3000000//len(notes)):
        payouts = defaultdict(float)
        for combination in product(*scenarios):
            mask = sum(x[0] for x in combination)
            mass = prod(x[1] for x in combination)
            value = sum(prize for required,prize in prizes if mask & required == required)
            payouts[value] += mass
        hit = sum(p for v,p in payouts.items() if v>0)
        profit = sum(p for v,p in payouts.items() if v>round(stake*100))
        max_prize = max(payouts)/100
        min_hit = min((v for v in payouts if v>0),default=0)/100
        bounds = None
        reason = '按 M0 赛前概率计算各注回款；不同比赛采用条件独立假设。'
    else:
        # Union bounds apply without inventing a cross-market correlation or
        # enumerating an unbounded number of payout states.
        note_probs = [prod(probabilities[i] for i in note) for note in notes]
        high_hit = min(1,sum(note_probs))
        low_hit = max(note_probs)
        guaranteed_profit = [p for (_,v),p in zip(prizes,note_probs) if v>round(stake*100)]
        low_profit = max(guaranteed_profit,default=0)
        high_profit = min(high_hit, (ev+stake)/(stake+.01))
        bounds = dict(hit=[low_hit,max(low_hit,high_hit)],profit=[low_profit,max(low_profit,high_profit)])
        hit = profit = None
        max_prize = estimated_max
        min_hit = min(v for _,v in prizes)/100
        reason = ('同场不同玩法的联合概率无法由当前 M0 边际概率唯一确定，采用可证明的概率区间。'
                  if not exact else '组合状态较多，采用可证明的概率区间。')
    if any(leg['play']=='hafu' for leg in legs):
        reason += ' 半全场使用 M0 有限截断分布归一化。'
    if any(matches[leg['m']]['meta']['analysis']['method']=='crs' for leg in legs):
        reason += ' 缺少胜平负报价的场次使用 M0 比分市场估算。'
    sizing = user.get('sizing') or {}
    budget = sizing.get('bounds') or {}
    initial = user.get('initial') or 0
    share = 100*stake/initial if initial else 0
    cap = min(budget.get('targetBase',0),budget.get('hardCap',0),sizing.get('available',0),
              *(sizing.get('cap',0)-sizing.get('exposure',{}).get(mid,0) for mid in groups))
    suggested = max(0,min(ledger.MAX_MULT,floor(cap/(len(notes)*2))))*len(notes)*2
    profit_floor = bounds['profit'][0] if bounds else profit
    risk = 20+(1-profit_floor)*42+min(32,max(0,(share-3)*2.2))
    risk += 14 if budget.get('hardCap',0)>0 and stake>budget['hardCap'] else 0
    risk += 6 if budget.get('tightened') else 0
    if not suggested:
        risk = max(risk,78)
    score = min(98,max(5,floor(risk+.5)))
    level = '高风险' if score>=78 else '偏高' if score>=62 else '中等' if score>=45 else '中低' if score>=28 else '低'
    condition = ('最高回款仍不高于投入' if max_prize<=stake else
                 '任一命中即可净盈利' if min_hit>stake else '实际命中注的合计回款需超过投入')
    if bounds:
        condition += '；最高回款为理论上限'
    metrics = dict(profitProb=profit,jointHitProb=hit,bankrollSharePct=share,stake=stake,
                   noteCount=len(notes),riskScore=score,riskLevel=level,suggestedStake=suggested,
                   profitCondition=condition,maxPrize=max_prize,expectedNet=round(ev,2))
    if bounds:
        metrics['bounds'] = bounds
    labels = dict(spf=['主胜','平局','客胜'],rq=['让胜','让平','让负'],
                  crs=reference.CRS,ttg=[str(x) for x in range(7)]+['7+'],hafu=reference.HALF)
    diagnosis = dict(verdict=level,
        summary=f'{reason} M0 模型期望净收益 ¥{ev:+.2f}，实际赛果仍存在不确定性。',
        riskPoints=[f'投入占虚拟本金 {share:.2f}%。',
                    f'净盈利概率{"下界" if bounds else ""} {profit_floor:.1%}。',
                    '当前方案超过风控参考额度。' if stake>suggested else '当前方案在风控参考额度内。'],
        sizingAdvice=f'按当前风控及可用虚拟余额，参考投入 ¥{suggested:.2f}。',
        selections=[f"{leg['homeName']} vs {leg['awayName']} · {labels[leg['play']][leg['opt']]} · SP {leg['sp']:.2f} · M0 {p:.1%}" for leg,p in zip(legs,probabilities)],
        notes=[f'第 {i+1} 注：虚拟投入 ¥{2*ledger.note_units(legs,note,multiple):.2f}，命中回款 ¥{prize/100:.2f}' for i,(note,(_,prize)) in enumerate(zip(notes,prizes))],
        intelNotes=['仅供测试 · 本场使用随机测试报价与 M0 概率。' if any(matches[leg['m']].get('testOnly') for leg in legs)
                    else '数据为当前已采集的实际赛前赔率与现有 M0 概率。'])
    return metrics, diagnosis
