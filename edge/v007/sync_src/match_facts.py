"""Display-only ESPN match facts, compatible with V007 and pitchlab's sports payload."""
from datetime import datetime, timedelta, timezone
from math import floor


_BJ = timezone(timedelta(hours=8))
_DAY = 86400000


def _obj(value):
    return value if isinstance(value, dict) else {}


def _items(value):
    return value if isinstance(value, list) else []


def _integer(value):
    if isinstance(value, bool):
        return None
    try:
        n = float(value)
        return int(n) if n.is_integer() else None
    except (TypeError, ValueError, OverflowError):
        return None


def _ms(value):
    if not isinstance(value, str):
        return _integer(value) or 0
    if value.isdigit():
        return int(value)
    try:
        stamp = datetime.fromisoformat(value.replace('Z', '+00:00'))
        if not stamp.tzinfo:
            return 0
        return int(stamp.timestamp() * 1000)
    except (ValueError, OverflowError, OSError):
        return 0


def _day(stamp):
    return (stamp + 28800000) // _DAY


def _date(stamp):
    return datetime.fromtimestamp(stamp / 1000, _BJ).date().isoformat()


def _known(doc, now):
    return all(0 < _ms(doc[k]) <= now for k in ('timestamp', 'observedAt')
               if doc.get(k) is not None)


def _score(value):
    if isinstance(value, dict):
        value = value.get('value', value.get('displayValue'))
    n = _integer(value)
    return n if n is not None and n >= 0 else None


def _events(schedule, team, now, names, exclude=''):
    """Index by exact ESPN team and event ID. Drop conflicting duplicate observations."""
    schedule = _obj(schedule)
    source_team = str(_obj(schedule.get('team')).get('id') or '')
    if not team or (source_team and source_team != team) or not _known(schedule, now):
        return [], []
    seen = {}
    for event in _items(schedule.get('events')):
        ev = _obj(event)
        eid = str(ev.get('id') or '')
        comps = _items(ev.get('competitions'))
        if not eid or eid == exclude or len(comps) != 1 or not _known(ev, now):
            continue
        comp = _obj(comps[0])
        stamp = _ms(ev.get('date') or comp.get('date'))
        if (stamp <= 0 or stamp > 253402214400000 or not _known(comp, now)
                or (comp.get('id') and str(comp['id']) != eid)
                or (comp.get('date') and _ms(comp['date']) != stamp)):
            continue
        participants = _items(comp.get('competitors'))
        sides = {_obj(x).get('homeAway'): _obj(x) for x in participants
                 if _obj(x).get('homeAway') in ('home', 'away')}
        if len(participants) != 2 or sides.keys() != {'home', 'away'}:
            continue
        teams = {key: _obj(x.get('team')) for key, x in sides.items()}
        ids = {key: str(x.get('id') or '') for key, x in teams.items()}
        if not all(ids.values()) or ids['home'] == ids['away'] or team not in ids.values():
            continue
        home = ids['home'] == team
        me, them = ('home', 'away') if home else ('away', 'home')
        opp = teams[them]
        name = (names.get(ids[them]) or opp.get('shortDisplayName')
                or opp.get('displayName') or opp.get('name') or opp.get('abbreviation'))
        status = _obj(comp.get('status') or ev.get('status'))
        typ = _obj(status.get('type'))
        label = ' '.join(str(typ.get(k, '')) for k in
                         ('name', 'detail', 'shortDetail', 'description')).upper()
        if any(word in label for word in ('CANCEL', 'POSTPON', 'SUSPEND', 'ABANDON',
                                          'FORFEIT', 'AWARD', 'DELAY', 'PPD')):
            continue
        state = typ.get('state')
        league = _obj(ev.get('league'))
        game = dict(eventId=eid, date=_date(stamp), isHome=home, opp=name, oppId=ids[them],
                    leagueSlug=league.get('slug') or schedule.get('slug') or '',
                    ts=stamp, year=_integer(_obj(ev.get('season')).get('year')))
        if stamp > now:
            if state != 'pre' or typ.get('completed'):
                continue
        else:
            # A shoot-out or extra-time score is not a verifiable 90-minute result.
            if (stamp >= now or state in ('pre', 'in') or typ.get('completed') is False
                    or (state != 'post' and typ.get('completed') is not True)
                    or (_integer(status.get('period')) or 0) > 2
                    or any(x in label for x in ('AET', 'PEN', 'EXTRA', 'SHOOTOUT', 'AFTER_ET', 'ET_FT'))):
                continue
            gf, ga = _score(sides[me].get('score')), _score(sides[them].get('score'))
            if gf is None or ga is None:
                continue
            game.update(gf=gf, ga=ga, res='W' if gf > ga else 'D' if gf == ga else 'L')
        seen[eid] = game if seen.get(eid, game) == game else None
    games = sorted((g for g in seen.values() if g), key=lambda g: g['ts'])
    return [g for g in reversed(games) if 'res' in g], [g for g in games if 'res' not in g]


def previous_event(schedule, team_id, before_ms):
    """Latest verified completed game known before the lineup reference cutoff."""
    past, _ = _events(schedule, str(team_id or ''), _ms(before_ms), {})
    return past[0]['eventId'] if past else ''


def _groups(doc):
    standings = _obj(doc.get('standings'))
    if standings.get('entries'):
        yield doc.get('name'), standings
    for child in _items(doc.get('children')):
        yield from _groups(_obj(child))


def _stat(entry, names, ids):
    team = _obj(entry.get('team'))
    tid = str(team.get('id') or '')
    name = names.get(tid) or team.get('displayName') or team.get('shortDisplayName')
    if not tid or not name:
        return None
    stats = {_obj(s).get('name'): _integer(_obj(s).get('value'))
             for s in _items(entry.get('stats'))}
    result = {key: stats.get(field) for key, field in (
        ('played', 'gamesPlayed'), ('wins', 'wins'), ('draws', 'ties'), ('losses', 'losses'),
        ('gf', 'pointsFor'), ('ga', 'pointsAgainst'), ('points', 'points'), ('rank', 'rank'))}
    if (None in result.values() or result['rank'] < 1
            or any(n < 0 for k, n in result.items() if k != 'points')
            or result['played'] != result['wins'] + result['draws'] + result['losses']):
        return None
    result.update(gd=result['gf'] - result['ga'], teamId=tid, name=name,
                  isHome=tid == ids[0], isAway=tid == ids[1])
    return result


def _round(x, scale=1):
    return floor(x * scale + 0.5) / scale


def _split(games):
    n = len(games)
    wins = sum(x['res'] == 'W' for x in games)
    draws = sum(x['res'] == 'D' for x in games)
    gf, ga = (sum(x[k] for x in games) for k in ('gf', 'ga'))
    return dict(played=n, wins=wins, draws=draws, losses=n-wins-draws, gf=gf, ga=ga,
                points=wins*3+draws, gpg=_round(gf/n, 100) if n else 0,
                gapg=_round(ga/n, 100) if n else 0, winPct=_round(100*wins/n, 10) if n else 0)


def _standing(entry, past, slug, year, start, end, group):
    result = dict(entry, leagueSlug=slug, groupName=group or '')
    same = [x for x in past if (not slug or x['leagueSlug'] == slug)
            and (not year or not x['year'] or x['year'] == year)
            and (not start or x['ts'] >= start) and (not end or x['ts'] < end)]
    n = result['played']
    # An incomplete schedule cannot support a season home/away percentage.
    totals = _split(same)
    if n and all(totals[k] == result[k] for k in ('played', 'wins', 'draws', 'losses', 'gf', 'ga')):
        result['home'] = _split([x for x in same if x['isHome']])
        result['away'] = _split([x for x in same if not x['isHome']])
    if n:
        # pitchlab's season display score. Never write to the M0 inputs or ratings.
        score = 1520 + 120*result['points']/n + 45*result['gd']/n
        if past:
            recent = _split(past[:5])
            score += (recent['points']/recent['played'] - 1.35)*18
        result['elo'] = int(_round(max(1420, min(1980, score))))
    return result


def _table(doc, ids, names, past, ko, now):
    doc = _obj(doc)
    if not _known(doc, now):
        return {}
    season = _obj(doc.get('season'))
    start, end = _ms(season.get('startDate')), _ms(season.get('endDate'))
    year = _integer(season.get('year'))
    if (start and ko < start) or (end and ko >= end):
        return {}
    for group, data in _groups(doc):
        rows = [_stat(_obj(e), names, ids) for e in _items(data.get('entries'))]
        table = sorted((r for r in rows if r), key=lambda r: r['rank'])
        lookup = {item['teamId']: item for item in table}
        if len(lookup) != len(table) or not all(t in lookup for t in ids):
            continue
        slug = doc.get('slug') or ''
        for link in _items(data.get('links')):
            url = str(_obj(link).get('href') or '')
            if '/league/' in url:
                slug = url.split('/league/')[-1].split('/')[0].split('?')[0]
                break
        if year and not start and not end:
            date = datetime.fromtimestamp(ko / 1000, _BJ)
            annual = slug.startswith(('usa.', 'jpn.', 'bra.', 'arg.'))
            if year != date.year - int(date.month < 7 and not annual):
                return {}
        result = {'table': table}
        for i, side in enumerate(('home', 'away')):
            result[side+'Standing'] = _standing(lookup[ids[i]], past[i], slug,
                                                year, start, end, group)
        return result
    return {}


def _radar(standing, past):
    def axis(value, low, high):
        return _round(max(.12, min(.96, (value-low)/(high-low))), 100)

    values = [None] * 6
    recent = past[:10]
    n = len(recent)
    if standing.get('played'):
        gf, ga = (standing[key] / standing['played'] for key in ('gf', 'ga'))
    elif n:
        gf, ga = (sum(x[key] for x in recent)/n for key in ('gf', 'ga'))
    else:
        return values
    values[0], values[1] = axis(gf, .4, 2.6), axis(2.4-ga, .2, 2.1)
    if n:
        values[2] = axis(sum(x['ga'] == 0 for x in recent)/n, 0, .65)
        values[3] = axis(sum(x['gf'] > 0 for x in recent)/n, .2, .95)
        weights = [.82**i for i in range(n)]
        weighted = sum({'W': 1, 'D': .4, 'L': 0}[x['res']]*w for x, w in zip(recent, weights))
        values[4] = axis(weighted/sum(weights), .05, .95)
    if standing.get('elo'):
        values[5] = axis(standing['elo'], 1450, 1960)
    return values


def _meetings(past, ids, names, existing):
    seen = {}
    for i, games in enumerate(past):
        for game in games:
            if game['oppId'] != ids[1-i]:
                continue
            home = i if game['isHome'] else 1-i
            gf, ga = game['gf'], game['ga']
            if not game['isHome']:
                gf, ga = ga, gf
            record = [game['date'], game['leagueSlug'], names[ids[home]],
                      names[ids[1-home]], f'{gf}:{ga}', '']
            eid = game['eventId']
            seen[eid] = record if seen.get(eid, record) == record else None
    rows = [record for record in seen.values() if record]
    if not rows:
        return []
    keys = {tuple(r[k] for k in (0, 2, 3)) for r in rows}
    for r in _items(existing):
        if isinstance(r, list) and len(r) >= 5 and tuple(r[k] for k in (0, 2, 3)) not in keys:
            rows.append(r)
    return sorted(rows, key=lambda r: r[0], reverse=True)


def enrich_meetings(row, home_id, away_id, summary, now_ms):
    """Add the ESPN head-to-head series without treating old meetings as recent form."""
    ids = (str(home_id or ''), str(away_id or ''))
    now = _ms(now_ms)
    ko = _ms(f"{row.get('date')}T{row.get('time')}+08:00") or _ms(row.get('koIso'))
    summary = _obj(summary)
    header = _obj(summary.get('header'))
    event_id = str(header.get('id') or '')
    comps = _items(header.get('competitions'))
    if (not (0 < now < ko) or not all(ids) or ids[0] == ids[1] or not event_id
            or not row.get('home') or not row.get('away') or len(comps) != 1
            or (row.get('espnEventId') and str(row['espnEventId']) != event_id)):
        return False
    match = _obj(comps[0])
    if (not all(_known(d, now) for d in (summary, header, match))
            or (match.get('id') and str(match['id']) != event_id)
            or _ms(match.get('date')) != ko):
        return False
    teams = _items(match.get('competitors'))
    participants = {c.get('homeAway'): str(_obj(c.get('team')).get('id') or '')
                    for c in teams if isinstance(c, dict) and c.get('homeAway') in ('home', 'away')}
    if len(teams) != 2 or (participants.get('home'), participants.get('away')) != ids:
        return False
    league = _obj(header.get('league'))
    league_uid = '~l:' + str(league.get('id') or '') + '~'
    events = []
    for raw in _items(summary.get('seasonseries')):
        group = _obj(raw)
        if group.get('type') != 'head-to-head' or not _known(group, now):
            continue
        for item in _items(group.get('events')):
            ev = _obj(item)
            status = _obj(ev.get('statusType'))
            if ev.get('status') != 'post' or not status:
                continue
            # Cups and league fixtures can both appear in one rivalry.
            slug = (league.get('slug') if league_uid in str(ev.get('uid')) else None)
            comp = dict(competitors=ev.get('competitors'), status={'type': status})
            events.append(dict(ev, league={'slug': slug or ev.get('competitionName') or ''},
                               competitions=[comp]))
    names = dict(zip(ids, (row['home'], row['away'])))
    past, _ = _events({'events': events}, ids[0], now, names, event_id)
    rows = _meetings([past, []], ids, names, row.get('h2h'))
    if not rows or row.get('h2h') == rows:
        return False
    row['h2h'] = rows
    return True


def _streaks(side, name, games):
    recent = games[:5]
    n = len(recent)
    if n < 3:
        return []
    out = []

    def badge(tone, label):
        out.append(dict(side=side, tone=tone, label=name+label))

    wins = sum(g['res'] == 'W' for g in recent)
    losses = sum(g['res'] == 'L' for g in recent)
    high = sum(g['gf'] + g['ga'] >= 3 for g in recent)
    clean = sum(g['ga'] == 0 for g in recent)
    conceded = sum(g['ga'] >= 2 for g in recent)
    both = sum(g['ga'] > 0 and g['gf'] > 0 for g in recent)
    if wins >= 4:
        badge('good', f'近{n}场豪取{wins}胜')
    elif losses == 0 and n >= 4:
        badge('good', f'连续{n}场保持不败')
    elif losses >= 4:
        badge('bad', f'近{n}场吞下{losses}败')
    if high >= 4:
        badge('info', f'近{n}场有{high}场总进球至少3球')
    elif high <= 1 and n >= 4:
        badge('info', f'近{n}场{n-high}次小比分(≤2球)')
    if clean >= 3:
        badge('good', f'近{n}场{clean}次零封对手')
    elif conceded >= 4:
        badge('bad', f'近{n}场{conceded}次失球≥2球')
    elif both >= 4:
        badge('info', f'近{n}场{both}次双方均有进球')
    venue = '主场' if side == 'home' else '客场'
    same = _split([g for g in games if g['isHome'] == (side == 'home')][:5])
    if same['wins'] >= 4:
        badge('good', f"近{same['played']}个{venue}{same['wins']}胜")
    elif same['losses'] >= 4:
        badge('bad', f"近{same['played']}个{venue}{same['losses']}负")
    return out


def _factors(side, name, sports, games):
    cards = []

    def add(kind, tag, title, detail, source='赛季数据'):
        cards.append(dict(kind=kind, tag=tag, title=title, detail=detail, source=source))

    st = _obj(sports.get(side+'Standing'))
    split = _obj(st.get(side))
    venue = '主场' if side == 'home' else '客场'
    if split.get('played', 0) >= 4:
        rate = split['winPct']
        detail = f"{venue}场均进 {split['gpg']:.2f} 球、失 {split['gapg']:.2f} 球。"
        if rate >= 62.5:
            add('good', venue+'强势', f"{venue}胜率高达 {rate:.0f}%（{split['wins']}胜{split['draws']}平{split['losses']}负）", detail)
        elif rate <= 20 and split['losses'] >= 3:
            add('bad', venue+'疲软', f"{venue} {split['played']} 战仅 {split['wins']} 胜（胜率 {rate:.0f}%）", detail)
    played = st.get('played') or 0
    if played >= 6:
        attack, defense = st['gf']/played, st['ga']/played
        if attack >= 1.85:
            add('good', '火力在线', f"赛季场均打进 {attack:.2f} 球（联赛第 {st['rank']} 名）",
                f"{played} 轮累计打进 {st['gf']} 球、净胜球 {st['gd']:+d}。")
        elif defense <= .85:
            add('good', '防线稳固', f'赛季场均仅失 {defense:.2f} 球', f"{played} 轮仅丢 {st['ga']} 球。")
        elif defense >= 1.75:
            add('bad', '防守漏洞', f'赛季场均失 {defense:.2f} 球，防线承压', f"{played} 轮累计失 {st['ga']} 球。")
    if len(games) >= 4:
        f = _split(games[:5])
        w, d, loss, gf, ga, n = (f[k] for k in ('wins', 'draws', 'losses', 'gf', 'ga', 'played'))
        if w >= 4 or (w >= 3 and not loss):
            add('good', '状态火热', f'近 {n} 场 {w} 胜 {d} 平 {loss} 负（进{gf}失{ga}）',
                f'{name}场均进 {gf/n:.2f} 球，净胜球 {gf-ga:+d}。', '近期走势')
        elif loss >= 3 and not w:
            add('bad', '近期低迷', f'近 {n} 场未尝胜绩（{d}平{loss}负，失{ga}球）',
                f'{name}共进 {gf} 球，净胜球 {gf-ga:+d}。', '近期走势')
    rest = sports.get('restDays'+side.title()) or 0
    if 0 < rest <= 3:
        add('bad', '体能吃紧', f'与上场比赛相隔 {rest} 天',
            '短间隔连续作战，主力阵容存在轮换与下半场体能下滑风险。', '赛程体能')
    elif rest >= 7:
        add('good', '以逸待劳', f'与上场比赛相隔 {rest} 天',
            '可结合首发名单核对主力是否连续出场。', '赛程体能')
    nxt = _obj(sports.get('nextMatch'+side.title()))
    if 0 < (nxt.get('daysAfter') or 0) <= 4 and nxt.get('opp'):
        add('bad', '密集赛程', f"{nxt['daysAfter']} 天后还将对阵 {nxt['opp']}",
            '下轮间隔极短，本场需留意教练排兵轮换与留力可能。', '赛程体能')
    return cards[:3]


def enrich(row, home_id, away_id, home_schedule, away_schedule, standings, now_ms, team_names=None):
    """Merge pre-match display facts only. Return True if the caller should persist the row."""
    ids = (str(home_id or ''), str(away_id or ''))
    sides = ('home', 'away')
    now = _ms(now_ms)
    ko = _ms(f"{row.get('date')}T{row.get('time')}+08:00") or _ms(row.get('koIso'))
    if not (0 < now < ko) or not all(ids) or ids[0] == ids[1] or not all(row.get(s) for s in sides):
        return False
    old = _obj(row.get('sports'))
    if any(old.get(s+'TeamId') and str(old[s+'TeamId']) != ids[i] for i, s in enumerate(sides)):
        return False
    names = dict(team_names or {})
    names.update({ids[i]: row[s] for i, s in enumerate(sides)})
    current = str(row.get('espnEventId') or '')
    histories = [_events(doc, ids[i], now, names, current)
                 for i, doc in enumerate((home_schedule, away_schedule))]
    past = [x[0] for x in histories]
    table = _table(standings, ids, names, past, ko, now)
    if not table and not any(past) and not any(x[1] for x in histories):
        return False
    sports = dict(old)
    if table:
        for i, s in enumerate(sides):
            if not past[i] and old.get(s+'Standing'):
                previous, new = old[s+'Standing'], table[s+'Standing']
                if all(previous.get(k) == new.get(k) for k in ('played', 'gf', 'ga', 'points')):
                    for key in ('home', 'away', 'elo'):
                        if key in previous:
                            new[key] = previous[key]
        if any(old.get(k) != v for k, v in table.items()):
            sports.update(table, standingsAt=now)
    changes = {}
    streaks, factors, radar = [], {}, []
    for i, side in enumerate(sides):
        games, upcoming = histories[i]
        sports[side+'TeamId'] = ids[i]
        if games:
            sports[side+'Form'] = [{k: g[k] for k in ('eventId', 'date', 'isHome', 'opp',
                                                       'leagueSlug', 'gf', 'ga', 'res')}
                                   for g in games[:8] if g['opp']]
            days = _day(ko) - _day(games[0]['ts'])
            if 0 < days <= 30:
                sports['restDays'+side.title()] = days
            else:
                sports.pop('restDays'+side.title(), None)
        for game in upcoming:
            diff = _day(game['ts']) - _day(ko)
            if 0 < diff <= 14 and game['opp']:
                sports['nextMatch'+side.title()] = dict(date=game['date'], daysAfter=diff,
                                                        opp=game['opp'], opponent=game['opp'],
                                                        isHome=game['isHome'])
                break
        # A transient feed error must not zero a previously saved display.
        sample = games or _items(sports.get(side+'Form'))
        streaks.extend(_streaks(side, row[side], sample))
        factors[side] = _factors(side, row[side], sports, sample)
        axes = _radar(_obj(sports.get(side+'Standing')), sample)
        cached = _items(row.get('radar'))
        if not games and sample and len(cached) == 2 and len(_items(cached[i])) == 6:
            axes[2:5] = cached[i][2:5]
        radar.append(axes)
    meetings = _meetings(past, ids, names, row.get('h2h'))
    if meetings:
        changes['h2h'] = meetings
    recent = (meetings or _items(row.get('h2h')))[:4]
    high = 0
    for record in recent:
        if isinstance(record, list) and len(record) >= 5:
            score = str(record[4]).split(':')
            if len(score) == 2 and all(x.isdigit() for x in score):
                high += int(int(score[0]) + int(score[1]) >= 3)
    if high >= 3:
        streaks.append(dict(side='h2h', tone='info', label=f'近{len(recent)}次交锋有{high}场总进球至少3球'))
    if streaks or old.get('streaks'):
        sports['streaks'] = streaks[:6]
    if any(factors.values()) or old.get('factors'):
        sports['factors'] = factors
    if any(v is not None for axes in radar for v in axes):
        changes['radar'] = radar
        forms = [_items(sports.get(s+'Form')) for s in sides]
        n = min(len(f) for f in forms)
        if n and any(axes[5] is None for axes in radar):
            for i in range(2):
                radar[i][5] = sum(g['gf'] >= g['ga'] for g in forms[i][:n])/n
            changes['radarAxis6'] = f'近{n}场不败率'
    clear_axis = 'radar' in changes and 'radarAxis6' not in changes and 'radarAxis6' in row
    if not clear_axis and sports == old and all(row.get(k) == v for k, v in changes.items()):
        return False
    if clear_axis:
        row.pop('radarAxis6')
    sports['updatedAt'] = now
    row.update(changes)
    row['sports'] = sports
    return True
