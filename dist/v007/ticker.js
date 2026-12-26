function fr(){
  return `<div class="ticker-bar" aria-label="系统公告"><span class="tk-tag">系统公告</span><div class="tk-vp"><div class="tk-track"></div></div></div>`;
}
function startLiveTicker(bar){
  if(!bar)return;
  const track=bar.querySelector(".tk-track");
  if(!track)return;
  const notices=[
    "赛程时间按北京时间显示 · 可在历史赛果中查看已完赛场次",
    "本平台数据、模型概率与组合测算仅供沙盘演示与风险研究参考",
    "体育赛事存在高度不确定性 · 请理性看待概率波动与回撤风险"
  ];
  track.innerHTML="";
  for(const text of notices){
    const item=document.createElement("span"), dot=document.createElement("i");
    item.className="tk-it";
    dot.className="tk-dot";
    item.append(dot,text);
    track.append(item);
  }
}
