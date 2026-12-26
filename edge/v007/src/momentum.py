"""Pre-match descriptive features, independent of the forecast and pick pipeline."""
from collections import defaultdict
from datetime import date, datetime, timedelta, timezone
from math import isfinite

BJ = timezone(timedelta(hours=8))
WINDOW = 365
HALF_LIFE = 75
OTHER_VENUE = .60
OPPONENT_PRIOR = 8
TEAM_PRIOR = 5


def _market(game):
    """Use dated, quoted, pre-kick 1X2 samples only. Do not invent an opening SP."""
    if game.get('quoted', {}).get('spf') is not True or not game.get('time'):
        return None
    try:
        cutoff = datetime.fromisoformat(game['date'] + 'T' + game['time']).replace(tzinfo=BJ)
        if game.get('saleEnd'):
            end = datetime.fromisoformat(game['saleEnd'].replace('Z', '+00:00'))
            cutoff = min(cutoff, end if end.tzinfo else end.replace(tzinfo=BJ))
        limit = cutoff.timestamp() * 1000
    except (ValueError, TypeError):
        return None
    rows = {}
    for sample in (game.get('snapshots') or {}).get('spf') or []:
        if not isinstance(sample, dict):
            continue
        at = sample.get('at')
        sp = sample.get('sp')
        if not (type(at) in (float, int) and 1e12 < at < limit):
            continue
        if not isinstance(sp, (list, tuple)) or len(sp) != 3 or not all(
                type(x) in (int, float) and isfinite(x) and x > 1 for x in sp):
            continue
        total = sum(1 / x for x in sp)
        rows[at] = [1 / x / total for x in sp]
    if len(rows) < 2:
        return None
    first, last = min(rows), max(rows)
    delta = [round(100 * (y - x), 3) for x, y in zip(rows[first], rows[last])]
    return dict(n=len(rows), first=first, last=last, deltaPP=delta,
                leaderChanged=max(range(3), key=rows[first].__getitem__) !=
                              max(range(3), key=rows[last].__getitem__))


def _valid_score(row):
    return all(type(row.get(k)) is int and row[k] >= 0 for k in ('hg', 'ag'))


def features(history, game):
    """Return JSON-ready metrics. Input dates are ISO local calendar dates, names canonical."""
    cutoff = date.fromisoformat(game['date'])
    lower = (cutoff - timedelta(days=WINDOW)).isoformat()
    names = (game['home'], game['away'])
    unique = {}
    for row in history:
        day = row.get('date')
        # Date filter precedes every score read. Exclude the entire target day.
        if not isinstance(day, str) or not lower <= day < game['date']:
            continue
        if row.get('league') != game['league'] and not any(
                row.get(k) in names for k in ('home', 'away')):
            continue
        if not row.get('home') or not row.get('away') or row['home'] == row['away']:
            continue
        if not _valid_score(row):
            continue
        key = (day, row.get('league') or '', row['home'], row['away'])
        score = row['hg'], row['ag']
        # Reject conflicting results, independent of input order.
        unique[key] = score if unique.get(key, score) == score else None
    fixtures = []
    loads = {team: set() for team in names}
    for (day, league, home, away), score in sorted(unique.items(), reverse=True):
        if score is None:
            continue
        try:
            age = (cutoff - date.fromisoformat(day)).days
        except ValueError:
            continue
        for team in (home, away):
            if team in loads:
                loads[team].add(age)
        if league == game['league']:
            fixtures.append((age, home, away, score[0], score[1]))
    n = len(fixtures)
    baseline = [sum(g[j] for g in fixtures) / n if n else None for j in (3, 4)]
    # Zero-score or tiny samples need a finite divisor. The floor is numerical only.
    rates = [max(.1, x or 0) for x in baseline]
    mu = sum(rates) / 2

    def team_stats(team, venue):
        matches = []
        opponents = defaultdict(lambda: [0., 0., 0., 0.])
        for age, home, away, h, a in fixtures:
            if team == home:
                matches.append((age, 0, away, h, a))
            elif team == away:
                matches.append((age, 1, home, a, h))
            else:
                # Exclude the analysed team's own games from opponent estimates.
                for club, slot, gf, ga in ((home, 0, h, a), (away, 1, a, h)):
                    record = opponents[club]
                    record[0] += gf
                    record[1] += ga
                    record[2] += rates[slot]
                    record[3] += rates[1-slot]
        gaps = loads[team]
        last = matches[:5]
        prev = matches[5:10]
        form = ''.join('胜' if f > a else '平' if f == a else '负' for *_, f, a in last)
        trend = None
        if len(prev) == 5:
            def margin(block):
                return sum(f - a for *_, f, a in block) / len(block)
            trend = round(margin(last) - margin(prev), 3)
        result = dict(n=len(matches), rest=min(gaps, default=None),
                      load14=sum(x <= 14 for x in gaps), form=3*form.count('胜') + form.count('平'),
                      last5=form, trend=trend, sameVenueN=sum(g[1] == venue for g in matches),
                      xgf=None, xga=None, effectiveN=0., weight=0., rawGF=None, rawGA=None)
        if not matches:
            return result
        weighted_for = weighted_against = total = squares = 0.
        prior = OPPONENT_PRIOR * mu
        for age, slot, opp, gf, ga in matches:
            sf, sa, ef, ea = opponents[opp]
            attack = (sf + prior) / (ef + prior)
            conceded = (sa + prior) / (ea + prior)
            w = 2 ** (-age / HALF_LIFE) * (1 if venue == slot else OTHER_VENUE)
            weighted_for += w * gf / rates[slot] / conceded
            weighted_against += w * ga / rates[1-slot] / attack
            total += w
            squares += w*w
        def shrink(value, slot):
            return round(rates[slot] * (value + TEAM_PRIOR) / (total + TEAM_PRIOR), 3)
        result.update(xgf=shrink(weighted_for, venue), xga=shrink(weighted_against, 1-venue),
                      effectiveN=round(total**2 / squares, 2), weight=round(total, 3),
                      rawGF=round(sum(g[3] for g in matches)/len(matches), 3),
                      rawGA=round(sum(g[4] for g in matches)/len(matches), 3))
        return result

    return dict(asOf=game['date'], leagueN=n, home=team_stats(names[0], 0),
                away=team_stats(names[1], 1), market=_market(game))
