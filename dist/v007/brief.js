async function En(unused=false,existing=null,phone="",registration=null){
  if(!existing && !phone)return me(We);
  const intro=existing
    ? "<p>请填写初始投入预算、期望收益率和完成周期。</p>"
    : `<p>稳茵（WENYIN QUANT）把每一次推荐放进完整的决策流程。系统会把你填写的<strong>虚拟预算、资金性质、参与频率与风险承受能力</strong>，转化为专属的模拟配仓方案与风控边界。</p>
      <div class="brief-list">
        <div><b>01 · 决定智能配仓精度</b><span>每场建议模拟金额由预算基数、参与频率和风险档位共同计算，如实填写能让资金安排更贴合你的计划。</span></div>
        <div><b>02 · 校准回撤与行为保护</b><span>系统根据你的风险偏好设定回撤边界，在连续波动时自动收紧投入，替你把住资金纪律。</span></div>
        <div><b>03 · 匹配你的策略取舍</b><span>系统按你的偏好筛选可执行的单关、同场组合与跨场方案，让方向、回款和风险使用同一套标准。</span></div>
      </div>`;
  const result=await dt({
    kicker:"PROFILE CALIBRATION",title:existing?"建档提示":"建档前提示：为什么请您如实填写个人财务与风险参数？",cls:"brief",dismiss:!existing,
    body:`${intro}<p class="hint-red">${profileNotice}</p>`,
    actions:[...(existing?[]:[{v:"__close",label:"暂不建档",cls:"ghost"}]),{v:"go",label:"我已了解，如实填写档案",cls:"pri"}]
  });
  if(result.v!=="go")return;
  if(existing)Ra(false,existing);
  else if(registration?.accountId===S.who && needsProfile())Ra(false,null,phone,registration);
}
