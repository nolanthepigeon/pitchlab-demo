function strategyHistory(user){
  const history=user.strategyHistory;
  if(!Array.isArray(history)||!history.length)return "";
  const hits=history.filter(item=>item.hit).length;
  const open=document.querySelector("#rep .strategy-history")?.open!==false;
  const matchLine=leg=>{
    const match=_[leg.m],text=`${m(leg.matchDate.slice(5))}　${m(leg.no)}　${m(leg.homeName)} vs ${m(leg.awayName)}　${m(leg.ft.join("∶"))}`;
    if(!match||match.no!==leg.no||match.matchDate!==leg.matchDate)return `<b>${text}</b>`;
    return `<button type="button" data-a="jumpMatch" data-m="${m(leg.m)}"><b>${text}</b></button>`;
  };
  const details=history.map(item=>{
    const label=item.kind==="2x1"?"2串1":item.kind==="single"?"单关":"单场";
    const picks=item.legs.map(leg=>et[leg.opt]).join(" × ");
    return `<div class="strategy-result">${item.legs.map(matchLine).join("")}
      <span>【${label}】${picks}　<b class="${item.hit?"up":"down"}">${item.hit?"命中":"未中"}</b></span>
    </div>`;
  }).join("");
  return `<details class="card wide wy-watch strategy-history"${open?" open":""}>
    <summary>往期策略历史　${history.length} 场已结 · 命中 ${hits} · 未中 ${history.length-hits}</summary>${details}
  </details>`;
}
