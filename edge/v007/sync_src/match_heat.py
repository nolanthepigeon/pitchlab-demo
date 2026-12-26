"""Display-only index from pitchlab internal/quant/bias.go. Never market turnover."""
import json, math, sqlite3, time
from contextlib import closing
from datetime import datetime, timedelta, timezone
from audit_odds import power_probs

BJ=timezone(timedelta(hours=8))

def rnd(x):
    return int(math.copysign(math.floor(abs(x)+.5),x))

def rows(labels, opening, latest, stakes):
    p=power_probs(latest)
    total=sum(stakes)
    def weight(i):
        tilt=(stakes[i]/total-p[i])*.22 if total else 0
        drift=(opening[i]-latest[i])/opening[i]
        return max(.05, max(.04,p[i])**1.1+drift*.55+tilt+(.025 if i==0 else 0))
    w=list(map(weight,range(3)))
    shares=[rnd(n/sum(w)*1000)/10 for n in w[:2]]
    shares.append(rnd((100-sum(shares))*10)/10)
    result=[]
    for i,share in enumerate(shares):
        trade=rnd(10000*share/100)
        result.append(dict(label=labels[i],sp=latest[i],tradeIdx=trade,share=share,
            plIdx=rnd(10000-trade*latest[i]),heatIdx=rnd((share-p[i]*100)*2.4)))
    return result

def volume(match, play, until):
    # Aggregate only eligible local tickets, never return account identifiers or individual amounts.
    from database import DB
    from local_ledger import matching_fixture
    out=[0.,0.,0.]
    try:
        with closing(sqlite3.connect(DB,timeout=1)) as db:
            for record, in db.execute('SELECT bet FROM local_tickets WHERE visible=1'):
                b=json.loads(record)
                if b.get('status')=='cancelled' or not (0 < b.get('at',0) <= until):continue
                for leg in b['legs']:
                    i=leg['opt']
                    if leg['play']!=play or not 0<=i<3 or not matching_fixture(leg,[match]):continue
                    out[i]+=2*leg['mult'] if leg.get('mult',0)>0 else b['stake']/len(b['legs'])
    except (sqlite3.Error, ValueError, TypeError, KeyError):
        return [0.,0.,0.]
    return out

def valid(v):
    return isinstance(v,list) and len(v)==3 and all(type(n) in (int,float) and math.isfinite(n) and n>1 for n in v)

def bias(match, play):
    if not match or play not in ('spf','rq'):return dict(ok=False,bias=None)
    meta=match['meta']
    quoted=meta.get('quotedPlays') or {}
    now=int(time.time()*1000)
    until=min(now,int(datetime.fromisoformat(match['koIso']).timestamp()*1000)-1)
    labels=['主胜','平局','客胜']
    samples=[]
    opening=None
    if quoted.get(play):
        if play=='rq':
            line=match.get('hcap')
            if type(line)!=int or not line:return dict(ok=True,bias=None)
            labels=['让'+k+'('+format(line,'+d')+')' for k in '胜平负']
        prices=match['odds'].get(play)
        for sn in (match.get('spSnapshots') or {}).get(play,[]):
            samples.append((sn.get('capturedAt'),[sn.get(k) for k in ('spHome','spDraw','spAway')]))
        basis='sp'
    elif play=='spf' and not quoted.get('rq'):
        info=(meta.get('sports') or {}).get('intlOdds') or {}
        prices=[info.get(k) for k in ('homeDec','drawDec','awayDec')]
        samples=[(v['at'],v['sp']) for v in info.get('points',[])]
        if valid(info.get('open')):opening=info['open']
        basis='international'
    else:return dict(ok=True,bias=None)
    if not valid(prices):return dict(ok=True,bias=None)
    intervals=[]
    last=0
    for stamp,point in samples:
        if type(stamp) not in (int,float) or not last<stamp<=until or not valid(point):continue
        last=stamp
        opening=opening or point
        # Historical checkpoints only use the quotes already known at each timestamp.
        h,d,a=[r['plIdx'] for r in rows(labels,opening,point,[0,0,0])]
        intervals.append(dict(label=datetime.fromtimestamp(stamp/1000,BJ).strftime('%m-%d %H:%M'),
                              hPl=h,dPl=d,aPl=a,totalPl=int((h+d+a)/3)))
    stakes=volume(match,play,until) if basis=='sp' else [0,0,0]
    result=rows(labels,opening or prices,prices,stakes)
    return dict(ok=True,bias=dict(play=play,source='synthetic',basis=basis,totalIdx=10000,rows=result,
            shares=[r['share'] for r in result],intervals=intervals if len(intervals)>1 else []))
