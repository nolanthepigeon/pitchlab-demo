"""Incremental, no-key ESPN calendar for the five top European leagues.

This separate results file supplements forecasts. It does not alter the
OpenFootball evaluation sample. Only regular-time, completed games are kept.
"""
import json
import os
import re
import tempfile
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timedelta, timezone
from pathlib import Path
from urllib.request import Request, urlopen

from sources import CN, LEAGUES, NAMES, _key, _ordered

DATA = Path(__file__).resolve().parent / 'data' / 'recent.json'
ROOT = 'https://site.api.espn.com/apis/site/v2/sports/soccer'
CODES = {'en': 'eng.1', 'it': 'ita.1', 'es': 'esp.1', 'de': 'ger.1', 'fr': 'fra.1'}
ALIASES = {('es', '90'): '拉科鲁尼亚', ('de', '127'): '汉堡', ('de', '122'): '科隆'}


def read_local():
    return json.loads(DATA.read_bytes()) if DATA.exists() else []


def refresh_due():
    """One calendar sync after 08:00 Beijing time. The caller throttles retries."""
    if not DATA.is_file():
        return True
    previous = datetime.fromtimestamp(DATA.stat().st_mtime, timezone.utc)
    return previous.date() < datetime.now(timezone.utc).date()


def save_recent(rows):
    if not rows:
        raise ValueError('近期赛果为空，保留原有数据')
    DATA.parent.mkdir(exist_ok=True, parents=True)
    buf = json.dumps(rows, ensure_ascii=False, separators=(',', ':'), allow_nan=False).encode('utf-8')
    with tempfile.NamedTemporaryFile(dir=DATA.parent, delete=False) as f:
        tmp = Path(f.name)
        f.write(buf)
    try:
        os.replace(tmp, DATA)
    finally:
        tmp.unlink(missing_ok=True)


def _name(code, item):
    team = item['team']
    for key in ('displayName', 'shortDisplayName', 'name'):
        label = NAMES.get(_key(team.get(key) or ''))
        if label:
            return label
    return ALIASES.get((code, str(item['id'])), team.get('displayName'))


def parse(events, code, now=None):
    from live_scores import _halftime
    now = now or datetime.now(CN)
    rows = []
    for event in events:
        state = event['status']['type']
        if not (state.get('name') == 'STATUS_FULL_TIME' and state.get('state') == 'post'
                and state.get('completed') is True):
            continue
        kickoff = datetime.fromisoformat(event['date'].replace('Z', '+00:00')).astimezone(CN)
        if kickoff >= now or not str(event.get('id', '')).isdigit():
            continue
        comp = event['competitions'][0]
        team = {item['homeAway']: item for item in comp['competitors']}
        home, away = (_name(code, team[side]) for side in ('home', 'away'))
        scores = [str(team[side].get('score', '')) for side in ('home', 'away')]
        if (not home or not away or home == away or
                not all(re.fullmatch(r'\d{1,2}', n) for n in scores)):
            continue
        totals = list(map(int, scores))
        ids = [str(team[side]['id']) for side in ('home', 'away')]
        ht = _halftime(comp, ids, totals) or [None, None]
        year = kickoff.year - int(kickoff.month < 7)
        rows.append(dict(id='espn-' + str(event['id']), league=LEAGUES[code][0],
                         date=kickoff.date().isoformat(), time=kickoff.strftime('%H:%M'),
                         home=home, away=away, hg=totals[0], ag=totals[1], hhg=ht[0], hag=ht[1],
                         odds=None, source='ESPN', season=year, round=''))
    return rows


def _month(task):
    code, month = task
    url = f'{ROOT}/{CODES[code]}/scoreboard?dates={month}&limit=500'
    req = Request(url, headers={'Accept': 'application/json', 'User-Agent': 'WenyinLocal/1.0'})
    with urlopen(req, timeout=7) as response:
        buf = response.read(3_000_001)
    if len(buf) > 3_000_000:
        raise ValueError('ESPN 月历响应超过限制')
    data = json.loads(buf)
    if not isinstance(data.get('events'), list):
        raise ValueError('ESPN 未返回比赛列表')
    return parse(data['events'], code)


def _tasks(today, previous):
    # Most times this is one monthly query per league. Retain the preceding
    # UTC month at rollover so games that started before midnight can finish.
    cursor = today.replace(day=1)
    months = [cursor.strftime('%Y%m')]
    if previous is None:
        previous = today - timedelta(days=95)
    while len(months) < 3 and previous < cursor:
        cursor = (cursor - timedelta(days=1)).replace(day=1)
        months.append(cursor.strftime('%Y%m'))
    return [(code, month) for month in reversed(months) for code in CODES]


def fetch_recent():
    """Read at most three calendar months on cold start. No writes on failure."""
    by_id = {m['id']: m for m in read_local()}
    now = datetime.now(timezone.utc)
    previous = datetime.fromtimestamp(DATA.stat().st_mtime, timezone.utc).date() if by_id else None
    with ThreadPoolExecutor(max_workers=3) as pool:
        for records in pool.map(_month, _tasks(now.date(), previous)):
            for row in records:
                by_id[row['id']] = row
    return _ordered(by_id.values())


def supplement(history, recent_rows=None):
    """Return only matches missing from the original completed league corpus.

    In these domestic leagues the ordered teams meet only once per season.
    This also reconciles UTC and Beijing dates that differ by a day.
    """
    def key(row):
        season = row.get('season')
        if season is None:
            season = int(row['date'][:4]) - int(row['date'][5:7] < '07')
        return row['league'], season, row['home'], row['away']
    known = {key(m) for m in history if m.get('hg') is not None and m.get('ag') is not None}
    result = {}
    for row in (read_local() if recent_rows is None else recent_rows):
        marker = key(row)
        if row.get('hg') is not None and row.get('ag') is not None and marker not in known:
            result[marker] = row
    return _ordered(result.values())


if __name__ == '__main__':
    try:
        games = fetch_recent()
        save_recent(games)
        print('已保存近期赛果', len(games), '场，最新开球时间', games[-1]['date'], games[-1]['time'])
    except Exception as error:
        raise SystemExit('更新失败，保留原有近期赛果。' + str(error))
