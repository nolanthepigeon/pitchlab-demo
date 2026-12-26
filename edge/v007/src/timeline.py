"""Bounded chronology of actual forecast.asof locks, independent of model training."""
from datetime import date, datetime, timedelta, timezone
from math import isfinite

from aliases import ALIASES
from model import LABELS
from reference import cutoff

LIMIT = 96
BJ = timezone(timedelta(hours=8))


def identity(game):
    """The first five fields are the canonical identity used by forecast.asof."""
    home, away = game.get('home'), game.get('away')
    return [game.get('date'), game.get('time'), ALIASES.get(home, home),
            ALIASES.get(away, away), game.get('league'), game.get('id'), game.get('mid')]


def _numbers(values, count):
    return (isinstance(values, (list, tuple)) and len(values) == count and
            all(type(n) in (int, float) and isfinite(n) and n >= 0 for n in values))


def _entry(data, at, limit, day):
    if not isinstance(data, dict) or data.get('basis') != 'locked':
        return None
    observed = data.get('sourceAt')
    # Use the exact freshness rule for records issued by forecast.asof.
    if (type(at) is not int or type(observed) is not int or
            not 0 < observed <= at < limit or at - observed >= 180_000):
        return None
    through = data.get('through')
    if through is not None:
        try:
            trained = date.fromisoformat(through)
            if (trained > day - timedelta(days=2) or
                    trained > datetime.fromtimestamp(at/1000, BJ).date()):
                return None
        except (TypeError, ValueError, OverflowError, OSError):
            return None
    p, pick = data.get('probs'), data.get('pick')
    if (not _numbers(p, 3) or max(p) > 1 or abs(sum(p)-1) > 1e-6 or
            pick not in LABELS or max(p) - p[LABELS.index(pick)] > 1e-6):
        return None
    engine = data.get('engineName') or '历史攻防模型'
    if not isinstance(engine, str):
        return None
    # Positive allow-list only. Scores, standings and live fields are never copied.
    item = dict(basis='locked', at=at, sourceAt=observed, through=through,
                probs=[round(n, 7) for n in p], pick=pick, engineName=engine,
                featured=data.get('featured') is True)
    for key, count in (('xg', 2), ('sp', 3)):
        if _numbers(data.get(key), count):
            item[key] = [round(n, 7) for n in data[key]]
    return item


def collect(game, now, previous=None):
    """Return new objects in issuance order. Import both sides of a lock replacement."""
    key = identity(game)
    limit = min(cutoff(game), now+1)
    if (limit <= 1 or not all(key[:6]) or
            ('predictionHistoryKey' in game and game['predictionHistoryKey'] != key)):
        return []
    day = date.fromisoformat(key[0])
    entries = {}
    saved = game.get('predictionHistory')
    if game.get('predictionHistoryKey') == key and isinstance(saved, list):
        for row in saved:
            if isinstance(row, dict):
                point = _entry(row, row.get('at'), limit, day)
                if point:
                    entries.setdefault(point['at'], point)
    for locked in (previous, game.get('locked')):
        if (not isinstance(locked, dict) or locked.get('v') != 1 or
                locked.get('identity') != key[:5]):
            continue
        ai = locked.get('forecast')
        if not isinstance(ai, dict) or ai.get('issuedAt') != locked.get('at'):
            continue
        point = _entry(ai, locked.get('at'), limit, day)
        if point:
            recommendation = ai.get('recommendation')
            if isinstance(recommendation, dict):
                point['featured'] = recommendation.get('featured') is True
            entries.setdefault(point['at'], point)
    result = []
    last = None
    for at in sorted(entries):
        point = entries[at]
        signature = {k:v for k,v in point.items() if k not in ('at','sourceAt')}
        if signature != last:
            result.append(point)
            last = signature
    # Preserve the first observation even if a busy fixture exceeds the limit.
    return result[:1] + result[-(LIMIT-1):] if len(result) > LIMIT else result
