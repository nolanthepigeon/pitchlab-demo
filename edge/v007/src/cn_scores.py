"""从 500 的公开竞彩比分表读取一个比赛日。仅下载 HTML，不执行站点脚本。"""
import re
import time
from datetime import date, datetime, timedelta, timezone
from html.parser import HTMLParser
from http.client import HTTPException
from urllib.request import Request, urlopen

import fixture_ranks

URL = 'https://live.500star.com/'
LIMIT = 2_000_000
WEEK = '一二三四五六日'
BJ = timezone(timedelta(hours=8))
_retried = {}
_aliases = {'美职足': '美职联', '日职联': '日职', '澳职': '澳超'}


class _ScoreTable(HTMLParser):
    def __init__(self):
        super().__init__()
        self.days, self.selected = [], None
        self.rows, self.notes = [], {}
        self.select = False
        self.row = self.cell = self.anchor = None

    def handle_starttag(self, tag, attrs):
        attr = dict(attrs)
        if tag == 'select':
            self.select = attr.get('id') == 'sel_expect'
        elif tag == 'option' and self.select:
            value = attr.get('value', '')
            if re.fullmatch(r'\d{4}-\d{2}-\d{2}', value):
                self.days.append(value)
                if 'selected' in attr:
                    self.selected = value
        elif tag == 'tr':
            self.row = self.cell = self.anchor = None
            if 'gy' in attr or 'parentid' in attr:
                self.row = dict(attrs=attr, cells=[], scores={})
        elif self.row is not None:
            if tag == 'td':
                self.cell = []
                self.row['cells'].append(self.cell)
            elif tag == 'a' and len(self.row['cells']) == 7:
                for name in (attr.get('class') or '').split():
                    if name in ('clt1', 'clt3'):
                        self.anchor = name
                        self.row['scores'][name] = []

    def handle_data(self, data):
        if self.cell is not None:
            self.cell.append(data)
        if self.row and self.anchor:
            self.row['scores'][self.anchor].append(data)

    def handle_endtag(self, tag):
        if tag == 'select':
            self.select = False
        elif tag == 'a':
            self.anchor = None
        elif tag == 'td':
            self.anchor = self.cell = None
        elif tag == 'tr' and self.row:
            attrs = self.row['attrs']
            cells = [''.join(c).strip() for c in self.row['cells']]
            if attrs.get('parentid'):
                key = attrs['parentid']
                self.notes[key] = self.notes.get(key, '') + ' ' + ''.join(cells)
            else:
                scores = [''.join(self.row['scores'].get(k, ())).strip()
                          for k in ('clt1', 'clt3')]
                self.rows.append((attrs, cells, scores))
            self.row = self.cell = self.anchor = None


def _read_score(attrs, cells, values, note):
    status, clock = attrs.get('status'), cells[4]
    halted = re.search(r'延期|取消|腰斩|中断|推迟|暂停|待定|判罚获胜|判胜|判负|弃权|无效|作废', clock + note)
    if halted:
        return 'paused', halted.group(), None, None
    if status == '0' and clock in ('', '未', '未开始'):
        return 'scheduled', '', None, None

    # 额外赛段只接受来源明确标出的 90 分钟结果。
    if status == '4' and clock in ('完', '完场'):
        state, label = 'finished', '完场'
    elif status in ('1', '2', '3') and not re.search(r'加时|点球|120分钟', note + clock):
        state, label = 'live', {'1': '上半场', '2': '中场', '3': '下半场'}[status]
    else:
        return None
    periods = set(re.findall(r'(?:90\s*分钟|常规时间)\s*[:：]?\s*[\[【（(]?\s*(\d{1,2})\s*[-:：]\s*(\d{1,2})(?!\d)', note))
    if len(periods) == 1 and state == 'finished':
        score = list(map(int, periods.pop()))
    elif re.search(r'加时|点球|常规时间|(?:90|120)\s*分钟|\b(?:AET|PEN)\b', note + clock, re.I):
        return None
    elif all(re.fullmatch(r'\d{1,2}', v) for v in values):
        score = list(map(int, values))
    else:
        return None

    ht = None
    parsed = re.fullmatch(r'(\d{1,2})\s*[-:：]\s*(\d{1,2})', cells[8])
    if status == '2':
        ht = score[:]
    elif status in ('3', '4') and parsed:
        ht = list(map(int, parsed.groups()))
        if any(h > s for h, s in zip(ht, score)):
            return None
    return state, label, score, ht


def _confirmed_empty_day(text, day, games):
    """Recognize a fully loaded, structurally valid but empty scoreboard."""
    if not day or any(game.get('day') == day for game in games):
        # A missing row for any locally known fixture is not an empty day.
        return False
    main = re.search(r'<table\b[^>]*\bid="table_match"[^>]*>(.*?)</table>',
                     text, re.I | re.S)
    if not main:
        return False
    return (bool(re.search(r'<thead\b[^>]*>.*?</thead>\s*<tbody\b[^>]*>\s*</tbody>',
                           main[1], re.I | re.S))
            and bool(re.search(r'window\.live_pcjczq_loaded\s*=\s*true\s*;', text))
            and bool(re.search(r'window\.live_pcjczq_expect\s*=\s*"'+re.escape(day)+r'"\s*;', text)))


def parse_scores(raw, games, stamp, expected_day=None, *, matched=None):
    table = _ScoreTable()
    enc = 'utf-8' if re.search(br'charset=["\']?utf-8', raw[:1024], re.I) else 'gb18030'
    text = raw.decode(enc, errors='replace')
    table.feed(text)
    table.close()
    day = table.selected or (table.days[0] if len(table.days) == 1 else None)
    if day is None:
        raise ValueError('500 比分页未返回明确的竞彩日期或比赛表')
    if expected_day is not None and day != expected_day:
        raise ValueError('500 返回的竞彩日期不匹配')
    if not table.rows:
        if _confirmed_empty_day(text, day, games):
            return [dict(game) for game in games]
        raise ValueError('500 比分页未返回明确的竞彩日期或比赛表')
    start = date.fromisoformat(day)
    index = {}
    for attrs, cells, values in table.rows:
        teams = attrs.get('gy', '').split(',')
        if len(cells) < 9 or len(teams) != 3 or not all(teams):
            continue
        if not re.fullmatch('周' + WEEK[start.weekday()] + r'\d{3}', cells[0]):
            continue
        if not re.fullmatch(r'\d+', attrs.get('fid', '')):
            continue
        note = table.notes.get(attrs.get('id'), '') + ' ' + table.notes.get(attrs['fid'], '')
        result = _read_score(attrs, cells, values, note)
        if result:
            ranks = {}
            # Five and seven are the documented home and away team cells.
            # Restrict to bracketed source labels, never infer from team order.
            for side, cell in (('home', cells[5]), ('away', cells[7])):
                labels = re.findall(r'\[([A-Za-z\u4e00-\u9fff]*\d{1,3})\]', cell)
                if len(labels) == 1:
                    ranks[side] = labels[0]
            teams[0] = _aliases.get(teams[0], teams[0])
            key = (cells[0], *teams)
            value = (attrs['fid'], cells[3], result, ranks)
            # Ambiguous repeated rows may be a stale copy. Do not pick the last one.
            index[key] = value if key not in index or index[key] == value else None
    out = [dict(g) for g in games]
    for index_in_games, game in enumerate(out):
        league = game.get('league')
        key = game.get('no'), _aliases.get(league, league), game.get('home'), game.get('away')
        if game.get('day') != day or not index.get(key):
            continue
        fid, kickoff, (state, label, score, ht), ranks = index[key]
        if (game.get('mid') or game.get('linked500')) not in (None, '', fid):
            continue
        if game.get('date') not in (day, (start + timedelta(days=1)).isoformat()):
            continue
        if kickoff != game['date'][5:] + ' ' + (game.get('time') or '')[:5]:
            continue
        if game.get('scoreSource') == fixture_ranks.OFFICIAL and game.get('liveStatus') == 'cancelled':
            continue
        if game.get('hg') is not None or game.get('ag') is not None:
            if state != 'finished' or [game.get('hg'), game.get('ag')] != score:
                continue
            if ht is not None and game.get('ht') is not None and game['ht'] != ht:
                continue
        elif state == 'scheduled' and game.get('liveStatus') in ('live', 'paused'):
            continue
        fixture_ranks.merge(game, ranks, fixture_ranks.SCORES, stamp)
        if game.get('scoreSource') == fixture_ranks.OFFICIAL and game.get('hg') is not None:
            # Keep provenance of an already verified official final result.
            if ht is not None and game.get('ht') is None:
                game['ht'] = ht
            if matched is not None:
                matched.add(index_in_games)
            continue
        game['linked500' if game.get('sportteryId') and not game.get('mid') else 'mid'] = fid
        game.update(liveStatus=state, score=score, liveClock=label,
                    scoreSource='500比分', liveAt=stamp)
        if state != 'scheduled':
            game['selling'] = False
        if ht is not None:
            game['ht'] = ht
        elif state == 'finished' and game.get('ht') and any(h > s for h, s in zip(game['ht'], score)):
            game['ht'] = None
        if state == 'finished':
            game['hg'], game['ag'] = score
        if matched is not None:
            matched.add(index_in_games)
    return out


def _page(day=None):
    url = URL if day is None else URL + '?e=' + day
    req = Request(url, headers={'User-Agent': 'WenyinLocal/1.0', 'Accept': 'text/html'})
    with urlopen(req, timeout=6) as response:
        raw = response.read(LIMIT + 1)
    if len(raw) > LIMIT:
        raise ValueError('500 比分页超过读取上限')
    return raw


def fetch_scores(games, *, stats=None):
    """当前比赛日加至多一个未完成的旧比赛日。旧日按半小时重试。"""
    if stats is None:
        stats = {}
    stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
    if not games:
        return []
    matched = set()
    stats['attempted'] += 1
    stamp = int(time.time() * 1000)
    current_error = None
    try:
        rows = parse_scores(_page(), games, stamp, matched=matched)
        stats.update(succeeded=1, matched=len(matched))
    except (HTTPException, OSError, ValueError) as exc:
        # An empty or unreachable current page does not prevent a dated
        # archive from supplying results for a previous lottery day.
        current_error = exc
        rows = [dict(game) for game in games]
    now = datetime.now(BJ)
    days, rank_days = set(), set()
    for index, row in enumerate(rows):
        if index in matched:
            continue
        need_score = row.get('hg') is None and row.get('ag') is None and row.get('liveStatus') != 'cancelled'
        need_rank = any(not (row.get('teamRanks', {}).get(side) or {}).get('label')
                        and not (row.get('sports', {}).get(side+'Standing') or {}).get('rank')
                        for side in ('home','away'))
        if not need_score and not need_rank:
            continue
        try:
            day = date.fromisoformat(row['day'])
            ko = datetime.strptime(row['date'] + ' ' + row['time'], '%Y-%m-%d %H:%M').replace(tzinfo=BJ)
        except (KeyError, TypeError, ValueError):
            continue
        if day < now.date() and ko < now - timedelta(hours=3):
            (days if need_score else rank_days).add(day.isoformat())
    for d in list(_retried):
        if stamp - _retried[d] >= 30 * 60_000:
            del _retried[d]
    pending = days.difference(_retried) or rank_days.difference(_retried)
    if pending:
        day = max(pending)
        _retried[day] = stamp
        stats['attempted'] += 1
        try:
            rows = parse_scores(_page(day), rows, int(time.time() * 1000), expected_day=day, matched=matched)
            stats['succeeded'] += 1
            stats['matched'] = len(matched)
        except (HTTPException, OSError, ValueError):
            # A missing archive should not discard current-day results.
            pass
    if current_error is not None and not stats['succeeded']:
        raise current_error
    return rows
