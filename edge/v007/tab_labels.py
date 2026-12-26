"""Only the match-tab decorations and the two requested labels."""
SCRIPT = 'app.faf3b29ef307.js'
STYLE = """
#rep .rtabs{padding-inline:3px;gap:2px}
#rep .rtabs>button{padding-inline:12px}
#rep .rtabs>button[data-t="gossip"] .vtag.open{display:inline-flex;align-items:center;justify-content:center;box-sizing:border-box;margin-left:7px;padding:0;width:26px;height:14px;border:0;border-radius:3px;background:linear-gradient(135deg,#f4c75d,#d99821);color:#51380c;font:700 9px/1 var(--num);vertical-align:middle}
#rep .rtabs .wy-data>summary{gap:4px;padding-inline:11px}
#rep .wy-free-badge,#rep .wy-data-caret{display:inline-flex;align-items:center;justify-content:center;box-sizing:border-box;border:1px solid;border-radius:3px;font-weight:700;line-height:1}
#rep .wy-free-badge{width:32px;height:16px;margin-left:1px;font-size:10px;color:#36e5ac;background:#0d2e28;border-color:#147457}
#rep .wy-data-caret{width:48px;height:20px;gap:4px;font-size:11px;color:#7dd3fc;background:#0e202a;border-color:#1b4f68}
#rep .wy-data-caret:after{content:"";border-inline:3px solid transparent;border-top:3px solid currentColor}
#rep .wy-data[open] .wy-data-caret:after{transform:rotate(180deg)}
@container (max-width:440px){
  #rep .rtabs>button,#rep .rtabs .wy-data>summary{padding-inline:5px;font-size:12.5px}
  #rep .wy-data.on>summary{display:inline-grid;grid-template-columns:auto auto auto;align-content:center;row-gap:0;line-height:1.3}
  #rep .wy-data.on>summary em{grid-column:1/-1;text-align:center}
  #rep .wy-data-menu{left:auto;right:0}
}
@container (max-width:320px){
  #rep .rtabs>button,#rep .rtabs .wy-data>summary{padding-inline:2px;font-size:12px}
}
"""

def link_match_gates(s):
    # Only the two single-match tabs use this layout. The daily page calls ka without a tab.
    for old,new in [
        ('return researchGate(t,i,o.label+(r?" · "+r:"赛事"))',
         'return researchGate(t,i,o.label+(r?" · "+r:"赛事"),s)'),
        ('if(!at(t,"canViewGossip",e.matchDate||""))return`<div class="vip-gate-wrap">${Ln("「系统研判」","查阅赛前对位、报价变化、判断依据与观察要点","canViewGossip")}</div>`;',
         'if(!at(t,"canViewGossip",e.matchDate||"")){const date=e.matchDate||J[e.day]?.date||t.currentDate;return researchGate(t,date,Qt(date).label+"赛事","gossip")}')]:
        assert s.count(old)==1,old
        s=s.replace(old,new,1)
    return s

def render(name,blob):
    if name not in (SCRIPT,'app.css'):
        return blob
    s=blob.decode()
    if name=='app.css':
        a=s.index('\n#rep .wy-data-caret{')
        b=s.index('\n}',s.index('@container (max-width:300px){',a))+3
        assert s[a:b].count('@container')==2
        return (s[:a]+STYLE+s[b:]).encode()
    for old,new in [
        ('<span>数据类型（免费）</span><span class="wy-data-caret" aria-hidden="true"></span>',
         '<span>数据类型</span><span class="wy-free-badge">免费</span><span class="wy-data-caret">展开</span>'),
        ('return researchGate(t,i,o.label+(r?" · "+r:"赛事研判"))','return researchGate(t,i,o.label+(r?" · "+r:"赛事"))'),
        ('<button class="k-btn sm pri" data-a="plans">会员中心</button>', '<button class="k-btn sm pri" data-a="plans">会员充值</button>')]:
        assert s.count(old)==1,old
        s=s.replace(old,new)
    return link_match_gates(s).encode()
