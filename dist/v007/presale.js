// As with ordinary dates, only opened sections are kept in the set.
const expandedPresales=new Set();

function presaleGroups(user,days){
  const open=[],pending=[],other=[];
  for(const {date,ms,expanded} of days){
    const selling=[],waiting=[],rest=[];
    for(const match of ms){
      const state=Ye(user,match);
      if(state==="open")selling.push(match);
      else if(state==="pending")waiting.push(match);
      else rest.push(match);
    }
    if(selling.length)open.push({date,ms:selling,saleKey:"open:"+date});
    if(waiting.length)pending.push({date,ms:waiting,saleKey:"pending:"+date});
    if(rest.length)other.push({date,ms:rest,expanded});
  }
  if(!pending.length)return days;
  // Preserve a single heading when the same date straddles the two sale sections.
  const last=open.at(-1);
  if(last?.date===pending[0].date)last.ms.push(...pending.shift().ms);
  const visible=open.concat(pending);
  for(const group of visible)group.expanded=expandedPresales.has(group.saleKey);
  return visible.concat(other);
}

function toggleMatchDay({date,saleKey}){
  const keys=saleKey?expandedPresales:cs;
  const key=saleKey||date;
  if(keys.has(key))keys.delete(key);
  else keys.add(key);
}

function showMatchDay(user,match){
  cs.add(match.matchDate);
  if(he!=="today")return;
  const state=Ye(user,match);
  expandedPresales.add(state+":"+match.matchDate);
  if(state==="pending")expandedPresales.add("open:"+match.matchDate);
}
