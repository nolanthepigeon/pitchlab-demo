"""Serial, synchronous V007 state transitions within one SQLite Durable Object.

The persistent store is Cloudflare SQL. /tmp is per-request working space only.
All modified SQLite pages and related feed state are committed atomically, before
an HTTP reply. No disk cache or client-supplied state is trusted on a later call.
"""
import base64, hashlib, json, sqlite3, zlib
from contextlib import closing
from pathlib import Path
import database, local_accounts, local_ledger, test_market

FILE=Path('/tmp/v007.sqlite3')
BLOCK=192*1024

def digest(blob):
    return hashlib.sha256(blob).hexdigest()

def describe(blob):
    return dict(size=len(blob),sha=digest(blob),parts=(len(blob)+BLOCK-1)//BLOCK)

class Store:
    def __init__(self,storage):
        self.storage=storage
        self.sql=storage.sql
        self.sql.exec('CREATE TABLE IF NOT EXISTS v007_blocks (k TEXT PRIMARY KEY, value TEXT NOT NULL)')

    def _load(self,key):
        return self.sql.exec('SELECT (SELECT value FROM v007_blocks WHERE k=?) AS payload', key).one().payload

    def info(self,key):
        value=self._load(key)
        return json.loads(value) if value else None

    def load(self,key):
        index=self.info(key)
        if not index: return None
        payload=b''.join(zlib.decompress(base64.b64decode(self._load(key+'#'+str(i)))) for i in range(index['parts']))
        if digest(payload)!=index['sha']: raise ValueError('state integrity check')
        return payload

    def read(self,key,default=None):
        value=self.load(key)
        return json.loads(value) if value is not None else default

    def commit(self,values):
        writes={}
        remove=[]
        for name,blob in values.items():
            if not isinstance(blob,bytes): blob=database.encode(blob)
            old=self.info(name) or {}
            new=describe(blob)
            if new['sha']==old.get('sha'): continue
            blocks=[]
            for i in range(new['parts']):
                part=blob[i*BLOCK:(i+1)*BLOCK]
                blocks.append(digest(part))
                if i>=len(old.get('blocks',[])) or blocks[i]!=old['blocks'][i]:
                    writes[name+'#'+str(i)]=base64.b64encode(zlib.compress(part,2)).decode('ascii')
            for i in range(new['parts'],old.get('parts',0)):
                remove.append(name+'#'+str(i))
            new['blocks']=blocks
            writes[name]=json.dumps(new,separators=(',',':'))
        if not writes: return
        def tx():
            for k,v in writes.items():
                self.sql.exec('INSERT INTO v007_blocks(k,value) VALUES(?,?) ON CONFLICT(k) DO UPDATE SET value=excluded.value',k,v)
            for k in remove:
                self.sql.exec('DELETE FROM v007_blocks WHERE k=?',k)
        self.storage.transactionSync(tx)

    def db(self,blob=None):
        if blob is None: blob=self.load('accounts')
        if not blob or not blob.startswith(b'SQLite format 3\0'):
            raise ValueError('missing database')
        for suffix in ['-journal','-wal','-shm']:
            Path(str(FILE)+suffix).unlink(missing_ok=True)
        FILE.write_bytes(blob)
        database.DB=FILE

    def validate(self,blob):
        self.db(blob)
        with closing(sqlite3.connect(FILE)) as db:
            if db.execute('PRAGMA integrity_check').fetchone()[0]!='ok' or db.execute('PRAGMA foreign_key_check').fetchall():
                raise ValueError('invalid database')
            tables=[row[0] for row in db.execute("SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%'")]
            assert 'local_users' in tables and 'member_grants' in tables
            return {k:db.execute('SELECT count(*) FROM "' + k.replace('"','""') + '"').fetchone()[0] for k in tables}

    def overlay(self,feed,now,marker):
        if marker:
            test_market.MARKER.write_bytes(database.encode(marker))
        else:
            test_market.MARKER.unlink(missing_ok=True)
        return test_market.with_test_market(feed,now)

    def settle(self,feed,now):
        self.db()
        day=next((m['matchDate'] for m in feed['matches'] if m.get('testOnly')),None)
        with local_accounts.connect(write=True) as db:
            test_market.release_pending(db,now,day)
        local_ledger.settle_all(feed)
        return FILE.read_bytes()
