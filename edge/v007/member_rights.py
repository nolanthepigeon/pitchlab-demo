"""Respect the actual package used to open a day, including pre-revision orders."""
FILES=('member_orders.py','local_ledger.py','client_api.py','evaluation.py')

def adapt(name,text):
    def replace(before,after):
        nonlocal text
        if text.count(before)!=1:
            raise ValueError(f"{name} unexpected source at {before[:100]}")
        text=text.replace(before,after,1)
    if name=='member_orders.py':
        replace("                strategyEvalPerDay=item.get('strategyEvalPerDay', 0))",
                """                systemReport=item.get('systemReport', False),
                strategyEvalPerDay=item.get('strategyEvalPerDay', 0))""")
        # Scope the report to the actual order that paid for this day. Other
        # days and the full data membership remain independent of this pass.
        replace("    current.update(points=total * client_api.UI['cfg']['dayCost'],",
                """    report_ids = {right['key'] for right in rights if right.get('systemReport') and right['type']=='pass'}
    report_dates = []
    if report_ids and 'entitlement_id' in {r['name'] for r in db.execute('PRAGMA table_info(local_unlocked_days)')}:
        report_dates = [r['date'] for r in db.execute(
            "SELECT date,entitlement_id FROM local_unlocked_days WHERE uid=? AND entitlement_kind='strategy' ORDER BY date",
            (uid,)) if r['entitlement_id'] in report_ids]
    current.update(systemReportDates=report_dates, points=total * client_api.UI['cfg']['dayCost'],""")
        # _snapshot already freezes strategyEvalPerDay. Old pass purchases
        # without that field used the previous one-assessment-per-day policy.
        replace("                               uses=int(uses), at=right['at']))",
                """                               uses=int(uses), at=right['at'],
                               dailyEval=right['type']=='pass' and right.get('strategyEvalPerDay',1)>0))""")
        replace("    permissions = dict(\n","""    daily_eval = any(item.get('dailyEval') for item in strategies)
    permissions = dict(
""")
        replace("canUsePlanEvaluate=bool(total or trial_eval or self_eval)",
                "canUsePlanEvaluate=bool(daily_eval or trial_eval or self_eval)")
        replace("strategyEvalPerDay=int(bool(paid_strategy)),","strategyEvalPerDay=int(daily_eval),")
    if name=='local_ledger.py':
        replace("""    evaluation_days = {day: int(day not in evaluated_days)
                       for day, source in strategy['sources'].items()
                       if source['kind'] == 'strategy' or source.get('accountingKind') == 'strategy'}""",
                """    included = {item['id'] for item in strategy['items'] if item.get('dailyEval')}
    evaluation_days = {day: int(day not in evaluated_days and source.get('entitlementId') in included)
                       for day, source in strategy['sources'].items()
                       if source['kind'] == 'strategy' or source.get('accountingKind') == 'strategy'}""")
    if name=='client_api.py':
        replace("def completed(match):","""def system_report(account,match):
    return bool(account and match and match.get('matchDate') in account.get('systemReportDates', ()))


def completed(match):""")
        replace("        if not completed(match):","""        report = system_report(account,match)
        if report and 'columnReview' in match['meta']:
            meta['columnReview'] = match['meta']['columnReview']
        if not report and not completed(match):""")
        replace('model=model,gossip=None,liveIntel=None,radar=None',
                "model=model,gossip=match.get('gossip') if report else None,liveIntel=None,radar=None")
        replace("kind == 'article/history' and completed(row)",
                "kind == 'article/history' and (completed(row) or system_report(account,row))")
    if name=='evaluation.py':
        replace("""                    if not view['evalStrategyByDate'].get(day):
                        raise ledger.Invalid('当日系统导入方案评估次数已用完',402)
                    bucket,entitlement_id = 'strategy',origin['entitlementId']""",
                """                    if view['evalStrategyByDate'].get(day):
                        bucket,entitlement_id = 'strategy',origin['entitlementId']
                    elif day in view['systemReportDates']:
                        allowed = ('self','legacy')
                    else:
                        raise ledger.Invalid('当前方案没有可用的评估次数',402)""")
    return text
