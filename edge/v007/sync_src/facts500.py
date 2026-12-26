"""Display-only facts from a pre-match 500.com shuju page (decoded GB18030)."""
from datetime import date, datetime, timedelta, timezone
from html import unescape
import re


_BJ = timezone(timedelta(hours=8))
_SIDES = ('home', 'away')
# Exact aliases only. In particular, do not match a club by substring.
_ALIASES = {'维拉': '阿斯顿维拉', '纽卡斯尔': '纽卡斯尔联', '布伦特': '布伦特福德',
            '诺丁汉': '诺丁汉森林', '热刺': '托特纳姆热刺', '伊普斯': '伊普斯维奇',
            '曼联': '曼彻斯特联', '曼城': '曼彻斯特城', '狼队': '伍尔弗汉普顿',
            '西悉尼流浪者': '西悉尼漫步者', '谢菲联': '谢菲尔德联', '雷克瑟姆': '雷克斯汉姆',
            '卡迪夫城': '加的夫城', '南安普顿': '南安普敦', '阿马多拉之星': '阿马多拉',
            '吉尔维森特': '吉维森特', '马德拉国民': '葡萄牙国民'}
_ROWS = re.compile(r'<tr\b([^>]*)>(.*?)</tr>', re.S)
_CELLS = re.compile(r'<td\b[^>]*>(.*?)</td>', re.S)
_URL = 'https://odds.500.com/fenxi/shuju-{}.shtml'


def _text(value):
    text = ' '.join(unescape(re.sub(r'<[^>]*>', '', value)).split())
    if '<' in text or '>' in text or '\ufffd' in text or len(text) > 100:
        return ''
    return text


def _field(block, name, tag='span'):
    match = re.search(r'<' + tag + r' class="' + name + r'"[^>]*>(.*?)</' + tag + '>', block, re.S)
    return _text(match[1]) if match else ''


def _team(value):
    value = re.sub(r'\[\d+\]', '', value).strip()
    return _ALIASES.get(value, value)


def _section(html, name, end='</table>'):
    body = html.partition('id="' + name + '"')[2]
    return body.partition(end)[0]


def _side(block, index):
    # A team can have a "no data" div and no table. Do not read its opponent's table.
    home, _, away = block.partition('<div class="team_b">')
    return (away if index else home.partition('<div class="team_a">')[2]).partition('</table>')[0]


def _fixture(row, html, now):
    mid = str(row.get('mid') or '')
    if not re.fullmatch(r'[1-9][0-9]{0,11}', mid) or row.get('hg') is not None or row.get('ag') is not None:
        return None
    if row.get('liveStatus') in ('live', 'finished', 'cancelled', 'paused'):
        return None
    page_ids = re.findall(r'<input\b[^>]*\sid="id"\s+value="(\d+)"', html)
    if page_ids != [mid] or _field(html, 'odds_hd_bf', 'p') != 'VS':
        return None
    league = re.search(r'<tr [^>]*\bbmatch\b[^>]*>\s*<td[^>]*>\s*<a [^>]*>([^<]+)</a>', html)
    if league and row.get('league') and _text(league[1]) != row['league']:
        return None
    when = f"{row.get('date')} {row.get('time')}"
    if _field(html, 'game_time', 'p') != when:
        return None
    try:
        kickoff = datetime.fromisoformat(when + '+08:00')
        today = datetime.fromtimestamp(now / 1000, _BJ).date()
    except (ValueError, TypeError, OSError, OverflowError):
        return None
    if now <= 0 or now >= kickoff.timestamp()*1000:
        return None
    names = re.findall(r'<a class="hd_name"[^>]*href="[^"]*/team/\d+/?"[^>]*>([^<]+)</a>', html)
    teams = [_team(str(row.get(side) or '')) for side in _SIDES]
    if not all(teams) or teams[0] == teams[1] or [_team(_text(n)) for n in names] != teams:
        return None
    return mid, teams, kickoff, today


def _games(block, mid):
    """Take the full-time score only, from the match link (never handicap or HT)."""
    seen = set()
    for attrs, tr in _ROWS.findall(block):
        if 'bmatch' in attrs:
            continue
        cells = _CELLS.findall(tr)
        if len(cells) < 3:
            continue
        link = re.search(r'href="[^"]*shuju-(\d+)\.shtml"', cells[2])
        split = re.split(r'</?em>', cells[2])
        if not link or link[1] == mid or link[1] in seen or len(split) != 3:
            continue
        league, day = map(_text, cells[:2])
        if len(day) == 8:
            day = '20' + day
        try:
            played = date.fromisoformat(day)
        except ValueError:
            continue
        h, score, a = map(_text, split)
        home, away = _team(h), _team(a)
        goals = re.fullmatch(r'(\d{1,2})\s*[-:]\s*(\d{1,2})', score)
        if not goals or not league or not home or not away or home == away:
            continue
        seen.add(link[1])
        yield played, league, home, away, int(goals[1]), int(goals[2])


def _standing(block, name):
    stats = {}
    keys = ('played', 'wins', 'draws', 'losses', 'gf', 'ga', 'gd', 'points', 'rank')
    for _, tr in _ROWS.findall(block):
        cells = list(map(_text, _CELLS.findall(tr)))
        if len(cells) != 11 or cells[0] not in ('总成绩', '主场', '客场'):
            continue
        if not all(re.fullmatch('[+-]?[0-9]{1,4}', v) for v in cells[1:10]):
            continue
        line = dict(zip(keys, map(int, cells[1:10])))
        n = line['played']
        if (n < 1 or line['rank'] < 1 or any(line[k] < 0 for k in keys[1:6])
                or line['gf'] - line['ga'] != line['gd']
                or line['wins'] + line['draws'] + line['losses'] != n):
            continue
        line.update(winPct=round(100*line['wins']/n, 1), gpg=round(line['gf']/n, 2),
                    gapg=round(line['ga']/n, 2))
        stats[cells[0]] = line
    total = stats.get('总成绩')
    if total:
        total.update(name=name, source='500.com')
        if ('主场' in stats and '客场' in stats and
                all(stats['主场'][k]+stats['客场'][k] == total[k] for k in keys[:6])):
            total.update(home=stats['主场'], away=stats['客场'])
    return total


def _next_match(block, team, kickoff):
    """Only the published schedule is knowable. Do not accept any score here."""
    for _, tr in _ROWS.findall(block):
        cells = _CELLS.findall(tr)
        if len(cells) != 4:
            continue
        try:
            day = date.fromisoformat(_text(cells[1]))
        except ValueError:
            return None
        gap = (day - kickoff.date()).days
        pair = re.split(r'</?em>', cells[2])
        if len(pair) != 3 or _text(pair[1]) != 'VS' or gap <= 0 or _text(cells[3]) != f'{gap}天':
            return None
        home, away = _text(pair[0]), _text(pair[2])
        is_home = _team(home) == team
        if not home or not away or is_home == (_team(away) == team):
            return None
        opponent = away if is_home else home
        return dict(date=day.isoformat(), daysAfter=gap, isHome=is_home, opp=opponent, opponent=opponent)


def _lineup(block, mid, kickoff, now):
    """Starter and substitute share a table row. The first cell alone is a starter."""
    xi, injuries = [], []
    ids, absent = set(), set()
    for attrs, tr in _ROWS.findall(block):
        cells = _CELLS.findall(tr)
        if 'class="shuju-lineup-starters"' in attrs and cells:
            first = cells[0]
            if not _text(first):
                continue
            uid = re.search(r'data-player-id="([1-9]\d*)"', first)
            name = _field(first, 'shuju-lineup-name')
            pos = _field(first, 'shuju-lineup-position')
            jersey = _field(first, 'td_sp3')
            if not uid or not name or not pos:
                continue
            ids.add(uid[1])
            xi.append(dict(name=name, jersey=jersey, position=pos, starter=True))
        elif 'class="shuju-lineup-missing"' in attrs:
            for cell in cells:
                uid = re.search(r'data-player-id="([1-9]\d*)"', cell)
                name = _field(cell, 'shuju-lineup-name')
                status = _field(cell, 'shuju-lineup-position')
                if not uid or uid[1] in absent or not name or not re.search('伤|停赛|禁赛|缺阵|生病|患病', status):
                    continue
                absent.add(uid[1])
                injuries.append(dict(player=name, reason='', statusCN=status,
                                     sourceLabel='500.com', sourceUrl=_URL.format(mid)))
    shape = _field(block, 'team_name', 'div').partition('阵型')[2].lstrip(':： ')
    if (not re.fullmatch('[1-6](-[1-6]){1,5}', shape) or sum(map(int, shape.split('-'))) != 10
            or len(ids) != 11 or len(xi) != 11 or ids & absent
            or sum(p['position'] == '守门员' for p in xi) != 1):
        return None, injuries
    return dict(projected=True, confirmed=False, reference=False, source='500.com', eventId=mid,
                eventAt=int(kickoff.timestamp()*1000), observedAt=now, formation=shape,
                xi=xi, leaders=[]), injuries


def enrich(row, html, now_ms):
    """Merge missing public match facts in place. Never change odds, results or model inputs."""
    if not isinstance(row, dict) or not isinstance(html, str) or len(html) > 2_500_000:
        return False
    fixture = _fixture(row, html, now_ms)
    if not fixture:
        return False
    mid, teams, kickoff, today = fixture
    old = row.get('sports') or {}
    if not isinstance(old, dict):
        return False
    sports = dict(old)
    # H2H comparisons in the UI and ESPN's merge both use the feed's display name.
    names = {teams[i]: row[s] for i, s in enumerate(_SIDES)}
    meetings = list(row.get('h2h') or [])
    dates = {g[0] for g in meetings if isinstance(g, (tuple, list)) and len(g) >= 5}
    for day, league, home, away, hg, ag in _games(_section(html, 'team_jiaozhan'), mid):
        if {home, away} != set(teams) or day >= today or day.isoformat() in dates:
            continue
        meetings.append([day.isoformat(), league, names[home], names[away], f'{hg}:{ag}'])
        dates.add(day.isoformat())
    table = _section(html, 'shuju-standings', 'id="team_jiaozhan"')
    headings = re.findall(r'<div class="team_name">([^<]+)<span>', table)
    valid_table = '赛前联赛积分排名' in table and [_team(_text(n)) for n in headings] == teams
    schedule = _section(html, 'shuju-fixtures', 'id="shuju-averages"')
    lineup = _section(html, 'shuju-lineup', 'id="shuju-recommend"')
    projected = '预计阵容' in lineup
    for i, side in enumerate(_SIDES):
        team = teams[i]
        block = _section(html, 'team_zhanji_' + str(1-i))
        games = []
        if _team(_field(block, 'team_name', 'strong')) == team:
            for day, league, h, a, hg, ag in _games(block, mid):
                if team not in (h, a):
                    continue
                # A completed result from a later date means this page is outside our observation window.
                if day > today:
                    return False
                if day == today:
                    continue
                gf, ga = (hg, ag) if h == team else (ag, hg)
                games.append(dict(date=day.isoformat(), league=league, isHome=h == team,
                                  opp=a if h == team else h, gf=gf, ga=ga,
                                  res='W' if gf > ga else 'L' if gf < ga else 'D', source='500.com'))
        form = side+'Form'
        if games and (not old.get(form) or all(g.get('source') == '500.com' for g in old[form])):
            sports[form] = sorted(games, key=lambda g: g['date'], reverse=True)[:10]
            days = (kickoff.date() - date.fromisoformat(sports[form][0]['date'])).days
            if 0 < days <= 30 and not old.get('restDays'+side.title()):
                sports['restDays'+side.title()] = days
        stat = side+'Standing'
        if valid_table and (not old.get(stat) or old[stat].get('source') == '500.com'):
            value = _standing(_side(table, i), names[team])
            if value:
                sports[stat] = value
        key = 'nextMatch' + side.title()
        if not old.get(key):
            upcoming = _next_match(_side(schedule, i), team, kickoff)
            if upcoming:
                sports[key] = upcoming
        squad = _side(lineup, i)
        if not projected or _team(_field(squad, 'team_name', 'div').partition('阵型')[0]) != team:
            continue
        xi, injuries = _lineup(squad, mid, kickoff, now_ms)
        key = side+'ProjectedLineup'
        saved = old.get(key) or {}
        if xi and (not saved or saved.get('source') == '500.com') and dict(xi, observedAt=saved.get('observedAt')) != saved:
            sports[key] = xi
        key = side+'Injuries'
        if injuries and (not old.get(key) or all(p.get('sourceLabel') == '500.com' for p in old[key])):
            sports[key] = injuries
            if not old.get('injurySourceLabel'):
                sports.update(injurySourceLabel='500.com', injurySourceUrl=_URL.format(mid))
    changed = False
    if len(meetings) > len(row.get('h2h') or []):
        row['h2h'] = sorted(meetings, key=lambda g: g[0], reverse=True)
        changed = True
    if sports != old:
        row['sports'] = sports
        changed = True
    return changed
