function Dr(t){
  const uses=packageStrategyUses(t),days=t.dataDays||t.validDays,credits=t.evalCredits||0;
  let title=Fs(t);
  if(Ve(t))return {title,unit:"每位用户限购一次",lines:[`含 ${uses} 次策略权益（不限时间）`,`含 ${days} 天全站数据`,`含 ${credits} 次 AI 方案评估`]};
  let unit;
  if(us(t)){
    if(uses===1)title+="（不限时间）";
    unit=uses?`折合每次 ¥${(t.price/uses).toFixed(2)}`:"策略次数长期有效";
  }else if(Mn(t)==="eval"){
    unit=`每次 ¥${(t.price/credits).toFixed(2)}`;
  }else{
    unit=`${days} 天`;
  }
  return {title,unit,lines:t.features||[],recommended:t.recommended===true,remark:t.remark||""};
}
function checkoutDescription(t){
  const plan=Dr(t);
  const card=membershipPlanDescription(t);
  plan.cardBadge=card.cardBadge;
  plan.remark=plan.remark||card.remark;
  return plan;
}
function packageHeading(plan){
  const badge=plan.cardBadge||(plan.recommended?"【推荐】":"");
  return m(plan.title)+(badge?`<span class="pkg-recommended">${m(badge)}</span>`:"");
}
function membershipPlanDescription(t){
  const plan=Dr(t);
  plan.title=t.name||plan.title;
  if(us(t)){
    const trial=Ve(t),uses=packageStrategyUses(t);
    if(!uses)return plan;
    plan.title=`${trial?"试用会员":"策略会员"}·${t.price}元/${uses}次（不限时间）`;
    plan.unit=`折合每次 ¥${(t.price/uses).toFixed(2)}`;
    plan.lines=["当天所有赛事，精选最佳策略方案","当天指定单场赛事，优选策略方案","单关策略方案","组合策略方案"];
    if(trial||t.systemReport)plan.lines.push("高价值数据-系统研判可阅","系统模型方案评估");
    if(trial){
      plan.cardBadge="【新用户特惠】";
      plan.remark="开放网站所有功能。";
    }else if(t.id==="pkg_day")plan.remark="开放网站所有功能。";
    else if(t.id==="pkg_pass_10")plan.remark="特别推荐，开放网站所有功能";
    else if(t.id==="pkg_month")plan.remark="价格最优，适合高频用户";
  }else if(Mn(t)==="eval"){
    plan.unit=`/ ${t.evalCredits}次评估`;
    if(t.id==="eval_single"||t.id==="pkg_eval_10"){
      plan.lines=[plan.remark];
      plan.remark="";
      plan.singleColumn=true;
    }
  }else if(Mn(t)==="data"){
    plan.unit=`/ ${t.dataDays||t.validDays}天数据`;
  }
  return plan;
}
function Nr(plan,card=false){
  const list=plan.lines.filter(Boolean).map(line=>`<li>${m(line)}</li>`).join("");
  const items=`<ul class="ul">${list}</ul>`;
  const remark=plan.remark?`<div class="pkg-remark">${m(plan.remark)}</div>`:"";
  const footer=plan.footer?`<div class="pkg-remark">${m(plan.footer)}</div>`:"";
  return card?remark+items+footer:items+remark;
}
