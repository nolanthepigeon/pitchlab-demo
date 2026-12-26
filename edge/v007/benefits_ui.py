"""V007 remaining benefits dropdown, using the same balances as My Account."""
SCRIPT = 'app.faf3b29ef307.js'
OLD = '<div class="kpi"><small>分析次数</small><b>${o.toLocaleString()}次</b></div>'
JS = """
function remainingBenefits(user, strategy){
  const q=reviewUses(user,"custom",user.currentDate);
  const active=document.querySelector(".tb details.remaining-benefits[open]");
  return `<details class="kpi remaining-benefits"${active?" open":""}>
    <summary>剩余权益</summary>
    <div class="remaining-menu">
      <div><span>策略剩余</span><b>${strategy}次</b></div>
      <div><span>数据剩余</span><b>${accountDataDays(user)}天</b></div>
      <div><span>评估剩余</span><b>${q.trial+q.self+q.strategy}次</b></div>
    </div>
  </details>`;
}
function dismissBenefits(event){
  const panel=document.querySelector(".tb details.remaining-benefits[open]");
  if(panel&&!panel.contains(event.target))panel.open=false;
}
document.addEventListener("click",dismissBenefits,true);
document.addEventListener("focusin",dismissBenefits,true);
document.addEventListener("keydown",event=>{
  if(event.key!=="Escape")return;
  const panel=document.querySelector(".tb details.remaining-benefits[open]");
  if(!panel)return;
  event.preventDefault();
  event.stopPropagation();
  panel.open=false;
  panel.querySelector("summary").focus();
},true);
"""
CSS = """
.tb:has(.remaining-benefits[open]){position:relative;z-index:15}
.tb .remaining-benefits{position:relative;flex-shrink:0}
.tb .remaining-benefits>summary{display:flex;align-items:center;gap:5px;min-height:35px;font-size:13px;font-weight:600;color:#e7edf4;cursor:pointer;white-space:nowrap;list-style:none}
.tb .remaining-benefits>summary::-webkit-details-marker{display:none}
.tb .remaining-benefits>summary:after{content:"";border:4px solid transparent;border-bottom:0;border-top-color:#8fa7be}
.tb .remaining-benefits[open]>summary:after{transform:rotate(180deg)}
.tb .remaining-menu{position:absolute;right:0;top:calc(100% + 7px);width:166px;padding:5px 13px;border:1px solid #274158;border-radius:8px;background:#0b131e;box-shadow:0 8px 24px #0008}
.tb .remaining-menu>div{display:flex;align-items:center;justify-content:space-between;gap:8px;font-size:13px;line-height:35px;white-space:nowrap;color:#c3d1df}
.tb .remaining-menu>div+div{border-top:1px solid var(--ln)}
.tb .remaining-menu b{font-size:14px;color:#eef5fb}
@media(max-width:600px){.tb .remaining-benefits>summary{font-size:11px;gap:3px}.tb .remaining-menu{width:148px}}
@media(max-width:380px){.tb .remaining-menu{right:-28px}}
"""

def render(name, blob):
    if name == 'app.css':
        assert b'.remaining-benefits' not in blob
        return blob + CSS.encode()
    if name != SCRIPT:
        return blob
    text = blob.decode()
    anchor = 'function Jd(t){'
    assert text.count(OLD)==1 and text.count(anchor)==1
    return text.replace(anchor, JS+anchor).replace(OLD,'${remainingBenefits(t,o)}').encode()
