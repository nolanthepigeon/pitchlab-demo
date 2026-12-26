function accountDataDays(user){
  if(!bs(user))return 0;
  const until=Date.parse((user.dataUntil||user.subUntil)+"T00:00:00+08:00");
  return Math.max(0,Math.ceil((until-Date.now())/86400000))||0;
}

function accountUsage(user){
  const q=reviewUses(user,"custom",user.currentDate);
  return `<ol class="my-stats my-usage">
    <li><small>1. 策略推荐</small><b>余 ${fo(user).available} 次</b></li>
    <li><small>2. 数据查阅</small><b>余 ${accountDataDays(user)} 天</b></li>
    <li><small>3. 方案评估</small><b>余 ${q.trial+q.self+q.strategy} 次</b></li>
  </ol>`;
}

function accountWallet(user){
  const a=_t(user);
  return `<div class="my-stats my-wallet">
    <div><small>虚拟资金</small><b>${V(a.net).replace(/\.00$/,"")}</b></div>
    <div><small>收益率</small><b class="${a.ret>=0?"up":"down"}">${a.ret>=0?"+":""}${ne(a.ret)}</b></div>
    <div><small>盈利单</small><b>${a.hits}/${a.done}</b></div>
    <div><small>最大回撤</small><b>${ne(a.dd)}</b></div>
  </div>`;
}

function accountSummary(label,startProfile=false){
  return `<summary${startProfile?" data-start-profile":""}>${label}<span class="my-action"><span>展开</span><span>折叠</span></span></summary>`;
}

function Ip(showProfile=false){
  if(showProfile && needsProfile())return promptProfile();
  const uid=F().id;
  let profile;
  const drawer=Os("我的",()=>{
    const user=F();
    profile=accountProfile(user);
    return `<div class="my-account">
      <details data-my="member" open>
        ${accountSummary("会员状态")}
        ${accountUsage(user)}
        <details data-my="usage">${accountSummary("消耗明细")}${accountMembership(user)}</details>
        <details data-my="orders">${accountSummary("订单记录")}${accountOrders(user)}</details>
      </details>
      <details data-my="profile"${showProfile?" open":""}>
        ${accountSummary("我的档案",!profile)}
        ${profile?.html||""}
      </details>
      <details data-my="wallet" open>${accountSummary("虚拟账户")}${accountWallet(user)}</details>
    </div>`;
  },{kicker:"MY CENTER",width:560});

  function bind(){
    if(profile)bindAccountProfile(drawer,F(),profile.limits);
  }
  function refresh(){
    if(!drawer.isConnected||F()?.id!==uid)return;
    const body=drawer.querySelector(".k-dbody");
    const top=body.scrollTop;
    const expanded=new Set([...drawer.querySelectorAll("details[data-my][open]")].map(item=>item.dataset.my));
    drawer.refresh();
    for(const item of drawer.querySelectorAll("details[data-my]"))item.open=expanded.has(item.dataset.my);
    body.scrollTop=top;
    bind();
  }
  bind();
  drawer.addEventListener("click",async event=>{
    if(F()?.id!==uid)return;
    if(event.target.closest("[data-start-profile]")){
      event.preventDefault();
      Jt();
      promptProfile();
      return;
    }
    const order=event.target.closest('[data-a="order"]');
    if(!order||order.disabled)return;
    order.disabled=true;
    try{await jr(order.dataset.id)}
    finally{order.disabled=false;refresh()}
  });
  if(S.onboarded)Xa().then(result=>{if(result?.ok)refresh()});
}
