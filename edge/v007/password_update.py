"""Connect the existing V007 password dialog to the active account service."""


def adapt(name, text):
    def replace(before, after):
        nonlocal text
        if text.count(before) != 1:
            raise ValueError(f'{name}: unexpected source for {before!r}')
        text = text.replace(before, after, 1)

    if name == 'local_accounts.py':
        replace("POST = {'/api/auth/sms/send',",
                "UPDATE_PASSWORD = '/api/user/password'\nPOST = {UPDATE_PASSWORD, '/api/auth/sms/send',")
        replace('def auth(path, body, header):', '''def update_password(body, header):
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
        return update_password(body, header)''')
    elif name == 'cloud_api.py':
        # Session and current password are checked in one transaction. Keep
        # _admit's existing rolling limit, without requiring an SMS test cookie.
        replace('if not signup and path not in (_PASSWORD, _LOGOUT, _SMS_ENTRY):',
                'if not signup and path not in (_PASSWORD, _LOGOUT, _SMS_ENTRY, local_accounts.UPDATE_PASSWORD):')
    return text
