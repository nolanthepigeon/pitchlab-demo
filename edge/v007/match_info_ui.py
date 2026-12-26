"""Only the public, read-only analysis panels. No change to active odds or sale permissions."""
from data_tabs import once, SCRIPT

QUOTE_VIEW = """
function marketPanel(match, render){
  if(!match.live||Lt(match,"spf")||Lt(match,"rq"))return render(match);
  const info=match.sports?.intlOdds;
  if(!info)return render(match);
  const prices=[info.homeDec,info.drawDec,info.awayDec];
  if(!prices.every(x=>Number.isFinite(x)&&x>1))return render(match);
  // The copy exists only during rendering. It never enters the calendar, model or calculator.
  const history=(info.points||[]).map(v=>({capturedAt:v.at,spHome:v.sp[0],spDraw:v.sp[1],spAway:v.sp[2]}));
  const view={...match,intlView:true,odds:{spf:prices},quotedPlays:{spf:true,rq:false},
    spSnapshots:{spf:history},saleEnd:null,sports:{...match.sports,intlOdds:null}};
  const label=info.provider||"ESPN";
  const initial=info.open?.length===3?" · 初盘 "+info.open.map(x=>x.toFixed(2)).join(" / "):"";
  const lines=[info.details,info.overUnder>0?("大小球 "+info.overUnder+" 球"):""].filter(Boolean);
  const header=`<p class="hint">国际欧赔 · ${m(label)}${m(initial)}${lines.length?" · "+m(lines.join(" · ")):""}（竞彩暂无报价）</p>`;
  return header+render(view).replaceAll("官方固定奖金","国际欧赔").replaceAll("固定奖金 (SP)","国际欧赔")
    .replaceAll("固定奖金（SP）","国际欧赔").replaceAll("固定奖金","欧赔").replaceAll("官方 SP","国际欧赔")
    .replaceAll("采集 SP","国际欧赔").replace(/\\bSP\\b/g,"欧赔");
}
"""

def render(name,blob):
    if name!=SCRIPT:return blob
    s=blob.decode()
    s=once(s,'function $p(t,e){',QUOTE_VIEW+'function $p(t,e){')
    s=once(s,'if(nt==="idx")return ya(e,t)+wa(t)+sp(e);','if(nt==="idx")return ya(e,t)+wa(t)+marketPanel(e,sp);')
    s=once(s,'if(nt==="bias")return i+op(t,e);','if(nt==="bias")return i+marketPanel(e,row=>op(t,row));')
    s=once(s,'if(!c&&!f&&!h)return"";let $=', 'if(!c&&!f&&!h&&!r?.homeProjectedLineup&&!r?.awayProjectedLineup)return\'<div class="card"><p class="hint">暂无已公布的阵容与伤停信息。</p></div>\';let $=')
    s=once(s,'参考双方上一场首发。红色标记表示伤停或出战待定，确认本场首发后自动更新。','未确认的首发参考上一场比赛。红色标记表示伤停或出战待定，确认本场首发后自动更新。')
    s=once(s,'E?.reference?`上轮参考 · ${m(E.formation||"首发")}`:', 'E?.projected?`预计阵容 · ${m(E.formation)} · 500.com`:E?.reference?`上轮参考 · ${m(E.formation||"首发")}`:')
    s=once(s,'${k}${w}${M(t.home,p,u,"主队")}${M(t.away,d,v,"客队")}', '''${k}${w}${M(t.home,p,u,"主队")}${M(t.away,d,v,"客队")}${!p?.confirmed&&r?.homeProjectedLineup?M(t.home,r.homeProjectedLineup,[],"主队"):""}${!d?.confirmed&&r?.awayProjectedLineup?M(t.away,r.awayProjectedLineup,[],"客队"):""}${h?"":'<div class="card wide"><p class="hint">暂无已核实的伤停名单。</p></div>'}''')
    s=once(s,'let i=a.provider==="xai_grok"?','let i=a.provider==="espn"?"ESPN":a.provider==="xai_grok"?')
    # Preserve the implied-probability card when the request is still pending or unavailable.
    s=once(s,'&&o.rows.some(h=>h.tradeIdx>0);if(!l){let h=Je(e,ee)', '''&&o.rows.some(h=>h.tradeIdx>0);
    let calculated=o?.source==="synthetic"&&o.basis===(e.intlView?"international":"sp")&&o.rows?.length===3&&o.rows.every((x,z)=>x.sp===e.odds[ee][z]&&Number.isFinite(x.share));
    if(!l&&!calculated){let h=Je(e,ee)''')
    s=once(s,'let r="市场交易数据",p=(i?.intervals||[])','let r=l?"市场交易数据":(e.intlView?"国际欧赔":"竞彩 SP")+" · 热度指数为量化测算，非真实交易流水",p=(i?.intervals||[])')
    # A missing handicap price is independent of the full 90-minute score model.
    s=once(s, 'v=yi(e,u),c=e.lambda?', """v=yi(e,u)||
      (e.live&&!Lt(e,"rq")&&!e.quotedPlays?.rq&&e.model.grid?.length>=6&&
       e.model.grid.slice(0,6).every(a=>a?.length>=6&&a.slice(0,6).every(Number.isFinite))&&
       ["spf","ttg","hafu","crs"].every(k=>e.model[k]?.length===H[k].opts.length&&e.model[k].every(Number.isFinite)&&e.model[k].some(p=>p>0))
       ?_n(e,u):null),c=e.lambda?""")
    return s.encode()
