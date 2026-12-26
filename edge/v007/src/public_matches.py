"""Project the local football feed into the public client's match schema.

No HTML, JS, account state or remote requests here. The public client consumes
numeric match IDs, a zero-based calendar, ordered market arrays and a separate
result map. All predictions come from database.build(), never the reference UI.
"""
from copy import deepcopy
from datetime import date, datetime, timedelta, timezone
from math import isfinite
from pathlib import Path
import json
import re
import time

import live_scores
import reference

BJ = timezone(timedelta(hours=8))
BADGES = Path(__file__).resolve().parent / 'web' / 'teams'
LENGTH = {'spf': 3, 'rq': 3, 'crs': 31, 'ttg': 8, 'hafu': 9}
# Public client club codes. Other clubs use a match-specific identifier.
CLUBS = {
    '拜仁': 'BAY', '塞维利亚': 'SEV', '曼城': 'MCI', 'AC米兰': 'ACM',
    '科莫': 'COM', '利物浦': 'LIV', '热刺': 'TOT', '多特蒙德': 'BVB',
    '尤文图斯': 'JUV', '佛罗伦萨': 'FIO', '马拉加': 'MAL', '威尼斯': 'VEN',
    '卡利亚里': 'CAG', '马竞': 'ATM', '阿森纳': 'ARS', '曼联': 'MUN',
    '维拉': 'AVL', '毕尔巴鄂': 'ATH', '贝蒂斯': 'BET', '波尔图': 'POR',
}


def _read_panels():
    """Display-only radar data, with null axes preserved and no lookup by ID alone."""
    path = Path(__file__).resolve().parent / 'data' / 'public-panels.json'
    panels = {}
    for row in [{'league': '欧协联', 'homeName': '贝红星', 'awayName': '特拉布宗', 'koIso': '2026-12-18T04:00:00+08:00', 'radar': [[0.55, 0.42, 0.31, 0.96, 0.65, 0.8], [0.73, 0.74, 0.62, 0.8, 0.84, 0.8]], 'radarAxis6': '近5场不败率'}, {'league': '欧协联', 'homeName': '中日德兰', 'awayName': '斯海杜克', 'koIso': '2026-12-18T04:00:00+08:00', 'radar': [[0.55, 0.32, 0.62, 0.8, 0.58, 0.6], [0.12, 0.32, 0.31, 0.27, 0.26, 0.4]], 'radarAxis6': '近5场不败率'}, {'league': '欧协联', 'homeName': '根特', 'awayName': '布兰', 'koIso': '2026-12-18T04:00:00+08:00', 'radar': [[0.27, 0.63, 0.62, 0.53, 0.6, 0.8], [0.64, 0.42, 0.31, 0.96, 0.67, 0.8]], 'radarAxis6': '近5场不败率'}, {'league': '欧协联', 'homeName': '阿贾克斯', 'awayName': '赫塔费', 'koIso': '2026-12-18T04:00:00+08:00', 'radar': [[0.95, 0.74, 0.62, 0.93, 0.75, 0.875], [0.14, 0.21, 0.15, 0.12, 0.23, 0.25]], 'radarAxis6': '近8场不败率'}, {'league': '澳超', 'homeName': '悉尼FC', 'awayName': '珀斯', 'koIso': '2026-12-18T16:40:00+08:00', 'radar': [[0.47, 0.71, 0.66, 0.69, 0.65, 0.8571428571428571], [0.34, 0.63, 0.44, 0.5, 0.28, 0.42857142857142855]], 'radarAxis6': '近7场不败率'}, {'league': '法国杯', 'homeName': '尼斯', 'awayName': '图卢兹', 'koIso': '2026-12-19T01:00:00+08:00', 'radar': [[0.77, 0.42, 0.15, 0.93, 0.45, 0.5], [0.55, 0.47, 0.31, 0.67, 0.49, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '德乙', 'homeName': '纽伦堡', 'awayName': '奥斯纳', 'koIso': '2026-12-19T01:30:00+08:00', 'radar': [[0.5, 0.32, 0.31, 0.93, 0.31, 0.5], [0.14, 0.63, 0.46, 0.4, 0.19, 0.375]], 'radarAxis6': '近8场不败率'}, {'league': '意甲', 'homeName': '弗洛西诺', 'awayName': '拉齐奥', 'koIso': '2026-12-19T01:30:00+08:00', 'radar': [[0.96, 0.12, 0.31, 0.8, 0.64, 0.75], [0.96, 0.63, 0.31, 0.96, 0.88, 1]], 'radarAxis6': '近8场不败率'}, {'league': '荷乙', 'homeName': '格拉夫', 'awayName': '赫拉克勒', 'koIso': '2026-12-19T03:00:00+08:00', 'radar': [[0.55, 0.58, 0.46, 0.96, 0.7, 0.75], [0.96, 0.68, 0.62, 0.96, 0.93, 1]], 'radarAxis6': '近8场不败率'}, {'league': '德甲', 'homeName': '拜仁', 'awayName': '不来梅', 'koIso': '2026-12-19T03:30:00+08:00', 'radar': [[0.95, 0.58, 0.46, 0.93, 0.57, 0.875], [0.73, 0.26, 0.31, 0.8, 0.37, 0.625]], 'radarAxis6': '近8场不败率'}, {'league': '英冠', 'homeName': '西布罗姆', 'awayName': '谢菲联', 'koIso': '2026-12-19T04:00:00+08:00', 'radar': [[0.59, 0.74, 0.46, 0.93, 0.6, 0.875], [0.64, 0.63, 0.46, 0.96, 0.61, 0.875]], 'radarAxis6': '近8场不败率'}, {'league': '美职足', 'homeName': '温哥华', 'awayName': '新英格兰', 'koIso': '2026-12-19T10:00:00+08:00', 'radar': [[0.82, 0.84, 0.77, 0.8, 0.96, 0.875], [0.5, 0.68, 0.46, 0.8, 0.77, 0.625]], 'radarAxis6': '近8场不败率'}, {'league': '日职', 'homeName': '水户蜀葵', 'awayName': '东京FC', 'koIso': '2026-12-19T13:00:00+08:00', 'radar': [[0.12, 0.32, 0.31, 0.4, 0.5, None], [None, None, None, None, None, None]]}, {'league': '日职', 'homeName': '长崎航海', 'awayName': '浦和红钻', 'koIso': '2026-12-19T13:30:00+08:00', 'radar': [[0.23, 0.53, 0.31, 0.4, 0.14, 0.375], [0.27, 0.32, 0.46, 0.53, 0.25, 0.5]], 'radarAxis6': '近8场不败率'}, {'league': '日职', 'homeName': '神户胜利', 'awayName': '横滨水手', 'koIso': '2026-12-19T14:00:00+08:00', 'radar': [[0.64, 0.37, 0.46, 0.93, 0.49, 0.625], [0.45, 0.63, 0.46, 0.8, 0.65, 1]], 'radarAxis6': '近8场不败率'}, {'league': '日职', 'homeName': '川崎前锋', 'awayName': '柏太阳神', 'koIso': '2026-12-19T15:00:00+08:00', 'radar': [[0.64, 0.42, 0.31, 0.93, 0.55, 0.5], [0.45, 0.68, 0.62, 0.53, 0.54, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '澳超', 'homeName': '墨尔本城', 'awayName': '墨胜利', 'koIso': '2026-12-19T16:40:00+08:00', 'radar': [[0.35, 0.46, 0.26, 0.84, 0.64, 0.6666666666666666], [0.47, 0.41, 0.12, 0.96, 0.52, 1]], 'radarAxis6': '近6场不败率'}, {'league': '英超', 'homeName': '布伦特', 'awayName': '纽卡斯尔', 'koIso': '2026-12-19T20:30:00+08:00', 'radar': [[0.64, 0.68, 0.62, 0.93, 0.66, 0.875], [0.36, 0.58, 0.46, 0.67, 0.59, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '西甲', 'homeName': '塞维利亚', 'awayName': '桑坦德', 'koIso': '2026-12-19T21:00:00+08:00', 'radar': [[0.68, 0.26, 0.46, 0.8, 0.57, 0.75], [0.45, 0.12, 0.12, 0.67, 0.52, 0.625]], 'radarAxis6': '近8场不败率'}, {'league': '德甲', 'homeName': '美因茨', 'awayName': '科隆', 'koIso': '2026-12-19T22:30:00+08:00', 'radar': [[0.68, 0.12, 0.15, 0.96, 0.39, 0.375], [0.5, 0.58, 0.31, 0.67, 0.49, 0.625]], 'radarAxis6': '近8场不败率'}, {'league': '德甲', 'homeName': '埃沃斯堡', 'awayName': '汉堡', 'koIso': '2026-12-19T22:30:00+08:00', 'radar': [[0.64, 0.12, 0.15, 0.4, 0.53, 0.5], [0.41, 0.32, 0.31, 0.67, 0.45, 0.5]], 'radarAxis6': '近8场不败率'}, {'league': '英超', 'homeName': '伯恩茅斯', 'awayName': '考文垂', 'koIso': '2026-12-19T23:00:00+08:00', 'radar': [[0.5, 0.47, 0.77, 0.8, 0.5, 0.75], [0.5, 0.12, 0.15, 0.67, 0.31, 0.375]], 'radarAxis6': '近8场不败率'}, {'league': '英超', 'homeName': '利兹联', 'awayName': '富勒姆', 'koIso': '2026-12-19T23:00:00+08:00', 'radar': [[0.36, 0.68, 0.62, 0.53, 0.59, 0.75], [0.27, 0.53, 0.31, 0.93, 0.29, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '英超', 'homeName': '曼城', 'awayName': '赫尔城', 'koIso': '2026-12-19T23:00:00+08:00', 'radar': [[0.59, 0.37, 0.31, 0.93, 0.45, 0.625], [0.5, 0.63, 0.46, 0.8, 0.73, 0.875]], 'radarAxis6': '近8场不败率'}, {'league': '荷甲', 'homeName': 'SBV精英', 'awayName': '阿尔克马', 'koIso': '2026-12-19T23:30:00+08:00', 'radar': [[0.27, 0.12, 0.31, 0.53, 0.54, 0.375], [0.45, 0.37, 0.15, 0.53, 0.3, 0.5]], 'radarAxis6': '近8场不败率'}, {'league': '意甲', 'homeName': 'AC米兰', 'awayName': '科莫', 'koIso': '2026-12-20T01:00:00+08:00', 'radar': [[0.77, 0.58, 0.46, 0.96, 0.82, 0.875], [0.55, 0.79, 0.77, 0.67, 0.74, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '英超', 'homeName': '利物浦', 'awayName': '热刺', 'koIso': '2026-12-20T01:30:00+08:00', 'radar': [[0.45, 0.58, 0.46, 0.53, 0.54, 0.75], [0.45, 0.79, 0.62, 0.8, 0.51, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '德甲', 'homeName': '莱红牛', 'awayName': '多特蒙德', 'koIso': '2026-12-20T01:30:00+08:00', 'radar': [[0.96, 0.12, 0.46, 0.93, 0.44, 0.625], [0.5, 0.68, 0.77, 0.93, 0.78, 0.875]], 'radarAxis6': '近8场不败率'}, {'league': '西甲', 'homeName': '奥萨苏纳', 'awayName': '比利亚雷', 'koIso': '2026-12-20T01:30:00+08:00', 'radar': [[0.32, 0.26, 0.46, 0.8, 0.44, 0.625], [0.55, 0.68, 0.46, 0.67, 0.76, 0.75]], 'radarAxis6': '近8场不败率'}, {'league': '意甲', 'homeName': '罗马', 'awayName': '尤文图斯', 'koIso': '2026-12-20T03:45:00+08:00', 'radar': [[0.96, 0.67, 0.62, 0.8, 0.58, 0.83], [0.55, 0.56, 0.62, 0.67, 0.46, 0.56]]}, {'league': '澳超', 'homeName': '阿德莱德', 'awayName': '纽喷气机', 'koIso': '2026-12-20T16:00:00+08:00', 'radar': [[0.21, 0.12, 0.12, 0.5, 0.12, 0.12], [0.27, 0.12, 0.12, 0.8, 0.12, 0.12]]}, {'league': '荷甲', 'homeName': '奈梅亨', 'awayName': '海牙', 'koIso': '2026-12-20T19:15:00+08:00', 'radar': [[0.53, 0.3, 0.31, 0.8, 0.56, 0.44], [0.39, 0.12, 0.15, 0.53, 0.28, 0.2]]}, {'league': '意甲', 'homeName': '佛罗伦萨', 'awayName': '博洛尼亚', 'koIso': '2026-12-20T19:30:00+08:00', 'radar': [[0.42, 0.12, 0.12, 0.67, 0.29, 0.24], [0.39, 0.56, 0.46, 0.93, 0.61, 0.5]]}, {'league': '西甲', 'homeName': '巴列卡诺', 'awayName': '马拉加', 'koIso': '2026-12-20T21:00:00+08:00', 'radar': [[0.33, 0.17, 0.31, 0.4, 0.33, 0.33], [0.19, 0.12, 0.12, 0.67, 0.12, 0.12]]}, {'league': '法国杯', 'homeName': '里昂', 'awayName': '南锡', 'koIso': '2026-12-20T21:45:00+08:00', 'radar': [[0.47, 0.59, 0.46, 0.8, 0.45, 0.55], [0.39, 0.81, 0.92, 0.93, 0.8, 0.69]]}, {'league': '英超', 'homeName': '桑德兰', 'awayName': '水晶宫', 'koIso': '2026-12-20T22:00:00+08:00', 'radar': [[0.18, 0.35, 0.62, 0.4, 0.38, 0.26], [0.42, 0.12, 0.12, 0.67, 0.29, 0.2]]}, {'league': '意甲', 'homeName': '威尼斯', 'awayName': '蒙扎', 'koIso': '2026-12-20T22:00:00+08:00', 'radar': [[0.12, 0.25, 0.46, 0.27, 0.44, 0.23], [0.55, 0.12, 0.46, 0.8, 0.54, 0.37]]}, {'league': '意甲', 'homeName': '都灵', 'awayName': '卡利亚里', 'koIso': '2026-12-20T22:00:00+08:00', 'radar': [[0.45, 0.28, 0.15, 0.8, 0.3, 0.34], [0.15, 0.42, 0.31, 0.4, 0.16, 0.33]]}, {'league': '西甲', 'homeName': '塞尔塔', 'awayName': '马竞', 'koIso': '2026-12-20T23:15:00+08:00', 'radar': [[0.22, 0.53, 0.62, 0.53, 0.22, 0.28], [0.81, 0.48, 0.62, 0.96, 0.48, 0.7]]}, {'league': '英超', 'homeName': '阿森纳', 'awayName': '曼联', 'koIso': '2026-12-21T00:30:00+08:00', 'radar': [[0.58, 0.74, 0.62, 0.96, 0.71, 0.75], [0.39, 0.12, 0.12, 0.53, 0.2, 0.21]]}, {'league': '德甲', 'homeName': '柏林联合', 'awayName': '霍芬海姆', 'koIso': '2026-12-21T00:30:00+08:00', 'radar': [[0.2, 0.12, 0.31, 0.67, 0.12, 0.12], [0.52, 0.19, 0.15, 0.67, 0.49, 0.4]]}, {'league': '德甲', 'homeName': '沙尔克04', 'awayName': '门兴', 'koIso': '2026-12-21T02:30:00+08:00', 'radar': [[0.13, 0.31, 0.46, 0.27, 0.27, 0.22], [0.45, 0.12, 0.15, 0.8, 0.2, 0.12]]}, {'league': '英冠', 'homeName': '伯明翰', 'awayName': '西汉姆联', 'koIso': '2026-12-19T20:30:00+08:00', 'radar': [[None, None, None, None, None, None], [0.36, 0.32, 0.31, 0.8, 0.42, None]]}, {'league': '英超', 'homeName': '诺丁汉', 'awayName': '埃弗顿', 'koIso': '2026-12-20T22:00:00+08:00', 'radar': [[0.27, 0.46, 0.15, 0.53, 0.41, 0.34], [0.33, 0.42, 0.15, 0.67, 0.24, 0.36]]}, {'league': '德甲', 'homeName': '弗赖堡', 'awayName': '斯图加特', 'koIso': '2026-12-20T22:30:00+08:00', 'radar': [[0.8, 0.59, 0.31, 0.96, 0.7, 0.75], [0.55, 0.23, 0.46, 0.67, 0.53, 0.44]]}, {'league': '意甲', 'homeName': '亚特兰大', 'awayName': '那不勒斯', 'koIso': '2026-12-21T03:45:00+08:00', 'radar': [[0.67, 0.21, 0.31, 0.93, 0.65, 0.52], [0.42, 0.6, 0.46, 0.53, 0.4, 0.47]]}, {'league': '澳超', 'homeName': '麦克阿瑟FC', 'awayName': '中央海岸', 'koIso': '2026-12-21T16:00:00+08:00', 'radar': [[0.4, 0.78, 0.66, 0.88, 0.78, 0.68], [0.21, 0.18, 0.22, 0.5, 0.12, 0.12]]}, {'league': '英超', 'homeName': '切尔西', 'awayName': '维拉', 'koIso': '2026-12-22T04:00:00+08:00', 'radar': [[0.73, 0.21, 0.46, 0.8, 0.54, 0.52], [0.64, 0.35, 0.46, 0.93, 0.68, 0.52]]}, {'league': '西甲', 'homeName': '毕尔巴鄂', 'awayName': '贝蒂斯', 'koIso': '2026-12-22T04:00:00+08:00', 'radar': [[0.56, 0.6, 0.46, 0.8, 0.6, 0.55], [0.61, 0.4, 0.31, 0.8, 0.56, 0.63]]}, {'league': '葡超', 'homeName': '法马利康', 'awayName': '波尔图', 'koIso': '2026-12-22T04:45:00+08:00', 'radar': [[None, None, None, None, None, None], [0.92, 0.82, 0.46, 0.96, 0.94, 0.96]]}, {'league': '葡超', 'homeName': '里奥阿维', 'awayName': '本菲卡', 'koIso': '2026-12-22T02:45:00+08:00', 'radar': [[None, None, None, None, None, None], [0.96, 0.71, 0.77, 0.96, 0.96, 0.96]]}]:
        key = (row['league'], row['homeName'], row['awayName'], row['koIso'])
        panels[key] = {k: row[k] for k in ('radar', 'radarAxis6') if k in row}
    return panels


PANELS = _read_panels()


def _calendar(games, now):
    today = datetime.fromtimestamp(now / 1000, BJ).date()
    days = {date.fromisoformat(m['day']) for m in games}
    days.update(today + timedelta(days=i) for i in range(3))
    return [dict(date=d.isoformat(), label=f'{d.month}月{d.day}日', wd='周' + '一二三四五六日'[d.weekday()])
            for d in sorted(days)]


def _ids(games):
    # F[id] is a JS array. Preserve existing public IDs, then assign compact
    # IDs in append order to new j<vendor-id> games without creating sparse arrays.
    ids = {str(m['id']): int(m['id']) for m in games if re.fullmatch(r'[1-9]\d{0,4}', str(m['id']))}
    current = max(ids.values(), default=0)
    for m in games:
        key = str(m['id'])
        if key not in ids:
            current += 1
            ids[key] = current
    return ids


def _prices(row):
    odds, quoted = {}, {}
    for play, n in LENGTH.items():
        values = (row.get('prices') or {}).get(play) or (row.get('odds') if play == 'spf' else None)
        available = bool((row.get('quoted') or {}).get(play) and isinstance(values, (tuple, list))
                         and len(values) == n and all(type(v) in (int, float) and isfinite(v) and v > 1 for v in values))
        quoted[play] = available
        # Zero arrays are the wire representation for unquoted plays. Only
        # quotedPlays=true and a complete valid price vector make them visible.
        odds[play] = list(values) if available else [0] * n
    return odds, quoted


def _snapshots(row, mid, now):
    series = {}
    for play in ('spf', 'rq'):
        points = []
        for sample in (row.get('snapshots') or {}).get(play) or []:
            sp = sample.get('sp')
            at = sample.get('at')
            if not reference.valid(sp) or not isinstance(at, (int, float)) or not 0 < at <= now:
                continue
            points.append(dict(matchId=mid, play=play, stageLabel='赛前最新' if points else '首次采集',
                               spHome=sp[0], spDraw=sp[1], spAway=sp[2], capturedAt=at))
        if points:
            series[play] = points
    return series


def _sports(row):
    sports = deepcopy(row.get('sports') or {})
    for side in ('home', 'away'):
        number = live_scores._team_id(row, side)
        badge = f'{number}.png'
        key = side + 'Logo'
        sports.pop(key, None)
        if number and re.fullmatch(r'\d+', number) and badge in ('101.png', '102.png', '103.png', '10388.png', '104.png', '105.png', '1068.png', '107.png', '109.png', '111.png', '11143.png', '112.png', '114.png', '11420.png', '122.png', '124.png', '126.png', '127.png', '132.png', '133.png', '134.png', '137.png', '139.png', '140.png', '144.png', '147.png', '167.png', '17530.png', '179.png', '1929.png', '19340.png', '239.png', '243.png', '244.png', '2502.png', '2566.png', '2572.png', '268.png', '269.png', '2726.png', '2922.png', '2925.png', '2950.png', '306.png', '3267.png', '337.png', '349.png', '357.png', '359.png', '360.png', '361.png', '362.png', '363.png', '364.png', '366.png', '367.png', '368.png', '370.png', '3708.png', '371.png', '382.png', '383.png', '384.png', '388.png', '392.png', '393.png', '398.png', '4007.png', '4057.png', '437.png', '5321.png', '5322.png', '5323.png', '5325.png', '5327.png', '5328.png', '598.png', '7013.png', '7911.png', '85.png', '87.png', '93.png', '97.png', '99.png'):
            sports[key] = 'teams/' + badge
    return sports


def _model(row, odds, quoted):
    ai = row.get('ai') or {}
    scores = ai.get('scoreProbs') or {}
    half = ai.get('halfFull') or {}
    margins = ai.get('margins') or {}
    rq = ai.get('rq')
    if not rq and margins and isinstance(row.get('hcap'), int):
        rq = [0.0, 0.0, 0.0]
        for diff, mass in margins.items():
            rq[reference.sign(int(diff) + row['hcap'])] += mass
    if not scores and margins and ai.get('grid'):
        # The compact local grid contains the 28 explicit correct scores.
        # Recover the three "other" categories from the full margin totals.
        grid = ai['grid']
        if len(grid) >= 6 and all(len(r) >= 6 for r in grid[:6]):
            other = [0.0, 0.0, 0.0]
            for diff, mass in margins.items():
                other[reference.sign(int(diff))] += mass
            for label in reference.CRS:
                if ':' in label:
                    i, j = map(int, label.split(':'))
                    scores[label] = grid[i][j]
                    other[reference.sign(i - j)] -= scores[label]
            for i, value in zip((12, 17, 30), other):
                scores[reference.CRS[i]] = max(0, value)
    model = dict(spf=ai.get('probs') or [], rq=rq or [], ttg=ai.get('goals') or [],
                 crs=[scores[k] for k in reference.CRS] if all(k in scores for k in reference.CRS) else [],
                 hafu=[half[k] for k in reference.HALF] if all(k in half for k in reference.HALF) else [],
                 grid=ai.get('grid'))
    if 'ttg' in (ai.get('joint') or {}).get('used', []):
        model['marketGoals'] = True
    market = reference.power_probs(odds['spf']) if quoted['spf'] else None
    handicap = reference.power_probs(odds['rq']) if quoted['rq'] else None
    edge = [p - q for p, q in zip(model['spf'], market)] if market else None
    return {'lambda': ai.get('xg'), 'shin': market, 'shinRq': handicap,
            'rawSpf': ai.get('rawSpf'), 'rawRq': ai.get('rawRq'), 'relEdge': edge, 'model': model}


def _analysis(row, quoted):
    ai = row.get('ai') or {}
    rec = ai.get('recommendation') or {}
    opt = rec.get('idx')
    if not ai.get('probs'):
        return None
    analysis = dict(featured=bool(quoted['spf'] and rec.get('featured')),
                    method=ai.get('engine') or 'local')
    if quoted['spf'] and rec.get('play') == 'spf' and opt in (0, 1, 2):
        analysis.update(play='spf', opt=opt)
    if ai.get('issuedAt'):
        analysis['asOf'] = ai['issuedAt']
    reasons = ai.get('reasons') or []
    if reasons:
        analysis['reason'] = reasons[0]
    if len(reasons) > 1:
        analysis['comparison'] = reasons[1]
    if ai.get('engineName'):
        analysis['sources'] = [ai['engineName']]
    return analysis


def _score(value):
    return (isinstance(value, (tuple, list)) and len(value) == 2
            and all(type(n) is int and n >= 0 for n in value))


def _recommendation(history):
    """Native result badges refer to the first actual featured publication."""
    points = []
    for item in history:
        pick = item.get('pick')
        if pick not in reference.LABELS or not reference.valid(item.get('sp')):
            continue
        opt = reference.LABELS.index(pick)
        point = dict(at=item['at'], featured=bool(item.get('featured')), opt=opt,
                     play='spf', sp=item['sp'][opt], probability=item['probs'][opt])
        points.append(point)
    first = next((v for v in points if v['featured']), None)
    return dict(first, latest=points[-1]) if first else None


def _match(row, mid, day, now):
    ko = datetime.fromisoformat(row['date'] + 'T' + row['time']).replace(tzinfo=BJ)
    ft, ht = [row.get('hg'), row.get('ag')], row.get('ht')
    settled, known = _score(ft), _score(ht)
    odds, quoted = _prices(row)
    sports = _sports(row)
    snapshots = _snapshots(row, mid, now)
    single = dict(row.get('single') or {})
    passes = dict(row.get('passPlays') or {})
    # Earlier local versions retained only singlePlays. If a quoted active
    # play was explicitly ineligible for singles, it was available for passes.
    for k, eligible in single.items():
        if eligible is False and quoted.get(k):
            passes.setdefault(k, True)
    status = row.get('liveStatus')
    opened = bool(row.get('selling') and status not in ('live', 'paused', 'cancelled')
                  and not settled and now < reference.cutoff(row))
    sale_status = 'open' if opened else 'closed'
    if not opened and not settled and now < reference.cutoff(row) and status not in ('live', 'paused', 'cancelled'):
        if row.get('saleStatus') in ('pending', 'paused', 'off_hours', 'unknown'):
            sale_status = row['saleStatus']
    meta = dict(source=row.get('source'), saleEnd=row.get('saleEnd'), saleOpen=opened,
                saleStatus=sale_status, quotedPlays=quoted,
                salePlays={k: bool(quoted[k] and (single.get(k) or passes.get(k))) for k in LENGTH},
                officialRQ=quoted['rq'], singleKnown=bool(single), singlePlays=single,
                passPlays=passes, singleSpf=bool(single.get('spf')), singleRq=bool(single.get('rq')),
                sports=sports, sportsReady=bool(sports), h2h=row.get('h2h') or [],
                homeLogo=sports.get('homeLogo',''), awayLogo=sports.get('awayLogo',''),
                path=[s['spHome'] for s in snapshots.get('spf', [])], htKnown=known)
    if row.get('teamRanks'):
        meta['teamRanks'] = deepcopy(row['teamRanks'])
    if row.get('mid'):
        meta['fid500'] = str(row['mid'])
    panel = PANELS.get((row['league'], row['home'], row['away'], ko.isoformat(timespec='seconds')))
    if panel:
        meta.update(deepcopy(panel))
    if not settled and status == 'live' and 0 <= now - (row.get('liveAt') or 0) < 300000 and _score(row.get('score')):
        meta.update(liveScore=list(row['score']), liveStatus=row.get('liveClock') or '比赛中')
    elif not settled and status in ('paused', 'cancelled'):
        meta['liveStatus'] = row.get('liveClock') or ('取消' if status == 'cancelled' else '暂停')
        if meta['liveStatus'] in ('取消', '已取消', '作废', '无效'):
            meta['voided'] = True
    analysis = _analysis(row, quoted)
    if analysis:
        meta['analysis'] = analysis
    # Never invent editorial content or publish a historical replay as a lock.
    history = [item for item in row.get('predictionHistory', [])
               if item.get('basis') == 'locked' and 0 < (item.get('sourceAt') or 0)
               <= (item.get('at') or 0) <= now and item['at'] < reference.cutoff(row)]
    if history:
        meta['predictionHistory'] = history
        if settled:
            recommendation = _recommendation(history)
            if recommendation:
                meta['recommendation'] = recommendation
    return dict(isDemo=False, id=mid, day=day, seq=int(row['no'][-3:]), matchDate=row['day'],
                no=row['no'], ko=ko.strftime('%m-%d %H:%M'), koIso=ko.isoformat(timespec='seconds'),
                home=CLUBS.get(row['home'], f'EXT_{mid}_H'), away=CLUBS.get(row['away'], f'EXT_{mid}_A'),
                homeName=row['home'], awayName=row['away'], league=row['league'], stage='竞彩赛前',
                hcap=row.get('hcap'), ft=ft if settled else [0, 0], ht=ht if known else [0, 0],
                htKnown=known, odds=odds, model=_model(row, odds, quoted), spSnapshots=snapshots,
                meta=meta, gossip=None, resultCalibrated=settled, llmGenerated=False, settled=settled)


def payload(data, revision=None, *, now=None):
    """Return the match portion shared by bootstrap and the calendar endpoint."""
    if now is None:
        now = int(time.time() * 1000)
    raw = data['fixtures']
    games = raw['matches']
    ids = _ids(games)
    days = _calendar(games, now)
    day_index = {d['date']: i for i, d in enumerate(days)}
    matches = [_match(m, ids[str(m['id'])], day_index[m['day']], now) for m in games]
    results = {str(m['id']): dict(ft=m['ft'], ht=m['ht'] if m['htKnown'] else None)
               for m in matches if m['settled']}
    providers = raw.get('providers') or {}
    failed = (providers.get('offers', {}).get('status') == 'failed' or
              any('赛程更新失败' in item for item in raw.get('warnings', [])))
    feed = dict(revision=str(revision if revision is not None else raw.get('checked') or raw.get('captured') or 0),
                capturedAt=raw.get('captured'), interval=1, failed=failed)
    scores = [providers.get(k, {}) for k in ('cn_scores', 'live_scores')]
    if any(v.get('status') in ('failed','partial') for v in scores):
        feed.update(scoreFailed=True, scoredAt=max((v.get('lastSuccess') or 0 for v in scores), default=0) or None)
    return dict(matches=matches, days=days, feed=feed, results=results)


def article(match, kind):
    """Only verified pre-match observations have archived reports."""
    if not match:
        return dict(ok=False, msg='未找到比赛')
    if kind != 'history':
        return dict(ok=False, msg='暂无已发布的深度解读。')
    reports = []
    for record in reversed(match['meta'].get('predictionHistory', [])):
        probs = record.get('probs')
        if not probs or len(probs) != 3:
            continue
        text = ' · '.join(f'{key} {prob:.1%}' for key, prob in zip(('主胜','平局','客胜'), probs))
        reports.append(dict(at=record['at'], direction=record.get('pick'), spf=record.get('sp'),
                            cards=[dict(key='model', catTitle=record.get('engineName') or '赛前研判',
                                        fullParagraphs=[text])]))
    return dict(ok=True, reports=reports)


def bias(match, play='spf'):
    # No measured transaction shares. The native client computes its own
    # implied probability chart when no commercial bias feed is present.
    return dict(ok=bool(match and play in ('spf', 'rq')), bias=None)


def intel(match):
    # Local formations are already supplied through meta.sports. They are
    # not independent editorial reports.
    return dict(ok=bool(match), intel=match.get('liveIntel') if match else None)
