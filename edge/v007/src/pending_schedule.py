"""Add unquoted fixtures from the public 500 numbered football scoreboard."""
from collections import Counter
from datetime import date, datetime, timedelta
import re

import cn_scores
import fixture_ranks


def _pending(table, attrs, cells, values, now):
    if (attrs.get('data-sell-status') != '0' or attrs.get('status') != '0'
            or len(cells) < 9 or not re.fullmatch(r'[1-9][0-9]{0,15}', attrs.get('fid', ''))):
        return None
    fid = attrs['fid']
    note = table.notes.get(attrs.get('id'), '') + ' ' + table.notes.get(fid, '')
    state = cn_scores._read_score(attrs, cells, values, note)
    if not state or state[0] != 'scheduled':
        return None
    # The page selector is today's date. Each row has its own lottery date.
    try:
        day = date.fromisoformat(attrs.get('data-match-expect', ''))
        if not re.fullmatch('周' + cn_scores.WEEK[day.weekday()] + r'[0-9]{3}', cells[0]):
            return None
        if not re.fullmatch(r'[0-9]{2}-[0-9]{2} [0-9]{2}:[0-9]{2}', cells[3]):
            return None
        actual = day if cells[3][:5] == day.isoformat()[5:] else day + timedelta(days=1)
        if actual.isoformat()[5:] != cells[3][:5]:
            return None
        kickoff = datetime.fromisoformat(actual.isoformat()+'T'+cells[3][6:]).replace(tzinfo=cn_scores.BJ)
        if not now < kickoff <= now+timedelta(days=21):
            return None
        league, home, away = (v.strip() for v in attrs.get('gy', '').split(','))
    except (ValueError, TypeError, OverflowError):
        return None
    if home == away or any(not name or len(name)>80 or '\ufffd' in name for name in (league,home,away)):
        return None
    # Never use an Asian handicap, an implied price or a guessed sales deadline.
    row = dict(id='j'+fid, mid=fid, day=day.isoformat(), no=cells[0],
               date=actual.isoformat(), time=cells[3][6:], league=cn_scores._aliases.get(league,league),
               home=home, away=away, source=fixture_ranks.SCORES, selling=False, saleStatus='pending',
               saleEnd=None, hcap=None, prices={}, odds=None, quoted={}, single={}, passPlays={},
               snapshots={}, sports={}, h2h=[], hg=None, ag=None, ht=None)
    ranks = {}
    for side,cell in (('home',cells[5]),('away',cells[7])):
        labels = re.findall(r'\[([A-Za-z\u4e00-\u9fff]*[0-9]{1,3})\]',cell)
        if len(labels)==1:
            ranks[side]=labels[0]
    fixture_ranks.merge(row,ranks,fixture_ranks.SCORES,int(now.timestamp()*1000))
    return row


def supplement(rows, raw, now):
    """Append missing games without disturbing real offers, results or public IDs."""
    table = cn_scores._ScoreTable()
    encoding = 'utf-8' if re.search(br'charset=["\']?utf-8', raw[:1024], re.I) else 'gb18030'
    text = raw.decode(encoding,errors='replace')
    table.feed(text)
    table.close()
    if not table.rows and not (table.days and cn_scores._confirmed_empty_day(text, table.days[0], [])):
        raise ValueError('竞彩比分表未返回有效赛程')
    now = now.astimezone(cn_scores.BJ)
    slots = Counter((a.get('data-match-expect'),c[0]) for a,c,_ in table.rows if c)
    fids = Counter(a.get('fid') for a,_,_ in table.rows)
    existing = {(m['day'],m['no']):m for m in rows}
    known = {str(m.get(k)) for m in rows for k in ('mid','linked500') if m.get(k)}
    ids = {str(m['id']) for m in rows}
    extra = []
    matched = 0
    for attrs, cells, scores in table.rows:
        game = _pending(table,attrs,cells,scores,now)
        if not game:
            continue
        key = game['day'],game['no']
        fid = game['mid']
        if slots[key]!=1 or fids[fid]!=1:
            continue
        old = existing.get(key)
        if old:
            if (old.get('saleStatus')=='pending' and old.get('mid')==fid
                    and all(old.get(k)==game[k] for k in ('date','time','home','away'))):
                matched += 1
            continue
        if fid in known or game['id'] in ids:
            continue
        extra.append(game)
        matched += 1
    rows.extend(extra)
    return matched
