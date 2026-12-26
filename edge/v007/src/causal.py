"""Date-gated local forecasts. Only complete scores through D-2 can enter day D."""
from collections import defaultdict
from datetime import date
from math import isfinite

import candidates as c
import model

DELAY = 2
LOCK = model._day('2026-03-07')
VALIDATE = model._day('2025-01-01')
LAST_VALIDATION = LOCK - DELAY
MIN_VALIDATION = 100
MAJOR = frozenset(('英超', '意甲', '西甲', '德甲', '法甲'))


def _final(m):
    return (isinstance(m, dict) and m.get('liveStatus') in (None, 'finished') and
            all(type(m.get(k)) is int and 0 <= m[k] <= 99 for k in ('hg', 'ag')))


def _history(history, last):
    """Whitelist result fields. Reject ambiguous scores instead of choosing by order."""
    games = {}
    for m in history:
        if not _final(m):
            continue
        try:
            key = model._key(m)
        except (ValueError, TypeError):
            continue
        if key[0] > last:
            continue
        score = dict(hg=m['hg'], ag=m['ag'])
        ht = m.get('ht')
        if not isinstance(ht, (list, tuple)) or len(ht)!=2:
            ht = m.get('hhg'), m.get('hag')
        if all(type(x) is int and 0<=x<=n for x,n in zip(ht,(m['hg'],m['ag']))):
            score['ht'] = tuple(ht)
        if key not in games:
            games[key] = score
        else:
            old = games[key]
            if old is None or (old['hg'],old['ag']) != (score['hg'],score['ag']):
                games[key] = None
            elif old.get('ht') != score.get('ht'):
                old.pop('ht',None)
    grouped = defaultdict(list)
    for key,score in sorted(games.items()):
        if score is not None:
            grouped[key[0]].append((key,score))
    return grouped


def _select(stats):
    if stats['poisson'].n < MIN_VALIDATION:
        return 'poisson'
    return min(stats, key=lambda name:(stats[name].log_loss, stats[name].brier))


def predict_many(history, matches):
    """Return one snapshot per queried fixture, in the input order.

    Prediction inputs consist only of the league, date and ordered team names.
    Creation, learning and scoring of outcomes use separate dates. The forecast
    of day t is never assessed for selection before day t+2.
    """
    queries = defaultdict(list)
    for i, m in enumerate(matches):
        key = model._key(m)
        queries[key[0]].append((i,key))
    if not queries:
        return []
    labels = _history(history,max(queries)-DELAY)
    # Query days do not drive learning. This makes single and batched replay equal.
    timeline = set(queries) | {d+DELAY for d in labels}
    timeline.update(d for d in labels if VALIDATE<=d<=LAST_VALIDATION)
    state = c._State()
    scores = {name:model._Metrics() for name in c.NAMES}
    pending = {}
    selected = None
    through = None
    train_n = 0
    out = [None] * sum(map(len,queries.values()))
    for today in sorted(timeline):
        mature = today-DELAY
        batch = labels.get(mature)
        if batch:
            for key, result in batch:
                if key in pending:
                    outcome = model._outcome(result['hg'],result['ag'])
                    for name, p in pending.pop(key).items():
                        scores[name].add(p,outcome)
            # Compute the learning gradient only after labels mature. This is
            # distinct from the pre-match probabilities used for validation.
            state.learn([(key, result, state.forecast(key,{})) for key,result in batch])
            through = date.fromordinal(mature).isoformat()
            train_n += len(batch)
        if today>=LOCK and selected is None:
            selected = _select(scores)
        if VALIDATE<=today<=LAST_VALIDATION:
            for key,_ in labels.get(today,()):
                if key[1] in MAJOR:
                    pending[key] = state.forecast(key,{})['all']
        for index, key in queries.get(today,()):
            ai = c._details(state.forecast(key,{}),key,{},selected or 'poisson')
            ai.update(through=through,latestTrainDate=through,trainN=train_n,
                      validationN=scores['poisson'].n)
            out[index] = ai
    return out


def performance(rows):
    """Evaluate stored price-free predictions, without recomputing or backfilling."""
    stats = c._Stats()
    seen = set()
    for m in rows:
        if not _final(m) or m.get('league') not in MAJOR:
            continue
        ai = m.get('ai')
        if not isinstance(ai,dict) or 'through' not in ai or 'trainN' not in ai:
            continue
        if ai.get('marketProbs') is not None or ai.get('marketWeight',0) != 0:
            continue
        try:
            key = model._key(m)
            cutoff = model._day(ai['through']) if ai['through'] is not None else None
        except (TypeError, ValueError):
            continue
        if key[0]<LOCK or key in seen or (cutoff is not None and cutoff>key[0]-DELAY):
            continue
        if type(ai['trainN']) is not int or ai['trainN']<0 or (cutoff is None)!=(ai['trainN']==0):
            continue
        p = ai.get('probs')
        if not isinstance(p,(list,tuple)) or len(p)!=3 or not all(
                type(x) in (int,float) and isfinite(x) and 0<=x<=1 for x in p):
            continue
        if abs(sum(p)-1)>1e-6:
            continue
        seen.add(key)
        stats.add(key,p,model._outcome(m['hg'],m['ag']))
    out = stats.report()
    out.update(start=date.fromordinal(min(stats.days)).isoformat() if stats.days else None,
               end=date.fromordinal(max(stats.days)).isoformat() if stats.days else None)
    return out
