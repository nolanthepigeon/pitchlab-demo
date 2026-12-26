"""Build switch shared by V007 test Pages, Worker and desktop packages."""
from pathlib import Path

ENABLED = True
FILES = ('member_orders.py','trial_rewards.py','evaluation.py','local_ledger.py')
SOURCE = Path(__file__).resolve().parent/'api_src'/'sandbox_orders.py'


def adapt(name,text):
    if name not in FILES:
        return text
    def replace(before,after):
        nonlocal text
        if text.count(before)!=1:
            raise ValueError((name, before))
        text=text.replace(before,after,1)

    if name=='member_orders.py':
        # The integration must be explicitly removed before wiring a merchant.
        if ENABLED and "raise Refused('收款服务尚未配置，暂时无法下单', 503)" not in text:
            raise ValueError('Test checkout requires the V007 unconfigured merchant stub')
        replace("CREATE = '/api/pay/orders'",f"""import sandbox_orders

TEST_CHECKOUT = {ENABLED}
TEST_CREATE = '/api/test/checkout'
CREATE = '/api/pay/orders'""")
        replace('return path == CREATE or', 'return (TEST_CHECKOUT and path == TEST_CREATE) or path == CREATE or')
        replace('            _init(db)\n            if path == CREATE:',
                '''            if path == TEST_CREATE:
                return 200, dict(ok=True, order=sandbox_orders.create(db, body, user))
            _init(db)
            if path == CREATE:''')
        replace("              for order in _orders(db, uid)","              for order in _orders(db, uid) + sandbox_orders.history(db, uid)")
        replace("if order.get('status') == 'paid'", "if order.get('status') == 'paid' and not order.get('testOnly')")
        replace("    return {**response, key: current, 'orders': orders}",
                """    orders.extend(test_orders)
    orders.sort(key=lambda item: item['at'], reverse=True)
    return {**response, key: current, 'orders': orders}""")
        replace("        orders = _orders(db, user['id'])","        orders = _orders(db, user['id'])\n        test_orders = sandbox_orders.history(db, user['id'])")
        replace('        report_dates = [r[', '        sandbox_orders.init_days(db)\n        report_dates = [r[')
        replace("FROM local_unlocked_days WHERE uid=? AND entitlement_kind='strategy'",
                "FROM active_days WHERE uid=? AND entitlement_kind='strategy'")
    if name=='local_ledger.py':
        replace("FROM local_unlocked_days d WHERE", "FROM active_days d WHERE")
        replace("SELECT 1 FROM local_unlocked_days WHERE uid=? AND date=?", "SELECT 1 FROM active_days WHERE uid=? AND date=?")
        replace("SELECT 1 FROM local_trial_outcomes WHERE uid=?", "SELECT 1 FROM active_trials WHERE uid=?")
    if name=='trial_rewards.py':
        replace('import member_orders','import member_orders\nfrom sandbox_orders import is_test_source, init_days, debit_table')
        replace('\n\ndef strategy_state(db, uid, now):','    init_days(db)\n\n\ndef strategy_state(db, uid, now):')
        replace('db.execute("""INSERT INTO local_unlocked_days', 'db.execute(f"""INSERT INTO {debit_table(source["id"])}')
        replace("db.execute('UPDATE local_unlocked_days SET", """db.execute(f'UPDATE {debit_table(row["entitlement_id"])} SET""")
        for before,after,count in [('FROM local_unlocked_days','FROM active_days',4),
                                   ('local_unlocked_days.', 'active_days.', 2),
                                   ('FROM local_trial_outcomes','FROM active_trials',3)]:
            assert text.count(before)==count,(before,text.count(before))
            text=text.replace(before,after)
        replace("'SELECT * FROM active_days WHERE uid=? ORDER BY date'",
                '''"SELECT * FROM active_days WHERE uid=? ORDER BY date,entitlement_id LIKE 'TEST%' DESC"''')
        replace("days=days, next=next((item for item in entitlements if remaining[item['id']] > 0), None))",
                """days=list({row['date']:row for row in days}.values()),
                next=min((item for item in entitlements if remaining[item['id']] > 0),
                         key=lambda item: not is_test_source(item['id']), default=None))""")
    if name=='evaluation.py':
        replace("import member_orders","import member_orders\nfrom sandbox_orders import is_test_source")
        replace("""selected = next((right for kind in allowed for right in rights
                                 if right['kind']==kind and right['remaining']>0),None)""",
                """selected = min((right for kind in allowed for right in rights
                                if right['kind']==kind and right['remaining']>0),
                               key=lambda right: not is_test_source(right['id']), default=None)""")
    return text
