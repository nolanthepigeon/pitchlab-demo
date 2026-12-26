"""V007 member cards and checkout, applied to both web bundles."""
from pathlib import Path

FILES = ('app.faf3b29ef307.js', 'app.css')
UI = Path(__file__).resolve().parent / 'ui_src'
RECOMMEND_BADGE = b""".plan[data-pkg-card]>:is(.pl-h,.pl-p,.pkg-remark){margin-inline:-6px}
.plan[data-pkg-card]>.pl-h{margin-block:-3px 3px}
.pl-h .pkg-recommended,.pay h3 .pkg-recommended{color:#211805;background:linear-gradient(110deg,#ffce34,#f7a70a);border-radius:4px;padding:2px 8px;font-size:12px;line-height:18px;font-weight:700;white-space:nowrap;box-shadow:0 3px 10px #f7a70a30}"""
CARD_REMARK = b""".plan .pkg-remark{border-left:3px solid #24d4aa;border-radius:4px;padding:7px 10px;background:linear-gradient(100deg,#0d2c28,#0a1920);color:#def8f3;font-size:12px;line-height:1.65;font-weight:600}"""
RECOMMEND_LAYOUT = b""".pl-h>b:has(>.pkg-recommended),.pay h3:has(>.pkg-recommended){display:grid;grid-template-columns:minmax(0,1fr) max-content;align-items:start;column-gap:6px}
.pl-h>b:has(>.pkg-recommended){width:100%}
.pay h3:has(>.pkg-recommended){padding-right:0}
"""


def without_status_card(text):
    # Only the package drawer loses its summary. My Account owns a separate copy.
    start = text.index('function Ls(')
    end = text.index('function xo()', start)
    drawer = text[start:end]
    values = drawer.index(',{available:d}=fo(i)')
    template = drawer.index(';return`<div class="me">', values)
    card = drawer.index('\n      <div class="me-c">', template)
    after = drawer.index('\n      </div>\n      ${p&&ae', card)
    assert drawer[card:after].count('<div><small>') == 4
    return text[:start] + drawer[:values] + drawer[template:card] + drawer[after:] + text[end:]


def stack_data_benefits(data: bytes) -> bytes:
    rule = b'.me .plan.me-simple-plan ul{grid-template-columns:minmax(0,1fr)}'
    assert data.count(rule)==1
    data_cards = (b'.me .plan[data-pkg-card="pkg_data_month"] ul,'
                  b'.me .plan[data-pkg-card="pkg_data_year"] ul,')
    return data.replace(rule, data_cards + rule, 1)


def render(name, data: bytes) -> bytes:
    if name == 'app.css':
        return stack_data_benefits(data) + b'\n' + RECOMMEND_BADGE + b'\n' + CARD_REMARK + b"""
.pay .pkg-remark{color:var(--gold);font-size:12px;line-height:1.65}
.pay .pkg-remark{margin-bottom:12px}
""" + RECOMMEND_LAYOUT
    if name != FILES[0]:
        return data
    text = data.decode()

    def replace(old, new):
        nonlocal text
        if text.count(old) != 1:
            raise ValueError('Unexpected V007 bundle near ' + old[:70])
        text = text.replace(old, new, 1)

    # The API can return the single assessment separately as cfg.singleEvalPrice.
    # Keep its original quote name and amount fields for server validation.
    replace('price:Number(t||ke.singleEvalPrice),validDays:0,points:0,tierId:"",evalCredits:1}',
            'price:Number(t||ke.singleEvalPrice),validDays:0,points:0,tierId:"",evalCredits:1,'
            'features:["AI智能方案评估 1次"],recommended:false,'
            'remark:"系统模型算法协助用户评判自选投注方案，给予相关的建议参考。"}')
    replace('e==="eval"&&a.unshift(gs())',
            'e==="eval"&&!a.some(r=>r.cycleType==="eval_single")&&a.unshift(gs())')
    replace('e.push(gs());let s=e.map(n=>',
            'if(!e.some(n=>n.cycleType==="eval_single"))e.push(gs());let s=e.map(n=>')
    replace('i=s||(n?gs():yo(F()).find(h=>h.id===t))',
            'i=s||yo(F()).find(h=>h.id===t)||(n&&gs())')

    # Feed both views from one description without changing the order payload.
    replace('function membershipPlanDescription(t){return Dr(t)}', '')
    replace('${Nr(p)}', '${Nr(p,true)}')
    replace('n=Os("会员中心",()=>{', 'n=Os("会员充值",()=>{')
    replace('class="plan${us(r)?" me-simple-plan":""}"', 'class="plan${us(r)||p.singleColumn?" me-simple-plan":""}"')
    start = text.index('function Dr(t){')
    end = text.index('async function wo(', start)
    replace(text[start:end], (UI / 'packages.js').read_text() + '\n')
    replace('<div class="pl-h"><b>${m(p.title)}</b></div>',
            '<div class="pl-h"><b>${packageHeading(p)}</b></div>')
    replace('l=Dr(i),r=Nr(l)', 'l=checkoutDescription(i),r=Nr(l)')
    replace('kicker:"CHECKOUT",title:l.title,cls:"pay"',
            'kicker:"CHECKOUT",title:packageHeading(l),cls:"pay"')
    replace('u=[l.unit,e&&`开启 ${Qt(e).label} 分析 · 使用 1 次`].filter(Boolean).map(h=>`<span>${h}</span>`).join("")',
            'u=`<span>${m(l.unit)}</span>`')

    # Remove only the list in the packages drawer. The account order view and
    # the existing pending trial resume action both use the old order handlers.
    replace('r=S.orders.filter(c=>c.uid===i.id).sort((c,f)=>f.at-c.at),p=t||i.currentDate',
            'p=t||i.currentDate')
    start = text.index('\n      <h4 class="sub">订单记录</h4>', text.index('function Ls('))
    end = text.index('\n    </div>`},{kicker:"PACKAGES"', start)
    text = text[:start] + text[end:]
    return without_status_card(text).encode()

def update_checkout_labels(blob):
    """Verify the delta from the previous V007 without changing prices or order details."""
    text=blob.decode()
    js=(UI/'packages.js').read_text()
    helper=js[js.index('function checkoutDescription(t){'):js.index('function packageHeading(plan){')]
    assert text.count('function packageHeading(plan){')==1 and text.count('l=Dr(i),r=Nr(l)')==1
    text=text.replace('function packageHeading(plan){',helper+'function packageHeading(plan){')
    return text.replace('l=Dr(i),r=Nr(l)','l=checkoutDescription(i),r=Nr(l)').encode()
