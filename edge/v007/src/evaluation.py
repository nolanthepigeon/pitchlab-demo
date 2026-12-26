"""Authenticated, persisted M0 evaluations and atomic entitlement consumption."""
import hashlib
import json
import re
import secrets
import sqlite3

import client_api
import local_accounts
import local_ledger as ledger
import member_orders
from sandbox_orders import is_test_source
import m0_evaluation
import strategy_service

PATH = '/api/plans/evaluate'


def init(db):
    db.execute("""CREATE TABLE IF NOT EXISTS local_evaluations (
        uid TEXT NOT NULL, id TEXT NOT NULL, source TEXT NOT NULL,
        bucket TEXT NOT NULL, entitlement_id TEXT NOT NULL, day TEXT NOT NULL,
        signature TEXT NOT NULL, request_id TEXT NOT NULL, result TEXT NOT NULL,
        created INTEGER NOT NULL,
        PRIMARY KEY(uid,id), UNIQUE(uid,signature), UNIQUE(uid,request_id))""")
    db.execute("""CREATE UNIQUE INDEX IF NOT EXISTS one_strategy_evaluation_per_day
        ON local_evaluations(uid,day) WHERE bucket='strategy'""")


def history(account, params):
    if not account:
        return 401, dict(ok=False, msg='请先登录')
    with local_accounts.connect(write=True) as db:
        init(db)
        query = 'SELECT result FROM local_evaluations WHERE uid=?'
        values = [account['id']]
        if params.get('id'):
            query += ' AND id=?'
            values.append(params['id'][0])
        query += ' ORDER BY created DESC,id DESC'
        return 200, dict(ok=True, evaluations=[json.loads(row['result']) for row in db.execute(query,values)])


def request_signature(body, source):
    legs, passes, mult = body.get('legs'), body.get('passes'), body.get('multiple')
    if not isinstance(legs,list) or not 1<=len(legs)<=ledger.MAX_NOTES or not all(
        isinstance(leg,dict) and type(leg.get('m')) is int and isinstance(leg.get('play'),str)
        and type(leg.get('opt')) is int and type(leg.get('sp')) in (float,int) for leg in legs
    ) or not isinstance(passes,list) or not all(isinstance(p,str) for p in passes) or type(mult) is not int:
        raise ledger.Invalid('请核对投注选项、过关方式与倍数')
    normalized = strategy_service.signature(legs,passes,mult)
    return hashlib.sha256(ledger.packed([source,normalized]).encode()).hexdigest()


def evaluate(body, account, feed):
    if not account:
        return 401, dict(ok=False,msg='请先登录')
    uid = account['id']
    now = ledger.now_ms()
    try:
        source = body.get('source', 'custom')
        if source not in ('custom','match','daily'):
            raise ledger.Invalid('方案来源无效')
        request_id = body.get('requestId')
        if not isinstance(request_id,str) or not re.fullmatch(r'[A-Za-z0-9_-]{1,128}',request_id):
            raise ledger.Invalid('评估请求无效')
        sig = request_signature(body,source)
        with local_accounts.connect(write=True) as db:
            ledger.init(db)
            init(db)
            records = ledger.rows(db,uid,feed,now)
            view = ledger.public_user(db,account,records,feed,now)
            prior = db.execute('SELECT signature,result FROM local_evaluations WHERE uid=? AND request_id=?',
                               (uid,request_id)).fetchone()
            if prior and prior['signature'] != sig:
                raise ledger.Invalid('该评估已处理，请核对方案',409)
            if not prior:
                prior = db.execute('SELECT result FROM local_evaluations WHERE uid=? AND signature=?',(uid,sig)).fetchone()
            if prior:
                return 200,dict(ok=True,user=view,evaluation=dict(json.loads(prior['result']),reused=True))
            if not view.get('profile'):
                raise ledger.Invalid('请先完善个人风控档案',403)
            if not strategy_service.fresh(feed,now):
                raise ledger.Invalid('等待实时赛程数据更新后再评估，未扣次数',409)
            legs,notes,stake,_ = ledger.prepare(body,feed,now)
            matches = {m['id']:m for m in feed['matches']}
            if not all(strategy_service.valid_model(matches[leg['m']],now,leg['play']) for leg in legs):
                raise ledger.Invalid('所选赛事的 M0 赛前概率尚未同步至当前报价，未扣次数',409)
            dates = {leg['matchDate'] for leg in legs}
            day = next(iter(dates)) if len(dates)==1 else ''
            rights = member_orders.evaluation_entitlements(db,uid,now)
            entitlement_id = None
            if source != 'custom':
                if day != view.get('currentDate') or not strategy_service.verify_plan(
                    view,feed,legs,body['passes'],body['multiple'],source,now,body.get('strategyToken')
                ):
                    raise ledger.Invalid('系统导入方案已更新，请重新一键导入',409)
                origin = view['strategySources'].get(day, {})
                if origin.get('kind') == 'strategy' or origin.get('accountingKind') == 'strategy':
                    if view['evalStrategyByDate'].get(day):
                        bucket,entitlement_id = 'strategy',origin['entitlementId']
                    elif day in view['systemReportDates']:
                        allowed = ('self','legacy')
                    else:
                        raise ledger.Invalid('当前方案没有可用的评估次数',402)
                elif origin.get('kind') in ('trial','trial_bonus'):
                    allowed = ('trial',)
                else:
                    raise ledger.Invalid('当前方案没有可用的评估权益',402)
            else:
                allowed = ('trial','self','legacy')
            if entitlement_id is None:
                selected = min((right for kind in allowed for right in rights
                                if right['kind']==kind and right['remaining']>0),
                               key=lambda right: not is_test_source(right['id']), default=None)
                if not selected:
                    raise ledger.Invalid('当前方案没有可用的评估次数',402)
                bucket,entitlement_id = selected['kind'],selected['id']
            metrics,diagnosis = m0_evaluation.estimate(view,feed,legs,notes,stake,body['multiple'],now)
            eid = 'ev'+secrets.token_hex(12)
            result = dict(id=eid,userId=uid,provider='m0',createdAt=now,legs=legs,passes=body['passes'],
                          multiple=body['multiple'],stake=stake,metrics=metrics,diagnosis=diagnosis,
                          quotaSource='custom' if bucket in ('self','legacy') else bucket,source=source,
                          model='M0-v1',sourceAt=min(matches[leg['m']]['meta']['analysis']['sourceAt'] for leg in legs),reused=False)
            db.execute('INSERT INTO local_evaluations VALUES(?,?,?,?,?,?,?,?,?,?)',
                       (uid,eid,source,bucket,entitlement_id,day,sig,request_id,ledger.packed(result),now))
            return 200,dict(ok=True,user=ledger.public_user(db,account,records,feed,now),evaluation=result)
    except ledger.Invalid as error:
        data = dict(ok=False,msg=str(error))
        if error.status == 402:
            data.update(singleEvalPrice=client_api.UI['cfg']['singleEvalPrice'],
                        evalPackages=[p for p in client_api.UI['packages'] if p['cycleType']=='eval_pack'])
        return error.status,data
    except sqlite3.Error:
        return 503,dict(ok=False,msg='评估服务暂不可用，请稍后核对评估历史')
