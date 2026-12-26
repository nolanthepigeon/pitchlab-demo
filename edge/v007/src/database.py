"""Local analytics, data-source isolation, and a small SQLite user store."""
import json
import sqlite3
from functools import lru_cache
from pathlib import Path

import causal
from datetime import datetime
import reference
import forecast
import m0
import timeline
import time
import sources
from aliases import ALIASES
import recent

ROOT = Path(__file__).resolve().parent
DATA = ROOT / 'data'
FIXTURES = DATA / 'matches.json'
DB = DATA / 'local.sqlite3'
def encode(obj):
    return json.dumps(obj, ensure_ascii=False, separators=(',',':'), allow_nan=False).encode()


def user_state(new=None):
    con = sqlite3.connect(DB,timeout=5)
    try:
        with con:
            con.execute('CREATE TABLE IF NOT EXISTS account (id INTEGER PRIMARY KEY, content TEXT, updated TEXT)')
            if new is not None:
                con.execute("INSERT OR REPLACE INTO account VALUES(1,?,datetime('now'))", (encode(new).decode(),))
            row = con.execute('SELECT content FROM account WHERE id=1').fetchone()
            return json.loads(row[0]) if row else {}
    finally:
        con.close()


def canon(row):
    return dict(row, **{k:ALIASES.get(row[k],row[k]) for k in ('home','away')})


def compact(ai):
    # Six displayed rows are sufficient. Preserve the complete totals and tails.
    ai['grid'] = [r[:6] for r in ai['grid'][:6]]
    ai['margins'] = {k:v for k,v in ai['margins'].items() if v>1e-8}
    def trim(x):
        if isinstance(x,float):
            return round(x,7)
        if isinstance(x,dict):
            return {k:trim(v) for k,v in x.items()}
        if isinstance(x,list):
            return [trim(y) for y in x]
        return x
    return trim(ai)


def league_corpus(rows):
    trained = [m for m in rows if m['hg'] is not None]
    extra = recent.supplement(trained)
    completed_count = len(trained)
    trained = trained + extra
    known = {(m['league'],m['season'],m['home'],m['away']):m for m in extra}
    for i,row in enumerate(rows):
        match = known.pop((row['league'],row['season'],row['home'],row['away']),None)
        if match:
            rows[i]=dict(match,id=row['id'])
    rows = sorted(rows + list(known.values()),key=lambda m:(m['date'],m['time'] or '',m['id']))
    # Historical replay for the league library is exclusively result-based.
    for m,ai in zip(rows,causal.predict_many(trained,rows)):
        ai.update(basis='replay' if m.get('hg') is not None else 'live',engineName='历史攻防模型')
        if m.get('hg') is None and m.get('oddsAt') and reference.valid(m.get('odds')):
            try:
                at=int(datetime.fromisoformat(m['oddsAt']).timestamp()*1000)
                if 0<at<reference.cutoff(m) and at<=time.time()*1000:
                    ai=m0.project(dict(at=at,hcap=0,quoted={'spf':True},prices={'spf':m['odds']},
                        odds=m['odds'],hg=None,ag=None),ai)
                    ai.pop('rq',None)
            except (ValueError,TypeError):
                pass
        m['ai'] = ai
    backtest=causal.performance(rows)
    for m in rows:
        m['ai']=compact(m['ai'])
        m['predictionHistory']=[]
    return dict(open=rows,report=backtest,complete=completed_count,recentCount=len(extra),
                last=max((m['date'] for m in trained), default='—'))


@lru_cache(maxsize=1)
def cached_corpus(version):
    return league_corpus(sources.read_local())


@lru_cache(maxsize=2)
def fixture_history(version,scores,queries):
    trained=[m for m in cached_corpus(version)['open'] if m['hg'] is not None]
    names=['date','league','home','away']
    keys=[dict(zip(names,row)) for row in queries]
    more=[dict(zip(names+['hg','ag'],row)) for row in scores]
    return causal.predict_many(trained+more,keys)


def build(fixtures=None, rows=None,record=None,*,algorithm='M0'):
    if algorithm not in ('M0','joint'):
        raise ValueError('未知预测版本')
    fixtures = json.loads(FIXTURES.read_bytes()) if fixtures is None else fixtures
    games = fixtures['matches']
    version = (sources.DATA.stat().st_mtime_ns, recent.DATA.stat().st_mtime_ns if recent.DATA.exists() else 0)
    corpus = cached_corpus(version) if rows is None else league_corpus(rows)
    trained=[m for m in corpus['open'] if m['hg'] is not None]
    keys=('date','league','home','away')
    queries=[canon(m) for m in games]
    # For the big five use the dated league corpus. No source-provided form or
    # undated standings. Other leagues contribute only confirmed final scores.
    extra=[{k:m[k] for k in keys+('hg','ag')} for m in queries if m['league'] not in causal.MAJOR
           and m.get('hg') is not None and m.get('ag') is not None]
    history=trained+extra
    if rows is None:
        preds=fixture_history(version,tuple(tuple(x.values()) for x in extra),
                              tuple(tuple(m[k] for k in keys) for m in queries))
    else:
        preds=causal.predict_many(history,queries)
    targets = {row['id']:row for row in record['matches']} if record is not None else {}
    for m,query,ai in zip(games,queries,preds):
        previous = query.get('locked')
        now = int(time.time()*1000)
        target = targets.get(m['id'])
        writable = target is not None and timeline.identity(target) == timeline.identity(m)
        if algorithm=='M0':
            fresh=not (fixtures.get('providers',{}).get('offers',{}).get('status') in ('failed','partial'))
            main,points=m0.predict(query,ai,now,target if writable and fresh else None)
            m['ai']=main if main.get('algorithm')==m0.VERSION else compact(main)
        else:
            # The historical regression suite can still reproduce the previous release.
            main=forecast.asof(query,ai,history,now=now,record=writable)
            m['ai']=compact(main)
            points=timeline.collect(query,now,previous)
            if writable:
                if query.get('locked'):
                    target['locked']=query['locked']
                target['predictionHistory']=points
                target['predictionHistoryKey']=timeline.identity(query)
        m['predictionHistory']=points
        m.pop('predictionHistoryKey',None)
        m.pop(m0.KEY,None)
        m.pop('locked',None)
        if m.get('liveStatus')=='live':
            m['inPlay']=live_forecast(m)
    return dict(fixtures=fixtures,algorithm=m0.VERSION if algorithm=='M0' else 'joint',teamAliases=ALIASES,review=forecast.evaluate(games),**corpus)



def save_fixtures(doc):
    tmp = FIXTURES.with_suffix('.tmp')
    tmp.write_bytes(encode(doc))
    tmp.replace(FIXTURES)


def live_forecast(match):
    """Conditional score estimate, distinct from the stored pre-match report."""
    import math
    import re
    if match.get('liveStatus')!='live' or match.get('hg') is not None or not match.get('score'):
        return None
    clock = str(match.get('liveClock') or '')
    minute = re.match(r'^(\d{1,3})(?!\d)', clock)
    if minute:
        t = int(minute.group(1))
    elif clock=='中场':
        t=45
    else:
        return None
    if not 0<=t<=90:
        return None
    # A regular-time approximation with four minutes of second-half stoppage time.
    remaining = 1 - .45*t/45 if t<=45 else .55*(94-t)/49
    def extra(rate):
        p=[math.exp(-rate)]
        for i in range(1,22):
            p.append(p[-1]*rate/i)
        return p
    h,a = match['score']
    home,away = (extra(v*remaining) for v in match['ai']['xg'])
    probs = [0.,0.,0.]
    for i,u in enumerate(home):
        for j,v in enumerate(away):
            margin=h+i-a-j
            probs[0 if margin>0 else 1 if margin==0 else 2]+=u*v
    return {'minute':t,'probs':[round(v,7) for v in probs]}
