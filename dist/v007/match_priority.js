function headerMembership(user){
  const current=user.strategySources?.[user.currentDate];
  const source=current?.accountingKind||current?.kind;
  const paid=user.paidStrategyUses>0||source==="strategy";
  const trial=user.trialStrategyUses>0||source==="trial"||source==="trial_bonus"||(bs(user)&&user.trialDataSubscription);
  const labels=[];
  if(paid)labels.push("策略会员");
  else if(trial)labels.push("试用会员");
  if(bs(user))labels.push("数据会员");
  if(labels.length)return labels.join("　");
  const fallback=user.tierName||qs[user.level];
  return ["试用会员","策略会员","数据会员"].includes(fallback)
    ?(user.evalSelfRemaining>0?"方案评估会员":"基础用户"):fallback||"基础用户";
}

function lowerSingleOdds(match,optimal,items){
  const hit=optimal?.hit;
  if(!optimal?.known||!Number.isFinite(hit)||hit<=0||hit>1)return false;
  const singles=items.filter(item=>Wt(match,item.play));
  return singles.length>0&&singles.every(item=>{
    const probs=match.model?.[item.play];
    if(!Array.isArray(probs)||probs.length!==H[item.play].opts.length||
      !probs.every(p=>Number.isFinite(p)&&p>=0&&p<=1)||!Number.isFinite(item.p))return false;
    const sum=probs.reduce((s,p)=>s+p,0);
    if(Math.abs(sum-1)>(item.play==="hafu"?.05:.001))return false;
    const probability=item.p/sum;
    return probability<hit&&W(probability)!==W(hit)&&W(item.p)!==W(hit);
  });
}
