const ao=[["fun","月度模拟预算"],["bankroll","长期模拟本金"]],no=[["low","每月 4–8 次"],["mid","每周 3–4 次"],["high","几乎每天"]];
const profileCycles=["按月管理","长期复利"];
// pitchlab-demo 630f999, dist/term.js. Keep the internal preference key separate from its UI label.
const portraitSources=[["none","平时不查阅信息"],["web","常用信息源网站"],["app","信息源 APP"]];
const portraitPlays=["单关稳健","2串1组合","防冷对冲","高赔博弈"];
const portraitLeagues=["五大联赛","欧冠欧联","日职韩职澳超","竞彩全赛事"];
const portraitFamily=["毫无影响","略有波动","影响日常开支","严重影响生活"];
const portraitPreferences=[
  ["保守","减少明显亏损，留意一次失手会抵掉几次盈利"],
  ["稳健","兼顾盈利机会、实际能赚多少和可能的损失"],
  ["激进","接受更大起伏，关注较高回报在什么情况下能兑现"]
];
const portraitBehavior=[
  ["连续几次净亏后，你通常会怎么做？",["暂停并复盘","按计划，不追加","加大投入追回损失"],"连续净亏后"],
  ["今天的预算已经用完，又有想看的比赛，你会？",["只看分析","等下个周期","临时追加预算"],"用完预算后"],
  ["比赛在最后时刻反转，方案落空，你会？",["先冷静复盘","按原计划继续","立刻补一单"],"遇到反转后"]
];
function isGoalProfile(profile){
  return !!profile && (profile.portraitVersion===1 || profile.portraitVersion===2 ||
    (profile.budget!=null && profile.target!=null && profileCycles.includes(profile.cycle) &&
     !profile.preference && !profile.answers && !profile.risk && profile.family==null));
}
function goalDetails(profile){
  const row=(label,value)=>value?`<tr><td>${m(label)}</td><td>${m(value)}</td></tr>`:"";
  const choice=(options,key)=>options.find(([value])=>value===key)?.[1];
  const answer=(options,key)=>Number.isInteger(key)?options[key]:"";
  const source=choice(portraitSources,profile.infoSrc);
  const sourceValue=source && profile.infoSrc!=="none" && profile.infoSrcVal?`${source}（${profile.infoSrcVal}）`:source;
  return `<table class="kt" data-portrait><tbody>
    <tr><td>初始投入预算</td><td>${V(profile.budget)}</td></tr>
    <tr><td>期望收益率</td><td>${m(profile.target)}%</td></tr>
    <tr><td>期望收益完成周期</td><td>${m(profile.cycle)}</td></tr>
    ${row("风控档位",Kt(profile.risk))}
    ${row("预算类型",choice(ao,profile.fundType))}
    ${row("模拟频率",choice(no,profile.freq))}
    ${row("日常偏好信息源",sourceValue)}
    ${row("信息源备注",profile.infoSrcNote)}
    ${row("策略偏好（仅展示）",profile.playPref)}
    ${row("关注赛事（仅展示）",profile.leagues)}
    ${row("亏损对家庭生活的影响",answer(portraitFamily,profile.family))}
    ${row("个人偏好",Kt(profile.preference))}
    ${portraitBehavior.map(([,options,label],index)=>row(label,answer(options,profile.behavior?.[index]))).join("")}
  </tbody></table>`;
}
function Ra(unused,existing,phone="",draft=null){
  const first=!existing,user=existing||F(),uid=user.id;
  if(!S.onboarded || uid!==S.who || (first&&draft?.accountId!==uid))return;
  const old=existing?.profile||draft||{};
  const locked=ys(user).length>0;
  const budget=locked?user.initial:old.budget;
  const selected=(pairs,value,fallback="")=>pairs.some(([v])=>v===value)?value:fallback;
  const validAnswer=(n,options)=>Number.isInteger(n)&&n>=0&&n<options.length?n:null;
  const state={
    cycle:profileCycles.includes(old.cycle)?old.cycle:"",
    fundType:selected(ao,old.fundType,"fun"),
    freq:selected(no,old.freq,"mid"),
    infoSrc:selected(portraitSources,old.infoSrc),
    playPref:portraitPlays.includes(old.playPref)?old.playPref:"",
    leagues:portraitLeagues.includes(old.leagues)?old.leagues:"",
    family:validAnswer(old.family,portraitFamily),
    preference:selected(portraitPreferences,old.preference==="进取"?"激进":old.preference),
    behavior:portraitBehavior.map(([,options],i)=>validAnswer(old.behavior?.[i],options))
  };
  const amountValue=x=>Number.isFinite(x)?x:"";
  const preset=(key,value,label,on)=>`<button type="button" class="chip${on?" on":""}" data-ob="${key}" data-val="${m(value)}" aria-pressed="${on}">${m(label)}</button>`;
  const chips=(key,options)=>`<div class="chips">${options.map(item=>{
    const [value,label]=Array.isArray(item)?item:[item,item];
    return preset(key,value,label,state[key]===value);
  }).join("")}</div>`;
  const question=(index,key,prompt,options,tip="")=>{
    const k=index-2;
    const current=key==="behavior"?state.behavior[k]:state[key];
    return `<div class="q-blk" data-q="${index}" data-fld="${key==="behavior"?"behavior"+k:key}">
      <p class="q" id="ob-question-${index}">${index+1}. ${m(prompt)}<i class="req">*</i></p>
      <div class="qo" role="group" aria-labelledby="ob-question-${index}">${options.map((option,i)=>{
        const value=key==="preference"?option[0]:i;
        const label=key==="preference"?Kt(value)+" · "+option[1]:option;
        return `<button type="button" class="${current===value?"on":""}" data-ob="${key}" ${key==="behavior"?`data-k="${k}"`:""} data-val="${m(value)}" aria-pressed="${current===value}">${m(label)}</button>`;
      }).join("")}</div>
      ${tip?`<p class="fld-tip">${m(tip)}</p>`:""}
    </div>`;
  };
  const body=`<div class="ob-form ob-g">
    <div class="fld wide" data-fld="budget">
      <div class="fld-hd"><span>初始投入预算<i class="req">*</i></span>
        <div class="num-unit"><input id="ob-budget" type="number" inputmode="decimal" min="100" max="100000000" step="any" value="${amountValue(budget)}" aria-label="初始投入预算" ${locked?"readonly":""}><em>元</em></div>
      </div>
      ${locked?'<small>当前账户周期已有模拟记录，初始预算已锁定。</small>':`<div class="chips">${[1000,3000,5000,10000,50000,100000].map(value=>preset("budget",value,value>=10000?value/10000+"万":value.toLocaleString(),value===budget)).join("")}</div>`}
    </div>
    <div class="fld wide" data-fld="target">
      <div class="fld-hd"><span id="ob-target-lbl">期望收益率<i class="req">*</i></span>
        <div class="num-unit"><input id="ob-target-n" type="number" inputmode="decimal" min="1" max="50" step="any" value="${amountValue(old.target)}" aria-label="期望收益率"><em>%</em></div>
      </div>
      <div class="chips">${[5,8,10,15,20].map(value=>preset("target",value,value+"%",value===old.target)).join("")}</div>
      <input id="ob-target" type="range" aria-label="期望收益率调节" min="1" max="50" step="1" class="${old.target==null?"unset":""}" value="${amountValue(old.target)||10}">
      <div class="rg-l"><small>1%</small><small>50%</small></div>
    </div>
    <div class="fld wide" data-fld="cycle">
      <span>期望收益完成周期<i class="req">*</i></span>
      ${chips("cycle",profileCycles)}
    </div>
    <div class="fld wide" data-fld="fundType">
      <span>这笔预算按什么周期使用？<i class="req">*</i></span>
      ${chips("fundType",ao)}
    </div>
    <div class="fld wide" data-fld="freq">
      <span>计划多久做一次模拟？<i class="req">*</i></span>
      ${chips("freq",no)}
      <p class="fld-tip">系统按预算类型、模拟频率和风险档位计算单次参考金额。未结算的方案占用可用余额。</p>
    </div>
    <div class="fld wide" data-fld="infoSrc">
      <span>日常偏好信息源参考<i class="req">*</i></span>
      ${chips("infoSrc",portraitSources)}
      <input id="ob-src-val" maxlength="512" class="mt6" hidden value="${m(old.infoSrcVal)}">
      <input id="ob-src-note" maxlength="512" class="mt6" aria-label="信息源备注" placeholder="选填：其他日常看盘习惯、关注博主或补充说明" value="${m(old.infoSrcNote)}">
    </div>
    <div class="fld wide" data-fld="playPref"><span>策略偏好（选填，仅展示）</span>${chips("playPref",portraitPlays)}</div>
    <div class="fld wide" data-fld="leagues"><span>关注赛事（选填，仅展示）</span>${chips("leagues",portraitLeagues)}</div>
    <div class="ob-q wide">
      ${question(0,"family","如果模拟资金对应的真实金额亏损，对家庭生活的影响是？",portraitFamily)}
      ${question(1,"preference","比较同样投入的方案，你希望优先考虑什么？",portraitPreferences,"选择决定偏好档位。生活开支和行为风险可能调低实际档位，预算与回撤仍限制金额。")}
      ${portraitBehavior.map(([prompt,options],i)=>question(i+2,"behavior",prompt,options)).join("")}
    </div>
  </div>`;
  dt({kicker:first?"WELCOME":"USER PROFILE",title:first?"建立个人风控档案":"编辑个人风控档案",
      cls:"ob goal-profile"+(first?" first-profile":""),body,
      dismiss:!existing?.pendingReonboard,actions:[{v:"save",label:"保存档案",cls:"pri"}],
      onAction(action){
        if(action!=="save")return false;
        save();
        return true;
      }});
  const dialog=A(".k-dlg.goal-profile");
  const input=dialog.querySelector("#ob-budget"),target=dialog.querySelector("#ob-target-n"),range=dialog.querySelector("#ob-target");
  const source=dialog.querySelector("#ob-src-val"),note=dialog.querySelector("#ob-src-note");
  const button=dialog.querySelector('[data-v="save"]');
  function sourceField(){
    source.hidden=state.infoSrc!=="web"&&state.infoSrc!=="app";
    source.required=!source.hidden;
    source.setAttribute("aria-label",state.infoSrc==="web"?"常用信息源网站网址":"常用信息源 APP 名称");
    source.placeholder=state.infoSrc==="web"?"必填：请输入常用信息源网站网址，如 https://www.sporttery.cn":"必填：请输入常用信息源 APP 名称，如 雷速体育、懂球帝";
    if(source.hidden)source.value="";
  }
  sourceField();
  const read=()=>({budget:input.valueAsNumber,target:target.valueAsNumber,...state,
    infoSrcVal:source.hidden?"":source.value.trim(),infoSrcNote:note.value.trim()});
  const groupFor=key=>dialog.querySelector(`[data-fld="${key}"]`);
  function update(key){
    const form=read(),group=groupFor(key);
    group.classList.remove("ob-miss");
    group.querySelectorAll("[data-ob]").forEach(c=>{
      const v=c.dataset.ob==="behavior"?form.behavior[Number(c.dataset.k)]:form[key];
      const on=String(v)===c.dataset.val;
      c.classList.toggle("on",on);
      c.setAttribute("aria-pressed",String(on));
    });
    if(key==="target"){
      range.classList.toggle("unset",!Number.isFinite(form.target));
      if(Number.isFinite(form.target))range.value=form.target;
    }
    if(first && S.who===uid)An({accountId:uid,phone,...form});
  }
  dialog.addEventListener("click",event=>{
    const choice=event.target.closest("[data-ob]");
    if(!choice||button.disabled)return;
    const key=choice.dataset.ob,value=choice.dataset.val;
    if(key==="behavior"){
      const index=Number(choice.dataset.k);
      state.behavior[index]=Number(value);
      update("behavior"+index);
      return;
    }
    if(key==="budget"&&!locked)input.value=value;
    else if(key==="target")target.value=value;
    else if(key==="family")state.family=Number(value);
    else if(key==="infoSrc"){
      state.infoSrc=value;
      sourceField();
    }else if(key==="playPref")state[key]=state[key]===value?"":value;
    else if(["cycle","fundType","freq","leagues","preference"].includes(key))state[key]=value;
    else return;
    update(key);
  });
  input.addEventListener("input",()=>update("budget"));
  target.addEventListener("input",()=>update("target"));
  range.addEventListener("input",()=>{target.value=range.value;update("target")});
  for(const field of [source,note])field.addEventListener("input",()=>update("infoSrc"));
  function missing(key,field,reason){
    const group=groupFor(key);
    group.classList.add("ob-miss");
    (field||group.querySelector("button")).focus({preventScroll:true});
    group.scrollIntoView({block:"nearest"});
    T(reason,"err");
  }
  async function save(){
    if(button.disabled || S.who!==uid)return;
    const form=read();
    if(!Number.isFinite(form.budget)||form.budget<100||form.budget>1e8)
      return missing("budget",input,"请填写初始投入预算（100 元至 1 亿元）");
    if(!Number.isFinite(form.target)||form.target<1||form.target>50)
      return missing("target",target,"请填写期望收益率（1%–50%）");
    if(!profileCycles.includes(form.cycle))
      return missing("cycle",null,"请选择期望收益完成周期");
    if(!form.infoSrc)return missing("infoSrc",null,"请选择日常偏好信息源参考");
    if(form.infoSrc==="web"&&!form.infoSrcVal)return missing("infoSrc",source,"请填写常用信息源网站网址");
    if(form.infoSrc==="app"&&!form.infoSrcVal)return missing("infoSrc",source,"请填写常用信息源 APP 名称");
    if(form.family===null)return missing("family",null,"请先回答第 1 题测评");
    if(!form.preference)return missing("preference",null,"请先选择希望优先考虑的盈亏形态");
    const unanswered=form.behavior.indexOf(null);
    if(unanswered>=0)return missing("behavior"+unanswered,null,`请先回答第 ${unanswered+3} 题测评`);
    button.disabled=true;
    try{
      const result=await Qn(form,uid);
      if(S.who!==uid)return;
      if(!result?.ok||result.user?.id!==uid||!result.user.profile){
        T(result?.msg||"保存失败","err");return;
      }
      if(dialog.isConnected)Re();
      Yi();
      Dt(result.user,result.orders);
      if(existing?.pendingReonboard)setTimeout(ps,250);
    }catch{
      if(dialog.isConnected)T("保存失败","err");
    }finally{
      button.disabled=false;
    }
  }
}
