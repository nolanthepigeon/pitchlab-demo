"""Read-only match panels. Keep observations outside the model input and the sale feed."""
import asyncio
import json
import re
import time
from copy import deepcopy
from datetime import datetime, timezone
import live_scores as live
import match_facts, match_squads, facts500

# ESPN team identities, checked against the league tables. Kickoff and both
# ordered teams must also match the scoreboard for the league on that UTC day.
_NAMES = {
'eng.1': '359阿森纳 382曼城 331布莱顿 364利物浦 357利兹联 337布伦特福德 362阿斯顿维拉 361纽卡斯尔联 306赫尔城 363切尔西 349伯恩茅斯 367热刺 393诺丁汉森林 368埃弗顿 388考文垂 366桑德兰 370富勒姆 384水晶宫 373伊普斯维奇 360曼彻斯特联',
'eng.2': '369米德尔斯堡 380伍尔弗汉普顿 383西布罗姆维奇 336斯托克城 392伯明翰 376南安普敦 318斯旺西 371西汉姆联 381诺维奇 398谢菲尔德联 334女王公园巡游者 352雷克斯汉姆 358博尔顿 385朴茨茅斯 365布莱克本 347加的夫城 372查尔顿 391米尔沃尔 314林肯城 395沃特福德 374德比郡 333布里斯托尔城 379伯恩利 394普雷斯顿',
'aus.1': '8352惠灵顿凤凰 5327悉尼FC 13696西悉尼漫步者 19340麦克阿瑟FC 5326布里斯班狮吼 22344奥克兰FC 11143墨尔本城 5328墨尔本胜利 5322珀斯光荣 5325中央海岸水手 5323纽卡斯尔喷气机 5321阿德莱德联',
'por.1':'437波尔图 1929本菲卡 2250葡萄牙体育 12215圣克拉拉 3699吉维森特 2994布拉加 15784阿罗卡 21607维塞乌 21613阿尔韦卡 12698法马利康 3472葡萄牙国民 3696莫雷拉人 5309吉马良斯 21610阿马多拉 3822里奥阿维 21581卡萨皮亚 552马里迪莫 12216埃斯托里尔',
}
NAMES = {str(v):k for k,v in live.CLUB_IDS.items()}
NAMES.update(dict(re.findall(r'(\d+)([^\s]+)', ' '.join(_NAMES.values()))))
IDS = {v:k for k,v in NAMES.items()}
IDS.update({'维拉':'362','曼联':'360','纽卡斯尔':'361','布伦特':'337','伊普斯':'373','利兹':'357','托特纳姆热刺':'367',
            '曼彻斯特城':'382','诺丁汉':'393','谢菲联':'398','谢菲尔德联队':'398','狼队':'380','西布罗姆':'383',
            '米堡':'369','南安普顿':'376','西汉姆':'371','西悉尼':'13696','纽喷气机':'5323','中央海岸':'5325',
            '阿德莱德':'5321','麦克阿瑟':'19340','墨胜利':'5328','奥克兰':'22344','布拉':'2994','国民队':'3472'})
FIELDS = ('sports','liveIntel','h2h','radar','radarAxis6')

def identity(row):
    return '|'.join(str(row.get(k) or '') for k in ('id','league','home','away','date','time'))

def kickoff(row):
    return datetime.fromisoformat(row['date']+'T'+row['time']+'+08:00')

def identifier(row, side):
    name=row.get(side)
    return IDS.get(name) or live.CLUB_IDS.get(live.ALIASES.get(name,name)) or ''

def pick_event(board, ko, ids):
    if not all(ids) or ids[0]==ids[1]:return None
    for game in board.get('events',[]):
        try:
            at=datetime.fromisoformat(game['date'].replace('Z','+00:00'))
            comp=game['competitions'][0]
            teams={t['homeAway']:str(t['team']['id']) for t in comp['competitors']}
            if (ko==at and [teams['home'],teams['away']]==ids and str(game['id']).isdigit()
                    and comp.get('status',{}).get('type',{}).get('state')=='pre'):
                return game
        except (ValueError,KeyError,IndexError,TypeError):pass

def decimal(american):
    v=int(american)
    if abs(v)<100:raise ValueError
    return round(1+(v/100 if v>0 else -100/v),4)

def quotes(sports, event, stamp):
    for item in event['competitions'][0].get('odds',[]):
        try:
            book=item['moneyline']
            def values(stage):
                return [decimal(book[k][stage]['odds']) for k in ('home','draw','away')]
            data=dict(zip(('homeDec','drawDec','awayDec'),values('close')))
            data['provider']='ESPN · '+item['provider']['name']
            data['at']=stamp
            try:data['open']=values('open')
            except (KeyError,ValueError,TypeError):pass
            line=(((item.get('pointSpread') or {}).get('home') or {}).get('close') or {}).get('line')
            if line is not None and re.fullmatch(r'[+-]?\d+(\.\d+)?',str(line)):
                data['details']='主队 '+str(line)
            if type(item.get('overUnder')) in (float,int):data['overUnder']=item['overUnder']
            previous=sports.get('intlOdds') or {}
            points=list(previous.get('points',[])) if previous.get('provider')==data['provider'] else []
            current=values('close')
            if not points or points[-1]['sp']!=current:
                points.append({'sp':current,'at':stamp})
                del points[1:-48]
            sports['intlOdds']=dict(data,points=points)
            return
        except (ValueError,KeyError,TypeError,OverflowError):continue

def decode(raw):
    if isinstance(raw,str):return raw
    if re.search(br'charset=["\x27]?utf-8',raw[:1500],re.I):
        return raw.decode('utf8','replace')
    try:return raw.decode('gb18030','replace')
    except LookupError:
        import js
        from pyodide.ffi import to_js
        return str(js.TextDecoder.new('gb18030').decode(to_js(raw)))

def clock():
    return int(time.time()*1000)

async def update(doc, get, limit=3):
    """Refresh a bounded batch per cycle. Keep last good values on network errors."""
    now=clock()
    saved=doc.get('_matchInfo') or {}
    cache={}
    due=[]
    for row in doc['matches']:
        key=identity(row)
        if key in saved:cache[key]=saved[key]
        if row.get('hg') is not None or row.get('ag') is not None or row.get('liveStatus') in ('paused','live','cancelled','finished'):continue
        try:ko=kickoff(row)
        except (KeyError,ValueError,TypeError):continue
        left=int(ko.timestamp()*1000)-now
        last=cache.get(key,{}).get('at',0)
        if left<=0:continue
        freq=180000 if left<5400000 else (900000 if left<86400000 else 3600000)
        if not cache.get(key,{}).get('data'):freq=min(freq,600000)
        if now-last>=freq:due.append((last, left, key, row, ko))
    tasks={}
    pool=asyncio.Semaphore(5)
    async def load(url):
        try:
            async with pool:
                raw=await get(url,headers={'User-Agent':'WenyinLocal/1.0','Accept':'*/*'},timeout=5)
            if not raw or len(raw)>2_500_000:return {}
            if url.endswith('.shtml'):return decode(raw)
            data=json.loads(raw)
            return data if isinstance(data,dict) else {}
        except Exception:return {}
    async def request(url):
        if not url:return {}
        if url not in tasks:tasks[url]=asyncio.create_task(load(url))
        return await tasks[url]
    async def one(job):
        last,left,key,original,ko=job
        data=deepcopy(cache.get(key,{}).get('data') or {})
        row=dict(original,sports={},h2h=[])
        row.update(data)
        slug=live.SLUG.get(row['league'])
        ids=[identifier(row,s) for s in ('home','away')]
        mid=str(row.get('mid') or row.get('linked500') or '')
        url500='https://odds.500.com/fenxi/shuju-'+mid+'.shtml' if re.fullmatch('[1-9][0-9]{4,10}',mid) else ''
        day=ko.astimezone(timezone.utc).strftime('%Y%m%d')
        root=live.ROOT+'/'+str(slug)
        board,page=await asyncio.gather(request(root+'/scoreboard?dates='+day if slug and all(ids) else ''),request(url500))
        event=pick_event(board,ko,ids)
        if event and row.get('espnEventId') and str(row['espnEventId'])!=str(event['id']):event=None
        if event:
            row['espnEventId']=str(event['id'])
            season=ko.year-int(ko.month<7 and slug not in ('usa.1','bra.1','arg.1','jpn.1'))
            suffix='?season='+str(season)
            def summary(eid):
                return request(root+'/summary?event='+str(eid) if str(eid).isdigit() else '')
            table,current,home,away=await asyncio.gather(
                request('https://site.api.espn.com/apis/v2/sports/soccer/'+slug+'/standings'+suffix),
                summary(event['id']),*(request(root+'/teams/'+team+'/schedule'+suffix) for team in ids))
            def prior(schedule, team, side):
                eid=match_facts.previous_event(schedule,team,clock())
                old=row['sports'].get(side+'Lineup') or {}
                if old.get('confirmed') or old.get('eventId')==eid and old.get('xi'):eid=''
                return summary(eid)
            p,q=await asyncio.gather(prior(home,ids[0],'home'),prior(away,ids[1],'away'))
        stamp=clock()
        if stamp>=ko.timestamp()*1000:return
        if event:
            for fn,args in [(quotes,(row['sports'],event,stamp)),
                            (match_facts.enrich_meetings,(row,*ids,current,stamp)),
                            (match_facts.enrich,(row,*ids,home,away,table,stamp,NAMES)),
                            (match_squads.enrich,(row,*ids,current,p,q,stamp))]:
                try:fn(*args)
                except Exception as exc:print('matchInfo',fn.__module__,type(exc).__name__)
        if isinstance(page,str):
            row['mid']=mid
            try:facts500.enrich(row,page,stamp)
            except Exception as exc:print('matchInfo500',type(exc).__name__)
        if data.get('sports') and not event and not isinstance(page,str):
            cache[key]=dict(at=stamp,data=data)
            return
        fresh={k:row[k] for k in FIELDS if row.get(k)}
        cache[key]=dict(at=stamp,data=fresh or data)
    result=await asyncio.gather(*(one(x) for x in sorted(due,key=lambda x:x[:3])[:limit]),return_exceptions=True)
    for job,value in zip(sorted(due,key=lambda x:x[:3]),result):
        if isinstance(value,Exception):
            print('matchInfo',type(value).__name__)
            cache[job[2]]=dict(cache.get(job[2],{}),at=now)
    doc['_matchInfo']=cache

def attach(feed,raw):
    """Merge only display data, after forecasting and after constructing strategy inputs."""
    cache=raw.get('_matchInfo') or {}
    for row,match in zip(raw['matches'],feed['matches']):
        data=(cache.get(identity(row)) or {}).get('data')
        if not data or (match['homeName'],match['awayName'])!=(row['home'],row['away']):continue
        meta=match['meta']
        sport=meta['sports']
        original=dict(sport)
        sport.update(data.get('sports') or {})
        for k in ('homeLineup','awayLineup'):
            if (original.get(k) or {}).get('confirmed') and not (sport.get(k) or {}).get('confirmed'):
                sport[k]=original[k]
        meta['sportsReady']=bool(sport)
        for k in ('h2h','radar','radarAxis6'):
            if data.get(k):meta[k]=data[k]
        if data.get('liveIntel'):match['liveIntel']=data['liveIntel']
    return feed

def local(doc):
    from urllib.request import Request, urlopen
    def read(url,headers,timeout):
        with urlopen(Request(url, headers=headers),timeout=timeout) as response:
            return response.read(2_500_001)
    async def get(url,headers,timeout):
        return await asyncio.to_thread(read,url,headers,timeout)
    asyncio.run(update(doc,get))
