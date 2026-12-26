// Only built into the V007 test site. No merchant request is made by this form.
async function testCheckoutDialog(view,packageId,type,quote){
  const watch=paymentWatch;
  if(!paymentSession(watch)||!watch.uid)return T("请先登录","err");
  const checkout=await dt({...view,kicker:"CHECKOUT · 测试支付 · 不会实际扣款"});
  if(checkout.v!=="pay"||!paymentSession(watch))return;
  const channel=A('input[name="pm"]:checked',checkout.el)?.value;
  if(channel!=="wx"&&channel!=="ali")return;
  const wx=channel==="wx",provider=wx?"微信":"支付宝",button=provider+"支付";
  const requestId=Array.from(crypto.getRandomValues(new Uint8Array(16)),n=>n.toString(16).padStart(2,"0")).join("");
  const stamp=new Date(Date.now()+8*3600000).toISOString().replace(/\D/g,"").slice(2,14);
  const cashierNo="WY"+stamp+String(parseInt(requestId.slice(0,8),16)%10000).padStart(4,"0");
  const item=S.packages.find(p=>p.id===packageId)||quote;
  const days=item.dataDays||quote.validDays,uses=packageStrategyUses(item);
  const rights=[days>0&&days+" 天",uses>0&&"策略分析 "+uses+" 次",
    quote.evalCredits>0&&"方案评估 "+quote.evalCredits+" 次"].filter(Boolean).join(" · ");
  const day=quote.unlockDate?" · 开启"+Qt(quote.unlockDate).label+"分析":"";
  let submitting=false;
  function preventDismiss(event){if(submitting&&event.target===event.currentTarget)event.stopImmediatePropagation()}
  async function submit(modal){
    if(submitting||!modal.isConnected||!paymentSession(watch))return;
    submitting=true;
    const pay=A('[data-v="confirm"]',modal),label=pay.textContent;
    const controls=modal.querySelectorAll('input,button');
    controls.forEach(el=>el.disabled=true);
    modal.dismissible=false;
    modal.addEventListener("click",preventDismiss,true);
    pay.innerHTML='<i class="sp"></i> 测试支付中';
    const body={uid:watch.uid,requestId,packageId,type,quote,channel,cashierNo};
    // A lost response can be retried with the same ID without a second grant.
    let result=await X("/api/test/checkout",body);
    if(result?.status===0&&paymentSession(watch)&&modal.isConnected)
      result=await X("/api/test/checkout",body);
    if(!modal.isConnected||modal!==Zt(".k-modal").at(-1))return;
    if(!paymentSession(watch)){Re();return}
    const order=result?.order;
    if(!result?.ok||!order?.testOnly||order.live!==false||order.uid!==watch.uid||
       order.status!=="paid"||result.user?.id!==watch.uid){
      controls.forEach(el=>el.disabled=false);
      modal.dismissible=true;
      pay.textContent=label;
      submitting=false;
      if(result?.status===409){Re();await Xa()}
      T(result?.msg||"测试支付未确认，请核对订单记录","err");
      return;
    }
    Re();
    Dt(result.user,result.orders);
    await to(order);
  }
  return dt({
    kicker:wx?"WECHAT PAY":"ALIPAY CASHIER",title:provider+"收银台",cls:"pay cashier-dlg",
    body:`<div class="cashier">
      <div class="cs-meta"><span>订单号 <b>${m(cashierNo)}</b></span><span>测试订单 · 请勿转账</span></div>
      <div class="cs-amt"><small>${m(quote.name+day)}</small><b>¥${Number(quote.price).toLocaleString()}</b></div>
      <p class="hint">${m(rights)}</p>
      <div class="cs-st"><i class="sp"></i><span>演示/测试模式已开启，点击下方「${button}」即可领取测试权益，不会实际扣款。</span></div>
    </div>`,
    actions:[{v:"later",label:"稍后支付",cls:"ghost"},{v:"confirm",label:button,cls:"pri"}],
    onAction(action,modal){
      if(action==="confirm"){submit(modal);return true}
    }
  });
}

function showTestReceipt(order,receipt){
  const dialog=dt({
    kicker:"测试支付 · 未实际扣款", title:"会员购买成功", cls:"paid-receipt cashier-dlg",
    body:'<div class="cashier"><div class="qr-box test-success '+(order.channel==="wx"?"wx":"ali")+
         '"><div class="qr-ok" role="status"><span>✓</span><b>付款成功</b></div></div>'+
         '<p>'+m(receipt.body)+'</p></div>',
    actions:[{v:"x",label:"开始使用",cls:"pri"}]
  });
  const box=A(".paid-receipt .test-success");
  if(box)requestAnimationFrame(()=>requestAnimationFrame(()=>box.classList.add("done")));
  return dialog;
}
