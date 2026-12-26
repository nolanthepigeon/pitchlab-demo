"""V007 account and ledger drawers. Apply before moving orders out of packages_ui."""
from pathlib import Path

UI = Path(__file__).resolve().parent / 'ui_src'
FILES = ('app.faf3b29ef307.js', 'app.css')

CSS = """
.my-account{display:flex;flex-direction:column;gap:24px}
.my-account>details{padding:14px 16px;border:1px solid var(--ln2);border-radius:10px;background:#0d0f13}
.my-account summary{display:flex;align-items:center;cursor:pointer;list-style:none;font-size:14px;font-weight:600;line-height:1.5}
.my-account summary::-webkit-details-marker{display:none}
.my-account .my-action{margin-left:auto;color:var(--dim);font-size:12px;font-weight:400}
.my-account details[open]>summary .my-action span:first-child,
.my-account details:not([open])>summary .my-action span:last-child{display:none}
.my-account>details>summary .my-action:after{content:"▾";display:inline-block;margin-left:5px}
.my-account>details:not([open])>summary .my-action:after{transform:rotate(-90deg)}
.my-account details details{margin-top:9px;border:1px dashed #30343c;border-radius:8px;background:#15171b}
.my-account details details>summary{padding:10px 14px;font-size:13px;font-weight:500;color:#c4ced9}
.my-account details details>summary:before{content:"▸";margin-right:6px}
.my-account details details[open]>summary:before{transform:rotate(90deg)}
.my-account .my-stats{display:grid;grid-template-columns:repeat(3,minmax(0,1fr));gap:9px;margin:10px 0 0;padding:0;list-style:none}
.my-account .my-wallet{grid-template-columns:repeat(4,minmax(0,1fr))}
.my-account .my-stats>*{display:flex;flex-direction:column;gap:2px;padding:10px;border:1px solid #2c3038;border-radius:8px;background:#16181c}
.my-account .my-stats b{font:600 16px/1.4 var(--num);overflow-wrap:anywhere}
.my-account .my-usage li:first-child b{color:var(--gold)}
.my-account .my-usage li:nth-child(2) b{color:var(--cyan)}
.my-account .my-usage li:last-child b{color:var(--dim)}
.my-account .prof{margin-top:10px}
.my-account .me-c,.my-account .olist,.my-account details details>.hint{margin:0 10px 10px}
.my-account .me-c{grid-template-columns:repeat(2,minmax(0,1fr))}
.my-account .me-c b{white-space:normal;overflow-wrap:anywhere}
.my-account .olist div{grid-template-columns:minmax(0,1fr) auto auto}
.my-account .olist span{overflow-wrap:anywhere}
.my-account .olist button{display:block;margin-top:6px}
.ledger-drawer .k-dbody{min-height:0;overflow:hidden}
.ledger-overview,.ledger-rows{display:flex;flex-direction:column;gap:12px;overflow-y:auto;overscroll-behavior:contain}
.ledger-overview{flex:none;max-height:70%}
.ledger-rows{flex:1;min-height:0}
.ledger-overview>*,.ledger-rows>*{flex:none}
@media(max-width:520px){
  .my-account>details{padding:12px 10px}
  .my-account .my-stats{gap:5px}
  .my-account .my-stats>*{padding:8px 5px}
  .my-account .my-stats b{font-size:14px}
  .my-account .my-wallet{grid-template-columns:repeat(2,minmax(0,1fr))}
  .my-account .olist div{grid-template-columns:minmax(0,1fr) auto;gap:4px 10px}
  .my-account .olist small{grid-column:1/-1;grid-row:2}
  .my-account .olist b{grid-column:2;grid-row:1}
  .my-account .sum.s4,.ledger-overview .sum.s4{grid-template-columns:repeat(2,minmax(0,1fr))}
  .my-account .led-goal,.ledger-overview .led-goal{grid-template-columns:repeat(3,minmax(0,1fr));overflow-wrap:anywhere}
}
"""


def render(name, data: bytes) -> bytes:
    if name == 'app.css':
        return data + CSS.encode()
    if name != FILES[0]:
        return data
    text = data.decode()

    def replace(old, new):
        nonlocal text
        if text.count(old) != 1:
            raise ValueError('Unexpected account markup near ' + old[:60])
        text = text.replace(old, new, 1)

    replace('data-a="profile" title="风险档案"', 'data-a="profile" title="我的"')
    replace('<span>档案</span></button>', '<span>我的</span></button>')
    # Keep the direct profile shortcut in the daily report.
    replace('case"profile":Ip();break;', 'case"profile":Ip(!e.closest(".tb"));break;')

    # Use the original status markup and order presentation (including go / Ia).
    plans = text[text.index('function Ls('):text.index('function xo()')]
    status_values = plans[plans.index('{available:d}=fo(i)'):plans.index(';return`<div class="me">')]
    status = plans[plans.index('<div class="me-c">'):plans.index('\n      </div>\n      ${p&&ae')]
    orders = plans[plans.index('${r.length?'):plans.index('\n    </div>`},{kicker:"PACKAGES"')]
    helpers = (
        'function accountMembership(i){const ' + status_values + ';return `' + status + '`}\n'
        'function accountOrders(i){const r=S.orders.filter(c=>c.uid===i.id).sort((c,f)=>f.at-c.at);'
        'return `' + orders + '`}\n'
    )

    # Keep the full goal and metrics block in the independent ledger.
    start = text.index('function xo()')
    end = text.index('function Vr(', start)
    ledger = text[start:end]
    values = ledger[ledger.index('a=_t(s),n='):ledger.index(',r=ua(s)')]
    bets = 'i=s.bets.slice().reverse()'
    metrics = ledger[ledger.index('<div class="led-goal">'):ledger.index('\n    <div class="eq big">')]
    helpers += 'function ledgerOverview(s,p=""){const ' + values.replace(bets+',', '') + ';return `' + metrics + '`}\n'
    replace(values, bets)
    replace(metrics, '<div class="ledger-overview">${ledgerOverview(s,p)}')
    replace('<h4 class="sub">投注记录</h4>\n    <div class="recent">',
            '</div><h4 class="sub">投注记录</h4>\n    <div class="ledger-rows"><div class="recent">')
    replace('`},{kicker:"LEDGER",width:560});S.onboarded',
            '</div>`},{kicker:"LEDGER",width:560});e.classList.add("ledger-drawer");S.onboarded')

    # Preserve both legacy risk fields and compact three-field profiles. The
    # restore controls are bound again whenever /api/me refreshes the drawer.
    start = text.index('function Ip()')
    end = text.index('function Tp()', start)
    old = text[start:end]
    fields = old[old.index('e=t.profile,s='):old.index('    <div class="ticket-cases">\n      <b>账户安全')]
    restore = old[old.index('for(let{risk:'):old.index('let u=d.querySelector("[data-set-pwd]")')]
    restore = restore.replace('h.onclick=async', 'if(!h)continue;h.onclick=async')
    helpers += (
        'function accountProfile(t){if(!t.profile||firstProfileMissing(t))return null;let ' + fields +
        '</div>`;return {html:p,limits:l}}\n'
        'function bindAccountProfile(d,t,l){' + restore + '}\n'
    )
    password = old[old.index('let u=d.querySelector("[data-set-pwd]")'):old.index(',d.querySelector("[data-redo]")')]
    password = password.replace('d.isConnected&&d.refresh()', 'd.isConnected&&(u.textContent=F()?.hasPassword?"修改密码":"设置密码")')
    replace(old, helpers + (UI / 'my_account.js').read_text() + '\n')
    replace('（当前登录）</b><small>${qs[t.level]} · ${V(_t(t).net)} · ${fo(t).available} 次分析</small>',
            '（当前登录）</b>')
    replace('其他手机号登录 / 注册</b><small>短信验证码登录，新号码验证后进入建档</small>',
            '其他手机号登录 / 注册</b>')
    replace('<div class="who-l"><a href="#home">',
            '<div class="who-l"><button type="button" data-set-pwd>${t.hasPassword?"修改密码":"设置密码"}</button><a href="#home">')
    replace('Os("账户与会话",e,{kicker:"ACCOUNTS",width:400}).addEventListener',
            'const d=Os("账户与会话",e,{kicker:"ACCOUNTS",width:400});' + password + ';d.addEventListener')
    return text.encode()
