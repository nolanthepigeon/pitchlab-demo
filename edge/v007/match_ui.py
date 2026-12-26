"""V007 shared desktop and Cloudflare match header and strategy headings."""
from pathlib import Path

FILES=('app.faf3b29ef307.js','app.css')
UI=Path(__file__).resolve().parent/'ui_src'
NOTICE = '<div class="single-match-notice">单赛事不提供串单策略，串单可关注【今日最佳策略】模块。</div>'
NOTE_STYLE = b'.wy-report .sec-sub .strategy-note{font:inherit;color:var(--red);line-height:1.65;overflow-wrap:anywhere}'
NOTICE_STYLE = b'.plan-zone>.single-match-notice{padding:7px 12px;border:1px solid rgba(245,158,11,.42);border-radius:6px;background:linear-gradient(100deg,#2c261e,#122836);color:#fde68a;font-size:12px;font-weight:700;line-height:20px;overflow-wrap:anywhere}'


HISTORY_STYLE = """
#rep .strategy-history>summary{display:flex;align-items:center;justify-content:space-between;gap:8px;list-style:none}
#rep .strategy-history>summary::-webkit-details-marker{display:none}
#rep .strategy-history>summary>span{flex:none;margin:0 0 0 auto;padding:2px 10px;border:1px solid var(--ln2);border-radius:4px;color:#bad0e6;font-size:12px;font-weight:500;line-height:20px;white-space:nowrap}
#rep .strategy-history>summary:is(:hover,:focus-visible)>span{color:#8ec5ff;border-color:#295785;background:#102238}
#rep .strategy-history[open]>summary>.history-expand,#rep .strategy-history:not([open])>summary>.history-collapse{display:none}
""".encode()


def update_history_toggle(name, blob):
    """Keep the native details control, its initial state and all result rows."""
    if name == 'app.css':
        assert blob.count(NOTICE_STYLE) == 1
        return blob.replace(NOTICE_STYLE, NOTICE_STYLE + HISTORY_STYLE)
    if name != FILES[0]:
        return blob
    end = b'</summary>${details}'
    assert blob.count(end) == 1
    labels = '<span class="history-expand">展开</span><span class="history-collapse">收起</span>'
    return blob.replace(end, labels.encode() + end)


def update_notice(name, blob):
    """Apply the same scoped change to a built V007 bundle."""
    if name == 'app.css':
        assert blob.count(NOTE_STYLE) == 1
        return blob.replace(NOTE_STYLE, NOTE_STYLE+b'\n'+NOTICE_STYLE)
    if name != FILES[0]:
        return blob
    old = '　<em class="strategy-note">本场比赛/单赛事不提供串单策略，串单可关注页面右上角中的【今日最佳策略】模块。</em></span></div>'.encode()
    assert blob.count(old) == 1
    return blob.replace(old, ('</span></div>\n  '+NOTICE).encode())


def presale(data):
    """Reorder the presale list only. Keep the original eligibility and date filters."""
    text=data.decode()

    def replace(old,new):
        nonlocal text
        if text.count(old)!=1:
            raise ValueError('Unexpected V007 fixture list near '+old[:70])
        text=text.replace(old,new,1)

    replace('function gr(t){',(UI/'presale.js').read_text()+'\nfunction gr(t){')
    replace('return{groups:n,leagues:[...s],focusDate:oo()}',
            'return{groups:he==="today"?presaleGroups(t,n):n,leagues:[...s],focusDate:oo()}')
    replace('e.groups.map(({date:s,ms:a,expanded:n})=>',
            'e.groups.map(({date:s,ms:a,expanded:n,saleKey})=>')
    replace('data-a="foldDay" data-date="${s}"',
            'data-a="foldDay" data-date="${s}"${saleKey?` data-sale-key="${m(saleKey)}"`:""}')
    replace('cs.has(e.dataset.date)?cs.delete(e.dataset.date):cs.add(e.dataset.date)',
            'toggleMatchDay(e.dataset)')
    replace('qt="all",cs.clear(),Ma()', 'qt="all",cs.clear(),expandedPresales.clear(),Ma()')
    replace('qt="all",cs.clear(),Ge="match"', 'qt="all",cs.clear(),expandedPresales.clear(),Ge="match"')
    replace('ho(e)||(qt="all"),cs.add(e.matchDate)', 'ho(e)||(qt="all"),showMatchDay(t,e)')
    replace('A("#list").scrollTop=0,A("#list .dh.cur")?.scrollIntoView',
            'A("#list").scrollTop=0,he!=="today"&&A("#list .dh.cur")?.scrollIntoView')
    return text.encode()


def render(name,data):
    if name=='app.css':
        return update_history_toggle(name, data+b'\n'+NOTE_STYLE+b'\n'+NOTICE_STYLE+b'\n')
    if name!=FILES[0]:
        return data
    text=data.decode()
    def replace(old,new):
        nonlocal text
        if text.count(old)!=1:
            raise ValueError('Unexpected V007 markup near '+old[:80])
        text=text.replace(old,new,1)

    replace('function Jd(t){',(UI/'match_priority.js').read_text()+'\nfunction Jd(t){')
    replace('r=[t.tierName||qs[t.level]||"基础用户",Xd(t)]','r=[headerMembership(t),Xd(t)]')
    replace('data-tip="${m(r)}"${p}>${m(r)}</span>', 'data-tip="${m(r)}"${p}>${m(headerMembership(t))}</span>')

    start=text.index(',f=s==="open"?Cn(t):null,h=',text.index('function ya(t,e)'))
    end=text.index(',k=[v?.venue?',start)
    replace(text[start:end],'')
    replace('    ${g}\n  </header>`}function wa(t)', '  </header>`}function wa(t)')

    replace('f=`<div class="rec-card">',f'''f=`<div class="sec-sub"><span>1. 本场比赛优选策略</span></div>
  {NOTICE}
  <div class="rec-card">''')
    replace('<span>四大玩法 · 单项回款</span>', '''<span>2. 单关策略方案${lowerSingleOdds(e,l,w)?'　<em class="strategy-note">此策略方案胜率低于上方【本场优选策略】</em>':""}</span>''')
    replace('<span>同场组合 · 模拟回款</span>','<span>3. 混合过关策略方案</span>')
    # Keep previous SPF results intact and show actual market names for new plans.
    replace('item.legs.map(leg=>et[leg.opt])','item.legs.map(leg=>leg.label?m(leg.label):et[leg.opt])')
    return update_history_toggle(name, trim_match_extras(trim_match_header(presale(text.encode()))))


def trim_match_extras(blob):
    """Hide venue-only summaries and general archive links, not targeted report or plan records."""
    text = blob.decode()

    def replace(old, new):
        nonlocal text
        if text.count(old) != 1:
            raise ValueError('Unexpected match or notification view near ' + old[:65])
        text = text.replace(old, new, 1)

    # The upstream feed uses summary to retain lineups and injuries. Filter the display copy only.
    replace('let a=t.liveIntel;',
            r'''let a=t.liveIntel;
    if(typeof a?.summary==="string"&&/^(?:比赛场地|球场)[：:]/m.test(a.summary)){
      a={...a,summary:a.summary.replace(/^(?:比赛场地|球场)[：:][^\r\n]*/gm,"").trim()};
    }
    ''')
    replace('''${le("data-record='category=review'","赛事档案")}''', '')
    replace('k&&b.mid>0?Cs({category:"report",matchId:b.mid},"赛事档案"):""', '""')
    replace('该场已不在当前赛程，请查看赛事档案', '该场已不在当前赛程')
    replace('[data-follow-mid],[data-archive-mid],[data-archive-plan],[data-archive]',
            '[data-follow-mid],[data-archive-plan]')
    replace('followMid:s,archiveMid:a,archivePlan:n', 'followMid:s,archivePlan:n')
    replace('else a!=null?yn({category:"report",matchId:a}):yn()', '')
    # Links to a specific past report or saved plan keep their existing record view.
    replace('Fr("赛事档案","ARCHIVE")', 'Fr(kp[t.category]||kp.review,"ARCHIVE")')
    replace('delete c.view,l=c;let f=o.length||e?', 'delete c.view,l=c;A("header h3",a).textContent=kp[c.category]||kp.review;let f=o.length||e?')
    return text.encode()


def trim_match_header(blob):
    """Remove the venue and archive shortcut only from the match header."""
    text = blob.decode()
    start = text.index('function ya(t,e){')
    end = text.index('function wa(t)', start)
    header = text[start:end]
    venue = ',k=[v?.venue?`球场 ${m(v.venue)}`:"",v?.referee?`主裁 ${m(v.referee)}`:""].filter(Boolean).join(" · ")'
    shortcut = '\n      <button class="k-btn sm ghost" type="button" data-archive-mid="${t.id}">赛事档案</button>'
    if header.count(venue) != 1 or header.count(shortcut) != 1:
        raise ValueError('Unexpected match metadata')
    header = header.replace(venue, ',k=v?.referee?`主裁 ${m(v.referee)}`:""').replace(shortcut, '')
    return (text[:start] + header + text[end:]).encode()

def update_date_defaults(blob):
    """Apply just the changed group state to the previous V007 bundle."""
    text=blob.decode()
    start=text.index('// Sale sections start open.')
    end=text.index('function gr(t){',start)
    assert text.count('foldedPresales.clear()')==2
    text=text[:start]+(UI/'presale.js').read_text()+'\n'+text[end:]
    return text.replace('foldedPresales.clear()', 'expandedPresales.clear()').encode()
