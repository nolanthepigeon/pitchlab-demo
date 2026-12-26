"""Synchronous V007 test API. The caller authenticates the origin and owns storage.

Only the original online route allowlist is reachable. No filesystem, management
or manual source-refresh handlers from the desktop HTTP server are exposed here.
"""
from collections import deque
import hashlib
from http.cookies import CookieError, SimpleCookie
import json
import re
import secrets
import time
from urllib.parse import parse_qs, urlsplit

import client_api
import evaluation
import local_accounts
import local_ledger
import member_orders
import sms_delivery
import test_market


_READ = {
    '/api/status', '/api/bootstrap', '/api/me', '/api/me/follows', '/api/me/archive',
    '/api/matches', '/api/matches/status', '/api/packages', '/api/tiers',
    '/api/notifications', '/api/admin/me', '/api/plans/evaluations',
}
_MATCH_DETAIL = re.compile(r'/api/matches/[0-9]{1,9}/(?:intel|bias|article/[\w-]{1,48})', re.ASCII)
_SMS_ENTRY = '/api/test-sms-entry'
_PASSWORD = '/api/auth/login-password'
_REGISTER = '/api/auth/register'
_SEND = '/api/auth/sms/send'
_LOGOUT = '/api/auth/logout'
_POST = (local_accounts.POST | local_ledger.PATHS | client_api.MUTATIONS |
         {evaluation.PATH, _SMS_ENTRY})
_EMPTY = {_LOGOUT, '/api/day/settle', '/api/inbox/pop'}
# A single synchronous object serves this isolated test site. Match the
# previous per-process rolling limit, without holding a thread lock.
_attempts = deque()


def _status(feed, config):
    metadata = feed.get('feed', {})
    status = config.get('status') or {}
    failed = status.get('failed', bool(metadata.get('failed')))
    return dict(version=status.get('version', metadata.get('capturedAt') or 0),
                failed=failed, errors=status.get('errors', ['fixtures'] if failed else []),
                busy=status.get('busy', False),
                updating=status.get('updating', dict(fixtures=False, league=False)))


def _read(url, cookie, feed, config):
    split = urlsplit(url)
    path = split.path
    if path not in _READ and not _MATCH_DETAIL.fullmatch(path):
        return 404, {}, []
    if path == '/api/status':
        return 200, _status(feed, config), []
    account = None
    if path in ('/api/bootstrap', '/api/me', '/api/me/follows', '/api/me/archive',
                '/api/plans/evaluations', '/api/matches') or path.startswith('/api/matches/'):
        account = local_accounts.current(cookie)
    if path == '/api/plans/evaluations':
        status, data = evaluation.history(account, parse_qs(split.query))
        return status, data, []
    if account and (path.startswith('/api/matches') or path == '/api/bootstrap'):
        account = member_orders.attach(dict(ok=True, user=account))['user']
    data = client_api.read(url, feed, account=account)
    if data is None:
        return 404, client_api.UNAVAILABLE, []
    if path == '/api/me' and not account:
        return 401, data, []
    if path == '/api/bootstrap':
        data['smsProvider'] = sms_delivery.PROVIDER
    if account and path in ('/api/bootstrap', '/api/me'):
        data = local_ledger.attach(member_orders.attach(data), feed)
    return (403 if data.get('permissionRequired') else 200), data, []


def _test_cookie(config):
    return local_accounts.cookie('wy_test', config['pin'], age=7 * 86400) + '; Secure'


def _admit(path, cookie, content_type, body, config, fields=None):
    pin = config.get('pin')
    # The public signup code is not proof of ownership of an existing account.
    fixed = sms_delivery.PROVIDER == 'local_fixed'
    signup = fixed and (path == _REGISTER or
                        (path == _SEND and fields.get('intent') == 'register'))
    if not signup and path not in (_PASSWORD, _LOGOUT, _SMS_ENTRY, local_accounts.UPDATE_PASSWORD):
        try:
            jar = SimpleCookie(cookie or '')
        except CookieError:
            return 403, {}, []
        if not pin or 'wy_test' not in jar or not secrets.compare_digest(
                jar['wy_test'].value.encode(), pin.encode()):
            return 403, dict(ok=False, msg='请先打开验证码测试入口，或使用专用测试账号密码登录'), []
        if fixed and fields.get('phone') != config.get('phone'):
            return 403, dict(ok=False, msg='请使用注册时设置的密码登录'), []
    now = time.time()
    while _attempts and now - _attempts[0] > 60:
        _attempts.popleft()
    if len(_attempts) >= 30:
        return 429, dict(ok=False, msg='请稍后重试'), []
    _attempts.append(now)
    if path == _SMS_ENTRY:
        digest = config.get('sms_digest')
        if (not pin or not digest or sms_delivery.PROVIDER != 'local_fixed'
                or content_type != 'text/plain' or len(body) != 43
                or not secrets.compare_digest(hashlib.sha256(body).hexdigest(), digest.strip())):
            return 403, dict(ok=False), []
        return 200, dict(ok=True), [_test_cookie(config)]
    return None


def _write(path, cookie, body, feed, config):
    if path in client_api.MUTATIONS:
        user = local_accounts.current(cookie)
        return 200, client_api.mutation(path, body, user and user['id'], feed), []
    if path in (evaluation.PATH, '/api/plans/place') and test_market.has_test_leg(body, feed):
        feed = test_market.for_transactions(feed)
    if path == evaluation.PATH:
        status, data = evaluation.evaluate(body, local_accounts.current(cookie), feed)
        return status, data, []
    if path in local_ledger.PATHS:
        status, data = local_ledger.handle(path, body, local_accounts.current(cookie), feed)
        return status, data, []
    if member_orders.matches(path):
        account = local_accounts.current(cookie)
        status, data = member_orders.handle(path, body, account)
        if data.get('ok') and account:
            data = local_ledger.attach(member_orders.attach(dict(data, user=account)), feed)
        return status, data, []
    if path == '/api/profile':
        data, status, cookies = local_accounts.save_profile(body, cookie)
    else:
        data, status, cookies = local_accounts.auth(path, body, cookie)
    if data.get('user'):
        data = local_ledger.attach(member_orders.attach(data), feed)
    result = [item + '; Secure' for item in cookies]
    if (path == _PASSWORD and data.get('ok') and config.get('pin') and config.get('phone')
            and data['user']['phone'] == config['phone']):
        result.append(_test_cookie(config))
    return status, data, result


def handle(method, path, headers, body, feed, config):
    """Return HTTP status, JSON payload and individual Set-Cookie values.

    path includes the query string, headers are lowercase, body is raw bytes.
    The outer Worker checks same-origin policy, delivers the result with
    private/no-store headers, and durably commits any writes, including on GET.
    """
    if method not in ('GET', 'POST', 'PUT'):
        return 405, {}, []
    if not path.startswith('/api/') or '#' in path or '\r' in path or '\n' in path:
        return 404, {}, []
    if len(body) > 32768:
        return 413, {}, []
    cookie = headers.get('cookie')
    if method == 'GET':
        return _read(path, cookie, feed, config)
    if headers.get('sec-fetch-site') not in (None, 'same-origin'):
        return 403, {}, []
    if method == 'PUT':
        if path != '/api/profile':
            return 404, {}, []
    elif path not in _POST and not member_orders.matches(path):
        return 404, {}, []
    kind = headers.get('content-type', '').split(';', 1)[0].strip().lower()
    if path == _SMS_ENTRY:
        return _admit(path, cookie, kind, body, config)
    if not body and (path in _EMPTY or path.startswith('/api/orders/')):
        parsed = {}
    else:
        if kind != 'application/json':
            return 403, {}, []
        if not body and path in client_api.MUTATIONS:
            return 413, {}, []
        try:
            parsed = json.loads(body)
        except (ValueError, RecursionError):
            return 400, dict(ok=False, msg='请求信息无效'), []
        if not isinstance(parsed, dict):
            return 400, {}, []
    if path in local_accounts.POST:
        result = _admit(path, cookie, kind, body, config, parsed)
        if result is not None:
            return result
    try:
        return _write(path, cookie, parsed, feed, config)
    except (ValueError, RecursionError):
        return 400, dict(ok=False, msg='请求信息无效'), []
