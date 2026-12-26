"""Build the V007 catalogue from the preceding edition's public configuration."""
from copy import deepcopy
import json
from pathlib import Path

BASE=Path(__file__).resolve().parent
FILES=('app.faf3b29ef307.js','app.css')
STRATEGIES=['今日最佳策略方案','本场比赛优选策略方案','单关策略方案','混合过关策略方案']
PLUS=STRATEGIES+['高价值数据-系统研判可阅','系统模型方案评估']
ASSESSMENT='系统模型算法协助用户评判自选投注方案，给予相关的建议参考。'

def catalogue(original):
    ui=deepcopy(original)
    plans={plan['id']:plan for plan in ui['packages']}
    assert set(plans)=={'pkg_promo_1','pkg_data_month','pkg_data_year','pkg_day','pkg_week','pkg_month','pkg_eval_5'}
    assert ui['cfg']['singleEvalPrice']==9.9
    assert plans['pkg_day']['price']==68 and plans['pkg_month']['price']==1098
    assert plans['pkg_data_month']['price']==19.9 and plans['pkg_data_year']['price']==99
    # Single assessment already has its own cfg-controlled checkout.
    plans['pkg_eval_5'].update(id='pkg_eval_10',name='方案评估会员 · 10次',price=59.9,evalCredits=10,
        features=['AI智能方案评估 10次'],recommended=True,remark=ASSESSMENT)
    for code in ['pkg_data_month','pkg_data_year']:
        yearly=code=='pkg_data_year'
        plans[code].update(features=['当日国内外全赛事赛前数据分析','高价值数据·系统研判'],
                           recommended=yearly,remark='特别推荐，高性价比' if yearly else '')
    plans['pkg_week'].update(id='pkg_pass_10',name='策略会员 · 10次',price=488,strategyUses=10,
        points=10*ui['cfg']['dayCost'],badge='10次策略')
    notes={'pkg_day':'','pkg_week':'特别推荐，开放网站所有功能。','pkg_month':'特别推荐，价格最优，适合高频用户。'}
    for code,remark in notes.items():
        plan=plans[code]
        extended=code in ('pkg_week','pkg_month')
        plan.update(features=PLUS if extended else STRATEGIES, recommended=extended,
                    remark=remark,strategyEvalPerDay=0,systemReport=extended)
        assert plan['strategyUses']*ui['cfg']['dayCost']==plan['points']
    tier=next(tier for tier in ui['tiers'] if tier['id']=='tier_vip')
    tier.update(dailyEvalQuota=0,description='按竞彩日开启策略方案，具体权益以所选套餐为准。')
    return ui

def encode(data):
    return json.dumps(data,ensure_ascii=False,separators=(',',':'),allow_nan=False).encode()

def with_ui(data):
    return encode(catalogue(json.loads(data)))+b'\n'

def render(name,data):
    if name not in FILES:return data
    import my_ui,packages_ui
    data=packages_ui.render(name,my_ui.render(name,data))
    if name!='app.faf3b29ef307.js':return data
    text=data.decode()
    def replace(before,after):
        nonlocal text
        assert text.count(before)==1,(before[:70],text.count(before))
        text=text.replace(before,after)
    replace('if(order.type==="pass")lines.push("每开启一个竞彩日赠', 'if(order.type==="pass"&&order.strategyEvalPerDay>0)lines.push("每开启一个竞彩日赠')
    replace('t.type==="pass"&&"每开启一个竞彩日赠', 't.type==="pass"&&t.strategyEvalPerDay>0&&"每开启一个竞彩日赠')
    replace('每次开启一个竞彩日赠送一次系统一键导入方案评估。已有报告可免费回看。','已有报告可免费回看。')
    replace('  if(["canViewPaidData","canViewGossip",',
            '  if(e==="canViewGossip"&&t.systemReportDates?.includes(date))return true;\n  if(["canViewPaidData","canViewGossip",')
    replace('.includes(kind)?trial:strategy):trial+self;',
            '.includes(kind)?trial:t?.systemReportDates?.includes(date)?self:strategy):trial+self;')
    replace('if(o){await dt({kicker:"PLAN REVIEW",title:"当日策略评估次数已用完"',
            'if(o&&!t.systemReportDates?.includes(context.date)){await dt({kicker:"PLAN REVIEW",title:"当日策略评估次数已用完"')
    replace('当前自选方案评估余额为 0 次。','当前${o?"":"自选"}方案评估余额为 0 次。')
    return text.encode()
