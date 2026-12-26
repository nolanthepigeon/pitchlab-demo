function researchBenefits(user,date){
  const lines=[],q=reviewUses(user,"custom",date);
  const bonus=user.trialBonusUses||0,trial=(user.trialStrategyUses||0)-bonus;
  if(trial>0)lines.push(`试用会员 ${trial} 次`);
  if(bonus>0)lines.push(`赠送策略 ${bonus} 次`);
  if(user.paidStrategyUses>0)lines.push(`策略会员 ${user.paidStrategyUses} 次`);
  if(bs(user))lines.push(`全站数据至 ${user.dataUntil||user.subUntil} 零时`);
  if(q.trial>0)lines.push(`试用 AI 方案评估 ${q.trial} 次`);
  if(q.self>0)lines.push(`自选 AI 方案评估 ${q.self} 次`);
  if(q.strategy>0)lines.push(`当日策略评估 ${q.strategy} 次`);
  if(!lines.length)return "";
  return `<p class="research-benefits"><b>已有权益</b>　${lines.map(m).join(" · ")}</p>`;
}
function researchGate(user,date,title,tab=""){
  const system=tab==="gossip";
  const remaining=fo(user).available, canOpen=remaining>0;
  const member=canOpen||bi(user)||user.paidStrategyTotal>0||user.paidDataUntil||
    user.evalSelfTotal>0||user.rechargeCount>0||bs(user);
  const trial=!member&&yo(user).find(Ve);
  const pending=trial&&Tr(user,trial.id);
  const shop=`data-a="plans" data-service="strategy" data-date="${m(date)}"`;
  let primary;
  if(pending)primary=go(pending);
  else if(trial)primary=`<button class="k-btn pri lg" data-a="buyPkg" data-pkg="${m(trial.id)}"${system?"":` data-date="${m(date)}"`}>试用会员 · ${m(trial.price)}元</button>`;
  else if(system)primary='<button class="k-btn pri lg" data-a="plans" data-service="data">查看套餐权益</button>';
  else {
    const action=canOpen?`data-a="unlock" data-date="${m(date)}"`:shop;
    primary=`<button class="k-btn pri lg" ${action}>确认开启 / 分析剩余 ${remaining} 次</button>`;
  }
  if(tab==="ai"||system)return `<div class="gate research-gate">
    <div class="g-ic">⌁</div><h3>开启${m(title)}</h3>
    <p class="hint">当日所有数据与策略已准备就绪<br>开启会员，即可查阅当日所有赛事</p>
    <div class="g-two">${primary}<button class="k-btn ghost lg" ${shop}>会员充值</button></div>
    ${system?"":researchBenefits(user,date)}
  </div>`;
  const ready=!S.feedOffline&&!S.feed?.failed&&xe(date).filter(match=>bt(user,match)).every(match=>match.model?.spf?.length===3);
  return `<div class="gate research-gate">
    <div class="g-ic">⌁</div><h3>开启${m(title)}</h3>
    <p class="g-summary">${Ct(S.feed?.capturedAt)?`<span>北京时间 ${Ct(S.feed.capturedAt)} 更新</span>`:""}${ready?"<span>当日所有数据与策略已准备就绪</span>":""}<span>开启会员 / 点击【确认开启】，即可查阅当日所有赛事</span></p>
    <div class="g-pts"><span>可用分析次数 <b>${remaining}次</b></span></div>
    <div class="g-two">${primary}<button class="k-btn ghost lg" ${shop}>会员中心</button></div>
    ${researchBenefits(user,date)}
  </div>`;
}
