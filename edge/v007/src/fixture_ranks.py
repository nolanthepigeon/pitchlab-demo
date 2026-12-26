"""Source-provided fixture rankings, recorded independently of prediction inputs."""
import re

OFFICIAL = '中国竞彩网'
OFFERS = '500.com'
SCORES = '500比分'


def label(value):
    if not isinstance(value, str):
        return None
    value = value.strip()
    if value.startswith('[') and value.endswith(']'):
        value = value[1:-1].strip()
    # A source may use a league/group prefix, for example [西甲16] or [West9].
    match = re.fullmatch(r'([A-Za-z\u4e00-\u9fff]{0,16})(\d{1,3})', value)
    if not match or not int(match[2]):
        return None
    return match[1] + str(int(match[2]))


def merge(row, ranks, source, at):
    current = dict(row.get('teamRanks') or {})
    for side, rank in ranks.items():
        if side not in ('home', 'away'):
            continue
        rank = label(rank)
        if not rank:
            continue
        old = current.get(side) or {}
        if old.get('source') == OFFICIAL and source != OFFICIAL:
            continue
        # The same fixture's explicit pre-match ranking may appear in both feeds.
        if old.get('at', 0) > at:
            continue
        current[side] = dict(label=rank, source=source, at=at)
    if current:
        row['teamRanks'] = current


# In domestic cups the source may omit a rank. Use the team's own league
# standings while the fixture is still pre-match, identifying both the
# competition and club exactly.
CUP_LEAGUES = {
    '意超杯': [('ita.1','意甲')], '意大利杯': [('ita.1','意甲'), ('ita.2','意乙')],
    '意杯': [('ita.1','意甲'), ('ita.2','意乙')],
    '法国杯': [('fra.1','法甲'), ('fra.2','法乙')],
    '西超杯': [('esp.1','西甲')], '西班牙杯': [('esp.1','西甲'), ('esp.2','西乙')],
    '英足总杯': [('eng.1','英超'),('eng.2','英冠')],
    '英联杯': [('eng.1','英超'),('eng.2','英冠')],
}
_rank_cache = {}


def _table(slug, season):
    import json
    from urllib.request import Request, urlopen
    url = f'https://site.api.espn.com/apis/v2/sports/soccer/{slug}/standings?season={season}'
    req = Request(url,headers={'User-Agent':'WenyinLocal/1.0','Accept':'application/json'})
    with urlopen(req,timeout=5) as response:
        raw = response.read(2_000_001)
    if len(raw)>2_000_000:
        raise ValueError('ESPN 积分榜超出读取上限')
    body = json.loads(raw)
    if (body.get('season') or {}).get('year') != season:
        raise ValueError('ESPN 积分榜赛季不一致')
    out = []
    def collect(group):
        for row in group.get('standings', {}).get('entries', []):
            team = row.get('team') or {}
            rank = next((v['value'] for v in row['stats'] if v.get('name') == 'rank'),None)
            if str(team.get('id','')).isdigit() and type(rank) in (int,float) and rank == int(rank) and 0 < rank < 200:
                out.append((team,int(rank)))
        for child in group.get('children',[]):
            collect(child)
    collect(body)
    if not out:
        raise ValueError('ESPN 积分榜为空')
    return out


def fetch_missing(rows, *, stats=None):
    """Acquire only actual missing pre-match ranks, never use today's standings
    for an already finished historical fixture."""
    from datetime import datetime
    import time
    import live_scores as live
    if stats is None:
        stats = {}
    stats.update(attempted=0,succeeded=0,matched=0,skipped=0)
    now = datetime.now(live.BJ)
    stamp = int(now.timestamp()*1000)
    clock = time.monotonic()
    found = set()
    for pos,row in enumerate(rows):
        if not row.get('mid') and not row.get('sportteryId'):
            continue
        if row.get('hg') is not None or row.get('liveStatus') in ('cancelled','paused','live','finished'):
            continue
        try:
            kickoff = datetime.fromisoformat(row['date']+'T'+row['time']).replace(tzinfo=live.BJ)
        except (ValueError,TypeError,KeyError):
            continue
        if kickoff <= now:
            continue
        known = row.get('teamRanks') or {}
        sports = row.get('sports') or {}
        for side in ('home','away'):
            if (known.get(side) or {}).get('label') or (sports.get(side+'Standing') or {}).get('rank'):
                continue
            id_ = live._team_id(row,side)
            name = live._known(row,side)
            if not (id_ or name):
                continue
            league = row.get('league')
            candidates = CUP_LEAGUES.get(league,[(live.SLUG.get(league),league)])
            for slug,league_name in candidates:
                if not slug:
                    continue
                season = kickoff.year if kickoff.month >= 7 or slug in ('jpn.1','usa.1','bra.1','arg.1') else kickoff.year-1
                cache_key = slug,season
                cached = _rank_cache.get(cache_key)
                if not cached or clock>=cached[0]:
                    if stats['attempted']>=4:
                        continue
                    stats['attempted']+=1
                    try:
                        entries = _table(slug,season)
                    except (OSError,ValueError,TypeError,KeyError,AttributeError):
                        entries = []
                    else:
                        stats['succeeded']+=1
                    cached = _rank_cache[cache_key] = (clock+(1800 if entries else 600),entries)
                hits = {rank for team,rank in cached[1] if
                        (str(team['id'])==id_ if id_ else
                         any(live.NAMES.get(live._key(team[k])) == name for k in ('displayName','name','shortDisplayName') if team.get(k)))}
                if len(hits)!=1:
                    continue
                rank = str(hits.pop())
                if league!=league_name:
                    rank = league_name+rank
                merge(row,{side:rank},'ESPN 联赛积分榜',stamp)
                found.add(pos)
                break
    stats['matched']=len(found)
    return rows
