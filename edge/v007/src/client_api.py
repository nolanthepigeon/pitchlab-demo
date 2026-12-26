"""Same-origin public responses and per-account preferences.

Only the HTTP handler supplies authenticated identities. Public exports omit them.
"""
import json
import re
import sqlite3
from urllib.parse import parse_qs, urlsplit

import database
import public_matches


UI = {'ok': True, 'smsProvider': 'disabled', 'payProvider': 'manual_qr', 'tiers': [{'id': 'tier_trial', 'name': '基础用户', 'badgeColor': '#64748b', 'description': '注册后可查看免费赛事数据。', 'dailyEvalQuota': 0, 'permissions': {'canViewAiAnalysis': False, 'canViewGossip': False, 'canViewBias': False, 'canUseAutoRecommend': False, 'canUsePlanEvaluate': False, 'canUseLiveIntel': False, 'canViewPaidData': False}, 'isDefault': True, 'sortOrder': 10, 'createdAt': 1797530248730, 'updatedAt': 1797831682660}, {'id': 'tier_basic', 'name': '轻享版', 'badgeColor': '#38bdf8', 'description': '历史配置，保留旧记录。', 'dailyEvalQuota': 0, 'permissions': {'canViewAiAnalysis': False, 'canViewGossip': False, 'canViewBias': False, 'canUseAutoRecommend': False, 'canUsePlanEvaluate': False, 'canUseLiveIntel': False, 'canViewPaidData': False}, 'isDefault': False, 'sortOrder': 20, 'createdAt': 1797530248730, 'updatedAt': 1797675743072}, {'id': 'tier_data', 'name': '数据会员', 'badgeColor': '#38bdf8', 'description': '订阅期内可查阅免费及付费数据内容。', 'dailyEvalQuota': 0, 'permissions': {'canViewAiAnalysis': False, 'canViewGossip': True, 'canViewBias': True, 'canUseAutoRecommend': False, 'canUsePlanEvaluate': False, 'canUseLiveIntel': True, 'canViewPaidData': True}, 'isDefault': False, 'sortOrder': 20, 'createdAt': 1797680163865, 'updatedAt': 1797680163865}, {'id': 'tier_pro', 'name': '尊享进阶', 'badgeColor': '#20d39a', 'description': '历史配置，保留旧记录。', 'dailyEvalQuota': 0, 'permissions': {'canViewAiAnalysis': False, 'canViewGossip': False, 'canViewBias': False, 'canUseAutoRecommend': False, 'canUsePlanEvaluate': False, 'canUseLiveIntel': False, 'canViewPaidData': False}, 'isDefault': False, 'sortOrder': 30, 'createdAt': 1797530248730, 'updatedAt': 1797680163865}, {'id': 'tier_vip', 'name': '策略会员', 'badgeColor': '#f59e0b', 'description': '按竞彩日开启策略方案，具体权益以所选套餐为准。', 'dailyEvalQuota': 0, 'permissions': {'canViewAiAnalysis': True, 'canViewGossip': False, 'canViewBias': False, 'canUseAutoRecommend': True, 'canUsePlanEvaluate': True, 'canUseLiveIntel': False, 'canViewPaidData': False}, 'isDefault': False, 'sortOrder': 40, 'createdAt': 1797530248730, 'updatedAt': 1797831682660}], 'packages': [{'id': 'pkg_promo_1', 'name': '试用会员', 'cycleType': 'promo_pass', 'price': 1, 'originalPrice': 0, 'validDays': 0, 'points': 50, 'tierId': 'tier_vip', 'evalCredits': 5, 'badge': '每账号限享一次', 'features': ['每账号限购一次', '5次策略权益，不限时间', '5天全站数据', '5次AI方案评估'], 'enabled': True, 'sortOrder': 5, 'createdAt': 1797680163865, 'updatedAt': 1797831682660, 'strategyUses': 5, 'dataDays': 5, 'strategyEvalPerDay': 0}, {'id': 'pkg_data_month', 'name': '数据会员 · 月卡', 'cycleType': 'month', 'price': 19.9, 'originalPrice': 0, 'validDays': 30, 'points': 0, 'tierId': 'tier_data', 'evalCredits': 0, 'badge': '数据畅看', 'features': ['当日国内外全赛事赛前数据分析', '高价值数据·系统研判'], 'enabled': True, 'sortOrder': 15, 'createdAt': 1797680163865, 'updatedAt': 1797831682660, 'strategyUses': 0, 'dataDays': 30, 'strategyEvalPerDay': 0, 'recommended': False, 'remark': ''}, {'id': 'pkg_data_year', 'name': '数据会员 · 年卡', 'cycleType': 'year', 'price': 99, 'originalPrice': 0, 'validDays': 365, 'points': 0, 'tierId': 'tier_data', 'evalCredits': 0, 'badge': '全年数据', 'features': ['当日国内外全赛事赛前数据分析', '高价值数据·系统研判'], 'enabled': True, 'sortOrder': 20, 'createdAt': 1797680163865, 'updatedAt': 1797831682660, 'strategyUses': 0, 'dataDays': 365, 'strategyEvalPerDay': 0, 'recommended': True, 'remark': '特别推荐，高性价比'}, {'id': 'pkg_day', 'name': '策略会员 · 单次', 'cycleType': 'pass', 'price': 68, 'originalPrice': 0, 'validDays': 0, 'points': 10, 'tierId': 'tier_vip', 'evalCredits': 0, 'badge': '1次策略', 'features': ['今日最佳策略方案', '本场比赛优选策略方案', '单关策略方案', '混合过关策略方案'], 'enabled': True, 'sortOrder': 30, 'createdAt': 1797530248730, 'updatedAt': 1797831682660, 'strategyUses': 1, 'dataDays': 0, 'strategyEvalPerDay': 0, 'recommended': False, 'remark': '', 'systemReport': False}, {'id': 'pkg_pass_10', 'name': '策略会员 · 10次', 'cycleType': 'pass', 'price': 488, 'originalPrice': 0, 'validDays': 0, 'points': 100, 'tierId': 'tier_vip', 'evalCredits': 0, 'badge': '10次策略', 'features': ['今日最佳策略方案', '本场比赛优选策略方案', '单关策略方案', '混合过关策略方案', '高价值数据-系统研判可阅', '系统模型方案评估'], 'enabled': True, 'sortOrder': 40, 'createdAt': 1797530248730, 'updatedAt': 1797831682660, 'strategyUses': 10, 'dataDays': 0, 'strategyEvalPerDay': 0, 'recommended': True, 'remark': '特别推荐，开放网站所有功能。', 'systemReport': True}, {'id': 'pkg_month', 'name': '策略会员 · 30次', 'cycleType': 'pass', 'price': 1098, 'originalPrice': 0, 'validDays': 0, 'points': 300, 'tierId': 'tier_vip', 'evalCredits': 0, 'badge': '30次策略', 'features': ['今日最佳策略方案', '本场比赛优选策略方案', '单关策略方案', '混合过关策略方案', '高价值数据-系统研判可阅', '系统模型方案评估'], 'enabled': True, 'sortOrder': 50, 'createdAt': 1797530248730, 'updatedAt': 1797831682660, 'strategyUses': 30, 'dataDays': 0, 'strategyEvalPerDay': 0, 'recommended': True, 'remark': '特别推荐，价格最优，适合高频用户。', 'systemReport': True}, {'id': 'pkg_eval_10', 'name': '方案评估会员 · 10次', 'cycleType': 'eval_pack', 'price': 59.9, 'originalPrice': 0, 'validDays': 0, 'points': 0, 'tierId': '', 'evalCredits': 10, 'badge': '按次加购', 'features': ['AI智能方案评估 10次'], 'enabled': True, 'sortOrder': 60, 'createdAt': 1797530248730, 'updatedAt': 1797831682660, 'strategyUses': 0, 'dataDays': 0, 'strategyEvalPerDay': 0, 'recommended': True, 'remark': '系统模型算法协助用户评判自选投注方案，给予相关的建议参考。'}], 'me': None, 'isAdmin': False, 'cfg': {'siteName': '稳茵量化风控沙盘', 'siteEnName': 'WENYIN QUANT', 'siteSubtitle': '用量化仓位与概率优势，实现虚拟资产的曲线增长', 'siteTagline': '竞彩足球 AI 研判与虚拟资产量化管理', 'footerDisclaimer': '', 'aiName': '稳茵 AI', 'csWechat': 'WenYin_Quant', 'csHours': '每日 09:00 – 23:00（赛事日实时在线）', 'csQr': 'data:image/svg+xml;base64,PHN2ZyB4bWxucz0iaHR0cDovL3d3dy53My5vcmcvMjAwMC9zdmciIHZpZXdCb3g9IjAgMCAxODAgMTgwIiB3aWR0aD0iMTgwIiBoZWlnaHQ9IjE4MCI+CiAgICAgIDxyZWN0IHdpZHRoPSIxODAiIGhlaWdodD0iMTgwIiBmaWxsPSIjZmZmZmZmIi8+CiAgICAgIDxyZWN0IHg9IjE0IiB5PSIxNCIgd2lkdGg9IjQ0IiBoZWlnaHQ9IjQ0IiBmaWxsPSJub25lIiBzdHJva2U9IiMxMTEiIHN0cm9rZS13aWR0aD0iOCIvPgogICAgICA8cmVjdCB4PSIyOCIgeT0iMjgiIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgZmlsbD0iIzExMSIvPgogICAgICA8cmVjdCB4PSIxMjIiIHk9IjE0IiB3aWR0aD0iNDQiIGhlaWdodD0iNDQiIGZpbGw9Im5vbmUiIHN0cm9rZT0iIzExMSIgc3Ryb2tlLXdpZHRoPSI4Ii8+CiAgICAgIDxyZWN0IHg9IjEzNiIgeT0iMjgiIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgZmlsbD0iIzExMSIvPgogICAgICA8cmVjdCB4PSIxNCIgeT0iMTIyIiB3aWR0aD0iNDQiIGhlaWdodD0iNDQiIGZpbGw9Im5vbmUiIHN0cm9rZT0iIzExMSIgc3Ryb2tlLXdpZHRoPSI4Ii8+CiAgICAgIDxyZWN0IHg9IjI4IiB5PSIxMzYiIHdpZHRoPSIxNiIgaGVpZ2h0PSIxNiIgZmlsbD0iIzExMSIvPgogICAgICA8cmVjdCB4PSI3NCIgeT0iMjAiIHdpZHRoPSIxMCIgaGVpZ2h0PSIxMCIgZmlsbD0iIzExMSIvPjxyZWN0IHg9Ijk0IiB5PSIyMCIgd2lkdGg9IjEwIiBoZWlnaHQ9IjEwIiBmaWxsPSIjMTExIi8+CiAgICAgIDxyZWN0IHg9Ijc0IiB5PSI0MiIgd2lkdGg9IjE4IiBoZWlnaHQ9IjEwIiBmaWxsPSIjMTExIi8+PHJlY3QgeD0iNzQiIHk9Ijc0IiB3aWR0aD0iMzIiIGhlaWdodD0iMzIiIGZpbGw9IiMwZWE1ZTkiLz4KICAgICAgPHJlY3QgeD0iMjAiIHk9Ijc4IiB3aWR0aD0iMzYiIGhlaWdodD0iMTAiIGZpbGw9IiMxMTEiLz48cmVjdCB4PSIxMjQiIHk9Ijc4IiB3aWR0aD0iNDIiIGhlaWdodD0iMTAiIGZpbGw9IiMxMTEiLz4KICAgICAgPHJlY3QgeD0iNzQiIHk9IjEyNiIgd2lkdGg9IjE0IiBoZWlnaHQ9IjE0IiBmaWxsPSIjMTExIi8+PHJlY3QgeD0iMTAyIiB5PSIxMjYiIHdpZHRoPSIxOCIgaGVpZ2h0PSIxOCIgZmlsbD0iIzExMSIvPgogICAgICA8cmVjdCB4PSIxMzIiIHk9IjEzMCIgd2lkdGg9IjMwIiBoZWlnaHQ9IjEwIiBmaWxsPSIjMTExIi8+PHJlY3QgeD0iNzYiIHk9IjE1MiIgd2lkdGg9IjQ0IiBoZWlnaHQ9IjEyIiBmaWxsPSIjMTExIi8+CiAgICA8L3N2Zz4=', 'trialDays': 0, 'defaultVirtualBudget': 10000, 'dayCost': 10, 'trialPoints': 0, 'defaultDrawdown': 12, 'defaultStakePct': 3, 'minStakeYuan': 10, 'smallBankrollCapPct': 20, 'tighten': 10, 'trialDailyEvalQuota': 0, 'singleEvalPrice': 9.9, 'memberFee': 0, 'subFee': 258, 'copy': {'breaker': ['冷静提示', '本次投入 {amount} 元，是建议金额的 {times} 倍。连续波动后盲目放大投入，是资金曲线最常见的回撤来源，建议参考系统风控金额执行。'], 'packageWelcome': ['套餐已生效', '您购买的「{pkgName}」已成功入账！会员权益有效期至 {until}，祝您模拟演练顺利。'], 'recoveryWin': ['逆袭战报 · 虚拟账户重回盈利', '感谢您始终信任 {ai}！您的虚拟账户已从阶段低点 {low} 稳步回升至 {net}（收益率 {ret}）。长期纪律配仓与冷静风控正在兑现复利价值，继续保持节奏！'], 'subWelcome': ['策略套餐已生效', '分析权益已到账，有效期至 {until}。'], 'trialEnd': ['试用期已完成', '虚拟账户收益率 {ret}。欢迎按需选购适合您的策略套餐卡，持续体验全量量化研判与风控追踪。'], 'trialWin': ['试用期战报', '{name}，免费试用期已完成。虚拟账户收益率 {ret}，最大回撤 {dd}。可按需选购单日、周度或月度策略卡继续全程研判。']}}, 'notifications': [], 'orders': [], 'adminName': ''}
UNAVAILABLE={'ok':False, 'msg':'本机未连接原站账户或交易服务。'}
MUTATIONS={'/api/me/follows','/api/notifications/read'}


def follows(who, change=None):
    """The HTTP handler resolves who from a verified session, never from the body."""
    if not who:
        return {'ok':False,'msg':'请先登录'}
    conn=sqlite3.connect(database.DB,timeout=5)
    try:
        with conn:
            conn.execute('CREATE TABLE IF NOT EXISTS local_follow (profile TEXT PRIMARY KEY, items TEXT, alerts INTEGER)')
            if change is not None:
                conn.execute('BEGIN IMMEDIATE')
            row=conn.execute('SELECT items,alerts FROM local_follow WHERE profile=?',(who,)).fetchone()
            ids,alerts=(json.loads(row[0]),bool(row[1])) if row else ([],True)
            if change is not None:
                if type(change.get('planAlerts')) is bool:
                    alerts=change['planAlerts']
                if type(change.get('mid')) is int and type(change.get('follow')) is bool:
                    mid=change['mid']
                    ids=[i for i in ids if i!=mid]
                    if change['follow']:
                        ids.append(mid)
                conn.execute('INSERT OR REPLACE INTO local_follow VALUES(?,?,?)',(who,json.dumps(ids),int(alerts)))
            return dict(ok=True,mids=ids,planAlerts=alerts)
    finally:
        conn.close()


def mutation(path, body, who, data):
    if path=='/api/me/follows' and who:
        if 'mid' in body and not any(x['id']==body['mid'] for x in data['matches']):
            return dict(ok=False,msg='未找到比赛')
        return follows(who,body)
    if path=='/api/notifications/read' and who:
        return dict(ok=True,notifications=[])
    return UNAVAILABLE


def paid_data(account):
    return bool(account and account.get('permissions', {}).get('canViewPaidData'))


def system_report(account,match):
    return bool(account and match and match.get('matchDate') in account.get('systemReportDates', ()))


def completed(match):
    return bool(match and (match.get('settled') or match.get('resultCalibrated')
                           or match.get('meta', {}).get('voided')))


def user_matches(data, account):
    if paid_data(account):
        return data
    # Keep public odds, M0 probabilities and ordinary sports data available.
    # Commercial articles and editorial review fields require data membership.
    chart_access = bool(account and account.get('id'))
    hidden_meta = ('columnReview',) if chart_access else ('columnReview','radarAxis6','radar')
    matches = []
    for match in data['matches']:
        meta = {k:v for k,v in match['meta'].items() if k not in hidden_meta}
        if chart_access:
            raw = match.get('model') or {}
            meta['chartModel'] = {'lambda': raw.get('lambda'), 'grid': (raw.get('model') or {}).get('grid')}
        report = system_report(account,match)
        if report and 'columnReview' in match['meta']:
            meta['columnReview'] = match['meta']['columnReview']
        if not report and not completed(match):
            meta.pop('predictionHistory', None)
        model = {k:v for k,v in match.get('model',{}).items()
                 if k not in ('lambda','rawSpf','rawRq','relEdge')}
        model['model'] = {k:v for k,v in model.get('model',{}).items() if k != 'grid'}
        # Marginals serve the four strategy cards, combinations and calculator.
        matches.append(dict(match,meta=meta,model=model,
                            gossip=match.get('gossip') if report else None,
                            liveIntel=match.get('liveIntel') if chart_access else None,
                            radar=match.get('radar') if chart_access else None))
    return dict(data,matches=matches)


def read(url,data,*,account=None):
    who = account and account['id']
    split=urlsplit(url)
    path=split.path
    params=parse_qs(split.query)
    if path=='/api/bootstrap':
        return dict(UI,**user_matches(data,account),me=account)
    if path=='/api/matches':
        return dict(ok=True,**user_matches(data,account))
    if path=='/api/matches/status':
        return dict(ok=True,feed=data['feed'])
    if path=='/api/me':
        if not account:
            return dict(ok=False,msg='请先登录')
        return dict(ok=True,user=account,orders=[],notifications=[],tiers=UI['tiers'])
    if path=='/api/me/follows':
        return follows(who)
    if path=='/api/packages':
        return dict(ok=True,packages=UI['packages'],dayCost=UI['cfg']['dayCost'],
                    singleEvalPrice=UI['cfg']['singleEvalPrice'])
    if path=='/api/tiers':
        return dict(ok=True,tiers=UI['tiers'])
    if path=='/api/notifications':
        return dict(ok=True,notifications=[])
    if path=='/api/admin/me':
        return dict(ok=True,isAdmin=False,adminName='')
    if path=='/api/me/archive' and who:
        return dict(ok=True,items=[],total=0,page=1,pageSize=16)
    if path=='/api/plans/evaluations' and who:
        return dict(ok=True,evaluations=[])
    hit=re.fullmatch(r'/api/matches/(\d{1,9})/(bias|intel|article/[\w-]{1,48})',path)
    if hit:
        mid,kind=hit.groups()
        row=next((r for r in data['matches'] if r['id']==int(mid)),None)
        if kind == 'article/history' and not row:
            return public_matches.article(row, 'history')
        match_data = who and kind in ('bias', 'intel')
        history = kind == 'article/history' and (completed(row) or system_report(account,row))
        if not (match_data or history or paid_data(account)):
            # The public intel endpoint also supplies only basic sports information.
            if kind == 'intel':
                return dict(ok=bool(row),intel=None)
            return dict(ok=False,msg='该内容需要数据会员',permissionRequired=True)
        if kind=='bias':
            import match_heat
            return match_heat.bias(row,params.get('play',['spf'])[0])
        if kind=='intel':
            return public_matches.intel(row)
        return public_matches.article(row,kind.split('/')[1])
    return None


def offline(data):
    """Export public replies only. Never read accounts, cookies or saved choices."""
    paths=['/api/'+k for k in ('bootstrap','matches','matches/status','me','packages','tiers',
                               'notifications','admin/me','me/archive','plans/evaluations')]
    for row in data['matches']:
        prefix='/api/matches/'+str(row['id'])+'/'
        paths.extend(prefix+k for k in ['intel','bias?play=spf','bias?play=rq','article/history'])
    return {k:read(k,data) for k in paths}
