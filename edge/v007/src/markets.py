"""Wenyin Local | public football fixtures and SP changes from 500.com."""
import re
import json
from datetime import datetime, timezone, timedelta
from html import unescape
from urllib.request import Request,urlopen
from pathlib import Path
from copy import deepcopy
from forecast import captured
import timeline
import feed_state
import fixture_ranks

BJ = timezone(timedelta(hours=8))
URL = 'https://trade.500.com/jczq/?playid=312&g=2'
ORDER = {
    'nspf': ('spf','3 1 0'), 'spf': ('rq','3 1 0'),
    'bqc': ('hafu','3-3 3-1 3-0 1-3 1-1 1-0 0-3 0-1 0-0'),
    'jqs': ('ttg','0 1 2 3 4 5 6 7'),
    'bf': ('crs','1:0 2:0 2:1 3:0 3:1 3:2 4:0 4:1 4:2 5:0 5:1 5:2 胜其它 0:0 1:1 2:2 3:3 平其它 0:1 0:2 1:2 0:3 1:3 2:3 0:4 1:4 2:4 0:5 1:5 2:5 负其它')}
PATTERN = re.compile(r'<tr\b[^>]*\bdata-matchnum="[^"]+"[^>]*>',re.I)


def attrs(tag):
    return {k:unescape(v).strip() for k,v in re.findall(r'data-([a-z]+)="([^"]*)"',tag)}


def _ranks(block):
    ranks = {}
    for side, suffix in (('home', 'l'), ('away', 'r')):
        team = re.search(r'<span\b[^>]*class="team-' + suffix + r'"[^>]*>(.*?)</span>', block, re.S | re.I)
        if not team:
            continue
        rank = re.search(r'<i\b[^>]*title="[^"]*排名[^"]*"[^>]*>([^<]*)</i>', team[1], re.I)
        if rank:
            ranks[side] = unescape(rank[1])
    return ranks


def _explicit_empty(text, now):
    """Recognize a complete, current mixed-market page's explicit empty state."""
    if not re.search(r'<title>【竞彩足球混合】', text) or not re.search(r'</body>\s*</html>\s*$', text, re.I):
        return False
    day = re.search(r'<li\s+class="subnav-li subnav-on"\s*>\s*<a\s+href="\?playid=312&g=2&date=(\d{4}-\d{2}-\d{2})"',
                    unescape(text), re.I)
    if not day or day.group(1) != now.astimezone(BJ).date().isoformat():
        return False
    panel = re.search(r'<div\s+class="bet-main bet-main-dg"\s*>(.*?)<!--\s*bet-main end\s*-->', text, re.I | re.S)
    if not panel or not re.search(r'<table\s+id="betTbThead"(?=\s|>)', panel.group(1), re.I):
        return False
    if re.search(r'<tr\b[^>]*\bdata-matchnum\s*=', panel.group(1), re.I):
        # There are actual rows, but the normal decoder could not parse them.
        return False
    return bool(re.search(r'<div\s+class="nodata"\s*>\s*<span\s+class="nodata-pic"\s*>\s*</span>\s*'
                          r'<p\s+class="nodata-txt"\s*>\s*暂无赛事信息\s*</p>\s*</div>',
                          panel.group(1), re.I))


def parse(raw, now):
    text = raw.decode('utf-8' if b'charset="utf-8"' in raw[:500].lower() else 'gb18030',errors='replace')
    markers = list(PATTERN.finditer(text))
    if not markers and _explicit_empty(text, now):
        return []
    out = []
    for i, marker in enumerate(markers):
        item = attrs(marker.group())
        block = text[marker.end():markers[i+1].start() if i+1<len(markers) else len(text)]
        if not item['fixtureid'].isdigit() or not re.fullmatch('周[一二三四五六日][0-9]{3}',item['matchnum']):
            continue
        start = datetime.fromisoformat(item['matchdate']+'T'+item['matchtime']).replace(tzinfo=BJ)
        end = datetime.fromisoformat(item['buyendtime']).replace(tzinfo=BJ)
        if start < now-timedelta(days=1) or start > now+timedelta(days=21):
            continue
        day = datetime.fromisoformat(item['processdate']).date().isoformat()
        active = dict(a.split(':') for a in item['subactive'].split(',') if ':' in a)
        quotes = {}
        for tag in re.findall('<[^>]+data-sp="[^"]+"[^>]*>',block):
            a = attrs(tag)
            if re.fullmatch(r'\d+(?:\.\d+)?',a['sp']) and 1<float(a['sp'])<100000:
                quotes[a.get('type'),a.get('value')] = float(a['sp'])
        prices,single,passes = {},{},{}
        for src,(name,keys) in ORDER.items():
            values = [quotes.get((src,code)) for code in keys.split()]
            stem = {'bqc':'bq','jqs':'jq'}.get(src,src)
            single[name] = active.get(stem+'dg')=='1'
            passes[name] = active.get(stem+'gg')=='1'
            if all(values) and (single[name] or passes[name]):
                prices[name] = values
        selling = bool(prices) and item['isactive']=='1' and item['isend']=='0' and now<min(end,start)
        status = ('closed' if item['isend'] == '1' or now >= min(end, start)
                  else 'open' if selling
                  else 'pending' if item['isactive'] == '0' and not prices
                  else 'unknown')
        event = dict(mid=item['fixtureid'],day=day,date=item['matchdate'],time=item['matchtime'],
                        home=item['homesxname'],away=item['awaysxname'],no=item['matchnum'],league=item['simpleleague'],
                        hcap=int(item['rangqiu'] or 0),prices=prices,single=single,passPlays=passes,odds=prices.get('spf'),
                        selling=selling,saleStatus=status,saleEnd=end.isoformat(),source='500.com',
                     quoted={k:k in prices for k,_ in ORDER.values()})
        fixture_ranks.merge(event, _ranks(block), fixture_ranks.OFFERS, int(now.timestamp()*1000))
        out.append(event)
    if not out or not any(m['prices'] or m['saleStatus'] in ('pending', 'closed') for m in out) or len({m['mid'] for m in out})!=len(out):
        raise ValueError('源站未返回有效的在售列表')
    return out


def offers(now):
    with urlopen(Request(URL,headers={'User-Agent':'WenyinLocal/1.0'}),timeout=9) as r:
        raw=r.read(3_000_000)
    return parse(raw,now)


def merge(games, fresh, now):
    index = {(m['day'],m['no'],m['home'],m['away']):m for m in games}
    by_id = {m['mid']:m for m in games if m.get('mid')}
    ids = {m['id'] for m in games}
    logos = {(m['league'],m[side]):m['sports'][side+'Logo'] for m in games for side in ['home','away']
             if m.get('sports',{}).get(side+'Logo')}
    for m in games:
        m['selling']=False
    for event in fresh:
        m = by_id.get(event['mid'])
        if m and ((m['home'],m['away'])!=(event['home'],event['away']) or
                  abs((datetime.fromisoformat(m['date'])-datetime.fromisoformat(event['date'])).days)>14):
            m = None
        if not m:
            m=index.get((event['day'],event['no'],event['home'],event['away']))
        if m and (m['hg'] is not None or m.get('liveStatus') == 'cancelled'):
            continue
        if not m:
            uid = 'j'+event['mid'] if event.get('mid') else 's'+event['sportteryId']
            if uid in ids:
                uid += '-'+event['day']+'-'+str(len(ids))
            ids.add(uid)
            m = dict(id=uid,sports={},snapshots={},hg=None,ag=None,ht=None,h2h=[])
            for side in ['home','away']:
                logo = logos.get((event['league'],event[side]))
                if logo:
                    m['sports'][side+'Logo']=logo
            games.append(m)
        elif timeline.identity(m) != timeline.identity(dict(m, **event)):
            # A reused vendor identifier or reschedule must not inherit old publications.
            for field in ('m0Archive','locked', 'predictionHistory', 'predictionHistoryKey', 'preMatch', 'tracking',
                          'espnEventId', 'scoreSource', 'liveAt', 'liveStatus', 'score', 'liveClock', 'teamRanks', 'sportteryId', 'officialClosed', 'officialSaleBlock', 'linked500'):
                m.pop(field, None)
            m.update(snapshots={}, ht=None, sports={key: value for key, value in (m.get('sports') or {}).items()
                                                   if key in ('homeLogo', 'awayLogo', 'homeColor', 'awayColor')})
        if m.get('hcap')!=event['hcap']:
            m['snapshots'].pop('rq',None)
        for k in ['spf','rq']:
            current=event['prices'].get(k)
            changes=m['snapshots'].setdefault(k,[])
            if current and (not changes or current!=changes[-1]['sp']):
                changes.append(dict(at=int(now.timestamp()*1000),sp=current))
                changes[1:-96]=[]
        if (event.get('saleStatus') == 'pending' and
                event.get('officialSaleBlock', m.get('officialSaleBlock')) != 'pending' and
                any(m.get('snapshots', {}).values())):
            event = dict(event, saleStatus='paused')
        ranks = event.get('teamRanks') or {}
        # Missing rankings in a new list must not erase an already observed rank.
        m.update({key: value for key, value in event.items() if key != 'teamRanks'})
        for side, rank in ranks.items():
            fixture_ranks.merge(m, {side: rank['label']}, rank['source'], rank['at'])
    return games


def update(doc):
    now=datetime.now(BJ)
    stamp=int(now.timestamp()*1000)
    rows=deepcopy(doc['matches'])
    warnings=[]
    verified=False
    providers=doc.setdefault('providers',{})
    try:
        fresh=offers(now)
        now=datetime.now(BJ)
        stamp=int(now.timestamp()*1000)
        rows=merge(deepcopy(rows),fresh,now)
        providers['offers']=feed_state.observation(providers.get('offers'),attempted=1,succeeded=1,
                                                   matched=len(fresh),stamp=stamp)
        doc['captured']=stamp
        verified=True
    except Exception as exc:
        providers['offers']=feed_state.observation(providers.get('offers') or {'lastSuccess':doc.get('captured')},attempted=1)
        warnings.append('500.com 赛程更新失败')
        print('500.com:',type(exc).__name__, ' '.join(str(exc).split())[:160], flush=True)
    for m in rows:
        if m.get('saleEnd') and datetime.fromisoformat(m['saleEnd'])<=now:
            m['selling']=False
    for module,func,label in [('official_football','fetch','中国竞彩网'),('cn_scores','fetch_scores','国内比分'),('live_scores','fetch_live','ESPN 比分'),
                              ('lineups','fetch_lineups','ESPN 阵容'),('fixture_ranks','fetch_missing','ESPN 排名')]:
        stats={}
        try:
            source=__import__(module)
            changed=getattr(source,func)(deepcopy(rows),stats=stats)
            if not isinstance(changed,list) or [x['id'] for x in changed]!=[x['id'] for x in rows]:
                raise ValueError('赛事列表身份发生变化')
            rows=changed
        except Exception as exc:
            stats.update(attempted=max(1,stats.get('attempted',0)),succeeded=0,matched=0)
            print(module,type(exc).__name__,flush=True)
        item=feed_state.observation(providers.get(module),**stats)
        providers[module]=item
        if item['status']=='failed':
            warnings.append(label+'未更新')
        elif item['status']=='partial':
            warnings.append(label+'部分请求失败')
    finished=int(datetime.now(BJ).timestamp()*1000)
    for m in rows:
        if m.get('liveStatus')=='live' and finished - (m.get('liveAt') or 0) > 300_000:
            m['liveStatus']='paused'
            m['liveClock']='比分待核实'
            m['score']=None
        if m['hg'] is not None or m.get('liveStatus') in ['live','paused','cancelled']:
            m['selling']=False
        if m.get('saleEnd') and datetime.fromisoformat(m['saleEnd']).timestamp()*1000<=finished:
            m['selling']=False
        if verified and m.get('selling'):
            captured(m,stamp)
    doc.update(matches=rows,warnings=warnings,checked=finished)
    return doc
