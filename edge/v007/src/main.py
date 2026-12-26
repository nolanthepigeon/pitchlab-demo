"""Cloudflare-only V007 test service. HTTP and scheduler use one persistent actor."""
import asyncio, base64, hashlib, json, secrets, time, traceback, zlib
from urllib.parse import urlsplit, urljoin
from workers import WorkerEntrypoint, Response, DurableObject, fetch
import js
import cloud_api, cloud_sync, database, strategy_service, test_market, m0
from cloud_store import Store, FILE, digest

def millis():
    return int(time.time()*1000)

def reply(data,status=200,cookies=()):
    r=Response(database.encode(data),status=status,headers={'Content-Type':'application/json; charset=utf-8','Cache-Control':'no-store, private','X-Content-Type-Options':'nosniff'})
    for c in cookies:
        r.js_object.headers.append('Set-Cookie',c)
    return r

def error_code(exc):
    return dict(kind=type(exc).__name__,at=[t.filename.split('/')[-1]+'@'+str(t.lineno) for t in traceback.extract_tb(exc.__traceback__)[-4:]])

def allowed(request,env):
    path=urlsplit(request.url).path
    if path.startswith('/internal/'):
        header,required='x-v007-control',env.V007_CONTROL
    elif path.startswith('/api/'):
        header,required='x-wy-origin',env.V007_ORIGIN_KEY
    else: return False
    actual=request.headers.get(header,'')
    return bool(required and actual and secrets.compare_digest(actual.encode(),required.encode()))

class Default(WorkerEntrypoint):
    async def fetch(self,request):
        if not allowed(request,self.env):
            return Response('Not found',status=404)
        return await self.env.STORE.getByName('v007').fetch(request.js_object)

    async def scheduled(self,controller,env=None,ctx=None):
        result=await self.env.STORE.getByName('v007').fetch('https://scheduled.invalid/internal/cron',method='POST')
        if not result.ok: raise RuntimeError('V007 scheduled update failed')

class V007(DurableObject):
    def __init__(self,ctx,env):
        super().__init__(ctx,env)
        self.store=Store(self.ctx.storage)
        self.active=False
        self.cached=None
        self.cached_id=None
        self.config=json.loads(self.env.V007_GATE)
        strategy_service.KEY=bytes.fromhex(self.env.V007_STRATEGY)

    def feed(self,now,marker):
        current=self.store.info('feed')['sha']
        if self.cached_id!=current:
            self.cached=self.store.read('feed')
            self.cached_id=current
        return self.store.overlay(self.cached,now,marker)

    def status(self):
        s=self.store
        state=s.read('state',{})
        info=s.info('accounts')
        if not info: return dict(ok=True,initialized=False)
        return dict(ok=True,initialized=True,accounts=info['sha'],busy=self.active,
                    tables=s.validate(s.load('accounts')),market=bool(s.read('market')),apiFault=s.read('last_error'),**state)

    def seed(self,data):
        s=self.store
        if s.read('state',{}).get('sealed') or self.active:
            return reply(dict(ok=False),409)
        payload={k:zlib.decompress(base64.b64decode(v)) for k,v in data['blobs'].items()}
        if set(payload)!={'accounts','raw','history','recent','market'}: return reply({},400)
        if {k:digest(v) for k,v in payload.items()}!=data['sha']:return reply({},400)
        counts=s.validate(payload['accounts'])
        if counts!=data['tables']: return reply({},409)
        raw,history,recent=[json.loads(payload[k]) for k in ('raw','history','recent')]
        # Do not manufacture pre-kickoff locks at import time.
        feed=cloud_sync.build_feed(json.loads(payload['raw']),history,recent,millis())
        assert len(feed['matches'])==len(raw['matches']) and history
        state=dict(sealed=False,imported=millis(),real=len(raw['matches']),history=len(history),recent=len(recent),
            locked=sum(bool(m.get(m0.KEY)) for m in raw['matches']),captured=raw.get('captured'),cycles=0,automatic=0)
        s.commit(dict(payload,feed=feed,state=state))
        return reply(self.status())

    async def alarm(self,*args):
        # Schedule first, so an upstream outage never removes the next run.
        if not self.store.read('state',{}).get('enabled'): return
        await self.ctx.storage.setAlarm(millis()+60000)
        await self.sync('alarm')

    async def sync(self,automatic):
        s=self.store
        state=s.read('state')
        if not state or (automatic and not state.get('enabled')): return reply({'ok':True,'waiting':True})
        if self.active: return reply({'ok':True,'busy':True})
        if automatic and millis()-state.get('started',0)<45000:
            return reply({'ok':True,'recent':True})
        self.active=True
        now=millis()
        try:
            counters={}
            async def get(url,headers=None,timeout=15,redirects=0):
                u=urlsplit(url)
                if u.scheme!='https' or u.hostname not in ('webapi.sporttery.cn','raw.githubusercontent.com','live.500star.com','trade.500.com','site.api.espn.com','odds.500.com'):
                    raise ValueError('unknown provider')
                key=u.hostname
                try:
                    if u.hostname=='trade.500.com':
                        timeout=max(timeout,12)
                    res=await fetch(url,headers=headers or {},redirect='manual',signal=js.AbortSignal.timeout(int(timeout*1000)))
                    if res.status in (301,302,303,307,308) and redirects < 3:
                        dest=urljoin(url,res.headers.get('location',''))
                        if dest!=url:
                            return await get(dest,headers,timeout,redirects+1)
                    if not res.ok:
                        key+='-'+str(res.status)
                        raise OSError('upstream')
                    blob=await res.bytes()
                    counters[key]=counters.get(key,0)+1
                    return blob
                except Exception as exc:
                    key+='-'+type(exc).__name__
                    counters[key]=counters.get(key,0)+1
                    raise
            raw,hist,recent=[s.read(k) for k in ('raw','history','recent')]
            raw,hist,recent=await cloud_sync.update(raw,hist,recent,get,daily=True)
            stamp=millis()
            feed=cloud_sync.build_feed(raw,hist,recent,stamp)
            overlay=s.overlay(feed,stamp,s.read('market'))
            # No await between reading accounts, settling and the atomic commit.
            accounts=s.settle(overlay,stamp)
            state.update(real=len(raw['matches']),history=len(hist),recent=len(recent),locked=sum(bool(m.get(m0.KEY)) for m in raw['matches']),
                         checked=raw.get('checked'),captured=raw.get('captured'),started=now,finished=millis(),cycles=state.get('cycles',0)+1,
                         details=sum(bool(v.get('data',{}).get('sports',{}).get('homeForm')) for v in raw.get('_matchInfo',{}).values()),
                         network=counters,providers={k:[v.get('status'),v.get('matched'),v.get('lastSuccess')] for k,v in raw.get('providers',{}).items()})
            if automatic:
                state.update(automatic=state.get('automatic',0)+1,lastAutomatic=millis(),trigger=automatic)
            state.pop('fault',None)
            s.commit(dict(accounts=accounts,feed=feed,raw=raw,history=hist,recent=recent,state=state))
            self.cached=None
            self.cached_id=None
            return reply(dict(ok=True,**state))
        except Exception as exc:
            state.update(fault=error_code(exc),faultAt=millis())
            s.commit(dict(state=state))
            return reply(dict(ok=False,fault=state['fault']),503)
        finally:
            self.active=False

    async def fetch(self,request):
        u=urlsplit(request.url)
        method=request.js_object.method
        admin=u.path.startswith('/internal/')
        try:
            if u.path=='/internal/cron' and u.hostname=='scheduled.invalid' and method=='POST':
                # Cron is a watchdog. Normally only the durable alarm fetches data.
                state=self.store.read('state',{})
                if not state.get('enabled'):return reply({'ok':True})
                upcoming=await self.ctx.storage.getAlarm()
                now=millis()
                self.store.commit({'watchdog':{'lastCron':now}})
                if not upcoming or upcoming<now-60000 or upcoming>now+120000:
                    await self.ctx.storage.setAlarm(now+60000)
                if now-state.get('started',0)>95000:
                    return await self.sync('cron')
                return reply({'ok':True})
            if not allowed(request,self.env):return reply({},404)
            if int(request.headers.get('content-length','0')) > (16_000_000 if admin else 32768):
                return reply({},413)
            payload=await request.bytes() if method!='GET' else b''
            s=self.store
            if admin:
                if u.path=='/internal/status' and method=='GET':
                    upcoming=await self.ctx.storage.getAlarm()
                    return reply(dict(self.status(),nextAlarm=upcoming or None,**s.read('watchdog',{})))
                if method!='POST':return reply({},405)
                if u.path=='/internal/seed':return self.seed(json.loads(payload))
                if u.path=='/internal/sync':return await self.sync(False)
                if self.active:return reply(dict(ok=False,busy=True),409)
                if u.path in ('/internal/enable','/internal/seal'):
                    state=s.read('state')
                    if not state:return reply({},409)
                    if u.path=='/internal/seal':state['sealed']=True
                    state['enabled']=True
                    s.commit({'state':state})
                    if not await self.ctx.storage.getAlarm():
                        await self.ctx.storage.setAlarm(millis()+2500)
                    return reply(self.status())
                if u.path=='/internal/remove-market':
                    stamp=millis()
                    overlay=self.feed(stamp,None)
                    s.commit({'market':None,'accounts':s.settle(overlay,stamp)})
                    return reply(dict(ok=True,market=False))
                return reply({},404)
            if not s.info('accounts'): return reply(dict(ok=False),503)
            stamp=millis()
            feed=self.feed(stamp,s.read('market'))
            s.db()
            headers={k:request.headers.get(k,'') for k in ['cookie','content-type']}
            path=u.path+('?' + u.query if u.query else '')
            status,data,cookies=cloud_api.handle(method,path,headers,payload,feed,self.config)
            result=reply(data,status,cookies)
            s.commit(dict(accounts=FILE.read_bytes()))
            return result
        except Exception as exc:
            failure=error_code(exc)
            if not admin:
                self.store.commit(dict(last_error=failure))
            return reply(dict(ok=False,fault=failure) if admin else dict(ok=False,msg='服务暂时无法连接，请稍后重试'),503)
