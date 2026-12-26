"""Translate one Sporttery calculator row to V007's mixed-market event form.

The caller establishes a unique match before passing a 500.com fallback. Never
reuse a 500 fixture ID as an official match ID, or a quote as a sale flag.
"""
from copy import deepcopy
from datetime import date, datetime, timedelta, timezone
import math
import re

import fixture_ranks
from reference import CRS


BJ = timezone(timedelta(hours=8))
WEEK = '一二三四五六日'


def _score_key(label):
    if ':' in label:
        home, away = label.split(':')
        return f's{int(home):02d}s{int(away):02d}'
    return 's1s' + {'胜': 'h', '平': 'd', '负': 'a'}[label[0]]


# Maintain the client order independently of the JSON object key order.
PLAYS = {
    'spf': ('had', ('h', 'd', 'a')),
    'rq': ('hhad', ('h', 'd', 'a')),
    'ttg': ('ttg', tuple('s' + str(i) for i in range(8))),
    'crs': ('crs', tuple(_score_key(label) for label in CRS)),
    'hafu': ('hafu', ('hh', 'hd', 'ha', 'dh', 'dd', 'da', 'ah', 'ad', 'aa')),
}


def _text(value):
    return str(value).strip() if type(value) in (str, int) else ''


def _first(*values):
    return next((v for v in map(_text, values) if v), '')


def _identity(item, backup):
    match_id = _text(item.get('matchId'))
    if not re.fullmatch(r'[1-9][0-9]*', match_id):
        return None
    number = _first(item.get('matchNumStr'), backup.get('no')).replace('星期', '周', 1)
    if not re.fullmatch(r'周[一二三四五六日][0-9]{3}', number):
        return None
    match_day = _first(item.get('matchDate'), backup.get('date'))
    hour = _first(item.get('matchTime'), backup.get('time'))
    if not re.fullmatch(r'\d\d:\d\d(?::00)?', hour):
        return None
    try:
        kickoff = datetime.fromisoformat(match_day + 'T' + hour).replace(tzinfo=BJ)
        business = _first(item.get('businessDate'), backup.get('day'))
        if not business:
            # The official number can refer to the preceding Beijing date.
            options = (kickoff.date(), kickoff.date() - timedelta(days=1))
            business = next(d.isoformat() for d in options if WEEK[d.weekday()] == number[1])
        day = date.fromisoformat(business)
    except (ValueError, StopIteration, OverflowError):
        return None
    if WEEK[day.weekday()] != number[1] or (kickoff.date() - day).days not in (0, 1):
        return None
    # A confirmed 500 match keeps the same local fixture identity (including
    # abbreviations). Changing these names resets the V007 forecast archive.
    values = {}
    for side in ('home', 'away'):
        values[side] = _first(backup.get(side), item.get(side+'TeamAbbName'),
                              item.get(side+'TeamName'), item.get(side+'TeamAllName'))
    if not all(values.values()) or values['home'] == values['away']:
        return None
    league = _first(backup.get('league'), item.get('leagueAbbName'),
                    item.get('leagueName'), item.get('leagueAllName'))
    if not league:
        return None
    return dict(mid=_text(backup.get('mid')), sportteryId=match_id, no=number,
                day=business, date=match_day, time=hour[:5], league=league, **values), kickoff


def _timestamp(value):
    if not isinstance(value, str) or not re.match(r'^\d{4}-\d\d-\d\d[T ]\d\d:\d\d', value.strip()):
        return None
    try:
        stamp = datetime.fromisoformat(value.strip().replace('Z', '+00:00'))
        return stamp.astimezone(BJ) if stamp.tzinfo else stamp.replace(tzinfo=BJ)
    except (ValueError, OverflowError):
        return None


def _line(value):
    if type(value) not in (str, int, float) or not re.fullmatch(r'[+-]?\d{1,2}(?:\.0+)?', str(value).strip()):
        return None
    line = int(float(value))
    return line if line else None


def _flag(value):
    if isinstance(value, bool):
        return value
    return {'0': False, 'false': False, '1': True, 'true': True}.get(_text(value).lower())


def _permission(blocks, fields, fallback):
    # Explicit prohibitions are binding, including when another flag disagrees.
    states = [_flag(block.get(k)) for block in blocks for k in fields]
    if False in states:
        return False
    if True in states:
        return True
    return _flag(fallback) is True


def _price(value):
    if type(value) not in (int, float, str):
        return None
    try:
        price = float(value)
    except (OverflowError, ValueError):
        return None
    return price if math.isfinite(price) and 1 < price < 100000 else None


def _prices(block, keys, alternative):
    if not isinstance(alternative, (list, tuple)) or len(alternative) != len(keys):
        alternative = [None] * len(keys)
    sources = set()
    prices = []
    for index, key in enumerate(keys):
        value = block.get(key)
        if key.startswith('s1s') and value in (None, ''):
            value = block.get('s-1s' + key[-1])
        price = _price(value)
        if price is not None:
            sources.add(fixture_ranks.OFFICIAL)
        else:
            price = _price(alternative[index])
            if price is None:
                return None, None
            sources.add(fixture_ranks.OFFERS)
        prices.append(price)
    return prices, '+'.join(sorted(sources, reverse=True))


def _sale(item, backup, kickoff, cutoff, now):
    match = _text(item.get('matchStatus')).lower()
    sale = _text(item.get('sellStatus')).lower()
    cancelled = ('取消', '已取消', '作废', '无效', 'cancel', 'canceled', 'cancelled', 'void', 'refund')
    if match in cancelled or sale in cancelled:
        return 'closed', 'cancelled'
    if now >= kickoff or (cutoff is not None and now >= cutoff):
        return 'closed', None
    if match in ('完赛', '已完赛', '比赛中', '上半场', '中场', '中场休息', '下半场',
                 'finished', 'closed', 'close', 'live', 'playing', 'ended'):
        return 'closed', None
    if sale in ('2', '已停售', '停售', 'closed', 'close', 'stopped', 'stop'):
        return 'closed', None
    if match in ('延期', '暂停', 'postponed', 'suspended', 'paused') or sale in (
            '暂停销售', '暂停', 'paused', 'suspended', 'pause'):
        return 'paused', None
    if sale in ('0', '待开售', '未开售', 'pending', 'presale') or match in (
            '待开售', '未开售', 'pending', 'presale'):
        return 'pending', None
    if sale in ('1', '开售中', '销售中', '恢复销售', '在售', 'open', 'selling'):
        return 'open', None
    if not sale:
        state = backup.get('saleStatus')
        if state in ('closed', 'pending', 'paused', 'off_hours'):
            return state, None
        if backup.get('selling') is True and state in (None, 'open'):
            return 'open', None
    # matchStatus=Selling alone can coexist with sellStatus=2.
    return 'unknown', None


def event(item, fallback, now):
    """Decode a real calculator row, including closed fixtures without any backup."""
    if not isinstance(item, dict) or not isinstance(now, datetime) or now.tzinfo is None:
        return None
    backup = fallback if isinstance(fallback, dict) else {}
    identity = _identity(item, backup)
    if identity is None:
        return None
    out, kickoff = identity
    now = now.astimezone(BJ)
    raw_end = item.get('sellEndTime')
    cutoff = _timestamp(backup.get('saleEnd') if raw_end in (None, '') else raw_end)
    status, live_status = _sale(item, backup, kickoff, cutoff, now)
    pools = item.get('poolList')
    if not isinstance(pools, list):
        pools = []
    prices, single, passes, quote_sources = {}, {}, {}, {}
    backup_line = _line(backup.get('hcap'))
    hcap = backup_line
    for play, (name, keys) in PLAYS.items():
        block = item.get(name)
        if not isinstance(block, dict):
            block = {}
        blocks = [block] + [p for p in pools if isinstance(p, dict) and
                            _text(p.get('poolCode')).lower() == name]
        single[play] = _permission(blocks, ('single', 'dg', 'bettingSingle'),
                                   (backup.get('single') or {}).get(play))
        passes[play] = _permission(blocks, ('gg', 'allUp', 'bettingAllup', 'bettingAllUp'),
                                   (backup.get('passPlays') or {}).get(play))
        for info in blocks:
            pool_status = _text(info.get('poolStatus')).lower()
            if pool_status in ('close', 'closed', 'paused', 'pause', 'pending', 'suspended',
                               'cancelled', 'canceled', 'refund', 'payout', '暂停', '停售', '未开售'):
                single[play] = passes[play] = False
        alt = (backup.get('prices') or {}).get(play)
        if (backup.get('quoted') or {}).get(play) is False:
            alt = None
        if play == 'rq':
            line = block.get('goalLine')
            if line in (None, ''):
                line = block.get('goalLineValue')
            if line not in (None, ''):
                hcap = _line(line)
            if hcap is None:
                continue
            if hcap != backup_line:
                alt = None
        values, origin = _prices(block, keys, alt)
        if values is not None:
            prices[play], quote_sources[play] = values, origin
    # Only a real, explicit cutoff and a permitted quoted play enable sales.
    if status == 'open' and (cutoff is None or not any(single[p] or passes[p] for p in prices)):
        status = 'unknown'
    out.update(hcap=hcap or 0, prices=prices, odds=prices.get('spf'), single=single,
               passPlays=passes, quoted={play: play in prices for play in PLAYS},
               selling=status == 'open', saleStatus=status,
               saleEnd=cutoff.isoformat() if cutoff else None,
               source=fixture_ranks.OFFICIAL, quoteSources=quote_sources)
    if live_status:
        out.update(liveStatus=live_status, liveClock='取消', scoreSource=fixture_ranks.OFFICIAL,
                   liveAt=int(now.timestamp()*1000), score=None)
    if backup.get('teamRanks'):
        out['teamRanks'] = deepcopy(backup['teamRanks'])
    fixture_ranks.merge(out, {side: item.get(side+'Rank') for side in ('home', 'away')},
                        fixture_ranks.OFFICIAL, int(now.timestamp()*1000))
    return out
