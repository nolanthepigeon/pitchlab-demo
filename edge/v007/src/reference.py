"""Reconstructed public-facing M0 probability and pick rules.

This module consumes decimal market quotations only. It has no dependency
on the reference site's scripts, accounts, API, or private model outputs.
"""
from collections import defaultdict
from math import exp, factorial, isfinite
from functools import lru_cache
from model import LABELS
from audit_odds import power_probs

CRS = '1:0 2:0 2:1 3:0 3:1 3:2 4:0 4:1 4:2 5:0 5:1 5:2 胜其他 0:0 1:1 2:2 3:3 平其他 0:1 0:2 1:2 0:3 1:3 2:3 0:4 1:4 2:4 0:5 1:5 2:5 负其他'.split()
HALF = [x+y for x in '胜平负' for y in '胜平负']


def sign(value):
    return 0 if value>0 else 1 if value==0 else 2


def rates(p):
    total = 2.944 - 1.4*p[1]
    ratio = (max(.05,p[0]) / max(.05,p[2]))**.62
    return tuple(max(.45,min(3.3,v)) for v in (total*ratio/(1+ratio), total/(1+ratio)))


def matrix(h, a, rho=-.11):
    def poisson(x):
        return [exp(-x)*x**k/factorial(k) for k in range(11)]
    def adjust(i,j):
        if i>1 or j>1:
            return 1.
        return max(.05,((1-h*a*rho,1+h*rho),(1+a*rho,1-rho))[i][j])
    left,right=poisson(h),poisson(a)
    raw=[[v*w*adjust(i,j) for j,w in enumerate(right)] for i,v in enumerate(left)]
    total=sum(map(sum,raw))
    return [[v/total for v in row] for row in raw]


def halftime(h,a,share=.44):
    first=matrix(h*share,a*share,0.)
    second=matrix(h*(1-share),a*(1-share),0.)
    result=[0.]*9
    for i in range(7):
        for j in range(7):
            bucket=3*sign(i-j)
            for k in range(7):
                for r in range(7):
                    result[bucket+sign(i+k-j-r)]+=first[i][j]*second[k][r]
    return result


@lru_cache(maxsize=512)
def distribution(h,a,hcap):
    grid=matrix(h,a)
    margins=defaultdict(float)
    raw=[0.,0.,0.]
    raw_rq=[0.,0.,0.]
    scores=[]
    correct=[0.]*len(CRS)
    goals=[0.]*8
    for i,row in enumerate(grid):
        for j,mass in enumerate(row):
            win=sign(i-j)
            raw[win]+=mass
            raw_rq[sign(i-j+hcap)]+=mass
            margins[str(i-j)]+=mass
            goals[min(7,i+j)]+=mass
            label=f'{i}:{j}'
            scores.append((mass,label))
            correct[CRS.index(label) if label in CRS else (12,17,30)[win]]+=mass
    half=halftime(h,a)
    return dict(grid=grid,goals=goals,scoreProbs=dict(zip(CRS,correct)),xg=[h,a],
                halfFull=dict(zip(HALF,half)),margins=dict(margins),rawSpf=raw,rawRq=raw_rq,
                scores=[[label,mass] for mass,label in sorted(scores,reverse=True)[:5]])


def valid(values):
    return isinstance(values,(list,tuple)) and len(values)==3 and all(
        type(v) in (int,float) and isfinite(v) and v>1 for v in values)


def score_proxy(prices):
    """Infer 1X2 from a complete 31-way correct-score market, only if 1X2 is absent."""
    if not isinstance(prices,(tuple,list)) or len(prices)!=len(CRS) or not all(
            type(x) in (int,float) and isfinite(x) and x>1 for x in prices):
        return None
    lo,hi=.5,2.
    q=[1/x for x in prices]
    for _ in range(54):
        k=(lo+hi)/2
        if sum(x**k for x in q)>1:lo=k
        else:hi=k
    w=[x**((lo+hi)/2) for x in q]
    total=sum(w)
    return [sum(group)/total for group in (w[:13],w[13:18],w[18:])]


def resolve(game, local):
    # Past records do not certify which SP was visible before kick-off.
    priced=game.get('hg') is None and bool(game.get('quoted',{}).get('spf')) and valid(game.get('odds'))
    handicap=game.get('prices',{}).get('rq')
    has_rq=game.get('hg') is None and bool(game.get('quoted',{}).get('rq')) and valid(handicap)
    ai=dict(local)
    proxy=None
    if game.get('hg') is None and not priced and game.get('quoted',{}).get('crs'):
        proxy=score_proxy(game.get('prices',{}).get('crs'))
    if priced or proxy:
        p=power_probs(game['odds']) if priced else proxy
        h,a=rates(p)
        ai.update(distribution(h,a,game['hcap']))
        winner=max(range(3),key=p.__getitem__)
        best,second,_=sorted(p,reverse=True)
        gap=best-second
        ai.update(probs=p,marketProbs=p,marketWeight=1.,modelProbs=local['probs'],
                  pick=LABELS[winner],confidence=round(100*best,1),engine='M0',engineName='M0 · 幂法去水',
                  firstHalfShare=.44,risk='高' if gap<.10 or best<.45 else '低' if best>=.65 and gap>=.25 else '中',
                  reasons=['按最新胜平负三项 SP 进行幂法去水，各方向概率合计为 100%',
                           f'预计进球 {h:.2f} 比 {a:.2f}，首选领先次选 {gap*100:.1f} 个百分点',
                           '胜平负和让球各自去水，比分及总进球由低比分修正的泊松分布推算',
                           '风险等级为本地分级，首选概率不代表历史命中率'])
        if proxy:
            ai.update(engine='crs',engineName='比分市场估算')
            ai['reasons'][0]='缺少胜平负报价，将 31 项比分报价幂法去水，再合并为主胜、平局和客胜，不列入精选'
            ai['reasons'][2]='比分分布由估计的胜平负概率反推，不能当作独立证据'
    if has_rq:
        ai['rq']=power_probs(handicap)
    probs=ai['probs']
    i=max(range(3),key=probs.__getitem__)
    featured=bool(priced and probs[i]>.5 and probs[i]>sum(v for j,v in enumerate(probs) if j!=i))
    ai['recommendation']=dict(idx=i,p=probs[i],sp=game['odds'][i] if priced else None,
         play='spf',featured=featured,score=probs[i] if featured else 0.,
         label='精选' if featured else '观察')
    return ai

def cutoff(m):
    """Earliest admissible cutoff in epoch milliseconds, all displays in Beijing."""
    from datetime import datetime
    try:
        times=[datetime.fromisoformat(m['date']+'T'+m['time']+'+08:00')]
        if m.get('saleEnd'):
            times.append(datetime.fromisoformat(m['saleEnd']))
        if any(t.tzinfo is None for t in times):
            return 0
        return int(min(times).timestamp()*1000)
    except (KeyError,TypeError,ValueError):
        return 0


def track(game, at):
    """Capture a local prediction only after observing a valid on-sale quote."""
    if (game.get('hg') is not None or game.get('liveStatus') in ('live','paused') or
        not game.get('selling') or not game.get('quoted',{}).get('spf') or
        not valid(game.get('odds')) or not 0 < at < cutoff(game)):
        return
    entry=dict(at=at,sp=list(game['odds']),p=power_probs(game['odds']))
    log=game.setdefault('tracking',{})
    log.setdefault('first',entry)
    if at > log.get('last',{}).get('at',0):
        log['last']=entry


def summarize(data):
    from math import sqrt, log
    n=len(data)
    hits=sum(x['hit'] for x in data)
    out={'n':n,'hits':hits,'accuracy':None,'ci':None,'brier':None,'logLoss':None,'mean':None}
    if n:
        rate=hits/n
        z=1.959964
        d=1+z*z/n
        c=(rate+z*z/(2*n))/d
        radius=z*sqrt(rate*(1-rate)/n+z*z/(4*n*n))/d
        out.update(accuracy=rate,ci=[max(0,c-radius),min(1,c+radius)],
                   mean=sum(max(x['p']) for x in data)/n,
                   brier=sum(sum((p-(j==x['result']))**2 for j,p in enumerate(x['p'])) for x in data)/n,
                   logLoss=-sum(log(max(x['p'][x['result']],1e-15)) for x in data)/n)
    return out


def review(games):
    """Keep forward monitoring separate from imported price replays."""
    reports=defaultdict(list)
    completed=waiting=0
    for m in games:
        limit=cutoff(m)
        if m.get('hg') is None or m.get('ag') is None:
            waiting+=int(bool(m.get('tracking')))
            continue
        completed+=1
        def before(x):
            return bool(x and valid(x.get('sp')) and isinstance(x.get('at'),(float,int)) and 0<x['at']<limit)
        def measure(item,kind,prob):
            i=max(range(3),key=prob.__getitem__)
            result=sign(m['hg']-m['ag'])
            row=dict(id=m['id'],at=item['at'],sp=item['sp'],p=prob,pick=i,hit=i==result,
                     result=result,featured=prob[i]>.5,kind=kind)
            reports[kind].append(row)
            return row
        m.pop('replay',None)
        for key in ('first','last'):
            row=m.get('tracking',{}).get(key)
            if before(row) and isinstance(row.get('p'),list) and len(row['p'])==3:
                m['replay']=measure(row,key,row['p'])
        if 'replay' not in m:
            quotes=[x for x in m.get('snapshots',{}).get('spf',[]) if before(x)]
            if quotes and m.get('quoted',{}).get('spf'):
                item=max(quotes,key=lambda x:x['at'])
                m['replay']=measure(item,'imported',power_probs(item['sp']))
    out={key:dict(all=summarize(reports[key]),featured=summarize([x for x in reports[key] if x['featured']]))
         for key in ('imported','first','last')}
    return dict(**out,waiting=waiting,completed=completed,excluded=completed-sum('replay' in g for g in games))

