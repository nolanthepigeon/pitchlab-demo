"""Public China Sports Lottery fixture/status/result source with 500 fallback.

The official and 500 vendor IDs are separate identifiers. Reconcile on both team
names, the numbered lottery session, date and (for offers) exact kickoff. Keep
all odds and their acquisition times in the original quote pipeline.
"""
from datetime import date, datetime, timedelta, timezone
import json
import re
import time
from urllib.parse import urlencode
from urllib.request import Request, urlopen

from aliases import ALIASES
import fixture_ranks

ROOT = 'https://webapi.sporttery.cn/gateway/uniform/football/'
CALCULATOR = 'getMatchCalculatorV1.qry'
RESULT = 'getUniformMatchResultV1.qry'
BJ = timezone(timedelta(hours=8))
RETRY = 15 * 60
_attempted = {}


def _query(method, **parameters):
    url = ROOT + method + '?' + urlencode(parameters)
    req = Request(url, headers={'User-Agent': 'WenyinLocal/1.0',
                                'Accept': 'application/json',
                                'Referer': 'https://www.sporttery.cn/'})
    with urlopen(req, timeout=5) as response:
        raw = response.read(3_000_001)
    if len(raw) > 3_000_000:
        raise ValueError('中国竞彩网响应过大')
    body = json.loads(raw)
    value = body.get('value')
    if body.get('success') is False or not isinstance(value, dict):
        raise ValueError('中国竞彩网响应异常')
    return value


def _offers():
    value = _query(CALCULATOR, channel='c')
    groups = value.get('matchInfoList')
    if not isinstance(groups, list):
        raise ValueError('中国竞彩网赛程格式变化')
    return [item for group in groups for item in group['subMatchList']]


def _results(day):
    return _query(RESULT, matchBeginDate=day, matchEndDate=day, leagueId='',
                  pageSize=50, pageNo=1, isFix=0, matchPage=1, pcOrWap=1)['matchResult']


def _name(name):
    if not isinstance(name, str):
        return ''
    name = ''.join(name.split())
    return ALIASES.get(name, name)


def _teams_equal(row, item):
    for side in ('home', 'away'):
        local = _name(row.get(side))
        public = {_name(item.get(key)) for key in (side+'Team', 'all'+side.title()+'Team',
                                                   side+'TeamAbbName', side+'TeamAllName', side+'TeamName')}
        if not local or local not in public:
            return False
    return True


def _identity(row, item, *, offer):
    if row.get('no') != item.get('matchNumStr') or not _teams_equal(row, item):
        return False
    identity = str(item.get('matchId') or '')
    if not identity.isdigit() or (row.get('sportteryId') and str(row['sportteryId']) != identity):
        return False
    if offer:
        return (row.get('day') == item.get('businessDate')
                and row.get('date') == item.get('matchDate')
                and (row.get('time') or '')[:5] == str(item.get('matchTime') or '')[:5])
    # Result responses give the actual match date; the lottery code identifies
    # its numbered session, including a possible post-midnight kickoff.
    return row.get('date') == item.get('matchDate')


def _score(value):
    if not isinstance(value, str):
        return None
    match = re.fullmatch(r'(\d{1,2})\s*:\s*(\d{1,2})', value)
    return list(map(int, match.groups())) if match else None


def apply_offers(rows, offers, stamp):
    """Apply actual source ranks and verified fixture IDs; the existing quote checks
    still control sale eligibility. No implied or invented odds are added."""
    matched = set()
    for i, row in enumerate(rows):
        hits = [item for item in offers if _identity(row, item, offer=True)]
        if len(hits) != 1:
            continue
        item = hits[0]
        row['sportteryId'] = str(item['matchId'])
        fixture_ranks.merge(row, {side: item.get(side+'Rank') for side in ('home','away')},
                            fixture_ranks.OFFICIAL, stamp)
        matched.add(i)
    return matched


def apply_results(rows, results, stamp):
    """Only explicit official finals and exact fixture identities may be published."""
    if not isinstance(results, list):
        raise ValueError('中国竞彩网赛果格式变化')
    matched = set()
    for i, row in enumerate(rows):
        hits = [item for item in results if _identity(row,item,offer=False)]
        if len(hits) != 1:
            continue
        item = hits[0]
        state = str(item.get('matchResultStatus'))
        if item.get('poolStatus') == 'Refund' and item.get('sectionsNo999') == '无效场次':
            row.update(hg=None, ag=None, ht=None, score=None, selling=False,
                       saleStatus='closed', liveStatus='cancelled', liveClock='无效')
        elif state == '2':
            score = _score(item.get('sectionsNo999'))
            ht = _score(item.get('sectionsNo1'))
            if score is None or (ht is not None and any(a > b for a,b in zip(ht,score))):
                continue
            if ht is None and [row.get('hg'),row.get('ag')] == score:
                prior = row.get('ht')
                if isinstance(prior,list) and len(prior)==2 and all(type(v) is int and 0 <= v <= n for v,n in zip(prior,score)):
                    ht = prior
            row.update(hg=score[0], ag=score[1], ht=ht, score=score, selling=False,
                       saleStatus='closed', liveStatus='finished', liveClock='完场')
        elif state == '0' and item.get('sectionsNo999') == '取消':
            row.update(hg=None, ag=None, ht=None, score=None, selling=False,
                       saleStatus='closed', liveStatus='cancelled', liveClock='取消')
        elif item.get('poolStatus') == 'Close' and row.get('hg') is None:
            row.update(selling=False, saleStatus='closed', sportteryId=str(item['matchId']))
            matched.add(i)
            continue
        else:
            continue
        row.update(sportteryId=str(item['matchId']), scoreSource=fixture_ranks.OFFICIAL, liveAt=stamp)
        matched.add(i)
    return matched


def fetch(rows, *, stats=None):
    """Bounded, independent official requests, with retry cooldown on failure.

    Older missing scores are retried independently of current fixtures. Other
    public sources continue updating even when the official endpoint is blocked.
    """
    if stats is None:
        stats = {}
    stats.update(attempted=0, succeeded=0, matched=0, skipped=0)
    if not any(row.get('mid') or row.get('sportteryId') for row in rows):
        return rows
    now = datetime.now(BJ)
    stamp = int(now.timestamp()*1000)
    monotonic = time.monotonic()
    today = now.date().isoformat()
    matched = set()
    pending = {row['date'] for row in rows if isinstance(row.get('date'), str)
               and row['date'] < today and
               (row.get('hg') is None or row.get('scoreSource') != fixture_ranks.OFFICIAL)}
    days = [today]
    prior = sorted(d for d in pending if monotonic >= _attempted.get(d, 0))
    if prior:
        days.append(prior[-1])
    jobs = [('offers', _offers, apply_offers)]
    jobs.extend((day, lambda d=day: _results(d), apply_results) for day in days)
    for key, source, apply in jobs:
        if monotonic < _attempted.get(key, 0):
            continue
        stats['attempted'] += 1
        try:
            records = source()
            matched.update(apply(rows, records, stamp))
        except (OSError, KeyError, TypeError, ValueError):
            _attempted[key] = monotonic + RETRY
            continue
        stats['succeeded'] += 1
        # Current data can update each minute. Historical backfills are bounded.
        if key not in ('offers', today):
            _attempted[key] = monotonic + RETRY
    stats['matched'] = len(matched)
    return rows
