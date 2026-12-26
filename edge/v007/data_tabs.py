"""Open only the match data menu. Keep strategy, system articles, and account roles separate."""
SCRIPT = 'app.faf3b29ef307.js'


def once(text, old, new):
    if text.count(old) != 1:
        raise ValueError('Unexpected V007 data tab source: ' + old[:72])
    return text.replace(old, new, 1)


def api(text):
    # A signed-in basic account can read the chart inputs and intel. Do not
    # grant a paid-data role, which also grants unrelated system articles.
    text = once(text, """    matches = []
    for match in data['matches']:
        meta = {k:v for k,v in match['meta'].items() if k not in ('columnReview','radarAxis6','radar')}""",
    """    chart_access = bool(account and account.get('id'))
    hidden_meta = ('columnReview',) if chart_access else ('columnReview','radarAxis6','radar')
    matches = []
    for match in data['matches']:
        meta = {k:v for k,v in match['meta'].items() if k not in hidden_meta}""")
    # A complete score grid is also used by the strategy cards and calculator.
    # Keep their original model intact and attach extra chart inputs separately.
    text = once(text, "        report = system_report(account,match)",
    """        if chart_access:
            raw = match.get('model') or {}
            meta['chartModel'] = {'lambda': raw.get('lambda'), 'grid': (raw.get('model') or {}).get('grid')}
        report = system_report(account,match)""")
    text = once(text, """        matches.append(dict(match,meta=meta,model=model,gossip=match.get('gossip') if report else None,liveIntel=None,radar=None))""",
    """        matches.append(dict(match,meta=meta,model=model,
                            gossip=match.get('gossip') if report else None,
                            liveIntel=match.get('liveIntel') if chart_access else None,
                            radar=match.get('radar') if chart_access else None))""")
    return once(text, """        if not paid_data(account) and not (kind == 'article/history' and (completed(row) or system_report(account,row))):""",
    """        match_data = who and kind in ('bias', 'intel')
        history = kind == 'article/history' and (completed(row) or system_report(account,row))
        if not (match_data or history or paid_data(account)):""")


def render(name, blob):
    if name != SCRIPT:
        return blob
    text = blob.decode()
    # Keep the seven labels, their order, active state, and click handlers.
    text = once(text,
        'function wa(t){let e=_[ut]?.matchDate,s=[["boards","核心图表",!0,at(t,"canViewPaidData",e)],["concl","多维量化",!0,at(t,"canViewPaidData",e)],["lineup","阵容与伤停",!1,!0],["idx","盘口走势",!1,!0],["intel","情报",!1,!0],["data","战绩与积分",!1,!0],["bias","市场热度",!0,at(t,"canViewBias",e)]]',
        'function wa(t){let s=[["boards","核心图表"],["concl","多维量化"],["lineup","阵容与伤停"],["idx","盘口走势"],["intel","情报"],["data","战绩与积分"],["bias","市场热度"]]')
    text = once(text,
        's.map(([n,i,o,l])=>`<button type="button" class="${nt===n?"on":""}${o?" vip-t":""}" data-a="rtab" data-t="${n}">${i}${o&&!l?" 🔒":""}</button>`)',
        's.map(([n,i])=>`<button type="button" class="${nt===n?"on":""}" data-a="rtab" data-t="${n}">${i}</button>`)')
    # Individual views have their own guards even after entering via the menu.
    for start, end in [
        ('if(!at(t,"canViewBias",e.matchDate||""))return`<div class="vip-gate-wrap">', 'let a=xt(e,"rq")'),
        ('if(!at(e,"canUseLiveIntel",t.matchDate||""))return`<div class="card wide live-intel-lock">', 'let a=t.liveIntel;'),
        ('  if(!at(t,"canViewPaidData",s)){', '  let l=e.model.spf,r=e.odds.spf,p=e.meta?.analysis')]:
        a = text.index(start)
        b = text.index(end, a)
        assert 0 < b-a < 320 and 'Ln(' in text[a:b]
        text = once(text, text[a:b], '')
    # Remove only the extra limits within intel, including archived fixtures.
    text = once(text, 'let l=at(e,"canViewPaidData",t.matchDate)&&!(t.meta?.analysis&&Na(t))?',
                      'let l=!(t.meta?.analysis&&Na(t))?')
    text = once(text, 'let s=ap(t),a=at(e,"canViewGossip",t.matchDate||""),n=0,i=', 'let s=ap(t),i=')
    text = once(text, 'let h=a?f:f.slice(0,1);return n+=f.length-h.length,`<div class="it-c">',
                      'return`<div class="it-c">')
    text = once(text, '${h.map($=>`<p>${$}</p>`).join("")}${f.length>h.length?`<p class="lock">› ${f.length-h.length} 条会员专属情报</p>`:""}',
                      '${f.map($=>`<p>${$}</p>`).join("")}')
    text = once(text, '${!a&&n?`<div class="card wide it-lock"><b>${n} 条会员专属情报</b><button class="k-btn pri" data-a="plans" data-service="data">查看数据会员</button></div>`:""}', '')
    # The comparison chart also has a second check. Scope this change to $p.
    a = text.index('function $p(t,e)')
    b = text.index('function ka(',a)
    view = text[a:b]
    view = once(view, '  let l=e.model.spf,r=e.odds.spf,p=e.meta?.analysis',
        """  const chart=e.meta?.chartModel;
  if(chart)e={...e,lambda:chart.lambda,model:{...e.model,grid:chart.grid}};
  let l=e.model.spf,r=e.odds.spf,p=e.meta?.analysis""")
    for old,new in [('P=oa(t,s),j=Pt(t,e)', 'j=Pt(t,e)'),
                    ('K=P&&!D&&', 'K=!D&&'),
                    ('${P&&u?`<div class="wy-other">','${u?`<div class="wy-other">'),
                    ("""${P?"":'<button class="wy-read" data-a="plans">查看数据会员权益 ›</button>'}""",'')]:
        view = once(view, old, new)
    return (text[:a]+view+text[b:]).encode()
