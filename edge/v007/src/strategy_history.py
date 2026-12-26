"""Public, settled strategy results. The caller owns the SQLite transaction."""
import json

import local_ledger as ledger
import reference
import strategy_service


def _identity(match):
    # The feed's compact integer indices can change between publications.
    day, no, home, away = (match.get(k) for k in ('matchDate', 'no', 'homeName', 'awayName'))
    kickoff = ledger.timestamp(match.get('koIso'))
    if (not all((day, no, home, away, kickoff)) or match.get('testOnly')
            or match.get('isDemo') or match['meta'].get('testOnly')):
        return None
    return day, no, home, away, kickoff


def _cutoff(match, kickoff):
    end = match['meta'].get('saleEnd')
    return min(kickoff, ledger.timestamp(end) or 0) if end else kickoff


def _first_featured(match, kickoff):
    """Only a time-stamped M0 lock can supply a legacy single-match direction."""
    cutoff = _cutoff(match, kickoff)
    points = []
    for item in match['meta'].get('predictionHistory', ()):
        at, source, pick = item.get('at'), item.get('sourceAt'), item.get('pick')
        if (item.get('basis') == 'locked' and item.get('featured') is True
                and type(at) is int and type(source) is int
                and 0 < source <= at < cutoff and at - source < strategy_service.MAX_SOURCE_AGE
                and pick in reference.LABELS and reference.valid(item.get('sp'))):
            points.append((at, reference.LABELS.index(pick)))
    return min(points, key=lambda pair: pair[0], default=None)


def _record(db, kind, picks, at):
    # Keep the first recommendation even when a later quote changes the pick,
    # a second account receives it, or the order of two legs is reversed.
    keys = sorted(picks)
    identity = ledger.packed(keys)
    table, other = 'public_strategy_history', 'public_strategy_markets'
    if any(isinstance(option, dict) for option in picks.values()):
        table, other = other, table
    db.execute(f"""INSERT OR IGNORE INTO {table} (fixtures, kind, issued, choices)
                   SELECT ?, ?, ?, ? WHERE NOT EXISTS (SELECT 1 FROM {other} WHERE fixtures=?)""",
               (identity, kind, at, ledger.packed([picks[k] for k in keys]), identity))


def _choices(match, legs, market, now):
    play = legs[0].get('play')
    meta = match['meta']
    if (play not in ledger.LENGTH or not meta.get(market, {}).get(play)
            or (meta.get('analysis') or {}).get('basis') != 'locked'):
        return None
    if hasattr(strategy_service, 'market_picks'):
        options = strategy_service.market_picks(match, now, play)
    else:
        options = [strategy_service.candidate(match, now)]  # Original V007 engine.
    opts = []
    for leg in legs:
        if not any(p and all(leg.get(k) == p.get(k) for k in ('play', 'opt', 'sp', 'hcap'))
                   for p in options):
            return None
        opts.append(leg['opt'])
    if len(set(opts)) != len(opts):
        return None
    if play == 'spf' and len(opts) == 1:
        return opts[0]
    choice = dict(play=play, opts=sorted(opts))
    if play == 'rq':
        choice['hcap'] = legs[0]['hcap']
    return choice


def _publish(db, feed, fixtures, decision, now):
    if not decision or not strategy_service.fresh(feed, now):
        return
    by_id = {m['id']: (key, m) for key, m in fixtures.items()}
    # These are plans returned by the strategy engine, never personal tickets.
    for entry in [decision, *decision.get('matches', {}).values()]:
        plan = entry.get('plan') or {}
        legs = plan.get('legs') or []
        if entry.get('status') != 'recommend' or len(legs) not in (1, 2):
            continue
        groups = {}
        for leg in legs:
            groups.setdefault(leg.get('m'), []).append(leg)
        kind, market = ('single', 'singlePlays') if len(groups) == 1 else ('2x1', 'passPlays')
        if plan.get('passes') != [kind]:
            continue
        picks = {}
        for mid, selections in groups.items():
            key, match = by_id.get(mid, (None, None))
            if not key or key[0] != decision.get('day') or now >= _cutoff(match, key[-1]):
                break
            choice = _choices(match, selections, market, now)
            if choice is None:
                break
            picks[key] = choice
        if len(picks) == len(groups):
            _record(db, kind, picks, now)


def _score(match, kickoff, now, play='spf'):
    if match['meta'].get('voided'):
        return []  # Distinguish a void from an outstanding result.
    if (kickoff <= now and match.get('resultCalibrated') is True
            and match.get('settled') is True and ledger.score(match.get('ft'))):
        if play == 'hafu':
            if not match.get('htKnown') or not ledger.score(match.get('ht')):
                return None
            return dict(ft=match['ft'], ht=match['ht'])
        return match['ft']
    return None


def _label(choice):
    play = choice['play']
    if play == 'rq':
        title, names = f"让球胜平负({choice['hcap']:+d})", ('让胜', '让平', '让负')
    elif play == 'ttg':
        title, names = '总进球', [f'{n}球' for n in range(7)] + ['7+球']
    elif play == 'crs':
        title, names = '比分', reference.CRS
    elif play == 'hafu':
        title, names = '半全场', reference.HALF
    else:
        title, names = '胜平负', reference.LABELS
    return title + ' ' + ' + '.join(names[opt] for opt in choice['opts'])


def for_user(db, feed, decision, now):
    """Record actual pre-match publications and return the same results to all tiers."""
    # A rolled-back client must never see a market object as an SPF option.
    for table in ('public_strategy_history', 'public_strategy_markets'):
        db.execute(f"""CREATE TABLE IF NOT EXISTS {table} (
            fixtures TEXT PRIMARY KEY, kind TEXT NOT NULL, issued INTEGER NOT NULL,
            choices TEXT NOT NULL, scores TEXT, resolved INTEGER)""")
    fixtures = {key: m for m in feed.get('matches', ()) if (key := _identity(m))}
    _publish(db, feed, fixtures, decision, now)
    market_rows = db.execute("""SELECT fixtures,kind,issued,choices,scores,resolved
                                FROM public_strategy_markets WHERE issued <= ?""", (now,)).fetchall()
    covered = {tuple(key) for row in market_rows for key in json.loads(row[0])}

    # Existing M0 archives only certify individual directions. Never infer a
    # combination from two matches that happened to be on sale together.
    for key, match in fixtures.items():
        if key in covered or not _score(match, key[-1], now):
            continue
        point = _first_featured(match, key[-1])
        if point:
            kind = 'single' if match['meta'].get('singlePlays', {}).get('spf') else 'direction'
            _record(db, kind, {key: point[1]}, point[0])

    rows = db.execute("""SELECT fixtures,kind,issued,choices,scores,resolved
                         FROM public_strategy_history h WHERE issued <= ? AND NOT EXISTS
                         (SELECT 1 FROM public_strategy_markets m WHERE m.fixtures=h.fixtures)""", (now,)).fetchall()
    rows.extend(market_rows)
    settled, paired = [], set()
    for raw_keys, kind, issued, choices, scores, resolved in rows:
        keys = [tuple(k) for k in json.loads(raw_keys)]
        if resolved and resolved > now:
            continue
        if kind == '2x1':
            # A single completed leg must not be displayed as a standalone
            # strategy while the second fixture is still pending.
            paired.update(keys)
        results = json.loads(scores) if scores else [None] * len(keys)
        legs = []
        selections = json.loads(choices)
        for i, (key, choice) in enumerate(zip(keys, selections)):
            day, no, home, away, kickoff = key
            play = choice['play'] if isinstance(choice, dict) else 'spf'
            match = fixtures.get(key)
            if match:
                results[i] = _score(match, kickoff, now, play) if issued < _cutoff(match, kickoff) else []
            leg = dict(m=match['id'] if match else None, matchDate=day, no=no,
                       homeName=home, awayName=away, ft=results[i], opt=choice)
            if isinstance(choice, dict):
                leg.update(choice, opt=choice['opts'][0], label=_label(choice))
                if play == 'hafu' and results[i]:
                    leg.update(results[i])
            legs.append(leg)
        # Preserve real results when fixtures later age out of the feed. Apply
        # upstream corrections without ever changing the original selections.
        updated = ledger.packed(results)
        if updated != scores:
            table = 'public_strategy_markets' if any(isinstance(c, dict) for c in selections) else 'public_strategy_history'
            db.execute(f"UPDATE {table} SET scores=?, resolved=? WHERE fixtures=?",
                       (updated, now if all(results) else None, raw_keys))
        if not all(results):
            continue
        hit = all(ledger.outcome({'play':'spf', **leg}) in leg.get('opts', [leg['opt']]) for leg in legs)
        settled.append((keys, dict(kind=kind, legs=legs, hit=hit)))

    # A recorded pair counts once, rather than once plus both directions.
    settled.sort(key=lambda row: row[0])
    settled.sort(key=lambda row: row[0][0][0], reverse=True)
    return [row for keys, row in settled if len(keys) == 2 or keys[0] not in paired]
