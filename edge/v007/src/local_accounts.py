"""Loopback-only accounts with independently verified SMS codes.

Only this service sees local profiles. Neither accounts nor sessions are part
of client_api's public replies, offline export or the public match database.
"""
import hashlib
import json
import re
import secrets
import sqlite3
import time
from contextlib import contextmanager, closing
from http.cookies import SimpleCookie, CookieError

import database
import sms_delivery

UPDATE_PASSWORD = '/api/user/password'
POST = {UPDATE_PASSWORD, '/api/auth/sms/send', '/api/auth/register', '/api/auth/login',
        '/api/auth/login-password', '/api/auth/logout'}
SESSION = 'wy_local_session'
CHALLENGE = 'wy_local_sms'
SESSION_TTL = 7 * 86400
SMS_TTL = 300

SCHEMA = """
CREATE TABLE IF NOT EXISTS local_users (
    id TEXT PRIMARY KEY, phone TEXT NOT NULL UNIQUE, name TEXT NOT NULL,
    salt BLOB NOT NULL, password_hash BLOB NOT NULL, created INTEGER NOT NULL,
    profile TEXT
);
CREATE TABLE IF NOT EXISTS local_sessions (
    digest BLOB PRIMARY KEY, uid TEXT NOT NULL REFERENCES local_users(id),
    expires INTEGER NOT NULL
);
CREATE TABLE IF NOT EXISTS local_sms (
    digest BLOB PRIMARY KEY, phone TEXT NOT NULL, intent TEXT NOT NULL,
    proof BLOB NOT NULL, expires INTEGER NOT NULL, attempts INTEGER NOT NULL,
    UNIQUE (phone, intent)
);
"""


@contextmanager
def connect(write=False):
    with closing(sqlite3.connect(database.DB, timeout=5)) as db:
        db.row_factory = sqlite3.Row
        db.executescript(SCHEMA)
        with db:
            if write:
                db.execute('BEGIN IMMEDIATE')
            yield db


def token(header, key):
    try:
        jar = SimpleCookie(header or '')
        if key in jar and re.fullmatch('[A-Za-z0-9_-]{43}', jar[key].value):
            return jar[key].value
    except CookieError:
        pass
    return ''


def digest(value):
    return hashlib.sha256(value.encode('ascii')).digest()


def password_hash(password, salt):
    from password_kdf import derive
    return derive(password.encode(), salt)


def cookie(key, value='', age=None):
    suffix = '' if age is None else '; Max-Age=' + str(age)
    return f'{key}={value}; Path=/; HttpOnly; SameSite=Strict' + suffix


def user(row):
    profile = effective_profile(json.loads(row['profile'])) if row['profile'] else None
    initial = profile['budget'] if profile else 0
    return dict(id=row['id'], name=row['name'], phone=row['phone'], created=row['created'],
                profile=profile, level=0, points=0, initial=initial, low=initial,
                day=1, epoch=0, hasPassword=True)


def current_row(db, header):
    return db.execute('''SELECT u.* FROM local_users u JOIN local_sessions s ON s.uid=u.id
                         WHERE s.digest=? AND s.expires>?''',
                      (digest(token(header, SESSION)), int(time.time()))).fetchone()


def current(header):
    if not token(header, SESSION):
        return None
    with connect() as db:
        row = current_row(db, header)
        return user(row) if row else None


def error(msg, status=400, **extra):
    return dict(ok=False, msg=msg, **extra), status, ()


# pitchlab-demo 630f999, internal/quant/model.go ScoreProfile and service/engine.go.
# Inserted in local_accounts.py by the desktop and Worker builds.
PROFILE_TIERS = {'保守': (.02, .25), '稳健': (.03, .33), '激进': (.05, .50)}


def valid_profile(p):
    if not isinstance(p, dict):
        return False
    options = {'preference': ('保守', '稳健', '激进', '进取'),
               'fundType': ('fun', 'bankroll'), 'freq': ('low', 'mid', 'high'),
               'cycle': ('按月管理', '长期复利'), 'infoSrc': ('none', 'web', 'app')}
    numbers = {'budget': (100, 1e8), 'target': (1, 50)}
    optional = {'playPref': ('', '单关稳健', '2串1组合', '防冷对冲', '高赔博弈'),
                'leagues': ('', '五大联赛', '欧冠欧联', '日职韩职澳超', '竞彩全赛事')}
    texts = ('infoSrcVal', 'infoSrcNote')
    # The client can submit answers, never the resulting tier or limits.
    if set(p).difference(options, numbers, optional, texts, ('family', 'behavior')):
        return False
    if any(p.get(k) not in choices for k, choices in options.items()):
        return False
    if any(p.get(k, '') not in choices for k, choices in optional.items()):
        return False
    if any(type(p.get(k)) not in (int, float) or not lo <= p[k] <= hi
           for k, (lo, hi) in numbers.items()):
        return False
    if any(not isinstance(p.get(k, ''), str) or len(p.get(k, '')) > 512 for k in texts):
        return False
    if p['infoSrc'] != 'none' and not p.get('infoSrcVal', '').strip():
        return False
    if type(p.get('family')) is not int or p['family'] not in range(4):
        return False
    behavior = p.get('behavior')
    return (isinstance(behavior, list) and len(behavior) == 3 and
            all(type(a) is int and a in range(3) for a in behavior))


def score_profile(p, previous=None):
    """Score a complete survey. Only server-held restrictions can carry over."""
    previous = previous or {}
    preference = '激进' if p['preference'] == '进取' else p['preference']
    sensitive = p['family'] >= 2
    chase = 2 in p['behavior']
    risk = preference
    if sensitive:
        risk = '保守'
    elif chase and risk == '激进':
        risk = '稳健'
    cap, kelly = PROFILE_TIERS[risk]
    if sensitive:
        cap = .01
    elif chase:
        cap = min(cap, .02)
    old_cap = previous.get('cap', 0)
    if 0 < old_cap < PROFILE_TIERS.get(previous.get('risk'), (0,))[0]:
        cap = min(cap, old_cap)
    result = dict(p, portraitVersion=2, preference=preference, risk=risk, cap=cap,
                  kelly=kelly, score=0, sensitive=sensitive, chaseRisk=chase,
                  drawdown=previous.get('drawdown') or 12)
    if previous.get('riskLimits'):
        result['riskLimits'] = previous['riskLimits']
    return result


def effective_profile(p):
    """Apply the legacy policy on read so rolling back preserves the original answers."""
    if not p:
        return None
    if p.get('portraitVersion') == 2:
        return p
    sensitive = bool(p.get('sensitive') or (p.get('family') or 0) >= 2)
    chase = bool(p.get('chaseRisk') or 2 in (p.get('behavior') or []))
    cap, kelly = PROFILE_TIERS['保守']
    if sensitive:
        cap = .01
    if (p.get('cap') or 0) > 0:
        cap = min(cap, p['cap'])
    return dict(p, portraitVersion=1, risk='保守', kelly=kelly, cap=cap,
                sensitive=sensitive, chaseRisk=chase)


def save_profile(body, header):
    with connect(write=True) as db:
        row = current_row(db, header)
        if not row:
            return error('请先登录', 401)
        if row['id'] != body.get('userId'):
            return error('请使用当前登录账户', 403)
        profile = body.get('profile')
        name = body.get('name', row['name'])
        if (set(body) - {'userId', 'profile', 'name'} or not valid_profile(profile)
                or not isinstance(name, str) or not 1 <= len(name.strip()) <= 40):
            return error('请检查档案信息')
        # Existing virtual tickets retain their original wallet basis.
        old = json.loads(row['profile']) if row['profile'] else None
        profile = score_profile(profile, effective_profile(old))
        if old and profile['budget'] != old['budget']:
            exists = db.execute("SELECT 1 FROM sqlite_master WHERE type='table' AND name='local_tickets'").fetchone()
            if exists and db.execute("SELECT 1 FROM local_tickets WHERE uid=? AND json_extract(bet,'$.status')!='cancelled'", (row['id'],)).fetchone():
                return error('已有虚拟方案记录，初始本金须保留', 409)
        db.execute('UPDATE local_users SET name=?, profile=? WHERE id=?',
                   (name.strip(), database.encode(profile).decode(), row['id']))
        return dict(ok=True, user=user(current_row(db, header)), orders=[]), 200, ()


def send_sms(phone, intent, challenge):
    now = int(time.time())
    nonce = secrets.token_urlsafe(32)
    code = f'{secrets.randbelow(1000000):06d}'
    key = digest(nonce)
    # Reserve without making the code usable. Do not hold the database write
    # lock while waiting for the SMS provider.
    with connect(write=True) as db:
        db.execute('DELETE FROM local_sms WHERE expires<=?', (now,))
        exists = db.execute('SELECT 1 FROM local_users WHERE phone=?', (phone,)).fetchone()
        if intent == 'register' and exists:
            return error('该手机号已注册，请直接登录', 409, code='PHONE_EXISTS')
        if intent == 'login' and not exists:
            return error('该手机号尚未注册，请先免费注册', 404)
        if sms_delivery.PROVIDER == 'local_fixed':
            # The owner enabled a fixed code for this loopback-only installation.
            return dict(ok=True, provider='local_fixed', localCode=sms_delivery.FIXED_CODE), 200, ()
        if db.execute('SELECT 1 FROM local_sms WHERE phone=? AND intent=? AND expires>?',
                      (phone, intent, now + SMS_TTL - 60)).fetchone():
            return error('请稍后再获取验证码', 429)
        db.execute('INSERT OR REPLACE INTO local_sms VALUES(?,?,?,?,?,0)',
                   (key, phone, intent, digest(nonce + code), now + SMS_TTL))
    try:
        delivered = sms_delivery.send_code(phone, code) is True
    except sms_delivery.NotConfigured:
        failure = error('短信服务未配置，暂时无法发送验证码', 503)
    except Exception:
        failure = error('短信发送失败，请稍后重试', 502)
    else:
        failure = None if delivered else error('短信发送失败，请稍后重试', 502)
    with connect(write=True) as db:
        if failure:
            db.execute('DELETE FROM local_sms WHERE digest=?', (key,))
            return failure
        db.execute('DELETE FROM local_sms WHERE digest=?', (digest(challenge),))
        db.execute('UPDATE local_sms SET attempts=5 WHERE digest=?', (key,))
    return dict(ok=True, cooldownSeconds=60), 200, (cookie(CHALLENGE, nonce, SMS_TTL),)


def update_password(body, header):
    with connect(write=True) as db:
        row = current_row(db, header)
        if not row:
            return error('请先登录', 401)
        if not isinstance(body, dict) or set(body) != {'currentPassword', 'password'}:
            return error('请输入当前密码和新密码')
        current, new = body['currentPassword'], body['password']
        for value in (current, new):
            if not isinstance(value, str) or not 6 <= len(value.encode('utf-16-le')) // 2 <= 64:
                return error('登录密码应为 6 至 64 位')
        if not secrets.compare_digest(password_hash(current, row['salt']), row['password_hash']):
            return error('当前密码错误', 403)
        salt = secrets.token_bytes(16)
        db.execute('UPDATE local_users SET salt=?, password_hash=? WHERE id=?',
                   (salt, password_hash(new, salt), row['id']))
        return dict(ok=True), 200, ()


def auth(path, body, header):
    if path == UPDATE_PASSWORD:
        return update_password(body, header)
    now = int(time.time())
    sid = digest(token(header, SESSION))
    challenge = token(header, CHALLENGE)
    phone = body.get('phone')
    if path != '/api/auth/logout':
        if not isinstance(phone, str) or not re.fullmatch('1[3-9][0-9]{9}', phone):
            return error('请输入正确的 11 位中国大陆手机号')
    if path == '/api/auth/sms/send':
        intent = 'register' if body.get('intent') == 'register' else 'login'
        return send_sms(phone, intent, challenge)
    with connect(write=True) as db:
        db.execute('DELETE FROM local_sessions WHERE expires<=?', (now,))
        db.execute('DELETE FROM local_sms WHERE expires<=?', (now,))
        if path == '/api/auth/logout':
            db.execute('DELETE FROM local_sessions WHERE digest=?', (sid,))
            db.execute('DELETE FROM local_sms WHERE digest=?', (digest(challenge),))
            return dict(ok=True), 200, (cookie(SESSION, age=0), cookie(CHALLENGE, age=0))
        row = db.execute('SELECT * FROM local_users WHERE phone=?', (phone,)).fetchone()
        register = path == '/api/auth/register'
        intent = 'register' if register else 'login'
        if register and row:
            return error('该手机号已注册，请直接登录', 409, code='PHONE_EXISTS')
        if not register and not row:
            return error('该手机号尚未注册，请先免费注册', 404)
        password = body.get('password')
        if register or path == '/api/auth/login-password':
            if not isinstance(password, str) or not 6 <= len(password.encode('utf-16-le')) // 2 <= 64:
                return error('登录密码应为 6 至 64 位')
        if path == '/api/auth/login-password':
            if not secrets.compare_digest(password_hash(password, row['salt']), row['password_hash']):
                return error('手机号或密码错误', 401)
        elif path in ('/api/auth/register', '/api/auth/login'):
            code = body.get('code')
            if sms_delivery.PROVIDER == 'local_fixed':
                if not isinstance(code, str) or not secrets.compare_digest(code.encode(), sms_delivery.FIXED_CODE.encode()):
                    return error('验证码错误')
            else:
                sms = db.execute('SELECT * FROM local_sms WHERE digest=? AND phone=? AND intent=? AND attempts>0',
                                 (digest(challenge), phone, intent)).fetchone()
                if not sms or not isinstance(code, str) or not re.fullmatch('[0-9]{6}', code):
                    return error('验证码无效或已过期，请重新获取')
                if not secrets.compare_digest(sms['proof'], digest(challenge + code)):
                    db.execute('UPDATE local_sms SET attempts=attempts-1 WHERE digest=?', (digest(challenge),))
                    return error('验证码错误')
            if register:
                salt = secrets.token_bytes(16)
                db.execute('INSERT INTO local_users VALUES(?,?,?,?,?,?,NULL)',
                           (secrets.token_hex(16), phone, '用户' + phone[-4:], salt,
                            password_hash(password, salt), now * 1000))
                row = db.execute('SELECT * FROM local_users WHERE phone=?', (phone,)).fetchone()
        else:
            return error('请求无效', 403)
        db.execute('DELETE FROM local_sms WHERE digest=?', (digest(challenge),))
        db.execute('DELETE FROM local_sessions WHERE digest=?', (sid,))
        session = secrets.token_urlsafe(32)
        db.execute('INSERT INTO local_sessions VALUES(?,?,?)', (digest(session), row['id'], now + SESSION_TTL))
        return dict(ok=True, user=user(row), orders=[]), 200, (cookie(SESSION, session), cookie(CHALLENGE, age=0))
