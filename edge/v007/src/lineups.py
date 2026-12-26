"""Small, bounded updater for confirmed starting elevens from ESPN.

A previous-match reference lineup is never a reliable source of an event ID.
Only update players after matching the current competition, both clubs, the
kickoff and a complete roster. Leave unavailable data in place.
"""
import re
import json
import time
from datetime import datetime, timezone
from http.client import HTTPException
from concurrent.futures import ThreadPoolExecutor
from urllib.request import Request, urlopen

import live_scores as live

# Limit refresh cost across overlapping fixtures and repeated UI refreshes.
MAX_GAMES = 2
RETRY_SECONDS = 10 * 60
_attempted = {}


def _summary(slug, event_id):
    request = Request(f'{live.ROOT}/{slug}/summary?event={event_id}',
                      headers={'Accept': 'application/json', 'User-Agent': 'WenyinLocal/1.0'})
    with urlopen(request, timeout=5) as response:
        payload = response.read(3_000_001)
    if len(payload) > 3_000_000:
        raise ValueError('ESPN 比赛摘要过大')
    return json.loads(payload)


def _matched(game, sides):
    for side in ('home', 'away'):
        team = sides[side]
        expected = live._team_id(game, side)
        if expected:
            if expected != str(team['id']):
                return False
        else:
            label = live._known(game, side)
            if not label or not any(live.NAMES.get(live._key(team[k])) == label
                                    for k in ('name', 'displayName', 'shortDisplayName') if team.get(k)):
                return False
    return True


def _valid_time(date, kickoff):
    when = datetime.fromisoformat(date.replace('Z', '+00:00'))
    return abs((when - kickoff).total_seconds()) <= 90 * 60


def _event(game, slug, kickoff):
    event_id = str(game.get('espnEventId') or '')
    if re.fullmatch(r'\d{1,14}', event_id):
        return event_id
    date = kickoff.astimezone(timezone.utc).strftime('%Y%m%d')
    for event in live._scoreboard(slug, date):
        if not _valid_time(event['date'], kickoff):
            continue
        teams = {c['homeAway']: c['team'] for c in event['competitions'][0]['competitors']}
        if _matched(game, teams) and re.fullmatch(r'\d{1,14}', str(event['id'])):
            return str(event['id'])
    return None


def _lineup(roster, event_id, stamp):
    shape = str(roster.get('formation') or '')
    if not re.fullmatch('[1-6](-[1-6]){1,5}', shape) or sum(map(int, shape.split('-'))) != 10:
        return None
    players, ids = [], set()
    for person in roster.get('roster') or []:
        if person.get('starter') is not True:
            continue
        player = person.get('athlete') or {}
        name = str(player.get('displayName') or player.get('fullName') or '').strip()
        identity = str(player.get('id') or '')
        if not identity.isdigit() or not name or identity in ids:
            return None
        ids.add(identity)
        players.append(dict(jersey=str(person.get('jersey') or '')[:4], name=name[:70],
                            position=str((person.get('position') or {}).get('abbreviation') or '')[:10],
                            starter=True))
    if len(players) != 11:
        return None
    return dict(confirmed=True, reference=False, source='espn', eventId=event_id,
                observedAt=stamp, formation=shape, xi=players, leaders=[])


def _enrich(task):
    """One task per fixture. Distinguish a valid lookup from a roster change."""
    game, slug, kickoff = task
    try:
        event_id = _event(game, slug, kickoff)
        if not event_id:
            return game, True, False
        summary = _summary(slug, event_id)
        header = summary['header']
        comp = header['competitions'][0]
        if (str(header['id']) != event_id or header['league']['slug'] != slug
                or not _valid_time(comp['date'], kickoff)):
            return game, True, False
        teams = {c['homeAway']: c['team'] for c in comp['competitors']}
        if not _matched(game, teams):
            return game, True, False
        sports = dict(game.get('sports') or {})
        stamp = int(time.time() * 1000)
        changed = False
        for roster in summary.get('rosters') or []:
            side = roster.get('homeAway')
            if side not in teams or str(roster['team']['id']) != str(teams[side]['id']):
                continue
            key = side + 'Lineup'
            prev = sports.get(key) or {}
            if prev.get('confirmed') and prev.get('eventId') == event_id and len(prev.get('xi', [])) == 11:
                continue
            lineup = _lineup(roster, event_id, stamp)
            if lineup:
                sports[key] = lineup
                changed = True
        if changed:
            sports['lineupUpdatedAt'] = stamp
            game['sports'] = sports
        game['espnEventId'] = event_id
        return game, True, changed
    except (HTTPException, OSError, KeyError, IndexError, ValueError, TypeError, AttributeError):
        return game, False, False


def fetch_lineups(games, *, stats=None):
    """Copy all rows, then update up to two due, unconfirmed fixtures.

    Called after fetch_live. When the event ID is available there is no
    separate scoreboard request. A failure on one fixture leaves others usable.
    """
    if stats is None:
        stats = {}
    stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
    rows = [dict(m) for m in games]
    now = datetime.now(live.BJ)
    clock = time.monotonic()
    for k in list(_attempted):
        if clock - _attempted[k] >= RETRY_SECONDS:
            _attempted.pop(k, None)
    requests = []
    for i, game in enumerate(rows):
        if game.get('hg') is not None or game.get('ag') is not None or game.get('liveStatus') == 'paused':
            continue
        info = game.get('sports') or {}
        if all((info.get(k) or {}).get('confirmed') and len(info[k].get('xi') or []) == 11
               for k in ('homeLineup', 'awayLineup')):
            continue
        try:
            ko = datetime.strptime(game['date'] + ' ' + game['time'], '%Y-%m-%d %H:%M').replace(tzinfo=live.BJ)
        except (KeyError, TypeError, ValueError):
            continue
        delta = (ko - now).total_seconds()
        if not -3 * 3600 <= delta <= 90 * 60:
            continue
        slug = live.SLUG.get(game.get('league'))
        if not slug or not all(live._team_id(game, k) or live._known(game, k) for k in ('home', 'away')):
            stats['skipped'] += 1
            continue
        marker = (slug, game.get('id'), ko)
        if marker not in _attempted:
            requests.append((abs(delta), i, marker, (game, slug, ko)))
    due = sorted(requests)[:MAX_GAMES]
    if not due:
        return rows
    for _, _, marker, _ in due:
        _attempted[marker] = clock
    stats['attempted'] = len(due)
    with ThreadPoolExecutor(max_workers=MAX_GAMES) as pool:
        for item, (fresh, success, changed) in zip(due, pool.map(_enrich, [r[-1] for r in due])):
            rows[item[1]] = fresh
            stats['succeeded'] += int(success)
            stats['matched'] += int(changed)
    return rows
