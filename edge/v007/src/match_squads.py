"""Transform caller-supplied ESPN soccer summaries for V007's public match panels."""
from datetime import datetime
import re


SIDES = ('home', 'away')
MATCH_URL = 'https://www.espn.com/soccer/match/_/gameId/'
NINETY_MIN = 90 * 60 * 1000


def _obj(value):
    return value if isinstance(value, dict) else {}


def _rows(value):
    return [x for x in value if isinstance(x, dict)] if isinstance(value, list) else []


def _text(value):
    return ' '.join(value.split()) if isinstance(value, str) else ''


def _id(value):
    return str(value) if re.fullmatch('[1-9][0-9]{0,13}', str(value)) else ''


def _at(value):
    if type(value) in (int, float):
        return int(value) if 0 < value < 253402214400000 else None
    if re.fullmatch('[0-9]{1,15}', _text(value)):
        return int(value)
    try:
        date = datetime.fromisoformat(_text(value).replace('Z', '+00:00'))
        return int(date.timestamp() * 1000) if date.tzinfo else None
    except (ValueError, OverflowError, OSError):
        return None


def _known(doc, now):
    return all(0 < (_at(doc[k]) or 0) <= now for k in ('timestamp', 'observedAt')
               if doc.get(k) is not None)


def _event(summary, now):
    header = _obj(summary.get('header'))
    matches = _rows(header.get('competitions'))
    if len(matches) != 1 or not all(_known(doc, now) for doc in (summary, header, matches[0])):
        return None
    match = matches[0]
    event = _id(header.get('id'))
    at = _at(match.get('date'))
    participants = _rows(match.get('competitors'))
    teams = {c.get('homeAway'): _id(_obj(c.get('team')).get('id'))
             for c in participants if c.get('homeAway') in SIDES}
    if (not event or not at or len(participants) != 2 or len(teams) != 2 or not all(teams.values()) or
            teams['home'] == teams['away'] or match.get('id') and _id(match['id']) != event):
        return None
    status = _obj(_obj(match.get('status')).get('type'))
    if re.search('CANCEL|POSTPON|SUSPEND|ABANDON|FORFEIT|AWARD', _text(status.get('name')).upper()):
        return None
    return event, at, teams, status


def _name(player):
    return _text(player.get('displayName') or player.get('fullName') or player.get('shortName'))[:80]


def _squad(summary, event, team, now, reference=False):
    event_id, at, teams, _ = event
    # An away side last round may be the home side today.
    groups = [r for r in _rows(summary.get('rosters'))
              if r.get('homeAway') in SIDES and teams[r['homeAway']] == team
              and _id(_obj(r.get('team')).get('id')) == team]
    if len(groups) != 1 or not _known(groups[0], now):
        return None
    group = groups[0]
    formation = _text(group.get('formation'))
    if (not re.fullmatch('[1-6](-[1-6]){1,5}', formation) or
            sum(map(int, formation.split('-'))) != 10):
        return None
    seen, xi = set(), []
    for p in _rows(group.get('roster')):
        if p.get('starter') is not True:
            continue
        athlete = _obj(p.get('athlete'))
        key, name = _id(athlete.get('id')), _name(athlete)
        if not key or key in seen or not name:
            return None
        seen.add(key)
        pos = _obj(p.get('position'))
        xi.append(dict(name=name, jersey=str(p.get('jersey') or '')[:4], starter=True,
                       position=_text(pos.get('abbreviation') or pos.get('displayName'))[:20]))
    if len(xi) != 11:
        return None
    return dict(confirmed=not reference, reference=reference, source='espn', eventId=event_id,
                eventAt=at, observedAt=now, formation=formation, xi=xi, leaders=[])


def _previous(summary, team, current_id, now):
    event = _event(summary, now)
    if not event:
        return None
    event_id, at, teams, status = event
    if (event_id == current_id or team not in teams.values() or at + NINETY_MIN > now
            or status.get('state') != 'post' or status.get('completed') is not True):
        return None
    return _squad(summary, event, team, now, reference=True)


def _leaders(summary, team):
    result, seen = [], set()
    for group in _rows(summary.get('leaders')):
        if _id(_obj(group.get('team')).get('id')) != team:
            continue
        for category in _rows(group.get('leaders')):
            first = next(iter(_rows(category.get('leaders'))), {})
            name = _name(_obj(first.get('athlete')))
            metric, value = _text(category.get('displayName')), _text(first.get('displayValue'))
            if name and name not in seen and metric and value:
                result.append(dict(name=name, metric=(metric + ' ' + value)[:100]))
                seen.add(name)
                if len(result) == 4:
                    return result
    return result


def _injuries(summary, team, cutoff):
    # An omitted player or a non-starter is not evidence of injury.
    states = {'out': '本场缺阵', 'missing fixture': '本场缺阵', 'suspended': '停赛',
              'questionable': '出战待定', 'doubtful': '出战待定', 'day-to-day': '每日观察'}
    result, seen = [], set()
    for group in _rows(summary.get('injuries')):
        if _id(_obj(group.get('team')).get('id')) != team:
            continue
        for item in _rows(group.get('injuries')):
            player = _name(_obj(item.get('athlete')))
            state = _text(item.get('status'))
            label = states.get(state.lower())
            changed = item.get('lastModified') or item.get('date')
            if changed and not 0 < (_at(changed) or 0) <= cutoff:
                continue
            if player and label and player not in seen:
                details = _obj(item.get('details'))
                reason = _text(item.get('reason') or details.get('type') or details.get('location'))
                result.append(dict(player=player, reason=reason[:80], status=state,
                                   statusCN=label, sourceLabel='ESPN'))
                seen.add(player)
    return result


def _previews(summary, event_id, cutoff):
    # The unfiltered news list contains other games and later recaps from the league.
    articles = [_obj(summary.get('article'))] + _rows(_obj(summary.get('news')).get('articles'))
    result, seen = [], set()
    for article in articles:
        if (_id(article.get('gameId')) != event_id or
                _text(article.get('type')).lower() not in ('preview', 'game preview')):
            continue
        published = _at(article.get('published'))
        changed = _at(article.get('lastModified')) if article.get('lastModified') else published
        title = _text(article.get('headline'))
        if not title or title in seen or not published or not changed or max(published, changed) > cutoff:
            continue
        seen.add(title)
        result.append(dict(title=title[:160], source='ESPN', url=MATCH_URL + event_id,
                           publishedAt=article['published']))
    return result[:4]


def _intel(row, sports, event_id, summary, now):
    old = _obj(row.get('liveIntel'))
    if old and old.get('provider') != 'espn':
        return
    if (_at(old.get('updatedAt')) or 0) > now:
        return
    intel = dict(provider='espn', highlights=_previews(summary, event_id, now))
    citations = [dict(title='ESPN 本场比赛', url=MATCH_URL + event_id)]
    if _text(sports.get('venue')):
        intel['summary'] = '比赛场地：' + sports['venue']
    injuries = []
    for side in SIDES:
        squad = _obj(sports.get(side + 'Lineup'))
        if len(_rows(squad.get('xi'))) == 11 and _text(squad.get('formation')):
            if squad.get('confirmed'):
                intel[side + 'Status'] = '本场已确认首发阵型 ' + squad['formation']
            elif squad.get('reference') and _id(squad.get('eventId')):
                intel[side + 'Status'] = '上轮参考阵型 ' + squad['formation'] + '，本场首发尚未确认'
                citations.append(dict(title=('主队' if side == 'home' else '客队') + '上轮比赛',
                                      url=MATCH_URL + str(squad['eventId'])))
        for item in _rows(sports.get(side + 'Injuries')):
            if item.get('sourceLabel') == 'ESPN' and item.get('player') and item.get('statusCN'):
                injuries.append(f"{row.get(side, '')} · {item['player']}（{item['statusCN']}）")
    if injuries:
        intel['injuries'] = injuries
    # V007's feed normalizer retains liveIntel only if it has a summary.
    if not intel.get('summary'):
        statuses = [row.get(side, side) + ' · ' + intel.pop(side + 'Status')
                    for side in SIDES if intel.get(side + 'Status')]
        if statuses:
            intel['summary'] = '；'.join(statuses)
        elif injuries:
            intel['summary'] = f'ESPN 列出 {len(injuries)} 名伤停或出战存疑球员。'
        elif intel['highlights']:
            intel['summary'] = f"ESPN 本场赛前报道 {len(intel['highlights'])} 条。"
        else:
            return
    intel['citations'] = citations
    if intel != {k: v for k, v in old.items() if k != 'updatedAt'}:
        row['liveIntel'] = dict(intel, updatedAt=now)


def enrich(row, home_id, away_id, current_summary, prev_home, prev_away, now_ms):
    """Add only verifiable display fields. No I/O, forecast or odds modifications."""
    kickoff = _at(f"{row.get('date')}T{row.get('time')}+08:00")
    teams = {'home': _id(home_id), 'away': _id(away_id)}
    if (not kickoff or not now_ms or not all(teams.values()) or teams['home'] == teams['away']
            or row.get('liveStatus') in ('cancelled', 'paused')):
        return False
    summary = _obj(current_summary)
    event = _event(summary, now_ms)
    current_id = _id(row.get('espnEventId'))
    if summary and not event:
        return False
    prematch = False
    if event:
        event_id, at, pair, status = event
        if (pair != teams or (current_id and event_id != current_id) or abs(at - kickoff) > NINETY_MIN
                or (status.get('state') in ('in', 'post') and now_ms < at)
                or (status.get('state') == 'post' and now_ms < at + NINETY_MIN)):
            return False
        current_id = event_id
        prematch = now_ms < min(kickoff, at) and status.get('state') == 'pre'
    before = dict(row)
    sports = dict(_obj(row.get('sports')))
    if prematch:
        venue = _obj(_obj(summary.get('gameInfo')).get('venue'))
        stadium = _text(venue.get('fullName') or venue.get('shortName'))
        city = _text(_obj(venue.get('address')).get('city'))
        if stadium:
            sports['venue'] = stadium + (' · ' + city if city and city not in stadium else '')
    for side, previous in (('home', prev_home), ('away', prev_away)):
        key = side + 'Lineup'
        team = teams[side]
        old = _obj(sports.get(key))
        squad = None
        if not (old.get('confirmed') and len(_rows(old.get('xi'))) == 11):
            if event and now_ms >= at - NINETY_MIN:
                squad = _squad(summary, event, team, now_ms)
            if not squad and now_ms < kickoff:
                squad = _previous(_obj(previous), team, current_id, now_ms)
                if squad and old.get('reference') and (_at(old.get('eventAt')) or 0) > squad['eventAt']:
                    squad = None
            if squad and old.get('eventId') == squad['eventId'] and old.get('xi') == squad['xi'] and (
                    old.get('confirmed') == squad['confirmed'] and old.get('formation') == squad['formation']):
                squad = None
        if squad:
            sports[key] = squad
            sports['lineupUpdatedAt'] = now_ms
        if prematch:
            leaders = _leaders(summary, team)
            if leaders and not old.get('confirmed'):
                sports[key] = dict(sports.get(key) or {}, leaders=leaders)
            injuries = _injuries(summary, team, now_ms)
            if injuries and (not sports.get(side + 'Injuries') or sports.get('injurySourceLabel') == 'ESPN'):
                sports[side + 'Injuries'] = injuries
                if not sports.get('injurySourceLabel') or sports['injurySourceLabel'] == 'ESPN':
                    sports.update(injurySourceLabel='ESPN', injurySourceUrl=MATCH_URL + current_id)
    if sports != _obj(row.get('sports')):
        row['sports'] = sports
    if prematch:
        _intel(row, sports, current_id, summary, now_ms)
    return row != before
