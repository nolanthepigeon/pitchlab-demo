"""Local production forecast. All features are assembled before results are read."""
from datetime import datetime, timedelta
from math import log, isfinite
from copy import deepcopy
import time

import fusion
import model
import momentum
import reference as ref


def captured(game, at):
    """Store the complete contemporaneous market only before both cutoffs."""
    if (not game.get('selling') or game.get('hg') is not None
            or game.get('liveStatus') in ('paused','live','cancelled')
            or not 0<at<ref.cutoff(game)):
        return
    point={k:deepcopy(game[k]) for k in ('odds','prices','quoted','hcap')}
    point['at']=at
    if point['quoted'].get('spf') and not ref.valid(point['odds']):
        return
    if at>game.get('preMatch',{}).get('at',0):
        game['preMatch']=point
    ref.track(game,at)


def permitted(game, now):
    """No price or auxiliary feature without an admissible observation time."""
    limit=min(ref.cutoff(game),now+1)
    point=game.get('preMatch')
    if point and 0<point['at']<limit and (not point.get('quoted',{}).get('spf') or ref.valid(point.get('odds'))):
        return dict(point,hg=None,ag=None)
    # Imported records have timestamps for individual 1X2 changes only.
    # First choose the last timely record, even when a later quote is present.
    picks=[x for x in game.get('snapshots',{}).get('spf',[])
           if ref.valid(x.get('sp')) and type(x.get('at')) in (int,float) and 0<x['at']<limit]
    if picks:
        x=max(picks,key=lambda z:z['at'])
        return dict(odds=x['sp'],at=x['at'],hcap=game.get('hcap',0),hg=None,ag=None,
                    prices={'spf':x['sp']},quoted={'spf':True})
    return None


def summarize_grid(grid,share=.44):
    both=0.
    half=[0.]*9
    for i,row in enumerate(grid):
        for j,w in enumerate(row):
            if i*j:both+=w
            for k,v in enumerate(model._half(i,j,share)):
                half[3*k+ref.sign(i-j)]+=w*v
    return dict(btts=both,halfFull=dict(zip(ref.HALF,half)))


def project(event, local):
    """Independent of date, final score, current standings, and post-game fields."""
    if not event:
        return dict(local,sourceAt=None,engineName='历史攻防模型')
    main=ref.resolve(event,local)
    main['sourceAt']=event['at']
    if main.get('engine')=='crs':
        # Distribute each complete category's market mass within its own cells.
        # This keeps the verified 31-way board and every collapsed view coherent.
        mass=fusion._price_prob(event['prices']['crs'],31)
        raw=[v for row in main['grid'] for v in row]
        prior=fusion._aggregate(raw,fusion.CRS,31)
        adjusted=[w*mass[k]/prior[k] for w,k in zip(raw,fusion.CRS)]
        grid=[adjusted[i:i+11] for i in range(0,121,11)]
        line=event.get('hcap',0)
        top=sorted(zip(fusion.CELLS,adjusted),key=lambda pair:-pair[1])[:5]
        xg=[sum(pt[k]*w for pt,w in zip(fusion.CELLS,adjusted)) for k in (0,1)]
        main.update(grid=grid,goals=fusion._aggregate(adjusted,fusion.TTG,8),
                    scoreProbs=dict(zip(ref.CRS,mass)),xg=xg,
                    scores=[[f'{i}:{j}',w] for (i,j),w in top],
                    margins=dict(zip(map(str,range(-10,11)),fusion._aggregate(adjusted,
                        [i-j+10 for i,j in fusion.CELLS],21))),
                    rq=fusion._aggregate(adjusted,[ref.sign(i-j+line) for i,j in fusion.CELLS],3))
        main.update(summarize_grid(grid))
        main['reasons'][1]=f'预计进球 {xg[0]:.2f} 比 {xg[1]:.2f}，仅供参考'
        main['reasons'][2]='从同场比分概率汇总总进球、让球方向和双方进球概率'
    if main.get('engine')=='M0':
        j=fusion.infer(event,main['probs'],local)
        if j and j['diagnostics']['converged']:
            d=j['diagnostics']
            main.update({k:j[k] for k in ('grid','scores','xg','margins','goals','scoreProbs','rq')})
            main.update(summarize_grid(j['grid']))
            main['joint']=dict(depth=min(local.get('teamSamples') or [0]),used=d['used'],confidence=d['confidence'],conflict=d['conflict'])
            main['engineName']='联合比分模型' if d['used'] else '赛前报价模型'
            main['reasons'][1]=f"预计进球 {j['xg'][0]:.2f} 比 {j['xg'][1]:.2f}，双方都有进球的概率 {main['btts']:.1%}"
            plays={'rq':'让球','crs':'比分','ttg':'总进球'}
            main['reasons'][2]=('联合'+ '、'.join(plays[k] for k in d['used'])+'报价修正比分分布，冲突越大权重越低'
                       if d['used'] else '仅使用有时间记录的胜平负报价修正比分分布')
            main['reasons'][3]='所有比分的胜平负分组与主判一致，半全场按进球时间分配估算'
    return main


def asof(game,local,history,now=None,record=False):
    now=now or int(time.time()*1000)
    key=[game[k] for k in ('date','time','home','away','league')]
    frozen=game.get('locked')
    fresh=game.get('preMatch',{}).get('at',0)
    needs_update=(record and game.get('selling') and game.get('hg') is None and 0<=now-fresh<180000
                  and now<ref.cutoff(game) and fresh>(frozen or {}).get('at',0))
    if (frozen and not needs_update and frozen.get('identity')==key and frozen.get('v')==1
        and 0<frozen['at']<min(ref.cutoff(game),now+1)):
        return deepcopy(frozen['forecast'])
    event=permitted(game,now)
    ai=project(event,local)
    ai['basis']='replay' if game.get('hg') is not None or now>=ref.cutoff(game) else 'live'
    if event:
        ai['sp']=event.get('odds')
    # Exclude the previous day too. Never carry source-side form/standings into training.
    edge=(datetime.fromisoformat(game['date'])-timedelta(days=1)).date().isoformat()
    point=event['at'] if event else 0
    changes=[x for x in game.get('snapshots',{}).get('spf',[]) if type(x.get('at')) in (int,float) and 0<x['at']<=point]
    signals=dict(game,snapshots={'spf':changes},quoted={'spf':bool(event and event['quoted'].get('spf'))})
    ai['signals']=momentum.features([x for x in history if x['date']<edge],signals)
    if (record and game.get('selling') and game.get('hg') is None and
            game.get('liveStatus') not in ('live','paused','cancelled') and
            event and 0<=now-event.get('at',0)<180_000 and 0<now<ref.cutoff(game)):
        ai['basis']='locked'
        ai['issuedAt']=now
        # Replace only on a verified pre-sale observation. At the cutoff this entry freezes.
        game['locked']=dict(v=1,at=now,identity=key,forecast=deepcopy(ai))
    return ai


def evaluate(games):
    groups={'locked':[],'replay':[]}
    metrics=[]
    pending=0
    for m in games:
        ai=m['ai']
        if m.get('hg') is None or m.get('ag') is None:
            pending+=int(ai.get('basis')=='locked')
            continue
        kind=ai.get('basis')
        if kind not in groups or kind=='replay' and not ai.get('sourceAt'):
            continue
        outcome=ref.sign(m['hg']-m['ag'])
        p=ai['probs']
        index=p.index(max(p))
        groups[kind].append(dict(result=outcome,p=p,hit=outcome==index,
                                 featured=ai.get('recommendation',{}).get('featured',False)))
        if kind=='locked' and ai.get('scoreProbs'):
            s=f"{m['hg']}:{m['ag']}"
            if s not in ref.CRS:s=('胜其他','平其他','负其他')[outcome]
            metrics.append([-log(max(ai['scoreProbs'][s],1e-15)),-log(max(ai['goals'][min(7,m['hg']+m['ag'])],1e-15))])
    def stats(rows):
        return dict(all=ref.summarize(rows),featured=ref.summarize([r for r in rows if r['featured']]))
    return dict(locked=stats(groups['locked']),replay=stats(groups['replay']),waiting=pending,
                goalN=len(metrics),losses=[sum(x)/len(metrics) for x in zip(*metrics)] if metrics else [])

