"""V007 test entitlements. No merchant operation or payment receipt belongs here."""
import json
import re
import secrets
import time

import member_orders as orders


def is_test_source(source):
    return isinstance(source, str) and source.startswith(('TEST', 'trial-bonus:TEST'))


def _public(row):
    # "paid" is the UI receipt state. No paid status is stored in a merchant table.
    return dict(json.loads(row['details']), id=row['id'], uid=row['uid'],
                at=row['created'], processedAt=row['created'], paidAt=row['created'],
                channel=row['channel'], amount=row['amount_fen']/100,
                status='paid', live=False, testOnly=True)


def history(db, uid):
    if not orders.TEST_CHECKOUT or not orders._has_table(db, 'test_member_orders'):
        return []
    return [_public(row) for row in db.execute(
        'SELECT * FROM test_member_orders WHERE uid=? ORDER BY created DESC', (uid,))]


def create(db, body, user):
    """Called under BEGIN IMMEDIATE. The session owns the order and its rights."""
    if not orders.TEST_CHECKOUT:
        raise orders.Refused('测试支付未开放', 403)
    if not isinstance(body, dict):
        raise orders.Refused('订单参数无效')
    data = dict(body)
    uid = user['id']
    if data.pop('uid', None) != uid:
        raise orders.Refused('账号已切换，请重新选择套餐', 403)
    request_id = data.pop('requestId', None)
    if not isinstance(request_id, str) or not re.fullmatch('[0-9a-fA-F]{32}', request_id):
        raise orders.Refused('请重新打开支付页面')
    # Only the sandbox display number crosses the two dialogs. The authenticated
    # user, server price and internal TEST identifier still govern the grant.
    cashier_no = data.pop('cashierNo', None)
    details, amount = orders._terms(data)
    if cashier_no is not None:
        if not isinstance(cashier_no, str) or not re.fullmatch('WY[0-9]{16}', cashier_no):
            raise orders.Refused('请重新打开收银台')
        details['cashierNo'] = cashier_no
    frozen = json.dumps(details, ensure_ascii=False, sort_keys=True)
    promo = details['type'] == 'promo_pass'
    db.execute("""CREATE TABLE IF NOT EXISTS test_member_orders (
        id TEXT PRIMARY KEY, uid TEXT NOT NULL REFERENCES local_users(id),
        request_id TEXT NOT NULL, channel TEXT NOT NULL, amount_fen INTEGER NOT NULL,
        details TEXT NOT NULL, created INTEGER NOT NULL, promo INTEGER NOT NULL,
        UNIQUE(uid, request_id))""")
    db.execute("""CREATE UNIQUE INDEX IF NOT EXISTS test_member_trial
                  ON test_member_orders(uid) WHERE promo=1""")
    old = db.execute('SELECT * FROM test_member_orders WHERE uid=? AND request_id=?',
                     (uid, request_id)).fetchone()
    if old:
        if (old['details'],old['amount_fen'],old['channel']) != (frozen,amount,data['channel']):
            raise orders.Refused('订单内容已变更，请重新选择套餐', 409)
        return _public(old)
    if cashier_no and db.execute("""SELECT 1 FROM test_member_orders
                                    WHERE uid=? AND json_extract(details,'$.cashierNo')=?""",
                                 (uid, cashier_no)).fetchone():
        raise orders.Refused('订单号重复，请重新打开收银台', 409)
    if promo:
        if (orders._trial_grant(db, uid) or
            db.execute('SELECT 1 FROM test_member_orders WHERE uid=? AND promo=1', (uid,)).fetchone() or
            (orders._has_table(db, 'member_orders') and
             db.execute("""SELECT 1 FROM member_orders WHERE uid=? AND promo=1
                           AND status!='rejected'""", (uid,)).fetchone())):
            raise orders.Refused('试用会员每位用户限购一次', 409)
    oid = 'TEST' + secrets.token_hex(10).upper()
    db.execute("""INSERT INTO test_member_orders
                  (id,uid,request_id,channel,amount_fen,details,created,promo)
                  VALUES(?,?,?,?,?,?,?,?)""",
               (oid,uid,request_id,data['channel'],amount,frozen,time.time_ns()//1000000,int(promo)))
    return _public(db.execute('SELECT * FROM test_member_orders WHERE id=?', (oid,)).fetchone())


def init_days(db):
    """Keep test-day debits out of the real (uid,date) key, including on rollback."""
    if orders.TEST_CHECKOUT:
        db.execute("""CREATE TABLE IF NOT EXISTS test_unlocked_days AS
                      SELECT * FROM local_unlocked_days WHERE 0""")
        db.execute("""CREATE UNIQUE INDEX IF NOT EXISTS test_open_day
                      ON test_unlocked_days(uid,date)""")
    union = 'SELECT * FROM test_unlocked_days UNION ALL ' if orders.TEST_CHECKOUT else ''
    db.execute('CREATE TEMP VIEW IF NOT EXISTS active_days AS '+union+'SELECT * FROM local_unlocked_days')
    where = '' if orders.TEST_CHECKOUT else " WHERE trial_id NOT LIKE 'TEST%'"
    db.execute('CREATE TEMP VIEW IF NOT EXISTS active_trials AS SELECT * FROM local_trial_outcomes'+where)


def debit_table(source):
    return 'test_unlocked_days' if is_test_source(source) else 'local_unlocked_days'
