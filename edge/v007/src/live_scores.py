"""ESPN public single-day scoreboards. Caller owns caching and polling.

Only join a fixture on competition, both ordered teams and kickoff time.
Never use an in-progress, extra-time, penalty or administrative score as FT.
"""
import json
import re
import time
from concurrent.futures import ThreadPoolExecutor, as_completed
from datetime import datetime, timedelta, timezone
from http.client import HTTPException
from pathlib import Path
from urllib.request import Request, urlopen
from sources import NAMES, _key
from aliases import ALIASES

BJ = timezone(timedelta(hours=8))
ROOT = 'https://site.api.espn.com/apis/site/v2/sports/soccer'
SLUG = {
    '英超': 'eng.1', '西甲': 'esp.1', '意甲': 'ita.1', '意超杯': 'ita.super_cup', '德甲': 'ger.1', '法甲': 'fra.1',
    '英冠': 'eng.2', '德乙': 'ger.2', '荷甲': 'ned.1', '荷乙': 'ned.2', '葡超': 'por.1',
    '法国杯': 'fra.coupe_de_france', '英足总杯': 'eng.fa', '英联杯': 'eng.league_cup',
    '澳超': 'aus.1', '澳职': 'aus.1', '日职': 'jpn.1', '日职联': 'jpn.1',
    '美职足': 'usa.1', '美职联': 'usa.1', '欧协联': 'uefa.europa.conf',
    '欧冠': 'uefa.champions', '欧罗巴': 'uefa.europa', '欧联': 'uefa.europa',
    '比甲': 'bel.1', '苏超': 'sco.1', '巴甲': 'bra.1', '阿甲': 'arg.1',
}
MAX_REQUESTS = 6
KNOWN_NAMES = set(NAMES.values())


def _club_ids():
    """ESPN identities are independent of optional local image files."""
    path = Path(__file__).resolve().parent / 'data' / 'espn_ids.json'
    data = {'AC米兰': '103', 'SBV精英': '2566', '不来梅': '137', '中央海岸': '5325', '亚特兰大': '105', '伯恩茅斯': '349', '伯明翰': '392', '佛罗伦萨': '109', '切尔西': '363', '利兹联': '357', '利物浦': '364', '南锡': '3267', '博洛尼亚': '107', '卡利亚里': '2925', '国际米兰': '110', '图卢兹': '179', '埃弗顿': '368', '埃斯托里': '12216', '埃沃斯堡': '10388', '塞尔塔': '85', '塞维利亚': '243', '墨尔本城': '11143', '墨胜利': '5328', '多特蒙德': '124', '奈梅亨': '147', '奥斯纳': '7013', '奥萨苏纳': '97', '威尼斯': '17530', '富勒姆': '370', '尤文图斯': '111', '尼斯': '2502', '巴列卡诺': '101', '布伦特': '337', '布拉加': '2994', '弗洛西诺': '4057', '弗赖堡': '126', '悉尼FC': '5327', '拉齐奥': '112', '拜仁': '132', '斯图加特': '134', '曼城': '382', '曼联': '360', '本菲卡': '1929', '柏林联合': '598', '格拉夫': '144', '桑坦德': '87', '桑德兰': '366', '比利亚雷': '102', '毕尔巴鄂': '93', '水晶宫': '384', '汉堡': '127', '沙尔克04': '133', '法马利康': '12698', '波尔图': '437', '海牙': '2726', '热刺': '367', '珀斯': '5322', '科莫': '2572', '科隆': '122', '纽伦堡': '269', '纽卡斯尔': '361', '纽喷气机': '5323', '维塞乌': '21607', '维拉': '362', '罗马': '104', '美因茨': '2950', '考文垂': '388', '莱红牛': '11420', '蒙扎': '4007', '西布罗姆': '383', '西汉姆联': '371', '诺丁汉': '393', '谢菲联': '398', '贝蒂斯': '244', '赫塔费': '2922', '赫尔城': '306', '赫拉克勒': '3708', '那不勒斯': '114', '都灵': '239', '里奥阿维': '3822', '里斯本': '2250', '里昂': '167', '门兴': '268', '阿尔克马': '140', '阿德莱德': '5321', '阿森纳': '359', '阿贾克斯': '139', '霍芬海姆': '7911', '马拉加': '99', '马竞': '1068', '麦克阿瑟FC': '19340'}
    return {ALIASES.get(team, team): str(value) for team, value in data.items()
            if re.fullmatch(r'[1-9]\d{0,13}', str(value))}


CLUB_IDS = _club_ids()


def _known(game, side):
    name = game.get(side)
    name = ALIASES.get(name, name)
    return name if name in KNOWN_NAMES else None


def _team_id(game, side):
    info = game.get('sports') or {}
    logo = str(info.get(side + 'Logo') or '').split('/')[-1]
    match = re.fullmatch(r'(\d+)(?:\.png)?', logo)
    if match:
        return match.group(1)
    name = game.get(side)
    return CLUB_IDS.get(ALIASES.get(name, name))


def _scoreboard(slug, date):
    req = Request(f'{ROOT}/{slug}/scoreboard?dates={date}',
                  headers={'Accept': 'application/json', 'User-Agent': 'WenyinLocal/1.0'})
    with urlopen(req, timeout=5) as response:
        raw = response.read(3_000_001)
    if len(raw) > 3_000_000:
        raise ValueError('ESPN 响应异常')
    events = json.loads(raw)['events']
    if not isinstance(events, list):
        raise ValueError('ESPN 赛况格式变化')
    return events


def _halftime(comp, teams, score):
    """Use goal times only when the complete goal log agrees with the score."""
    if score == [0, 0]:
        return [0, 0]
    ht, totals = [0, 0], [0, 0]
    for item in comp.get('details') or []:
        if item.get('scoringPlay') is not True or item.get('shootout'):
            continue
        team = str((item.get('team') or {}).get('id'))
        minute = re.fullmatch(r"(\d+)'(?:\+\d+')?", str((item.get('clock') or {}).get('displayValue')))
        if team not in teams or not minute or item.get('scoreValue') != 1:
            return None
        index = teams.index(team)
        totals[index] += 1
        if int(minute.group(1)) <= 45:
            ht[index] += 1
    return ht if totals == score else None


def _update(game, event, kickoff, ids, stamp):
    if game.get('hg') is not None or game.get('ag') is not None or game.get('liveStatus') == 'cancelled':
        return False
    if game.get('espnEventId') and str(game['espnEventId']) != str(event.get('id')):
        return False
    if game.get('liveStatus') == 'paused' and game.get('liveClock') in ('取消', '作废', '无效', '腰斩', '弃权'):
        return False
    comp = event['competitions'][0]
    sides = {x['homeAway']: x for x in comp['competitors']}
    ordered = [sides['home'], sides['away']]
    actual_ids = [str(side['id']) for side in ordered]
    for i, side in enumerate(('home', 'away')):
        if ids[i]:
            if actual_ids[i] != ids[i]:
                return False
        else:
            team = ordered[i].get('team') or {}
            known = _known(game, side)
            labels = (team.get('displayName'), team.get('shortDisplayName'), team.get('name'))
            if not known or not any(NAMES.get(_key(n)) == known for n in labels if n):
                return False
    actual = datetime.fromisoformat(event['date'].replace('Z', '+00:00'))
    if abs((actual - kickoff).total_seconds()) > 90 * 60:
        return False
    status = event['status']
    state, name = status['type']['state'], status['type']['name']
    extra = (int(status.get('period') or 0) > 2 or
             any(side.get('shootoutScore') not in (None, '', '0', 0) for side in ordered) or
             any(d.get('shootout') for d in comp.get('details') or []))
    full = (not extra and name == 'STATUS_FULL_TIME' and state == 'post'
            and status['type'].get('completed') is True)
    score, clock = None, ''
    normal_play = name in ('STATUS_FIRST_HALF', 'STATUS_HALFTIME', 'STATUS_HALF_TIME',
                           'STATUS_SECOND_HALF', 'STATUS_IN_PROGRESS')
    if full or (not extra and state == 'in' and normal_play):
        values = [str(side.get('score', '')) for side in ordered]
        if not all(re.fullmatch(r'\d{1,2}', value) for value in values):
            return False
        score = list(map(int, values))
        result = 'finished' if full else 'live'
        clock = '完场' if full else str(status.get('displayClock', ''))[:18]
        if name in ('STATUS_HALFTIME', 'STATUS_HALF_TIME'):
            clock = '中场'
            game['ht'] = score[:]
        elif (full or name == 'STATUS_SECOND_HALF') and (
                game.get('ht') is None or any(h > s for h, s in zip(game['ht'], score))):
            game['ht'] = _halftime(comp, actual_ids, score)
        game['selling'] = False
        if full:
            game['hg'], game['ag'] = score
    elif state == 'pre' and name == 'STATUS_SCHEDULED':
        if game.get('liveStatus') in ('live', 'paused', 'finished'):
            return False
        result = 'scheduled'
    else:
        result = 'paused'
        game['selling'] = False
        clock = {'STATUS_POSTPONED': '延期', 'STATUS_CANCELED': '取消', 'STATUS_CANCELLED': '取消',
                 'STATUS_SUSPENDED': '暂停', 'STATUS_DELAYED': '推迟',
                 'STATUS_FINAL_SHOOTOUT': '点球结束', 'STATUS_FINAL_AET': '加时结束'}.get(name, '待核实')
    if str(event.get('id','')).isdigit():
        game['espnEventId'] = str(event['id'])
    game.update(liveStatus=result, score=score, liveClock=clock, liveAt=stamp, scoreSource='ESPN')
    return True


def fetch_live(games, *, stats=None):
    """Return every game, preserving order and IDs. No requests for inactive days.

    At most six requests, one per league/date, with five-second socket timeouts.
    A failed feed never erases a local result. If all requests fail, signal the
    failure to the caller so that the UI can keep its previous update time.
    """
    # Each request covers a league/date, and can match several fixtures.
    if stats is None:
        stats = {}
    stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
    rows = [dict(g) for g in games]
    now = datetime.now(BJ)
    groups = {}
    for game in rows:
        if game.get('hg') is not None or game.get('ag') is not None or game.get('liveStatus') == 'cancelled':
            continue
        try:
            kickoff = datetime.strptime(game['date'] + ' ' + game['time'], '%Y-%m-%d %H:%M').replace(tzinfo=BJ)
        except (KeyError, TypeError, ValueError):
            continue
        if not -3600 <= (now - kickoff).total_seconds() <= 36 * 3600:
            continue
        slug = SLUG.get(game.get('league'))
        ids = [_team_id(game, side) for side in ('home', 'away')]
        if not slug or any(not ids[i] and not _known(game, side)
                           for i, side in enumerate(('home', 'away'))):
            stats['skipped'] += 1
            continue
        key = (slug, kickoff.astimezone(timezone.utc).strftime('%Y%m%d'))
        groups.setdefault(key, []).append((game, kickoff, ids))
    if not groups:
        return rows
    priority = sorted(groups, key=lambda key: min(abs((now - ko).total_seconds())
                                                  for _, ko, _ in groups[key]))[:MAX_REQUESTS]
    with ThreadPoolExecutor(max_workers=len(priority)) as pool:
        jobs = {pool.submit(_scoreboard, *group): group for group in priority}
        stats['attempted'] = len(jobs)
        for job in as_completed(jobs):
            try:
                events = job.result()
            except (HTTPException, OSError, ValueError, KeyError, TypeError):
                continue
            stats['succeeded'] += 1
            stamp = int(time.time() * 1000)
            for game, kickoff, ids in groups[jobs[job]]:
                for event in events:
                    try:
                        if _update(game, event, kickoff, ids, stamp):
                            stats['matched'] += 1
                            break
                    except (ValueError, TypeError, AttributeError, KeyError, IndexError):
                        continue
    if not stats['succeeded']:
        raise RuntimeError('ESPN 暂时无法访问，保留上次赛况')
    return rows
