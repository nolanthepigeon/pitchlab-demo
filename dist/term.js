// User-facing analysis terminal: match list, report, bet slip, wallet.
import * as E from "./engine.js?v=20261217a";
const verifyTerminalRouteBinding = () => E.API.getRouteToken() || E.S?.user?.executionEpoch || "";
import { MATCHES, DAYS, PLAYS, team, probability } from "./engine.js?v=20261217a";
import { consistentPicks, flag, FORM, RADAR_AXES, ROUND_NAMES, OPP, indexData, teamMeta, STANDINGS, marketBias, gossipData } from "./data.js?v=20261217a";
import { runReasoning, countUp, miniThink } from "./think.js?v=20261217a";
import { radar, lines, spark, equity, bars, donut } from "./charts.js?v=20261217a";
import { $, $$, esc, money, toast, modal, closeModal, drawer, closeDrawer } from "./ui.js?v=20261217a";
import * as Calc from "./calc.js?v=20261217a";
import { betRow } from "./calc.js?v=20261217a";

const C = { home: "#2a8dff", away: "#ff9a3d", up: "#20d39a", down: "#ff5b6b" };
const brandName = () => E.S.cfg?.siteName || "稳茵量化风控沙盘";
const brandEn = () => E.S.cfg?.siteEnName || "WENYIN QUANT";

let sel = null; // selected match id
let filter = "today"; // all | today (在售) | res (赛中及终场)
let quickFilter = "all";
const expandedDays = new Set();
let dataVenueOnly = false; // 同主客一键筛选
let mtab = "list";
let rtab = "ai";          // report tab: ai | lineup | idx | intel | data | bias | gossip
let centerMode = "match"; // match | priority (synced with right panel 系统今日优选策略)
let dataSub = "preview";  // data sub-tab: preview (前瞻) | stats (统计)
let idxPlay = "spf", idxView = "odds";
let biasPlay = "spf";
const openFolds = new Set(["boards"]); // core quant charts open by default so key visual edge shows immediately
const ANIM_KEY = "wy.seenAnimDays";
const loadSeenAnimDays = () => {
  try { return new Set(JSON.parse(localStorage.getItem(ANIM_KEY) || "[]")); }
  catch { return new Set(); }
};
const seenAnimDays = loadSeenAnimDays();
const markAnimSeen = (dk) => {
  seenAnimDays.add(dk);
  try { localStorage.setItem(ANIM_KEY, JSON.stringify([...seenAnimDays].slice(-40))); } catch {}
};
let pendingAnimDay = null; // ONLY armed when user actively unlocks a lottery day for the first time
const myVote = {};
const GF_LOGO = `<svg class="gf-logo" viewBox="0 0 32 32" aria-hidden="true"><defs><linearGradient id="gfg-app" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#20d39a"/><stop offset="100%" stop-color="#2a8dff"/></linearGradient></defs><polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="none" stroke="url(#gfg-app)" stroke-width="2"/><path d="M16 7L24 14L16 25L8 14Z" fill="url(#gfg-app)" opacity=".2"/><path d="M7 11L16 15L25 11L19 20L16 25L13 20Z" fill="url(#gfg-app)"/><circle cx="16" cy="11.5" r="1.9" fill="#e9fff7"/></svg>`;
const qtip = (t) => `<i class="qtip" data-tip="${t}">?</i>`;
const pctS = (p, d = 1) => (p * 100).toFixed(d) + "%";

// ---------------- realistic SMS verification helper ----------------
const smsStore = { phone: "", timer: 0, until: 0 };
function syncSmsButtons() {
  const left = Math.ceil((smsStore.until - Date.now()) / 1000);
  for (const prefix of ["lg", "ob"]) {
    const button = $("#" + prefix + "-send");
    if (!button || button.dataset.sending) continue;
    const waiting = left > 0 && $("#" + prefix + "-phone")?.value.trim() === smsStore.phone;
    button.disabled = waiting;
    button.textContent = waiting ? `${left}s 后重发` : "获取验证码";
  }
  if (left <= 0) clearInterval(smsStore.timer);
}
document.addEventListener("input", (e) => {
  if (e.target.matches("#lg-phone, #ob-phone")) syncSmsButtons();
});
function showSmsBanner(phone, code, onFill) {
  $(".sms-banner")?.remove();
  const b = document.createElement("div");
  b.className = "sms-banner";
  b.innerHTML = `<div class="sms-ic">💬</div><div class="sms-tx"><div class="sms-hd"><b>演示短信</b><small>刚刚 · ${esc(phone.replace(/^(\d{3})\d{4}(\d{4})$/, "$1****$2"))}</small></div>
    <p>【${esc(brandName())}】您的安全验证码为 <b>${code}</b>，5分钟内有效。请勿泄露给他人，如非本人操作请忽略。</p></div>
    <div class="sms-act"><button type="button" class="k-btn sm pri" data-fill>一键填入</button><button type="button" class="sms-x" aria-label="关闭">×</button></div>`;
  document.body.append(b);
  const kill = () => { b.classList.add("out"); setTimeout(() => b.remove(), 260); };
  b.querySelector("[data-fill]").onclick = () => { onFill?.(code); kill(); };
  b.querySelector(".sms-x").onclick = kill;
  setTimeout(() => { if (document.body.contains(b)) kill(); }, 18000);
}
async function triggerSms(phoneInput, btnSel, codeSel) {
  const phone = (phoneInput?.value || "").trim();
  if (!/^1[3-9]\d{9}$/.test(phone)) {
    phoneInput?.classList.remove("shake"); void phoneInput?.offsetWidth; phoneInput?.classList.add("shake");
    toast("请输入正确的 11 位中国大陆手机号", "err");
    phoneInput?.focus();
    return false;
  }
  if (smsStore.phone === phone && smsStore.until > Date.now()) { syncSmsButtons(); return false; }
  const curBtn = $(btnSel);
  if (curBtn) { curBtn.dataset.sending = "1"; curBtn.disabled = true; curBtn.textContent = "发送中…"; }
  const res = await E.sendSMS(phone);
  if (curBtn) delete curBtn.dataset.sending;
  if (!res?.ok) {
    if (curBtn) { curBtn.disabled = false; curBtn.textContent = "获取验证码"; }
    toast(res?.msg || "短信发送失败", "err");
    return false;
  }
  smsStore.phone = phone;
  smsStore.until = Date.now() + (res.cooldownSeconds || 60) * 1000;
  clearInterval(smsStore.timer);
  syncSmsButtons();
  smsStore.timer = setInterval(syncSmsButtons, 1000);
  if (res.mockCode) {
    showSmsBanner(phone, res.mockCode, (c) => {
      const ci = $(codeSel) || $("#ob-code, #lg-code");
      if (ci && $("#ob-phone, #lg-phone")?.value.trim() === phone) {
        ci.value = c;
        ci.dispatchEvent(new Event("input", { bubbles: true }));
      }
    });
    toast("模拟短信验证码已发送，请查收顶部通知");
  } else {
    toast("短信验证码已发送至您的手机，请注意查收");
  }
  return true;
}
function openLegal(which, agreeTargetId = "") {
  const sn = esc(brandName()), en = esc(brandEn());
  const docs = {
    terms: ["用户服务协议", `<p>1. ${sn}（${en}，以下简称“本平台”）为用户提供基于足球赛事公开数据的量化统计建模、概率推演与个人虚拟沙盘仓位管理演练服务。</p><p>2. 本平台所有虚拟预算、模拟投注记录与收益曲线均仅用于策略复盘与风险纪律训练，不构成任何收益承诺，亦不提供任何形式的真实资金交易或线上代购彩票服务。</p><p>3. 策略套餐积分仅用于解锁平台赛事深度分析报告，按日开启、同日不重复扣分。</p>`],
    privacy: ["隐私保护政策", "<p>1. 账号以手机号识别，发送验证码时需向短信服务商传递手机号。运营后台显示脱敏号码。</p><p>2. 站内保存称呼、虚拟预算、测评结果、模拟记录、积分与套餐订单，用于生成画像、计算风险提示、记账、核对订单及客户管理。授权管理员可查看账户档案及使用情况。系统可根据试用结果和积分状态进行客户分组和记录跟进，守护模式账户排除销售分配。</p><p>3. 可在个人档案中修改偏好。当前账户周期内有未撤销的模拟记录时，初始预算会锁定。需要核对或申请删除个人资料时，请联系运营方。</p>"],
    sandbox: ["虚拟沙盘模拟演练说明", `<p>1. <b>纯虚拟资金演练：</b>${sn}内展示的全部初始预算、可用资金、累计盈亏与收益曲线均为个人虚拟沙盘演练数据，不涉及任何真实资金充值投注、撮合交易或资金托管。</p><p>2. <b>赛前主判与模拟方案</b>　系统分别对胜平负、让球胜平负的固定奖金做幂法去水，结合近期战绩、阵容和伤停解读比赛。本场优选只看当前比赛，今日优选从当日在售场次中选择。系统按测评档位和模拟预算筛选，优选方案可填入计算器。</p><p>3. <b>参考清单与合规边界：</b>「虚拟演练清单」与「保存相册」用于个人复盘。部分数值为模型估算，不是实际票据或投注凭证。本平台不受理投注或代购。</p><p>4. <b>理性看待赛事波动：</b>体育赛事受临场状态、红黄牌与偶然因素影响较大，短期连错或回撤属正常概率分布现象，请始终保持理性演练与健康心态。</p>`],
  }[which] || ["服务说明", ""];
  document.querySelectorAll(".legal-ov").forEach((x) => x.remove());
  const ov = document.createElement("div");
  ov.className = "k-modal legal-ov in";
  ov.innerHTML = `<div class="k-dlg"><div class="k-top"><small class="k-kick">AGREEMENT</small><button type="button" class="k-x" aria-label="关闭">×</button></div><h3>${docs[0]}</h3><div class="k-body legal-b">${docs[1]}</div><div class="k-acts"><button type="button" class="k-btn ghost" data-legal-close>关闭</button><button type="button" class="k-btn pri" data-legal-agree>我已阅读并同意</button></div></div>`;
  document.body.append(ov);
  const close = () => ov.remove();
  ov.querySelector(".k-x").onclick = close;
  ov.querySelector("[data-legal-close]").onclick = close;
  ov.querySelector("[data-legal-agree]").onclick = () => {
    if (agreeTargetId) {
      const cb = document.getElementById(agreeTargetId);
      if (cb && !cb.checked) {
        cb.checked = true;
        cb.dispatchEvent(new Event("change", { bubbles: true }));
      }
    }
    close();
  };
  ov.onclick = (e) => { if (e.target === ov) close(); };
}

export function openWechatCS() {
  const c = E.S.cfg || {};
  const wx = (c.csWechat || "").trim();
  const hours = (c.csHours || "每日 09:00 – 23:00").trim();
  const qr = (c.csQr || "").trim();
  if (!wx && !qr) {
    toast("暂未配置微信客服联系方式");
    return;
  }
  const body = `<div class="cs-card">
    ${qr ? `<div class="cs-qr"><img src="${esc(qr)}" alt="微信客服二维码"></div>` : `<div class="cs-qr cs-qr-empty"><span>微信</span><small>请搜索下方微信号添加专属客服</small></div>`}
    ${wx ? `<div class="cs-wx"><div><small>专属客服微信号</small><b>${esc(wx)}</b></div><button type="button" class="k-btn sm pri" data-v="copywx">复制微信号</button></div>` : ""}
    <p class="cs-hours">服务时间：${esc(hours)}</p>
    <p class="hint">添加微信客服可咨询套餐开通、人工审单到账、功能使用与数据复盘问题。</p>
  </div>`;
  modal({
    kicker: "WECHAT SUPPORT",
    title: `${brandName()} · 微信客服`,
    cls: "cs-dlg",
    body,
    actions: [{ v: "__close", label: "关闭", cls: "ghost" }],
    onAction: (v) => {
      if (v === "copywx" && wx) {
        if (navigator.clipboard?.writeText) navigator.clipboard.writeText(wx).catch(() => {});
        else { const ta = document.createElement("textarea"); ta.value = wx; document.body.append(ta); ta.select(); try { document.execCommand("copy"); } catch {} ta.remove(); }
        toast(`已复制微信号：${wx}`);
        return true;
      }
      return false;
    },
  });
}

const isHistorical = state => state === "finished" || state === "voided" || state === "live";
function matchState(u, m) {
  if (E.isVoided(m)) return "voided";
  return E.isSettled(u, m) ? "finished" : E.matchState(m);
}
function inFilter(u, m) {
  const state = matchState(u, m);
  if (filter === "res") return isHistorical(state);
  return filter === "all" || (state === "open" && E.sellable(u, m));
}
function showMatchPanel() {
  if (centerMode === "priority") Calc.setSub("calc");
  centerMode = "match";
}
function selectMatch(u, m) {
  if (sel !== m?.id) rtab = "ai";
  sel = m?.id ?? null;
  mtab = "rep";
  showMatchPanel();
  if (!m) return;
  if (!inFilter(u, m)) filter = isHistorical(matchState(u, m)) ? "res" : "all";
  if (!passesQuick(m)) quickFilter = "all";
  expandedDays.add(m.matchDate);
}
function startSessionView() {
  Calc.reset();
  Calc.setSub("calc");
  filter = "today";
  resetFilters();
  rtab = "ai";
  mtab = "list";
  sel = null;
  render();
  location.hash = sel == null ? "#app" : "#app/" + sel;
}

const root = () => $("#term");
export function mount(id, opts = {}) {
  document.body.className = "mode-app";
  E.applyBrand(E.S.cfg);
  const u = E.cur();
  const valid = Number.isInteger(id) && MATCHES[id];
  if (valid) selectMatch(u, MATCHES[id]);
  if (!root().dataset.ready) shell();
  render();
  if (E.S.ready) {
    E.init().then(() => {
      if (!document.body.classList.contains("mode-app")) return;
      const nu = E.cur();
      render();
      if (!opts.skipAuto && E.S.onboarded) {
        if (nu.pendingReonboard && !$(".k-modal")) openRegister(false, nu);
        else flush();
      }
    }).catch(() => {});
  }
  if (opts.skipAuto) return;
  if (!E.S.onboarded) openRegister(true);
  else if (u.pendingReonboard) openRegister(false, u);
  else flush();
}

export async function openRegister(first = false, editing = null) {
  const isRe = !!editing;
  const sn = esc(brandName()), en = esc(brandEn());
  const r = await modal({
    kicker: "PROFILE CALIBRATION",
    title: isRe ? "更新个人风控档案" : "设置模拟预算和风险偏好",
    cls: "brief",
    dismiss: !first && !isRe,
    body: `<p>${sn}（${en}）根据虚拟预算、未结算金额和风险偏好评估本轮方案。</p>
      <div class="brief-list">
        <div><b>模拟预算</b><span>设置初始虚拟资金，作为计算单场投入的依据。</span></div>
        <div><b>风险偏好</b><span>根据测评结果选择策略，设定投入和回撤提示。</span></div>
        <div><b>账本复盘</b><span>查看每笔模拟投入、结算回款与净值变化。</span></div>
      </div>`,
    actions: [
      ...(first && !isRe && E.S.allowDemoUsers ? [{ v: "demo", label: "使用演示账户体验", cls: "ghost" }] : !isRe ? [{ v: "__close", label: "暂不注册", cls: "ghost" }] : []),
      { v: "go", label: isRe ? "开始重新校准档案" : "开始建档", cls: "pri" },
    ],
  });
  if (r.v === "demo") { await E.switchUser(E.S.demoUsers[0]?.id || ""); render(); flush(); return; }
  if (r.v === "go") onboarding(first && !isRe, editing);
}

export async function openLogin(initialPhone = "", remember = true) {
  const u = E.cur();
  let tab = "sms";
  const body = () => `
    <div class="auth-tabs"><button type="button" class="${tab === "sms" ? "on" : ""}" data-at="sms">手机验证码登录</button>${E.S.allowDemoUsers ? `<button type="button" class="${tab === "demo" ? "on" : ""}" data-at="demo">演示账户快捷登录</button>` : ""}</div>
    ${tab === "sms" ? `<div class="auth-form">
      <label class="fld">手机号<div class="ph-in"><span>+86</span><input id="lg-phone" value="${esc(initialPhone)}" inputmode="numeric" maxlength="11" placeholder="请输入 11 位手机号"></div></label>
      <label class="fld">短信验证码<div class="sms-in"><input id="lg-code" inputmode="numeric" maxlength="6" placeholder="请输入 6 位验证码"><button type="button" class="k-btn ghost sms-btn" id="lg-send">获取验证码</button></div></label>
      <div class="auth-row"><label class="chk"><input type="checkbox" id="lg-auto" ${remember ? "checked" : ""}><span>7 天内自动登录</span></label><span class="hint">未注册手机号验证后将自动引导建档</span></div>
      <div class="chk agree"><input type="checkbox" id="lg-agree" checked><span class="chk-txt"><label for="lg-agree">登录即代表同意</label> <a href="#" data-legal="terms" data-agree-for="lg-agree">《用户服务协议》</a> 与 <a href="#" data-legal="privacy" data-agree-for="lg-agree">《隐私保护政策》</a></span></div>
    </div>` : `<div class="auth-demo"><p class="hint">选择预置演示账户免验证进入，体验不同风控画像与虚拟资金状态：</p>
      <div class="who">${(E.S.demoUsers.length ? E.S.demoUsers : E.S.users).map((x) => { const w = E.wallet(x); return `<button class="wu ${x.id === u.id ? "on" : ""}" data-v="u:${x.id}"><i>${esc(x.name[0])}</i><div><b>${esc(x.name)}</b><small>${E.LEVELS[x.level]} · ${E.yuan(w.net)} · ${x.points} 积分</small></div></button>`; }).join("")}</div></div>`}`;
  const acts = () => tab === "sms"
    ? [{ v: "reg", label: "免费注册新账户", cls: "ghost" }, { v: "submit", label: "立即登录", cls: "pri" }]
    : [{ v: "reg", label: "免费注册新账户", cls: "ghost" }, { v: "__close", label: "取消", cls: "ghost" }];

  let authedPhone = "", authedCode = "";
  queueMicrotask(syncSmsButtons);
  const r = await modal({
    kicker: "SIGN IN", title: `登录 ${brandName()} 分析台`, body: body(), cls: "auth-dlg",
    actions: acts(),
    onAction: (v, el) => {
      if (v === "submit") {
        const phEl = $("#lg-phone", el), cdEl = $("#lg-code", el), agEl = $("#lg-agree", el);
        const phone = (phEl?.value || "").trim(), code = (cdEl?.value || "").trim();
        if (!/^1[3-9]\d{9}$/.test(phone)) { phEl?.classList.add("shake"); toast("请输入正确的 11 位手机号", "err"); return true; }
        if (!/^\d{6}$/.test(code)) { cdEl?.classList.remove("shake"); void cdEl?.offsetWidth; cdEl?.classList.add("shake"); toast("请输入 6 位短信验证码", "err"); return true; }
        if (!agEl?.checked) { agEl?.closest(".chk")?.classList.add("shake"); toast("请先勾选同意用户协议与隐私政策", "err"); return true; }
        authedPhone = phone; authedCode = code;
        remember = !!$("#lg-auto", el)?.checked;
        return false;
      }
      return false;
    },
  });
  if (r.v === "reg") { openRegister(false); return; }
  if (r.v === "submit" && authedPhone) {
    const res = await E.smsLogin(authedPhone, authedCode, remember);
    if (!res?.ok) { toast(res?.msg || "登录校验失败", "err"); openLogin(authedPhone, remember); return; }
    if (res.needRegister) {
      toast("验证通过！首次登录请完善您的个人风控档案");
      onboarding(false, null, authedPhone);
    } else {
      startSessionView();
      toast("登录成功");
      flush();
    }
    return;
  }
  if (r.v?.startsWith("u:")) {
    const res = await E.switchUser(r.v.slice(2));
    if (!res?.ok) { toast(res?.msg || "切换失败", "err"); return; }
    startSessionView();
    flush();
  }
}

// Delegated listeners for login modal tabs, SMS send button & legal links
document.addEventListener("click", (e) => {
  const leg = e.target.closest("[data-legal]");
  if (leg) { e.preventDefault(); e.stopPropagation(); openLegal(leg.dataset.legal, leg.dataset.agreeFor || ""); return; }
  const sendLg = e.target.closest("#lg-send");
  if (sendLg) { triggerSms($("#lg-phone"), "#lg-send", "#lg-code"); return; }
  const sendOb = e.target.closest("#ob-send");
  if (sendOb) { triggerSms($("#ob-phone"), "#ob-send", "#ob-code"); return; }
  const at = e.target.closest(".auth-dlg [data-at]");
  if (at) {
    const dlg = at.closest(".auth-dlg"), t = at.dataset.at;
    if (!E.S.allowDemoUsers || at.classList.contains("on")) return;
    queueMicrotask(syncSmsButtons);
    dlg.querySelectorAll("[data-at]").forEach((b) => b.classList.toggle("on", b.dataset.at === t));
    const u = E.cur();
    const bodyEl = dlg.querySelector(".k-body"), actsEl = dlg.querySelector(".k-acts");
    if (t === "sms") {
      bodyEl.innerHTML = `<div class="auth-tabs"><button type="button" class="on" data-at="sms">手机验证码登录</button><button type="button" data-at="demo">演示账户快捷登录</button></div>
        <div class="auth-form">
          <label class="fld">手机号<div class="ph-in"><span>+86</span><input id="lg-phone" inputmode="numeric" maxlength="11" placeholder="请输入 11 位手机号"></div></label>
          <label class="fld">短信验证码<div class="sms-in"><input id="lg-code" inputmode="numeric" maxlength="6" placeholder="请输入 6 位验证码"><button type="button" class="k-btn ghost sms-btn" id="lg-send">获取验证码</button></div></label>
          <div class="auth-row"><label class="chk"><input type="checkbox" id="lg-auto" checked><span>7 天内自动登录</span></label><span class="hint">未注册手机号验证后将自动引导建档</span></div>
          <div class="chk agree"><input type="checkbox" id="lg-agree" checked><span class="chk-txt"><label for="lg-agree">登录即代表同意</label> <a href="#" data-legal="terms" data-agree-for="lg-agree">《用户服务协议》</a> 与 <a href="#" data-legal="privacy" data-agree-for="lg-agree">《隐私保护政策》</a></span></div>
        </div>`;
      actsEl.innerHTML = `<button class="k-btn ghost" data-v="reg">免费注册新账户</button><button class="k-btn pri" data-v="submit">立即登录</button>`;
    } else {
      bodyEl.innerHTML = `<div class="auth-tabs"><button type="button" data-at="sms">手机验证码登录</button><button type="button" class="on" data-at="demo">演示账户快捷登录</button></div>
        <div class="auth-demo"><p class="hint">选择预置演示账户免验证进入，体验不同风控画像与虚拟资金状态：</p>
        <div class="who">${(E.S.demoUsers.length ? E.S.demoUsers : E.S.users).map((x) => { const w = E.wallet(x); return `<button class="wu ${x.id === u.id ? "on" : ""}" data-v="u:${x.id}"><i>${esc(x.name[0])}</i><div><b>${esc(x.name)}</b><small>${E.LEVELS[x.level]} · ${E.yuan(w.net)} · ${x.points} 积分</small></div></button>`; }).join("")}</div></div>`;
      actsEl.innerHTML = `<button class="k-btn ghost" data-v="reg">免费注册新账户</button><button class="k-btn ghost" data-v="__close">取消</button>`;
    }
  }
});

function tickerHtml() {
  const seq = [];
  const demo = E.S.allowDemoUsers && !MATCHES.some(m => m?.live);
  if (demo) {
    seq.push('<span class="tk-it"><i class="tk-dot"></i>沙盘示例 · 选中场次查看攻防对位，填入计算器对比不同赛果的回款</span>');
  } else {
    const liveNotifs = (E.S.notifications || [])
      .map((n) => n.title)
      .filter(Boolean);
    const liveMs = MATCHES.filter((m) => m && m.live);
    const liveDyn = [];
    if (liveMs.length) {
      const topLive = liveMs.find((m) => E.sellable(E.cur(), m) && m.sports?.styleTags?.length);
      if (topLive) liveDyn.push(`焦点扫描 · ${topLive.no} ${team(topLive.home)} vs ${team(topLive.away)}（${topLive.sports.styleTags.slice(0, 2).join(" / ")}）`);
    }
    for (const txt of [...liveDyn, ...liveNotifs]) {
      seq.push(`<span class="tk-it"><i class="tk-dot"></i>${esc(txt)}</span>`);
    }
  }
  if (!seq.length) {
    seq.push(`<span class="tk-it"><i class="tk-dot"></i>赛程时间按北京时间显示 · 可在历史赛果中查看已完赛场次</span>`);
  }
  const track = seq.join("");
  return `<div class="ticker-bar" aria-label="系统播报"><span class="tk-tag">${demo ? "沙盘示例" : "系统播报"}</span><div class="tk-vp"><div class="tk-track">${track}${track}</div></div></div>`;
}

function beijingTime(value, year = false) {
  if (!value) return "";
  const ts = new Date(value).getTime();
  return Number.isFinite(ts) ? new Date(ts + 28800000).toISOString().slice(year ? 0 : 5, 16).replace("T", " ") : "";
}
function syncLabel(state, now = Date.now()) {
  const { capturedAt, interval = 15, failed } = state.feed || {};
  const label = beijingTime(capturedAt);
  const desc = (label ? "赛程与赔率检查于 " + label + "（北京时间）" : "暂无采集记录") + "，每 " + interval + " 分钟检查一次";
  if (state.feedOffline || state.loadError) return ["连接中断", label ? "上次采集 " + label + "（北京时间）" : "暂未获取赛程", true];
  if (state.allowDemoUsers && !MATCHES.some((m) => m && m.live)) return ["示例赛程", "沙盘训练场", false];
  if (failed) return ["采集失败", desc, true];
  if (state.feed?.scoreFailed) {
    const at = beijingTime(state.feed.scoredAt);
    return ["比分更新中", at ? "最近比分 " + at + "（北京时间）" : "等待首次比分同步", true];
  }
  if (!label) return ["待采集", desc, true];
  if (now - capturedAt > (interval * 2 + 1) * 60000) return ["更新延迟", desc, true];
  return [label.slice(6) + " 数据更新", desc, false];
}
function displaySync() {
  const tag = $(".sync-tag", root());
  if (!tag) return;
  const [label, title, stale] = syncLabel(E.S);
  tag.textContent = label;
  tag.title = title;
  tag.classList.toggle("stale", stale);
  const warning = $("#feed-warning", root());
  if (warning) {
    warning.hidden = !stale;
    warning.textContent = stale ? label + " · " + title : "";
  }
}
function canRefresh() {
  return !document.hidden && document.body.classList.contains("mode-app") && !thinking &&
    !$(".k-modal, .k-drawer, .ob-ov") && !document.activeElement?.matches("input, textarea, select, [contenteditable]");
}
async function refreshCalendar() {
  if (!canRefresh()) return;
  await E.checkCalendar(canRefresh);
  if (canRefresh() && Date.now() >= nextTransition) render();
  else displaySync();
}

let lastTickerDisc = "", nextTransition = Infinity;
function shell() {
  root().dataset.ready = 1;
  lastTickerDisc = "";
  root().innerHTML = `<div id="tk-host">${tickerHtml()}</div><div class="tb"></div><div class="G" data-tab="rep">
    <section class="pn plist"><div class="pn-h"><div><small>MATCH CENTER <button class="sync-tag" data-a="reloadFeed" title="刷新赛程">待采集</button></small><h2>竞彩足球</h2></div><div class="seg" id="lf"></div></div>
      <small id="feed-warning" hidden></small>
      <div class="qf-bar" id="qfb"></div>
      <div class="pn-b" id="list"></div>
      <div class="plist-foot" id="plist-cs"></div></section>
    <section class="pn prep"><div class="pn-b" id="rep"></div></section>
    <section class="pn pslip"><div id="slip"></div></section>
  </div>
  <nav class="mtab">${[["list", "赛事"], ["rep", "分析"], ["slip", "投注"], ["me", "我的"]].map(([k, l]) => `<button data-mt="${k}">${l}</button>`).join("")}</nav>`;
  root().addEventListener("click", onClick);
  root().addEventListener("input", onInput);
  $("#qfb").addEventListener("change", e => setQuickFilter(e.target.value));
  Calc.setRender(() => render());
  Calc.setPriorityHandler(on => { centerMode = on ? "priority" : "match"; });
  Calc.setEvalPurchaseHandler?.((kind, pkgId, offer) => buyPackage(pkgId || kind, "", offer));
  Calc.setUpgradeHandler?.(() => plans("", "eval"));
  Calc.setNeedUnlockHandler?.(() => {
    Calc.setSub("pri");
    mtab = "rep";
    render();
  });
  E.onChange(() => {
    if (!document.body.classList.contains("mode-app")) return;
    const m = MATCHES[sel];
    if (m) {
      if (!inFilter(E.cur(), m)) filter = "all";
      if (!passesQuick(m)) quickFilter = "all";
      expandedDays.add(m.matchDate);
    }
    render();
  });
  setInterval(refreshCalendar, 30000);
  document.addEventListener("visibilitychange", refreshCalendar);
  window.addEventListener("pageshow", refreshCalendar);
  window.addEventListener("online", refreshCalendar);
}

export function render() {
  const u = E.cur(), c = E.S.cfg;
  syncFollows(u);
  const prior = sel;
  const view = matchGroups(u);
  const visible = view.groups.filter(g => g.expanded).flatMap(g => g.ms);
  if (!visible.some(m => m.id === sel)) {
    sel = visible[0]?.id ?? null;
    if (prior !== sel) rtab = "ai";
  }
  if (prior !== sel && location.hash.startsWith("#app/") && !["#app/plans", "#app/ledger"].includes(location.hash)) {
    history.replaceState(null, "", sel == null ? "#app" : "#app/" + sel);
  }
  displaySync();
  E.applyBrand(c);
  const curDisc = JSON.stringify([c?.footerDisclaimer, E.S.allowDemoUsers, E.S.notifications, E.S.feed?.revision]);
  if (curDisc !== lastTickerDisc && $("#tk-host")) {
    lastTickerDisc = curDisc;
    $("#tk-host").innerHTML = tickerHtml();
  }
  const keep = (id) => $(id)?.scrollTop || 0;
  const s1 = keep("#list"), s3 = keep("#slip .cx-scroll");
  $(".tb", root()).innerHTML = topbar(u);
  $("#lf").innerHTML = [["all", "全部"], ["today", "开售中"], ["res", "历史赛果"]].map(([k, l]) => `<button class="${filter === k ? "on" : ""}" data-f="${k}">${l}</button>`).join("");
  const qfb = $("#qfb");
  const pills = [["all", "全部"], ["high", "高把握"], ["move", "盘口异动"], ["following", "我的关注"]];
  qfb.innerHTML = pills.map(([key, label]) => `<button type="button" class="${quickFilter === key ? "on" : ""}" data-a="qf" data-v="${key}">${label}</button>`).join("") +
    `<select aria-label="赛事类型" class="${quickFilter.startsWith("lg:") ? "on" : ""}"><option value="all">类型</option>${view.leagues.map(lg =>
      `<option value="lg:${esc(lg)}"${quickFilter === "lg:" + lg ? " selected" : ""}>${esc(lg)}</option>`).join("")}</select>`;
  $("#list").innerHTML = list(u, view);
  const csHost = $("#plist-cs");
  if (csHost) {
    const hasCS = Boolean((c.csWechat || "").trim() || (c.csQr || "").trim());
    csHost.hidden = !hasCS;
    csHost.innerHTML = hasCS ? `<button type="button" class="cs-side-btn" data-a="wechatCS"><i class="wx-ic">微</i><div><b>联系微信客服</b><small>${esc(c.csHours || "咨询套餐与使用帮助")}</small></div><span>→</span></button>` : "";
  }
  renderReport(u);
  $("#slip").innerHTML = Calc.calcView(u, sel);
  $("#list").scrollTop = prior === sel ? s1 : 0;
  if (prior !== sel) $("#list .mr.on")?.scrollIntoView({ block: "nearest" });
  const cs = $("#slip .cx-scroll"); if (cs) cs.scrollTop = s3;
  Calc.syncFocus(sel);
  $(".G", root()).dataset.tab = mtab === "me" ? "slip" : mtab;
  $$(".mtab button", root()).forEach((b) => b.classList.toggle("on", b.dataset.mt === mtab));
}
let lastRep = null;
function dayKey(u, d) { return `${u.id}:${u.epoch}:${d}`; }
function canShowReasoning(u, m, date) {
  return !E.isVoided(m) && E.dayMatches(date).some(x => !isHistorical(matchState(u, x)));
}
function renderReport(u) {
  const el = $("#rep"), top = el.scrollTop, m = MATCHES[sel];
  if (centerMode === "priority") {
    el.innerHTML = priorityCenterView(u) + publicPicks(u);
    el.scrollTop = lastRep === "priority" ? top : 0;
    lastRep = "priority";
    return;
  }
  if (!m) {
    el.innerHTML = MATCHES.some(Boolean)
      ? `<div class="gate empty-cal"><h3>请选择比赛</h3><p>展开竞彩日或调整筛选条件，查看对应场次。</p></div>`
      : `<div class="gate empty-cal"><h3>${E.S.loadError ? "赛程加载失败" : "当前暂无在售竞彩赛事"}</h3>
          <p>${E.S.loadError ? "请稍后重试。" : "新赛程发布后将在这里显示。"}</p>
          <div class="g-two"><button type="button" class="k-btn pri" data-a="reloadFeed">刷新赛程</button><a class="k-btn ghost" href="#home">返回首页</a></div></div>`;
    lastRep = null;
    return;
  }
  el.innerHTML = report(u, m);
  el.scrollTop = lastRep === sel ? top : 0;
  lastRep = sel;
  tickCountdown();
  const mDate = m.matchDate || DAYS[m.day]?.date || "";
  const dk = dayKey(u, mDate);
  if (pendingAnimDay === dk && !thinking && rtab === "ai" && E.userCan(u,"canViewAiAnalysis",mDate) && canShowReasoning(u, m, mDate)) {
    pendingAnimDay = null;
    markAnimSeen(dk);
    reasonDay(u, mDate);
  }
}
// Live reports are already available when the unlock request succeeds.
let thinking = false;
async function reasonDay(u, dayDate) {
  thinking = true;
  const host = $(".prep"), p = u.profile;
  const dayMs = E.dayMatches(dayDate);
  const m = MATCHES[sel] && (MATCHES[sel].matchDate || DAYS[MATCHES[sel].day]?.date) === dayDate ? MATCHES[sel] : dayMs[0];
  if (dayMs.some((x) => x.live)) {
    thinking = false;
    $("#rep .cards")?.classList.remove("pre");
    return;
  }
  const nSp = dayMs.reduce((acc, x) => acc + Object.values(x.odds).reduce((a, arr) => a + arr.length, 0), 0);
  const hm = teamMeta(m.home), am = teamMeta(m.away);
  const ix = indexData(m);
  const dInfo = E.dayInfo(dayDate);
  const steps = [
    { act: "正在整理", what: `${dInfo.label}（${dInfo.wd}）${dayMs.length} 场示例赛事`, done: `共 5 类玩法、${nSp} 项演示 SP`, ms: 1750 },
    { act: "正在对照", what: "赛前固定奖金变化", done: `${m.no} 主胜 ${ix.moves.hDiff >= 0 ? "+" : ""}${ix.moves.hDiff.toFixed(2)} · ${ix.moves.trendLabel}`, ms: 1850 },
    { act: "正在整理", what: "球队近况、阵型和伤停资料", done: `示例对阵 ${hm.name} ${hm.formation} vs ${am.name} ${am.formation}`, ms: 1750 },
    { act: "正在核对", what: "胜平负与让球胜平负的三项固定奖金", done: "两种玩法分别按幂法去水，得到各自的赛果概率", ms: 1850 },
    { act: "正在对照", what: "比分分布与全场方向", done: "已列出对应的比分、总进球和半全场示例", ms: 1950 },
    { act: "正在整理", what: `${E.riskLabel(p.risk)}型风险档位与可用预算`, done: `${E.riskLabel(p.risk)}型 · 已核对可用预算`, ms: 1650 },
  ];
  await runReasoning(host, { title: "演示 · 当日全赛事 AI 量化推演", engine: `${brandEn()} CORE v3`, steps });
  markAnimSeen(dayKey(u, dayDate));
  thinking = false;
  const cards = $("#rep .cards");
  if (cards) { cards.classList.remove("pre"); cards.classList.add("reveal"); countUp(cards); }
  else render();
}

// ---------------- top bar ----------------
function entitlementPeriod(u) {
  return [E.hasDataSub(u) && `${E.hasFullSub(u) ? "策略" : "数据"}订阅至 ${u.subUntil} 零时（北京）`,
    u.passTierId && "次卡长期有效"].filter(Boolean).join(" · ");
}
function topbar(u) {
  const unreadNotifs = unreadCount();
  const w = E.wallet(u), d = E.dayInfo(u.currentDate || u.day), done = E.dayDone(u), last = !E.hasNextDay(u);
  const cta = u.level === 0 ? "策略套餐" : "续费 / 套餐";
  const tName = u.tierName || E.LEVELS[u.level] || "免费试用";
  const lvTxt = [tName, entitlementPeriod(u)].filter(Boolean).join(" · ");
  const badgeStyle = u.tierBadgeColor ? ` style="border-color:${esc(u.tierBadgeColor)};color:${esc(u.tierBadgeColor)}"` : "";
  return `<a class="brand" href="#home" title="返回首页" aria-label="返回首页">${GF_LOGO}<span class="brand-txt"><b data-brand-name>${esc(brandName())}</b><small data-brand-en>${esc(brandEn())}</small></span></a>
  <div class="clock"><span class="dot ${done ? "" : "live"}"></span><div><small>竞彩日</small><b>${d.label} ${d.wd}</b></div>
    ${!E.dayMatches(u.currentDate).length && last ? '<span class="chip">暂无赛程</span>' : done ? (last ? `<span class="chip">当日已结束</span>` : `<button class="k-btn sm ghost" data-a="next">下一比赛日 →</button>`) : (!last && !E.dayMatches(u.currentDate).some(m => E.sellable(u, m)) ? '<button class="k-btn sm ghost" data-a="next">下一比赛日 →</button>' : "")}</div>
  <div class="kpis">
    <div class="kpi"><small>虚拟资金</small><b>${E.yuan(w.net)}</b></div>
    <div class="kpi"><small>累计盈亏</small><b class="${w.pl > 0 ? "up" : w.pl < 0 ? "down" : ""}">${w.pl > 0 ? "+" : ""}${money(w.pl)} <em>${E.pct(w.ret, true)}</em></b></div>
    <div class="kpi"><small>分析积分</small><b>${u.points.toLocaleString()}</b></div>
    <span class="badge l${u.level}" title="${esc(lvTxt)}" data-tip="${esc(lvTxt)}"${badgeStyle}>${esc(lvTxt)}</span>
  </div>
  <div class="tb-act">
    <button class="k-btn sm pri" data-a="plans">${cta}</button>
    <button class="ib notif-btn" data-a="notif" title="消息中心"><svg viewBox="0 0 20 20"><path d="M10 3a5 5 0 0 0-5 5v3l-1.5 2h13L15 11V8a5 5 0 0 0-5-5zm-1.8 12a2 2 0 0 0 3.6 0"/></svg>${unreadNotifs ? `<em class="ndot">${unreadNotifs}</em>` : ""}<span>消息</span></button>
    <button class="ib" data-a="ledger" title="账本"><svg viewBox="0 0 20 20"><path d="M4 3h12v14H4zM7 7h6M7 10h6M7 13h4"/></svg><span>账本</span></button>
    <button class="ib" data-a="profile" title="风险档案"><svg viewBox="0 0 20 20"><path d="M10 2l7 3v5c0 4-3 7-7 8-4-1-7-4-7-8V5z"/></svg><span>档案</span></button>
    <button class="avatar" data-a="who" title="切换账户">${esc(u.name[0])}</button>
  </div>`;
}

// ---------------- match list ----------------
function primaryMarket(m) {
  const rq = E.quoteLabel(m, "rq") !== "参考 SP";
  return rq && (m.quotedPlays?.spf === false || m.salePlays?.spf === false) ? "rq" : "spf";
}
function spMovementBadge(m, ix = indexData(m, "spf")) {
  if (E.quoteLabel(m, "spf") === "参考 SP") return null;
  if (!ix.hasTrend) return null;
  let best = null;
  for (let i = 0; i < 3; i++) {
    const open = ix.openSp[i], cur = ix.latest[i];
    const drop = open - cur;
    if (open > 1 && (drop >= 0.08 || drop / open >= 0.045)) {
      if (!best || drop > best.drop) best = {
        idx: i, drop, label: `${E.SIDES[i]} SP ↓${drop.toFixed(2)}`,
        tip: `${E.SIDES[i]} SP · 首次采集 ${open.toFixed(2)} → 最新 ${cur.toFixed(2)}（下降 ${drop.toFixed(2)}）`,
      };
    }
  }
  return best;
}

function passesQuick(m) {
  if (quickFilter === "following") return isFollowed(m.id);
  if (quickFilter === "high") return E.matchTier(m).featured;
  if (quickFilter === "move") return Boolean(spMovementBadge(m));
  return !quickFilter.startsWith("lg:") || m.league === quickFilter.slice(3);
}
function setQuickFilter(value) {
  showMatchPanel();
  quickFilter = value;
  render();
}
function resetFilters() {
  quickFilter = "all";
  expandedDays.clear();
  showMatchPanel();
}
function matchGroups(u) {
  const byDay = new Map(), leagues = new Set();
  const now = Date.now();
  nextTransition = Infinity;
  for (const m of MATCHES) {
    if (!m) continue;
    if (m.live) for (const iso of [m.saleEnd, m.koIso]) {
      const t = Date.parse(iso);
      if (t > now) nextTransition = Math.min(nextTransition, t);
    }
    if (!inFilter(u, m)) continue;
    if (m.league?.trim()) leagues.add(m.league);
    if (!byDay.has(m.matchDate)) byDay.set(m.matchDate, []);
    byDay.get(m.matchDate).push(m);
  }
  if (quickFilter.startsWith("lg:") && !leagues.has(quickFilter.slice(3))) quickFilter = "all";
  const groups = [];
  for (const date of [...byDay.keys()].sort((a, b) => filter === "today" ? a.localeCompare(b) : b.localeCompare(a))) {
    const ms = byDay.get(date).filter(passesQuick).sort((a, b) => a.no.localeCompare(b.no, "zh-CN", { numeric: true }) || a.ko.localeCompare(b.ko));
    if (ms.length) groups.push({ date, ms, expanded: expandedDays.has(date) });
  }
  const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
  return { groups, leagues: [...leagues], focusDate: today };
}
function statusLabel(m, state) {
  if (state === "closed" && /取消|推迟|延期|中断|腰斩/.test(m.liveStatus)) return esc(m.liveStatus) + " · 已停售";
  if (state === "live") return /比赛中|进行中|半场|中场|加时|点球/.test(m.liveStatus) ? esc(m.liveStatus) : m.liveScore ? "比赛中" : "已到开球时间 · 赛况待确认";
  return E.stateLabels[state];
}
function matchStage(m, state) {
  // 采集入库时的通用阶段只适用于赛前，真实杯赛轮次始终保留。
  return m.stage === "竞彩赛前" && (isHistorical(state) || state === "voided") ? "" : m.stage;
}
function scoreText(u, m, state) {
  if (state === "live") return m.liveScore?.join("∶") || "比分待更新";
  return E.isSettled(u, m) && E.result(m).ft ? E.result(m).ft.join("∶") : "赛果待确认";
}
function halfText(m) {
  const r = E.result(m);
  return (m.htKnown ?? !m.live) && r.ht ? "半场 " + r.ht.join("∶") : "半场待确认";
}
function list(u, view = matchGroups(u)) {
  if (!view.groups.length) return `<div class="empty">${quickFilter !== "all" ? "没有符合条件的比赛，请调整筛选。" : filter === "res" ? "暂无已确认赛果" : E.S.loadError ? "赛程加载失败，请刷新重试" : "暂无符合条件的赛事"}</div>`;
  return view.groups.map(({ date, ms, expanded }) => {
    const day = E.dayInfo(date);
    const header = `<button type="button" class="dh ${date === view.focusDate ? "cur" : ""}" data-a="foldDay" data-date="${date}" aria-expanded="${expanded}"><b>${expanded ? "▾" : "▸"} ${day.label}</b><span>${day.wd} · ${ms.length} 场</span><span class="day-toggle">${expanded ? "收起" : "展开"}</span></button>`;
    if (!expanded) return header;
    return header + ms.map(m => {
      const state = matchState(u, m);
      const finished = state === "finished", live = state === "live";
      const stage = matchStage(m, state);
      const kickoffDate = m.ko.slice(0, 5);
      const crossDay = kickoffDate !== date.slice(5);
      const play = primaryMarket(m);
      const handicap = m.hcap > 0 ? "+" + m.hcap : m.hcap;
      const rank = (code, side) => {
        const n = m.live ? m.sports?.[side + "Standing"]?.rank : teamMeta(code).rank;
        return n > 0 ? `<em>[${n}]</em>` : "";
      };
      const hit = finished ? E.recommendationHit(m) : "";
      const odds = m.odds?.[play] || [];
      const names = PLAYS[play].opts;
      let right = "";
      if (finished || live) {
        right = `<b class="score">${finished && E.isSettled(u, m) ? "<small>全场</small> " : ""}${scoreText(u, m, state)}</b><small>${finished ? halfText(m) : esc(m.liveStatus || "")}</small>${hit ? `<em class="res-hit ${hit.endsWith("未中") ? "miss" : "main"}">${esc(hit)}</em>` : ""}`;
      } else if (E.hasQuote(m, play) && !E.isVoided(m)) {
        right = odds.map((o,i) => `<i data-tip="${esc(names[i])} · ${E.quoteLabel(m,play)} ${o.toFixed(2)}">${o.toFixed(2)}</i>`).join("");
        const market = play === "rq" ? "让球 " + handicap : "胜平负";
        right += `<small>${market} · ${state === "open" ? E.playStatus(u, m, play) : "最近报价"}</small>`;
      }
      const ix = E.quoteLabel(m,play) !== "参考 SP" ? indexData(m,play) : null;
      const mv = state === "open" && play === "spf" && ix?.hasTrend ? spMovementBadge(m,ix) : null;
      const path = mv ? ix.timeline.map(row => row.sp[mv.idx]) : ix?.path;
      const spTip = mv?.tip || ix?.trendLabel || "";
      const trend = ix?.hasTrend ? spark(path, mv || ix.moves.hDiff <= 0 ? C.up : C.away, 56, 24) : "";
      const followed = isFollowed(m.id);
      return `<div class="wy-fixture"><a class="mr ${m.id === sel ? "on" : ""} ${E.isUnlocked(u,date) ? "" : "lk"}" href="#app/${m.id}" data-mid="${m.id}" ${m.id===sel ? 'aria-current="true"' : ""}>
        <div class="mr-l${crossDay ? " cross-day" : ""}"><b>${esc(m.no)}</b><small>${crossDay ? esc(kickoffDate) + "<br>" : ""}${esc(m.ko.slice(6))}</small><em class="lg-p">${esc(m.league)}</em></div>
        <div class="mr-c"><span>${flag(m.home)}${rank(m.home,"home")}${esc(team(m.home))}</span><span>${flag(m.away)}${rank(m.away,"away")}${esc(team(m.away))}</span></div>
        <div class="mr-s" data-tip="${esc(spTip)}">${trend}${mv ? `<em class="mv-tag">${esc(mv.label)}</em>` : stage ? `<small>${esc(stage)}</small>` : ""}</div>
        <div class="mr-o" data-tip="${finished ? "90分钟常规时间赛果与半场比分" : esc(PLAYS[play].name)}"><small class="match-state ${state}">${statusLabel(m,state)}</small>${right}</div>
      </a><button type="button" class="wy-follow" data-a="followMatch" data-m="${m.id}" data-follow-mid="${m.id}" aria-label="${followed ? "取消关注" : "关注"} ${esc(m.no)}" aria-pressed="${followed}">${followed ? "★" : "☆"}</button></div>`;
    }).join("");
  }).join("");
}

// ---------------- report ----------------
function cdText(m) {
  let ko = m.koIso ? new Date(m.koIso).getTime() : NaN;
  if (!Number.isFinite(ko)) {
    const yr = (m.matchDate || DAYS[m.day]?.date || new Date().toISOString().slice(0, 10)).slice(0, 4);
    ko = new Date(`${yr}-${m.ko.replace(" ", "T")}:00+08:00`).getTime();
  }
  let s = Math.max(0, Math.floor((ko - Date.now()) / 1000));
  const h = Math.floor(s / 3600); s %= 3600;
  return [h, Math.floor(s / 60), s % 60].map((x) => String(x).padStart(2, "0")).join(":");
}
let cdTimer = 0;
function tickCountdown() {
  clearInterval(cdTimer);
  const el = $("#rep .cd");
  if (!el) return;
  const m = MATCHES[Number(el.dataset.m)];
  cdTimer = setInterval(() => {
    if (!document.body.contains(el)) return clearInterval(cdTimer);
    if (Date.now() >= nextTransition && canRefresh()) render();
    else el.textContent = cdText(m);
  }, 1000);
}
function head(m, u) {
  const state = matchState(u, m), settled = state === "finished", playing = state === "live";
  const stage = matchStage(m, state);
  const tag = (m.live ? "" : "演示数据 · ") + statusLabel(m, state);
  const handicap = m.hcap > 0 ? "+" + m.hcap : m.hcap;
  const end = state !== "voided" && m.saleEnd && beijingTime(m.saleEnd);
  const updated = beijingTime(m.sports?.updatedAt);
  const pendingScore = settled && !E.isSettled(u, m) || playing && !m.liveScore;
  let timing = "";
  if (settled && !pendingScore) {
    timing = m.officialRQ ? `让球 ${handicap} · ${PLAYS.rq.opts[E.outcome("rq", E.result(m).ft, null, m.hcap)]}` : "常规时间";
  } else if (playing) timing = esc(m.liveStatus || "已过开赛时间");
  else if (!isHistorical(state) && Date.parse(m.koIso) > Date.now()) timing = `距离开赛 <b class="cd" data-m="${m.id}">${cdText(m)}</b>`;
  const sp = m.sports || null;
  const sub = (code, role, st) => {
    if (m.live) {
      if (st && st.rank > 0) return `${role} · 联赛第 ${st.rank} 名 · ${st.points} 分`;
      return role;
    }
    const meta = teamMeta(code);
    return `[${esc(meta.league)} ${meta.rank}] · 身价 ${meta.value.toFixed(2)}亿欧`;
  };
  const mv = state === "open" ? spMovementBadge(m) : null;
  const stylePills = (sp?.styleTags || []).map((t) => `<span class="st-pill">${esc(t)}</span>`);
  if (mv) stylePills.unshift(`<span class="mv-tag">${esc(mv.label)}</span>`);
  const topFacs = [...(sp?.factors?.home || []).map((f) => ({ ...f, who: team(m.home) })), ...(sp?.factors?.away || []).map((f) => ({ ...f, who: team(m.away) }))].slice(0, 2);
  const facPills = topFacs.map((f) => `<button type="button" class="st-pill ${f.kind === "bad" ? "bad" : "good"}" data-a="jumpIntel" title="查看详细情报">${esc(f.who)} · ${esc(f.tag)}</button>`);
  const tagsRow = (stylePills.length || facPills.length) ? `<div class="rh-tags">${stylePills.join("")}${facPills.join("")}</div>` : "";
  const extraMeta = [sp?.venue ? `球场 ${esc(sp.venue)}` : "", sp?.referee ? `主裁 ${esc(sp.referee)}` : ""].filter(Boolean).join(" · ");
  return `<header class="rh">
    <div class="rh-meta"><span class="tagb">${esc(m.no)}</span><span>${esc(m.league)}${stage ? " · " + esc(stage) : ""}</span><span>北京时间 ${esc(m.ko)}</span><span class="tagb dim">${tag}</span>${end ? `<span>停售 ${end}</span>` : ""}${updated ? `<span>资料更新 ${updated}</span>` : ""}${extraMeta ? `<span>${extraMeta}</span>` : ""}
      <button class="k-btn sm ghost" type="button" data-archive-mid="${m.id}">赛事档案</button><span class="rh-cd">${timing}</span></div>
    <div class="rh-vs">
      <div class="side"><span class="fl">${flag(m.home, "flag big")}</span><div><b>${esc(team(m.home))}</b><small>${sub(m.home, "主队", sp?.homeStanding)}</small></div></div>
      <div class="mid">${state === "voided" ? '<span class="score-pending">无赛果</span>' : settled || playing
        ? `<b class="${pendingScore ? "score-pending" : "fs"}">${scoreText(u, m, state)}</b><small>${settled ? "全场 · " + halfText(m) : "场上比分"}</small>`
        : `<b class="vs">VS</b><small>${E.quoteLabel(m, "rq") === "参考 SP" ? "暂无让球报价" : "让球 " + handicap}</small>`}</div>
      <div class="side r"><div><b>${esc(team(m.away))}</b><small>${sub(m.away, "客队", sp?.awayStanding)}</small></div><span class="fl">${flag(m.away, "flag big")}</span></div>
    </div>
    ${tagsRow}
  </header>`;
}
function rtabs(u) {
  const date = MATCHES[sel]?.matchDate;
  const data = [["boards", "核心量化图表"], ["concl", "多维量化"], ["lineup", "阵容与伤停"],
    ["idx", "盘口走势"], ["intel", "情报"], ["data", "战绩、交锋与积分"], ["bias", "市场热度"]];
  const tab = ([key, label]) => `<button type="button" class="${rtab === key ? "on" : ""}" data-a="rtab" data-t="${key}">${label}</button>`;
  return `<nav class="rtabs" aria-label="比赛分析">
    ${tab(["ai", "本场策略"])}${tab(["gossip", "系统研判"])}
    <details class="wy-data${data.some(([key]) => key === rtab) ? " on" : ""}"><summary>赛事数据 ▾</summary>
      <div>${data.map(([k,l]) => tab([k, l + (k === "bias" && !E.userCan(u,"canViewBias",date) ? " 🔒" : "")])).join("")}</div>
    </details>
  </nav>`;
}

// ---------------- lineup tab (pitch formation SVG + XI + injuries) ----------------
function formationCoords(f, isHome) {
  const lines = f.split("-").map(Number); // e.g. [4,2,3,1]
  const rows = [[1], ...lines.map((n) => Array.from({ length: n }, (_, i) => i))];
  const pts = [];
  const total = rows.length;
  rows.forEach((row, r) => {
    const xFrac = 0.08 + (r / (total - 1)) * 0.37; // 0.08 .. 0.45 of pitch width
    const x = isHome ? xFrac * 600 : (1 - xFrac) * 600;
    const cnt = row.length;
    for (let i = 0; i < cnt; i++) {
      const y = ((i + 1) / (cnt + 1)) * 320;
      pts.push([x, y]);
    }
  });
  return pts;
}
function injuryLinks(sp) {
  const url = sp?.injurySourceUrl;
  const espn = /espn\./i.test(url || "") || /ESPN/i.test(sp?.injurySourceLabel || "");
  const verify = sp?.verificationURL || (espn ? url : "");
  const source = espn ? "" : esc(sp?.injurySourceLabel || "");
  return [
    url && !espn ? `<a class="fac-src-lnk" href="${esc(url)}" target="_blank" rel="noopener">来源 · ${source || "伤停名单"} ↗</a>` : source,
    verify && `<a class="fac-src-lnk" href="${esc(verify)}" target="_blank" rel="noopener">${/espn\./i.test(verify) ? "ESPN " : ""}赛况核验 ↗</a>`,
  ].filter(Boolean).join(" · ");
}
function injuryLine(x) {
  const label = [x.reason, x.statusCN].filter(Boolean).join("，");
  return label ? x.player + "（" + label + "）" : x.player;
}

function lineupTab(m) {
  if (m.live) {
    const sp = m.sports;
    const hLu = sp?.homeLineup, aLu = sp?.awayLineup;
    const hInj = sp?.homeInjuries || [], aInj = sp?.awayInjuries || [];
    const hasXI = Boolean(hLu?.xi?.length || aLu?.xi?.length);
    const hasLeaders = Boolean(hLu?.leaders?.length || aLu?.leaders?.length);
    const hasInj = Boolean(hInj.length || aInj.length);
    if (!hasXI && !hasLeaders && !hasInj) {
      return `<div class="cards"><div class="card wide"><div class="ch"><h4>首发与伤停</h4><small>临场更新</small></div>
        <p class="hint">暂无可核实的首发与伤停记录。</p></div></div>`;
    }
    const isPlayerInjured = (name, injs) => {
      if (!name || !injs?.length) return false;
      const nLow = String(name).toLowerCase().trim();
      const last = nLow.split(/\s+/).at(-1) || nLow;
      return injs.some((x) => {
        const pLow = String(x.player || "").toLowerCase().trim();
        return pLow && (pLow === nLow || (last.length >= 4 && pLow.includes(last)) || pLow.includes(nLow));
      });
    };
    const isRef = Boolean(hLu?.reference || aLu?.reference) && !(hLu?.confirmed && aLu?.confirmed);
    const injBannerParts = [];
    if (hInj.length) injBannerParts.push(`${team(m.home)}：${hInj.map(injuryLine).join("、")}`);
    if (aInj.length) injBannerParts.push(`${team(m.away)}：${aInj.map(injuryLine).join("、")}`);
    const injTopCard = injBannerParts.length
      ? `<div class="card wide"><div class="ch"><h4>伤停与出战存疑名单</h4><small class="down">共 ${hInj.length + aInj.length} 人 ${injuryLinks(sp)}</small></div><div class="inj" style="margin-top:0"><small>伤停速览</small><span>${esc(injBannerParts.join("；"))}</span></div></div>`
      : "";
    let pitchHtml = "";
    if (hLu?.xi?.length >= 11 && aLu?.xi?.length >= 11 && hLu.formation && aLu.formation) {
      const hp = formationCoords(hLu.formation, true), ap = formationCoords(aLu.formation, false);
      const dot = (x, y, p, i, cls) => `<g class="lp ${cls}" transform="translate(${x.toFixed(1)},${y.toFixed(1)})"><circle r="11"/><text y="3.5" class="ln">${esc(p.jersey || String(i + 1))}</text><text y="23" class="lt">${esc((p.name || "").slice(0, 5))}</text></g>`;
      const titleTxt = hLu.confirmed && aLu.confirmed ? "已确认首发阵型" : isRef ? "上轮参考首发阵型对位" : "阵型参考 · 首发未确认";
      pitchHtml = `<div class="card wide"><div class="ch"><h4>${titleTxt}</h4><small><span class="lh">${esc(team(m.home))} ${esc(hLu.formation)}</span> vs <span class="la">${esc(team(m.away))} ${esc(aLu.formation)}</span></small></div>
        <svg class="pitch" viewBox="0 0 600 320" role="img" aria-label="阵型对比">
          <rect x="6" y="6" width="588" height="308" rx="6" fill="#091a14" stroke="#1e4d3a" stroke-width="1.5"/>
          <line x1="300" y1="6" x2="300" y2="314" stroke="#1e4d3a" stroke-width="1.2"/>
          <circle cx="300" cy="160" r="42" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
          <circle cx="300" cy="160" r="2.5" fill="#1e4d3a"/>
          <rect x="6" y="78" width="76" height="164" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
          <rect x="6" y="118" width="28" height="84" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
          <rect x="518" y="78" width="76" height="164" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
          <rect x="566" y="118" width="28" height="84" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
          ${hLu.xi.slice(0, hp.length).map((p, i) => dot(hp[i][0], hp[i][1], p, i, "h")).join("")}
          ${aLu.xi.slice(0, ap.length).map((p, i) => dot(ap[i][0], ap[i][1], p, i, "a")).join("")}
        </svg>${isRef ? `<p class="hint" style="margin-top:8px">参考双方上一场首发。红色标记表示伤停或出战待定，确认本场首发后自动更新。</p>` : ""}</div>`;
    }
    const sideCard = (code, lu, injs, role) => {
      const xiHtml = lu?.xi?.length
        ? `<div class="xi-grid">${lu.xi.map((p, i) => {
            const hit = isPlayerInjured(p.name, injs);
            return `<span class="${hit ? "inj-hit" : ""}"${hit ? ' title="伤停/出战存疑"' : ""}><i>${esc(p.jersey || String(i + 1))}</i><b>${esc(p.name)}${hit ? " ✚" : ""}</b></span>`;
          }).join("")}</div>`
        : "";
      const ldHtml = lu?.leaders?.length
        ? `<table class="kt"><tbody>${lu.leaders.map((p) => `<tr><td><b>${esc(p.name)}</b></td><td>${esc(p.metric || "")}</td></tr>`).join("")}</tbody></table>`
        : "";
      const injHtml = injs.length
        ? `<div class="inj"><small>伤停 / 存疑</small><span>${injs.map(x => esc(injuryLine(x))).join("、")}</span></div>`
        : "";
      if (!xiHtml && !ldHtml && !injHtml) return "";
      const sideMeta = lu?.confirmed ? `已确认首发 · ${esc(lu.formation || "")}` : lu?.reference ? `上轮参考 · ${esc(lu.formation || "首发")}` : lu?.formation ? `阵型 ${esc(lu.formation)}` : (injs.length ? `伤停 ${injs.length} 人` : "关键球员");
      return `<div class="card"><div class="ch"><h4>${flag(code)} ${esc(team(code))} · ${role}</h4><small>${sideMeta}</small></div>${xiHtml}${ldHtml}${injHtml}</div>`;
    };
    return `<div class="cards">${injTopCard}${pitchHtml}${sideCard(m.home, hLu, hInj, "主队")}${sideCard(m.away, aLu, aInj, "客队")}</div>`;
  }
  const hm = teamMeta(m.home), am = teamMeta(m.away);
  const hp = formationCoords(hm.formation, true), ap = formationCoords(am.formation, false);
  const dot = (x, y, name, num, cls) => `<g class="lp ${cls}" transform="translate(${x.toFixed(1)},${y.toFixed(1)})"><circle r="11"/><text y="3.5" class="ln">${num}</text><text y="23" class="lt">${esc(name.slice(0, 5))}</text></g>`;
  const svg = `<svg class="pitch" viewBox="0 0 600 320" role="img" aria-label="阵型对比">
    <rect x="6" y="6" width="588" height="308" rx="6" fill="#091a14" stroke="#1e4d3a" stroke-width="1.5"/>
    <line x1="300" y1="6" x2="300" y2="314" stroke="#1e4d3a" stroke-width="1.2"/>
    <circle cx="300" cy="160" r="42" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
    <circle cx="300" cy="160" r="2.5" fill="#1e4d3a"/>
    <rect x="6" y="78" width="76" height="164" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
    <rect x="6" y="118" width="28" height="84" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
    <rect x="518" y="78" width="76" height="164" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
    <rect x="566" y="118" width="28" height="84" fill="none" stroke="#1e4d3a" stroke-width="1.2"/>
    ${hm.xi.map((nm, i) => dot(hp[i][0], hp[i][1], nm, i + 1, "h")).join("")}
    ${am.xi.map((nm, i) => dot(ap[i][0], ap[i][1], nm, i + 1, "a")).join("")}
  </svg>`;
  const xiList = (meta, side) => `<div class="card"><div class="ch"><h4>${flag(side === "h" ? m.home : m.away)} ${meta.name} · 赛前预计首发</h4><small>预计阵型 ${meta.formation}</small></div>
    <div class="xi-grid">${meta.xi.map((nm, i) => `<span><i>${i === 0 ? "门" : i + 1}</i><b>${esc(nm)}</b></span>`).join("")}</div>
    <div class="kv4"><div><small>总身价</small><b>${meta.value.toFixed(2)}亿欧</b></div><div><small>平均年龄</small><b>${meta.age.toFixed(1)} 岁</b></div><div><small>平均身高</small><b>${meta.height.toFixed(1)} cm</b></div></div></div>`;
  return `<div class="cards">
    <div class="card wide"><div class="ch"><h4>赛前预计首发阵型对位</h4><small><span class="lh">${hm.name} ${hm.formation}</span> vs <span class="la">${am.name} ${am.formation}</span></small></div>${svg}
      <div class="inj"><small>赛前伤停</small><span>${m.note.out}</span></div>
      <p class="hint">沙盘示例 · 在阵型图上对照两队首发和伤停位置。</p></div>
    ${xiList(hm, "h")}${xiList(am, "a")}
  </div>`;
}

function indexTab(m) {
  const rqAvailable = E.quoteLabel(m, "rq") !== "参考 SP";
  const spfAvailable = E.quoteLabel(m, "spf") !== "参考 SP";
  if (!spfAvailable && !rqAvailable) return '<div class="card"><p class="hint">胜平负和让球胜平负均暂无采集报价。</p></div>';
  if (!rqAvailable || !spfAvailable) idxPlay = rqAvailable ? "rq" : "spf";
  const ix = indexData(m, idxPlay);
  const f = (x) => x.toFixed(2);
  const dFmt = (d) => `${d > 0.005 ? "+" : ""}${d.toFixed(2)}${d > 0.005 ? "↑" : d < -0.005 ? "↓" : ""}`;
  const dCls = (d) => (d < -0.005 ? "up" : d > 0.005 ? "down" : "");
  const viewMode = idxView === "prob" ? "prob" : "odds";
  const lbls = idxPlay === "rq" ? ["让胜", "让平", "让负"] : ["主胜", "平局", "客胜"];
  const val = (r, i) => (viewMode === "odds" ? f(r.sp[i]) : probability(r.prob[i]));
  const io = m.sports?.intlOdds;
  const hasIntl = Boolean(io && (io.homeDec > 1 || io.details || io.overUnder > 0));
  let intlCard = "";
  if (hasIntl) {
    const intlCols = [];
    if (io.homeDec > 1 && io.drawDec > 1 && io.awayDec > 1) {
      intlCols.push(`<div><small>国际欧赔（主/平/客）</small><b>${io.homeDec.toFixed(2)} / ${io.drawDec.toFixed(2)} / ${io.awayDec.toFixed(2)}</b></div>`);
    }
    if (io.details) {
      intlCols.push(`<div><small>国际亚盘参考线</small><b>${esc(io.details)}</b></div>`);
    } else if (io.spread) {
      intlCols.push(`<div><small>国际让球盘线</small><b>${io.spread > 0 ? "+" : ""}${io.spread}</b></div>`);
    }
    if (io.overUnder > 0) {
      intlCols.push(`<div><small>大小球盘线</small><b>${io.overUnder.toFixed(1)} 球</b></div>`);
    }
    intlCard = `<div class="card wide"><div class="ch"><h4>体彩 SP vs 国际主流盘口对照</h4><small>${esc(io.provider || "国际主流机构")}</small></div>
      <div class="kv4" style="margin-top:0;padding-top:0;border:0">
        <div><small>${idxPlay === "rq" ? "让球 " + m.hcap : "胜平负"} · ${E.quoteLabel(m, idxPlay)}（${lbls.join("/")}）</small><b>${m.odds[idxPlay].map(f).join(" / ")}</b></div>
        ${intlCols.join("")}
      </div>
      <p class="hint" style="margin-top:8px">比较国际赔率与竞彩 SP 时，先核对玩法、让球数和主客队顺序。</p></div>`;
  }
  return `<div class="ixw">
    <div class="ix-top"><div class="seg">${[["spf", spfAvailable ? "胜平负" : "胜平负无报价"], ["rq", rqAvailable ? `让球 ${m.hcap > 0 ? "+" : ""}${m.hcap}` : "让球暂无报价"]].map(([k, l]) => `<button ${(k === "rq" ? !rqAvailable : !spfAvailable) ? "disabled" : ""} class="${idxPlay === k ? "on" : ""}" data-a="ixp" data-t="${k}">${l}</button>`).join("")}</div>
      <div class="seg">${[["odds", "固定奖金 (SP)"], ["prob", "去水后概率"]].map(([k, l]) => `<button class="${viewMode === k ? "on" : ""}" data-a="ixv" data-t="${k}">${l}</button>`).join("")}</div></div>
    ${intlCard}
    <div class="ix-cards">
      <div class="card"><div class="ch"><h4>赛前固定奖金变化</h4><small>${ix.moves.trendLabel}</small></div>
        <div class="kv4" style="margin-top:0;padding-top:0;border:0">
          ${[0, 1, 2].map((i) => `<div><small>${lbls[i]} SP</small><b>${ix.hasTrend ? f(ix.openSp[i]) + " → " : ""}<em class="${dCls(ix.timeline.at(-1).diff[i])}" style="font-style:normal">${f(ix.latest[i])}</em></b></div>`).join("")}
        </div>
        <p class="hint" style="margin-top:8px">绿字代表 SP 走低，橙字代表 SP 抬升。</p></div>
      <div class="card"><div class="ch"><h4>当前市场隐含概率</h4><small>幂法去水</small></div>
        <div class="mv"><i class="w" style="flex:${ix.same.w}"></i><i class="f" style="flex:${ix.same.d}"></i><i class="l" style="flex:${ix.same.l}"></i></div>
        <div class="mv-l">${ix.timeline.at(-1).prob.map((x, i) => `<span class="${["lh", "", "la"][i]}">${lbls[i]} ${probability(x)}</span>`).join("")}</div>
        <p class="hint" style="margin-top:8px">将胜、平、负三项 SP 换算为概率，再用幂法去水，使三项合计为 100%。各时点使用当时的报价。</p></div>
    </div>
    <div class="card wide"><div class="ch"><h4>${m.live ? "" : "演示数据 · "}赛前固定奖金（SP）记录</h4><small>${m.saleEnd ? "停售 " + beijingTime(m.saleEnd) : "北京时间"}</small></div>
      <div class="tw"><table class="ixt"><thead><tr><th>采集时间（北京时间）</th><th>采集顺序</th><th>${lbls[0]}</th><th>${lbls[1]}</th><th>${lbls[2]}</th><th>相对首次采集的 SP 变化（${lbls.join(" / ")}）</th></tr></thead><tbody>
        ${ix.timeline.map((r) => `<tr class="${r.latest ? "off" : ""}"><td><b>${esc(r.stage)}</b>${r.latest ? ' <span class="tagb">最新</span>' : ""}</td><td>${r.note}</td>${[0, 1, 2].map((i) => `<td class="${r.latest ? dCls(r.diff[i]) : ""}"><b>${val(r, i)}</b></td>`).join("")}<td>${!ix.hasTrend ? "—" : r.diff.map((d, i) => `<span class="${dCls(d)}" style="margin:0 4px">${dFmt(d)}</span>`).join("")}</td></tr>`).join("")}
      </tbody></table></div></div>
  </div>`;
}

function intel(m) {
  const out = { h: { g: [], b: [], n: [] }, a: { g: [], b: [], n: [] } };
  for (const [side, code] of [["h", m.home], ["a", m.away]]) {
    const f = FORM[code].slice(0, m.n), opp = OPP[code];
    const gf = f.reduce((s, x) => s + x[0], 0), ga = f.reduce((s, x) => s + x[1], 0);
    const w = f.filter((x) => x[0] > x[1]).length, d = f.filter((x) => x[0] === x[1]).length, cs = f.filter((x) => x[1] === 0).length;
    const last = f.at(-1), lr = last[0] > last[1] ? "击败" : last[0] === last[1] ? "战平" : "不敌";
    const o = out[side], top = (side === "h" ? m.note.h : m.note.a)[0];
    if (gf / f.length >= 1.6) o.g.push(`本届 ${f.length} 场常规时间打进 ${gf} 球，场均 ${(gf / f.length).toFixed(2)} 球，进攻火力充足。`);
    if (cs >= 2) o.g.push(`${cs} 场零封对手，防线稳固。`);
    if (last[0] > last[1]) o.g.push(`上一轮 ${last[0]}–${last[1]} ${lr}${opp[f.length - 1]}，士气正盛。`);
    if (top && top[1] >= 2) o.g.push(`${top[0]}本届已入 ${top[1]} 球，状态火热。`);
    if (ga / f.length >= 1.2) o.b.push(`场均失 ${(ga / f.length).toFixed(2)} 球，防守端存在漏洞。`);
    if (w === 0) o.b.push("本届尚无常规时间胜绩。");
    if (d >= 2) o.b.push(`${d} 场常规时间战平，终结比赛的能力不足。`);
    if (last[0] < last[1]) o.b.push(`上一轮 ${last[0]}–${last[1]} 不敌${opp[f.length - 1]}。`);
    if (m.note.out.includes(team(code))) o.b.push(`人员缺阵：${m.note.out.split("：")[1]}。`);
    if (gf / f.length < 1) o.b.push(`场均进球不足 1 个，阵地战破门手段有限。`);
    o.n.push(`${m.league}${m.stage}常规时间（90分钟+伤停补时）作为竞彩赛果结算依据。`);
    const l = f.length - w - d;
    if (!o.g.length) o.g.push(l === 0 ? `本届 ${f.length} 场常规时间保持不败。` : `${top ? top[0] : "主力锋线"}本届贡献 ${top ? top[1] : gf} 球，是球队主要得分点。`);
    if (!o.b.length) o.b.push(l > 0 ? `本届已有 ${l} 场常规时间失利，稳定性存疑。` : `${f.length} 场共失 ${ga} 球，${ga ? "防线并非无懈可击" : "但面对强队的检验仍然有限"}。`);
    if ((m.host === 1 && side === "h") || (m.host === -1 && side === "a")) o.g.push("东道主作战，主场氛围加成。");
  }
  return out;
}
function liveIntelCard(m, u) {
  const canLive = E.userCan(u, "canUseLiveIntel", m.matchDate || "");
  if (!canLive) {
    return `<div class="card wide live-intel-lock">${vipLockedOverlay("「赛前新闻」", "查看本场球队动态、伤停报道和原文出处", "canUseLiveIntel")}</div>`;
  }
  const li = m.liveIntel;
  const hasRealContent = Boolean(li && (
    (li.highlights && li.highlights.length) ||
    (li.injuries && li.injuries.length) ||
    (li.homeStatus && !/暂无/.test(li.homeStatus)) ||
    (li.awayStatus && !/暂无/.test(li.awayStatus)) ||
    (li.summary && !/未取得|暂无/.test(li.summary))
  ));
  if (!hasRealContent) return "";
  const provName = li.provider === "xai_grok" ? "xAI Grok 搜索 · AI 解读" : li.provider === "public_verified" ? "公开来源 · 精选报道" : "公开信息源摘要";
  const showHome = li.homeStatus && !/暂无/.test(li.homeStatus);
  const showAway = li.awayStatus && !/暂无/.test(li.awayStatus);
  return `<div class="card wide live-intel-card">
    <div class="ch"><h4>赛前新闻</h4><span class="tagb up">${esc(provName)} · ${li.updatedAt ? "采集于 " + beijingTime(li.updatedAt) + "（北京时间）" : esc(li.cacheDate || "")}</span></div>
    ${li.summary ? `<p class="li-sum">${esc(li.summary)}</p>` : ""}
    ${(showHome || showAway) ? `<div class="li-grid">
      ${showHome ? `<div><small>${esc(team(m.home))} 近期状态</small><p>${esc(li.homeStatus)}</p></div>` : ""}
      ${showAway ? `<div><small>${esc(team(m.away))} 近期状态</small><p>${esc(li.awayStatus)}</p></div>` : ""}
    </div>` : ""}
    ${(li.injuries || []).length ? `<div class="inj"><small>伤停动态</small><span>${li.injuries.map(esc).join("；")}</span></div>` : ""}
    ${(li.highlights || []).length ? `<div class="li-hi">${li.highlights.slice(0, 4).map((h) => `<div class="li-it">
      <div class="li-ih"><b>${esc(h.title || h.source)}</b><small>${esc(h.source || "")}${h.publishedAt ? ` · ${esc(h.publishedAt)}` : ""}</small></div>
      <p>${esc(h.excerpt || "")}</p>
      ${h.url ? `<a href="${esc(h.url)}" target="_blank" rel="noopener">查看原始出处 ↗</a>` : ""}
    </div>`).join("")}</div>` : ""}
    ${(li.citations || []).length ? `<div class="li-cites"><small>参考来源出处：</small>${li.citations.slice(0, 6).map((c) => `<a href="${esc(c.url)}" target="_blank" rel="noopener">${esc(c.title || c.url)}</a>`).join("")}</div>` : ""}
  </div>`;
}
function intelTab(m, u) {
  if (m.live) {
    const info = E.userCan(u, "canViewAiAnalysis", m.matchDate) && !(m.meta?.analysis && staleColumn(m)) ? m.note || {} : {};
    const sp = m.sports;
    const liveCard = liveIntelCard(m, u);
    const previewTxt = info.preview || info.key || "";
    const previewParas = previewTxt ? previewTxt.split(/\n+/).map((x) => x.trim()).filter(Boolean) : [];
    const hInj = sp?.homeInjuries || [], aInj = sp?.awayInjuries || [];
    const injLines = [];
    if (hInj.length) injLines.push(`${team(m.home)}：${hInj.map(injuryLine).join("、")}`);
    if (aInj.length) injLines.push(`${team(m.away)}：${aInj.map(injuryLine).join("、")}`);

    // 1. 双方利好 / 隐患信号卡（红绿配色 + 具体足球标签，客观溯源）
    const hFacs = sp?.factors?.home || [], aFacs = sp?.factors?.away || [];
    let factorSection = "";
    if (hFacs.length || aFacs.length) {
      const hg = hFacs.filter((f) => f.kind === "good").length, hb = hFacs.filter((f) => f.kind === "bad").length;
      const ag = aFacs.filter((f) => f.kind === "good").length, ab = aFacs.filter((f) => f.kind === "bad").length;
      const renderCol = (code, role, list) => `<div class="fac-col">
        <div class="ch" style="margin-bottom:4px"><h4>${flag(code)} ${esc(team(code))} · ${role}</h4><small>${list.length ? `${list.length} 项信号` : "暂无异动"}</small></div>
        ${list.length ? list.map((f) => `<div class="fac-card ${f.kind === "bad" ? "bad" : "good"}">
          <div class="fac-hd"><b>${esc(f.tag)}</b>${/伤停/.test(f.tag) ? injuryLinks(sp) : f.sourceUrl ? `<a class="fac-src-lnk" href="${esc(f.sourceUrl)}" target="_blank" rel="noopener">出处：${esc(f.source || "核验来源")} ↗</a>` : `<span>${esc(f.source || "赛事数据")}</span>`}</div>
          <p>${esc(f.detail)}</p>
        </div>`).join("") : `<p class="hint">当前暂无明显利好或风险信号。</p>`}
      </div>`;
      factorSection = `<div class="card wide">
        <div class="ch"><h4>攻防利好与隐患扫描</h4><small>基于赛季战绩、伤停、体能与赛程自动提炼</small></div>
        <div class="fac-sum">
          <span><b>${esc(team(m.home))}</b>：<em class="up">${hg} 项利好</em> · <em class="down">${hb} 项隐患</em></span>
          <span><b>${esc(team(m.away))}</b>：<em class="up">${ag} 项利好</em> · <em class="down">${ab} 项隐患</em></span>
        </div>
        <div class="fac-grid">${renderCol(m.home, "主队", hFacs)}${renderCol(m.away, "客队", aFacs)}</div>
      </div>`;
    }

    // 2. 赛程体能与留力对比卡
    let fatigueCard = "";
    if (sp && (sp.restDaysHome > 0 || sp.restDaysAway > 0 || sp.nextMatchHome || sp.nextMatchAway)) {
      const restBadge = d => d > 0 ? `<b>距上场 ${d} 天</b>` : "上场时间待更新";
      const nextDesc = nm => nm ? `${nm.daysAfter} 天后（${esc((nm.date || "").slice(5))}）${nm.isHome ? "主场" : "客场"}对阵 <b>${esc(nm.opponent)}</b>` : "下场赛程待更新";
      fatigueCard = `<div class="card wide">
        <div class="ch"><h4>赛程体能与下轮牵制</h4><small>按实际开球日期计算间隔</small></div>
        <div class="fat-grid">
          <div class="fat-box"><small>${esc(team(m.home))}（主队）</small><div style="margin:4px 0">${restBadge(sp.restDaysHome)}</div><span>下轮：${nextDesc(sp.nextMatchHome)}</span></div>
          <div class="fat-box"><small>${esc(team(m.away))}（客队）</small><div style="margin:4px 0">${restBadge(sp.restDaysAway)}</div><span>下轮：${nextDesc(sp.nextMatchAway)}</span></div>
        </div>
      </div>`;
    }

    // 近期赛果与进球
    const streaks = sp?.streaks || [];
    const streakCard = streaks.length ? `<div class="card wide">
      <div class="ch"><h4>近况与进球规律</h4><small>赛前已完赛样本</small></div>
      <div class="strk-wall">${streaks.map((s) => `<span class="strk-pill ${s.tone === "up" ? "up" : s.tone === "down" ? "down" : ""}">${esc(s.label)}</span>`).join("")}</div>
    </div>` : "";

    const keyCard = previewParas.length ? `<div class="card wide"><div class="ch"><h4>赛前看点</h4><small>${m.llmGenerated && info.key ? reportTime(m) : "赛前资料"}</small></div>
      ${previewParas.map((p) => `<p>${citedText(p, m.gossip?.evidence)}</p>`).join("")}
      ${(m.llmGenerated && info.tac && (info.tac[0] || info.tac[1])) ? `<div class="li-grid" style="margin-top:10px">
        ${info.tac[0] ? `<div><small>${esc(team(m.home))} 战术焦点</small><p>${citedText(info.tac[0], m.gossip?.evidence)}</p></div>` : ""}
        ${info.tac[1] ? `<div><small>${esc(team(m.away))} 战术焦点</small><p>${citedText(info.tac[1], m.gossip?.evidence)}</p></div>` : ""}
      </div>` : ""}
      ${injLines.length ? `<div class="inj"><small>伤停关注</small><span>${esc(injLines.join("；"))} ${injuryLinks(sp)}</span></div>` : ""}
    </div>` : "";

    const allCards = `${factorSection}${fatigueCard}${streakCard}${liveCard}${keyCard}`;
    return `<div class="cards">${allCards || `<div class="card wide"><div class="ch"><h4>赛前看点</h4></div><p class="hint">暂无新的赛前情报。</p></div>`}</div>`;
  }
  const it = intel(m), member = E.userCan(u, "canViewGossip", m.matchDate || "");
  let locked = 0;
  const block = (side, code) => {
    const o = it[side];
    const cat = (k, title, cls) => {
      const list = o[k]; if (!list.length) return "";
      const show = member ? list : list.slice(0, 1);
      locked += list.length - show.length;
      return `<div class="it-c"><h5 class="${cls}">${title}（${list.length}）</h5>${show.map((t) => `<p>${t}</p>`).join("")}${list.length > show.length ? `<p class="lock">› ${list.length - show.length} 条会员专属情报</p>` : ""}</div>`;
    };
    return `<div class="card it"><div class="ch"><h4>${flag(code)} ${team(code)}</h4><small>${side === "h" ? "主队" : "客队"}</small></div>${cat("g", "有利情报", "g")}${cat("b", "不利情报", "b")}${cat("n", "中立情报", "n")}</div>`;
  };
  const html = block("h", m.home) + block("a", m.away);
  return `<div class="cards">${liveIntelCard(m, u)}${html}<div class="card wide"><div class="ch"><h4>关键事件</h4><small>赛前综述</small></div><p>${esc(m.note.key)}</p><div class="inj"><small>伤停</small><span>${m.note.out}</span></div></div>
    ${!member && locked ? `<div class="card wide it-lock"><b>${locked} 条会员专属情报</b><button class="k-btn pri" data-a="plans" data-service="data">查看数据会员</button></div>` : ""}</div>`;
}

// Identify teams by exact feed name; external team IDs may be specific to each fixture.
function matchHistory(m) {
  const home = team(m.home), away = team(m.away);
  const earlier = MATCHES.filter(x => x?.live && x.id !== m.id && x.resultCalibrated &&
    Date.parse(x.koIso) < Date.parse(m.koIso) && Array.isArray(x.ft) && x.ft.length === 2 && x.ft.every(Number.isInteger))
    .sort((a, b) => Date.parse(b.koIso) - Date.parse(a.koIso) || b.id - a.id);
  const recent = (name) => earlier.filter((x) => team(x.home) === name || team(x.away) === name).slice(0, 5);
  const headToHead = earlier.filter((x) => (team(x.home) === home && team(x.away) === away) ||
    (team(x.home) === away && team(x.away) === home)).slice(0, 5);
  return { home: recent(home), away: recent(away), headToHead };
}

function historyCard(title, list) {
  const rows = list.map((x) => `<tr><td>${esc(x.matchDate)} · ${esc(x.league)}</td><td>${esc(team(x.home))}</td><td><b>${x.ft.join(":")}</b></td><td>${esc(team(x.away))}</td></tr>`).join("");
  return `<div class="card wide"><div class="ch"><h4>${esc(title)}</h4><small>已核对赛果 · ${list.length} 场</small></div>
    ${rows ? `<div class="tw"><table class="kt"><thead><tr><th>比赛日</th><th>主队</th><th>全场</th><th>客队</th></tr></thead><tbody>${rows}</tbody></table></div>` : '<p class="hint">暂无可核对的历史赛果</p>'}</div>`;
}

function dataTab(m) {
  if (m.live) {
    const sp = m.sports;
    const history = matchHistory(m);
    if (!sp || (!sp.homeStanding && !sp.awayStanding && !(sp.homeForm?.length) && !(sp.awayForm?.length))) {
      return `<div class="cards"><div class="card wide"><h4>站内历史战绩与交锋</h4>
        <p class="hint">按开球时间列出此前最近 5 场已确认赛果。</p></div>
        ${historyCard("历史交锋", history.headToHead)}${historyCard(team(m.home) + " · 近期战绩", history.home)}${historyCard(team(m.away) + " · 近期战绩", history.away)}</div>`;
    }
    const stat = (lab, a, b, fmt = (x) => x, inv = false) => {
      const t = (inv ? (1 / Math.max(0.2, a)) + (1 / Math.max(0.2, b)) : a + b) || 1;
      const hw = inv ? ((1 / Math.max(0.2, a)) / t) * 100 : (a / t) * 100;
      return `<div class="cmpb"><span>${fmt(a)}</span><div><i class="h" style="width:${hw.toFixed(1)}%"></i><i class="a" style="width:${(100 - hw).toFixed(1)}%"></i></div><span>${fmt(b)}</span><small>${lab}</small></div>`;
    };
    const hs = sp.homeStanding, as = sp.awayStanding;
    const basicCard = (hs && as && hs.played > 0 && as.played > 0) ? `<div class="card wide"><div class="ch"><h4>赛季基础对比</h4><small>${esc(team(m.home))} [第${hs.rank}名] vs ${esc(team(m.away))} [第${as.rank}名]</small></div>
      ${stat("联赛排名（越靠前越强）", hs.rank, as.rank, (x) => "#" + x, true)}
      ${stat("赛季积分", hs.points, as.points, (x) => x + " 分")}
      ${stat("场均进球", hs.gf / hs.played, as.gf / as.played, (x) => x.toFixed(2))}
      ${stat("场均失球（越低越稳）", hs.ga / hs.played, as.ga / as.played, (x) => x.toFixed(2), true)}
      ${hs.elo && as.elo ? stat("赛季实力评分", hs.elo, as.elo, (x) => Math.round(x)) : ""}
    </div>` : "";
    const tableCard = sp.table?.length ? `<div class="card wide"><div class="ch"><h4>联赛积分榜</h4><small>${esc(m.league)}</small></div>
      <div class="tw"><table class="stt"><thead><tr><th>排名</th><th>球队</th><th>赛</th><th>胜/平/负</th><th>进/失</th><th>净胜</th><th>积分</th></tr></thead><tbody>
        ${sp.table.map((r) => `<tr class="${r.isHome || r.isAway ? "hi" : ""}"><td>${r.rank}</td><td><b class="${r.isHome ? "lh" : r.isAway ? "la" : ""}">${esc(r.name)}</b></td><td>${r.played}</td><td>${r.wins}/${r.draws}/${r.losses}</td><td>${r.gf}/${r.ga}</td><td>${r.gd >= 0 ? "+" : ""}${r.gd}</td><td><b>${r.points}</b></td></tr>`).join("")}
      </tbody></table></div></div>` : "";
    const formCard = (code, rawList, st, wantHome) => {
      if (!rawList?.length) return "";
      const list = dataVenueOnly ? rawList.filter((x) => Boolean(x.isHome) === wantHome) : rawList;
      if (!list.length) {
        return `<div class="card"><div class="ch"><h4>${flag(code)} ${esc(team(code))} · ${wantHome ? "主场战绩" : "客场战绩"}</h4><small>同主客筛选</small></div><p class="hint">近期样本中暂无${wantHome ? "主场" : "客场"}记录，可切回「全部赛程」查看。</p></div>`;
      }
      const w = list.filter((x) => x.res === "W").length;
      const d = list.filter((x) => x.res === "D").length;
      const l = list.length - w - d;
      const gf = list.reduce((s, x) => s + x.gf, 0), ga = list.reduce((s, x) => s + x.ga, 0);
      return `<div class="card"><div class="ch"><h4>${flag(code)} ${esc(team(code))} · ${dataVenueOnly ? (wantHome ? "近期主场战绩" : "近期客场战绩") : "近期战绩"}</h4><small>近 ${list.length} 场 · 胜率 ${Math.round((w / list.length) * 100)}%</small></div>
        <div class="frm">${list.map((x) => `<i class="${x.res === "W" ? "w" : x.res === "D" ? "d" : "l"}">${x.res === "W" ? "胜" : x.res === "D" ? "平" : "负"}</i>`).join("")}</div>
        <table class="kt"><tbody>${list.map((x) => `<tr><td>${esc((x.date || "").slice(5))}</td><td>${x.isHome ? "主" : "客"} <b>${x.gf}–${x.ga}</b> ${esc(x.opp)}</td><td class="${x.res === "W" ? "up" : x.res === "L" ? "down" : ""}">${x.res === "W" ? "胜" : x.res === "D" ? "平" : "负"}</td></tr>`).join("")}</tbody></table>
        <div class="kv4"><div><small>近${list.length}场</small><b>${w}胜${d}平${l}负</b></div><div><small>进 / 失</small><b>${gf} / ${ga}</b></div><div><small>${st ? "主/客场胜率" : "零封"}</small><b>${st && (st.home?.played || st.away?.played) ? `${Math.round(st.home.winPct)}% / ${Math.round(st.away.winPct)}%` : `${list.filter((x) => x.ga === 0).length} 场`}</b></div></div></div>`;
    };
    const rawH2H = m.h2h?.length ? m.h2h : history.headToHead.map((x) => [x.matchDate, x.league, team(x.home), team(x.away), x.ft.join(":")]);
    const h2hList = dataVenueOnly ? rawH2H.filter((r) => r[2] === team(m.home)) : rawH2H;
    const h2hCard = rawH2H.length ? `<div class="card wide"><div class="ch"><h4>${dataVenueOnly ? "同主客历史交锋" : "历史交锋"}</h4><small>近 ${h2hList.length} 场</small></div>
      ${h2hList.length ? `<div class="tw"><table class="h2ht"><thead><tr><th>赛制 / 日期</th><th>主队</th><th>比分</th><th>客队</th></tr></thead><tbody>
        ${h2hList.map(([dt, cp, hn, an, ft]) => `<tr><td><b>${esc(cp)}</b><small>${esc(dt)}</small></td><td class="${hn === team(m.home) ? "lh" : ""}">${esc(hn)}</td><td class="sc"><b>${esc(ft)}</b></td><td class="${an === team(m.home) ? "lh" : ""}">${esc(an)}</td></tr>`).join("")}
      </tbody></table></div>` : `<p class="hint">同主客条件下暂无历史交锋记录，可切换「全部赛程」查看双方全部交手。</p>`}</div>` : "";
    const venueBar = `<div class="dsub" style="margin-bottom:10px"><div class="seg"><button type="button" class="${!dataVenueOnly ? "on" : ""}" data-a="toggleVenue" data-v="0">全部赛程</button><button type="button" class="${dataVenueOnly ? "on" : ""}" data-a="toggleVenue" data-v="1">仅看同主客</button></div></div>`;
    return venueBar + `<div class="cards">${basicCard}${tableCard}${formCard(m.home, sp.homeForm, hs, true)}${formCard(m.away, sp.awayForm, as, false)}${h2hCard}</div>`;
  }
  const hm = teamMeta(m.home), am = teamMeta(m.away);
  const stat = (lab, a, b, fmt = (x) => x, inv = false) => {
    const t = (inv ? (1 / Math.max(1, a)) + (1 / Math.max(1, b)) : a + b) || 1;
    const hw = inv ? ((1 / Math.max(1, a)) / t) * 100 : (a / t) * 100;
    const aw = 100 - hw;
    return `<div class="cmpb"><span>${fmt(a)}</span><div><i class="h" style="width:${hw.toFixed(1)}%"></i><i class="a" style="width:${aw.toFixed(1)}%"></i></div><span>${fmt(b)}</span><small>${lab}</small></div>`;
  };
  const subNav = `<div class="dsub"><div class="seg">${[["preview", "前瞻（基础/交锋/积分）"], ["stats", "统计（攻防/近况）"]].map(([k, l]) => `<button class="${dataSub === k ? "on" : ""}" data-a="dsub" data-t="${k}">${l}</button>`).join("")}</div></div>`;

  // 基础信息对比（对齐雷速「基础信息」）
  const basicCard = `<div class="card wide"><div class="ch"><h4>基础信息对比</h4><small>${hm.name} [${hm.league} ${hm.rank}] vs ${am.name} [${am.league} ${am.rank}]</small></div>
    ${stat("俱乐部排名（越靠前越强）", hm.clubRank, am.clubRank, (x) => "#" + x, true)}
    ${stat("总身价（亿欧）", hm.value, am.value, (x) => x.toFixed(2) + "亿")}
    ${stat("平均年龄（岁）", hm.age, am.age, (x) => x.toFixed(1))}
    ${stat("平均身高（cm）", hm.height, am.height, (x) => x.toFixed(1))}
    ${stat("Elo 战力评分", hm.elo, am.elo, (x) => Math.round(x))}
  </div>`;

  // 历史交锋（对齐竞彩网「历史交锋」）
  const h2hRows = m.h2h.length ? m.h2h.map(([dt, cp, hn, an, ft, ht]) => {
    const [g1, g2] = ft.split(":").map(Number);
    return `<tr><td><b>${cp}</b><small>${dt}</small></td><td class="${hn === hm.name ? "lh" : ""}">${hn}</td><td class="sc"><b>${ft}</b><small>半(${ht})</small></td><td class="${an === hm.name ? "lh" : ""}">${an}</td><td>${g1 + g2}</td></tr>`;
  }).join("") : `<tr><td colspan="5" class="dim">近 5 年暂无正式比赛交锋记录</td></tr>`;
  const h2hWins = m.h2h.reduce((acc, r) => {
    const [g1, g2] = r[4].split(":").map(Number);
    const homeIsH = r[2] === hm.name;
    const diff = homeIsH ? g1 - g2 : g2 - g1;
    acc[diff > 0 ? 0 : diff === 0 ? 1 : 2]++;
    return acc;
  }, [0, 0, 0]);
  const h2hCard = `<div class="card wide"><div class="ch"><h4>历史交锋</h4><small>近 ${m.h2h.length} 场 · ${hm.name} ${h2hWins[0]}胜 ${h2hWins[1]}平 ${h2hWins[2]}负</small></div>
    <div class="tw"><table class="h2ht"><thead><tr><th>赛制 / 日期</th><th>主队</th><th>比分</th><th>客队</th><th>总进球</th></tr></thead><tbody>${h2hRows}</tbody></table></div></div>`;

  // 积分排名表（对齐雷速 总/主/客/近 + 竞彩网 积分榜）
  const stBlock = (meta, code) => {
    const st = meta.st, f = FORM[code];
    const rw = f.filter(([a, b]) => a > b).length, rd = f.filter(([a, b]) => a === b).length, rl = f.length - rw - rd;
    const rgf = f.reduce((s, x) => s + x[0], 0), rga = f.reduce((s, x) => s + x[1], 0);
    const rows = [
      ["总", st[0], `${st[1]}/${st[2]}/${st[3]}`, `${st[4]}/${st[5]}`, Math.round((st[1] / st[0]) * 100) + "%", st[6], meta.rank],
      ["主", st[7][0], `${st[7][1]}/${st[7][2]}/${st[7][3]}`, `${st[7][4]}/${st[7][5]}`, Math.round((st[7][1] / Math.max(1, st[7][0])) * 100) + "%", st[7][6], "—"],
      ["客", st[8][0], `${st[8][1]}/${st[8][2]}/${st[8][3]}`, `${st[8][4]}/${st[8][5]}`, Math.round((st[8][1] / Math.max(1, st[8][0])) * 100) + "%", st[8][6], "—"],
      ["近5", f.length, `${rw}/${rd}/${rl}`, `${rgf}/${rga}`, Math.round((rw / f.length) * 100) + "%", rw * 3 + rd, "—"],
    ];
    return `<div class="card"><div class="ch"><h4>${flag(code)} ${meta.name} · 积分排名</h4><small>${meta.league} 2026/27 · 第 ${meta.rank} 名</small></div>
      <div class="tw"><table class="stt"><thead><tr><th>维度</th><th>赛</th><th>胜/平/负</th><th>进/失</th><th>胜率</th><th>积分</th><th>排名</th></tr></thead><tbody>
        ${rows.map((r, i) => `<tr class="${i === 0 ? "hi" : ""}"><td>${r[0]}</td><td>${r[1]}</td><td>${r[2]}</td><td>${r[3]}</td><td>${r[4]}</td><td><b>${r[5]}</b></td><td>${r[6]}</td></tr>`).join("")}
      </tbody></table></div></div>`;
  };

  if (dataSub === "preview") return subNav + `<div class="cards">${basicCard}${h2hCard}${stBlock(hm, m.home)}${stBlock(am, m.away)}</div>`;

  // 统计子页签（攻防统计 + 近5场逐场战绩）
  const side = (code) => {
    const f = FORM[code], opp = OPP[code];
    const w = f.filter((x) => x[0] > x[1]).length, d = f.filter((x) => x[0] === x[1]).length, l = f.length - w - d;
    const gf = f.reduce((s, x) => s + x[0], 0), ga = f.reduce((s, x) => s + x[1], 0);
    return `<div class="card"><div class="ch"><h4>${flag(code)} ${team(code)} · 近期战绩</h4><small>近 ${f.length} 场 · 胜率 ${Math.round((w / f.length) * 100)}%</small></div>
      <div class="frm">${f.map(([a, b]) => `<i class="${a > b ? "w" : a === b ? "d" : "l"}">${a > b ? "胜" : a === b ? "平" : "负"}</i>`).join("")}</div>
      <table class="kt"><tbody>${f.map(([a, b], i) => `<tr><td>${ROUND_NAMES[i]}</td><td>${team(code)} <b>${a}–${b}</b> ${opp[i]}</td><td class="${a > b ? "up" : a < b ? "down" : ""}">${a > b ? "胜" : a === b ? "平" : "负"}</td></tr>`).join("")}</tbody></table>
      <div class="kv4"><div><small>胜 / 平 / 负</small><b>${w} / ${d} / ${l}</b></div><div><small>进 / 失</small><b>${gf} / ${ga}</b></div><div><small>零封</small><b>${f.filter((x) => x[1] === 0).length} 场</b></div></div></div>`;
  };
  const hst = hm.st, ast = am.st;
  const statsCard = `<div class="card wide"><div class="ch"><h4>攻防统计对比</h4><small>2026/27 赛季场均与模型预期</small></div>
    ${stat("场均进球", hst[4] / hst[0], ast[4] / ast[0], (x) => x.toFixed(2))}
    ${stat("场均失球（越少越好）", hst[5] / hst[0], ast[5] / ast[0], (x) => x.toFixed(2), true)}
    ${stat("赛季积分", hst[6], ast[6])}
    ${stat("Dixon-Coles 预期进球 λ", m.lambda[0], m.lambda[1], (x) => x.toFixed(2))}
    ${stat("Elo 理论胜率", m.elo[0] * 100, m.elo[2] * 100, (x) => x.toFixed(1) + "%")}
  </div>`;
  return subNav + `<div class="cards">${statsCard}${side(m.home)}${side(m.away)}</div>`;
}

function vipLockedOverlay(title, desc, permKey = "") {
  const tiers = permKey ? E.tiersWithPerm(permKey) : [];
  const tierHint = tiers.length ? `（${esc(tiers.join(" / "))}）` : "";
  return `<div class="unlock"><b>${title}</b><p>${desc}${tierHint}</p><button class="k-btn pri" data-a="plans" data-service="${permKey ? "data" : "strategy"}">查看套餐权益</button></div>`;
}

// ---------------- 市场热度 ----------------
function biasTab(u, m) {
  const vip = E.userCan(u, "canViewBias", m.matchDate || "");
  if (!vip) return `<div class="vip-gate-wrap">${vipLockedOverlay("「市场热度」", "查看固定奖金与市场隐含概率", "canViewBias")}</div>`;
  const rqAvailable = E.quoteLabel(m, "rq") !== "参考 SP";
  const spfAvailable = E.quoteLabel(m, "spf") !== "参考 SP";
  if (!rqAvailable && !spfAvailable) return '<div class="card">暂无可用于测算的采集报价。</div>';
  if (!rqAvailable || !spfAvailable) biasPlay = rqAvailable ? "rq" : "spf";
  const live = E.getCachedBias(m.id, biasPlay);
  if (!live) {
    E.prefetchMatchBias(m.id, biasPlay, () => {
      if (rtab === "bias" && sel === m.id && document.body.classList.contains("mode-app")) renderReport(E.cur());
    });
  }
  const b = live || marketBias(m, biasPlay);
  const commercial = b?.source === "commercial" && b.totalIdx > 0 && b.rows?.length === 3 &&
    b.rows.every((r,i) => r.sp === m.odds[biasPlay][i] && Number.isFinite(r.share)) && b.rows.some(r => r.tradeIdx > 0);
  if (!commercial) {
    const ix = indexData(m, biasPlay);
    const labels = biasPlay === "rq" ? PLAYS.rq.opts : E.SIDES;
    const probs = ix.timeline.at(-1).prob;
    return `<div class="ixw"><div class="ix-top"><div class="seg">${["spf","rq"].filter(k => E.hasQuote(m,k)).map(k =>
      `<button class="${biasPlay === k ? "on" : ""}" data-a="biasp" data-t="${k}">${k === "rq" ? "让球 " + m.hcap : "胜平负"}</button>`).join("")}</div></div>
      <div class="card wide"><div class="ch"><h4>市场隐含概率</h4><small>${E.quoteLabel(m,biasPlay)} · 幂法去水</small></div>
      <div class="bias-donut-wrap">${donut(probs.map((v,i) => ({v, color:[C.home,"#7d8b99",C.away][i]})),118)}
      <div class="bias-leg">${probs.map((v,i) => `<div>${labels[i]} · SP ${ix.latest[i].toFixed(2)} <b>${probability(v)}</b></div>`).join("")}</div></div>
      <p class="hint">暂无可核实的成交量。${ix.moves.trendLabel}。</p></div></div>`;
  }
  const source = "市场交易数据";
  const intervals = (live?.intervals || []).filter(it => it.label && Number.isFinite(it.totalPl));
  const cols = [C.home, "#7d8b99", C.away];
  const dParts = b.rows.map((r, i) => ({ v: r.share / 100, color: cols[i] }));
  const maxAbsPl = Math.max(1, ...intervals.map((x) => Math.abs(x.totalPl)));
  const fmtSigned = (n) => `${n >= 0 ? "+" : ""}${n.toLocaleString()}`;
  const content = `<div class="ixw">
    <div class="ix-top">
      <div class="seg">${[["spf", spfAvailable ? "胜平负" : "胜平负无报价"], ["rq", rqAvailable ? `让球胜平负 (${m.hcap > 0 ? "+" : ""}${m.hcap})` : "让球暂无报价"]].map(([k, l]) => `<button ${(k === "rq" ? !rqAvailable : !spfAvailable) ? "disabled" : ""} class="${biasPlay === k ? "on" : ""}" data-a="biasp" data-t="${k}">${l}</button>`).join("")}</div>
    </div>
    <p class="hint">${source}</p>
    <div class="bias-top">
      <div class="card bias-donut-card">
        <div class="ch"><h4>${commercial ? "交易占比分布" : "测算占比分布"}</h4><small>${PLAYS[biasPlay].name}</small></div>
        <div class="bias-donut-wrap">
          ${donut(dParts, 118)}
          <div class="bias-leg">${b.rows.map((r, i) => `<div><i style="background:${cols[i]}"></i><span>${esc(r.label)}</span><b>${r.share.toFixed(1)}%</b></div>`).join("")}</div>
        </div>
      </div>
      <div class="card bias-kpi-card">
        <div class="ch"><h4>本场受注热度</h4><small>${commercial ? "市场数据" : "量化测算"}</small></div>
        <div class="bias-kpis ${commercial ? "" : "k4"}">
          <div><small>${commercial ? "总交易指数" : "测算总指数"}</small><b>${b.totalIdx.toLocaleString()}</b><span>${commercial ? "市场数据" : "模型测算"}</span></div>
          ${commercial ? `<div><small>当前交易排名${qtip("本场比赛在当日全部在售竞彩场次中的总交易指数排名，第 1 名为当日最受关注焦点战。")}</small><b class="up">第 ${b.tradeRank} 名</b><span>当日竞彩热度榜</span></div>
          <div><small>赔付压力排名${qtip("按各场最大潜在赔付压力排名，第 1 名的压力最大。")}</small><b class="down">第 ${b.lossRank} 名</b><span>当日赔付压力榜</span></div>` : (() => {
            const topShare = b.rows.reduce((a, r) => a.share >= r.share ? a : r);
            const topHeat = b.rows.reduce((a, r) => a.heatIdx >= r.heatIdx ? a : r);
            return `<div><small>测算占比最高</small><b>${esc(topShare.label)} ${topShare.share.toFixed(1)}%</b><span>按方向比较</span></div>
            <div><small>冷热指数最高</small><b>${esc(topHeat.label)} (${topHeat.heatIdx >= 0 ? "+" : ""}${topHeat.heatIdx})</b><span>相对隐含概率</span></div>
            <div><small>最低盈亏指数${qtip("比较三个赛果下的市场盈亏，指数最低的方向对应最高赔付压力。")}</small><b>${fmtSigned(Math.min(...b.rows.map(r => r.plIdx)))}</b><span>赔付压力预警</span></div>`;
          })()}
        </div>
      </div>
    </div>
    <div class="card wide">
      <div class="ch"><h4>受注倾向与盈亏指数明细</h4><small>结合 SP 与指数分布计算</small></div>
      <div class="tw"><table class="ixt bias-t">
        <thead><tr>
          <th>选项</th>
          <th>${E.quoteLabel(m, biasPlay)}</th>
          <th>${commercial ? "交易指数" : "测算指数"}</th>
          <th>${commercial ? "交易占比" : "测算占比"}</th>
          <th>盈亏指数${qtip("从市场赔付方看，正值表示有结余，负值表示赔付超过受注总量。数值越低，赔付压力越大。")}</th>
          <th>冷热指数${qtip("比较该方向的受注占比与赔率去水后的隐含概率。正值偏热，负值偏冷，接近零表示两者相近。")}</th>
        </tr></thead>
        <tbody>${b.rows.map((r) => `<tr>
          <td><b>${esc(r.label)}</b></td>
          <td>${r.sp.toFixed(2)}</td>
          <td>${r.tradeIdx.toLocaleString()}</td>
          <td><b>${r.share.toFixed(1)}%</b></td>
          <td class="${r.plIdx >= 0 ? "up" : "down"}"><b>${fmtSigned(r.plIdx)}</b></td>
          <td class="${r.heatIdx >= 8 ? "down" : r.heatIdx <= -8 ? "up" : ""}"><b>${r.heatIdx >= 0 ? "+" : ""}${r.heatIdx}</b>${r.heatIdx >= 10 ? ' <em class="htag hot">偏热</em>' : r.heatIdx <= -10 ? ' <em class="htag cold">偏冷</em>' : ""}</td>
        </tr>`).join("")}</tbody>
      </table></div>
    </div>
    ${intervals.length ? `<div class="card wide">
      <div class="ch"><h4>分时盈亏指数</h4><small>${commercial ? "分时市场数据" : "各时点三种赛果的平均盈亏指数 · 北京时间"}</small></div>
      <div class="pl-bars">
        ${intervals.map((it) => {
          const pctH = Math.max(12, Math.round((Math.abs(it.totalPl) / maxAbsPl) * 100));
          const pos = it.totalPl >= 0;
          return `<div class="plb ${pos ? "pos" : "neg"}" data-tip="${esc(it.label)} 分项指数：${esc(b.rows[0].label)} ${fmtSigned(it.hPl)} / ${esc(b.rows[1].label)} ${fmtSigned(it.dPl)} / ${esc(b.rows[2].label)} ${fmtSigned(it.aPl)}">
            <b>${fmtSigned(it.totalPl)}</b>
            <div class="plb-track"><i style="height:${pctH}%"></i></div>
            <small>${esc(it.label)}</small>
          </div>`;
        }).join("")}
      </div>
    </div>` : ""}
  </div>`;
  return content;
}

// ---------------- AI 赛前专栏与历史版本 ----------------
function citedText(text, evidence = []) {
  return esc(text).replace(/\[E(\d+)\]|\bE(\d+)\b/g, (_, bracketed, bare) => {
    const n = Number(bracketed || bare);
    const src = evidence?.[n - 1];
    if (!/^https?:\/\//i.test(src?.url)) return "";
    return `<a class="fac-src-lnk" href="${esc(src.url)}" target="_blank" rel="noopener" title="${esc(src.title)}">[E${n}]</a>`;
  });
}
function changeLine(text, evidence) {
  return citedText(text, evidence).replace(/（北京时间 \d{4}-\d\d-\d\d \d\d:\d\d）/g, '<time style="white-space:nowrap">$&</time>');
}
function reportTime(m) { // The article reflects the inputs at generation time.
  const label = beijingTime(m.gossip?.at, true);
  return label ? `赛前专栏 · ${label} 北京时间` : "赛前专栏 · 历史存档";
}
function staleColumn(m) {
  const a = m.meta?.analysis, g = m.gossip;
  if (!m.live || !m.llmGenerated) return false;
  if (!a || !g?.analysis) return true;
  const prev = g.analysis;
  // The server retires editions on material moves. Show smaller changes beside the signed publication time.
  return ["method", "play", "opt", "featured"].some(k => prev[k] !== a[k])
    ;
}
function methodLabel(a) {
  if (a?.method === "M0") return "赔率推算";
  return /^M[1-8]$/.test(a?.method) ? "赛前模型" : "赛前分析";
}
function matchGossip(m) {
  const cards = m.gossip?.cards;
  if (!m.llmGenerated || !Array.isArray(cards) || cards.length !== 4 ||
      cards.some(c => !c || !Array.isArray(c.items) || !c.items.length || !c.items.every(Boolean) ||
        !Array.isArray(c.fullParagraphs) || !c.fullParagraphs.length)) return gossipData(m);
  const archived = staleColumn(m);
  return { archived, cards: cards.map(c => ({ ...c,
    source: archived ? "历史专栏" : "AI 深度解读", time: reportTime(m), tagCls: ["up", "dim", "gold"].includes(c.tagCls) ? c.tagCls : "",
  })), evidence: m.gossip?.evidence || [] };
}
function matchupRadar(m) {
  const values = m.live ? m.meta?.radar : m.radar;
  if (!values?.[0] || !values[1]) return "";
  const axes = [...RADAR_AXES];
  if (m.live) axes[5] = esc(m.meta.radarAxis6?.trim() || "赛季评分");
  const plot = radar(axes, values, [C.home, C.away]);
  if (!plot) return "";
  const season = m.sports?.homeStanding?.played && m.sports?.awayStanding?.played;
  return `<div class="card"><div class="ch"><h4>攻防雷达</h4><small>${m.live ? (season ? "赛季统计与赛前近况" : "赛前近况") : `赛前近 ${m.n} 场历史数据`}</small></div>
    <div class="radar-wrap">${plot}</div>
    <div class="legend"><span class="lh">${esc(team(m.home))}</span><span class="la">${esc(team(m.away))}</span></div></div>`;
}

function marketLeader(sp) {
  if (sp?.length !== 3 || !sp.every(v => Number.isFinite(v) && v > 1)) return "";
  const low = Math.min(...sp);
  return sp.indexOf(low) === sp.lastIndexOf(low) ? E.SIDES[sp.indexOf(low)] : "";
}

function columnView(g, sp, summary = "") {
  const first = g.independent, verdict = g.verdict;
  const market = marketLeader(sp);
  const split = market && E.SIDES.includes(verdict) && market !== verdict;
  const seen = new Set();
  const line = (name, text) => {
    if (!text || seen.has(text)) return "";
    seen.add(text);
    const body = citedText(text, g.evidence).trim();
    return body ? `<p><b>${name}</b>${body}</p>` : "";
  };
  const body = line("关键对位", g.tacticalKey || first?.matchup || summary)
    + line("主要反证", first?.counter)
    + line(split ? "分歧所在" : "市场理由", g.marketCase)
    + line("临场核验", g.watchFor || first?.watchFor);
  const details = line("对位", first?.matchup) + line("相反依据", first?.counter) + line("临场核验", first?.watchFor);
  const title = verdict ? `<div class="wy-verdict"><strong>系统观点 · ${esc(verdict)}</strong>${market ? `<span class="${split ? "wy-split" : ""}">${split ? "与市场分歧 · " : ""}胜平负最低 SP · ${market}</span>` : ""}</div>` : "";
  const initial = first?.direction ? `AI 独立初判 · ${esc(first.direction)}` : "独立研判依据";
  if (!title && !body && !details && !first?.direction) return "";
  return `<div class="wy-column">${title}${body}${details ? `<details><summary>${initial} · 展开依据</summary>${details}</details>` : first?.direction ? `<small>${initial}</small>` : ""}</div>`;
}

function lineupBrief(m) {
  const xi = ["home", "away"].map((side, i) => {
    const lu = m.sports?.[side + "Lineup"];
    if (!lu?.xi?.length && !lu?.formation) return "";
    const status = lu.confirmed ? "确认首发" : lu.reference ? "上轮参考" : "阵容未确认";
    return `<span>${i ? "客" : "主"} · ${status} ${esc(lu.formation)}</span>`;
  }).join("");
  return xi ? `<button type="button" class="wy-xi" data-a="rtab" data-t="lineup">${xi}<b>阵容 ›</b></button>` : "";
}

function liveBrief(u, m, tier = E.matchTier(m)) {
  const a = m.meta?.analysis;
  if (E.isVoided(m)) return "";
  const allowed = E.userCan(u, "canViewGossip", m.matchDate);
  const g = allowed && m.llmGenerated ? m.gossip : null;
  const archived = staleColumn(m);
  const current = g && !archived;
  const sp = E.quoteLabel(m, "spf") === "采集 SP" ? m.odds.spf : null;
  const previous = allowed && (m.meta?.previousQuote || g);
  const move = sp && previous?.spf?.flatMap((v, i) =>
    v > 1 && sp[i] > 1 && v !== sp[i] ? [E.SIDES[i] + " " + v.toFixed(2) + " → " + sp[i].toFixed(2)] : []).join("　");
  const showNote = !archived && E.userCan(u, "canViewAiAnalysis", m.matchDate);
  const key = showNote && m.note.key !== a?.reason ? m.note.key : "";
  if (!a && !current && !key) return "";
  const stamp = beijingTime(a?.asOf);
  const time = previous && beijingTime(previous.at);
  const published = time && stamp && time.slice(0, 5) === stamp.slice(0, 5) ? time.slice(6) : time;
  const source = [methodLabel(a), stamp && `测算 ${stamp}`, current && published && `AI 发布 ${published}`].filter(Boolean).join(" · ");
  const leader = marketLeader(sp);
  const model = a?.method === "M0" && leader ? "市场主判" : "模型主判";
  const evidence = [a?.reason || (a && tier.note), a?.comparison, a?.sources?.join(" · ")].filter(Boolean);
  const label = current && g.verdict ? "" : leader && a?.method !== "M0" ? `<span>胜平负最低 SP · ${leader}</span>` : "";
  const tactics = showNote && (m.llmGenerated || !m.live) && E.hasVipAccess(u, m.matchDate) ?
    m.note.tac.slice(0, 2).map((v,i) => v && v !== key ? `<p><b class="${i ? "la" : "lh"}">${i ? "客队" : "主队"}</b> ${citedText(v, g?.evidence)}</p>` : "").join("") : "";
  const vip = E.hasVipAccess(u, m.matchDate);
  const full = showNote && vip;
  const other = tier.pick ? 1-tier.pick.p : null;
  const rows = full ? [
    ["Dixon-Coles 修正泊松", m.rawSpf],
    ...(sp && a?.method!=="M0" ? [["固定奖金隐含概率", m.shin]] : []),
    [a?.method==="M0" ? "固定奖金去水概率" : "模型估计概率", m.model.spf]
  ].filter(([,values])=>values?.length===3 && values.every(Number.isFinite) && values.some(v=>v>0)) : [];
  const comparison = rows.length>1 ? `
    <h5>模型概率对比</h5>
    <table class="mt"><thead><tr><th>模型 / 理论</th><th>主胜</th><th>平局</th><th>客胜</th></tr></thead><tbody>
      ${rows.map(([name,values],i) => `<tr class="${i===rows.length-1?"tot":""}"><td>${name}</td>${values.map(v=>`<td>${probability(v)}</td>`).join("")}</tr>`).join("")}
    </tbody></table>` : "";
  return `<section class="card wide wy-view">
    ${current ? columnView(g, sp, key) : key ? `<p>${citedText(key)}</p>` : ""}
    ${current && g.change ? `<p class="wy-change"><b>研判更新</b>${changeLine(g.change, g.evidence)}</p>` : ""}
    ${move && time ? `<p class="wy-change">较上次研判（北京时间 ${time}）　${esc(move)} · 新报价待复核</p>` : ""}
    <div class="wy-byline"><b>${a ? model : "赛前看点"}</b><small>${esc(source)}${stamp || time ? "（北京时间）" : ""}</small></div>
    ${a ? `<div class="wy-call"><h3>${E.directionLabel(tier)}</h3>${tier.pick ? `<span>SP ${tier.pick.sp.toFixed(2)}</span>` : ""}${label}</div>` : ""}
    ${!current && a?.reason ? `<p>${esc(a.reason)}</p>` : ""}
    ${lineupBrief(m)}
    ${full && (tactics || other!=null) ? `<div class="fx">
      <div class="fx-a"><h5>${m.llmGenerated ? "AI 战术解读" : "赛前模型摘要"}</h5>${tactics || (a?.reason ? `<p>${esc(a.reason)}</p>` : "")}</div>
      ${other==null ? "" : `<div class="fx-b"><h5>其余两项概率合计</h5><div class="gauge"><b>${Math.round(other*100)}</b><small>/ 100</small></div><div class="gbar"><i style="width:${other*100}%"></i></div><p class="hint">${E.SIDES.filter((_,i)=>i!==tier.pick.opt).join("与")}合计 ${probability(other)}</p></div>`}
    </div>` : ""}
    ${comparison}
    ${evidence.length || (!full && tactics) ? `<details class="wy-basis"><summary>展开研判依据</summary>${full?"":tactics}${evidence.map(v => `<p>${esc(v)}</p>`).join("")}</details>` : ""}
  </section>`;
}

function gossipTab(u, m) {
  const vip = E.userCan(u, "canViewGossip", m.matchDate || "");
  if (!vip) return `<div class="vip-gate-wrap">${vipLockedOverlay("「深度解读」", "查阅赛前对位、报价变化、判断依据与观察要点", "canViewGossip")}</div>`;
  const g = matchGossip(m);
  const history = m.gossip?.hasHistory || (m.live && !g && (m.meta?.analysis || isHistorical(matchState(u,m))))
    ? '<button type="button" class="k-btn sm ghost" data-a="gosHistory">历次赛前研判</button>' : "";
  if (!g) {
    const brief = liveBrief(u,m);
    const missing = isHistorical(matchState(u,m)) ? "暂无可查的赛前研判原稿。" : "暂无已发布的深度解读。";
    return (E.isSettled(u,m) || E.isVoided(m) ? columnReview(m,u) : "") + brief +
      `<div class="card"><p class="hint">${missing}</p>${history}</div>`;
  }
  const { archived } = g;
  const links = (g.evidence || []).map((src, i) => /^https?:\/\//i.test(src.url)
    ? `<a href="${esc(src.url)}" target="_blank" rel="noopener">[E${i + 1}] ${esc(src.source)} ${esc(src.title)} ${esc(src.publishedAt)}</a>` : "").filter(Boolean);
  const evidence = links.join("");
  const content = `<div class="gos-wrap">${E.isSettled(u,m) || E.isVoided(m) ? columnReview(m, u) : ""}${liveBrief(u, m)}${history}
    ${archived ? `<details class="card wide"><summary style="cursor:pointer">历史专栏 · 查看发布时的解读（${esc(reportTime(m))}）</summary>` : ""}
    ${archived ? columnView(m.gossip, m.gossip.spf) : ""}
    ${archived && m.gossip.change ? `<p class="wy-change">${changeLine(m.gossip.change, m.gossip.evidence)}</p>` : ""}
    <div class="gos-top"><div><h4>${m.live ? (archived ? "发布时的赛前分析" : "赛前分析与观察要点") : "解读示例"}</h4><small>${m.live ? `${reportTime(m)}${links.length ? " · 外部资料 " + links.length + " 条" : ""}` : "演示内容"}</small></div></div>
    <div class="gos-quad wy-reading">${g.cards.map((c) => `<div class="card gos-card">
      <div class="ch"><h4>${esc(c.catTitle)}</h4><small>${esc(c.sub)}</small></div>
      ${m.live ? "" : `<div class="gos-meta-line"><span class="tagb ${c.tagCls}">${esc(c.source)}</span><small>${esc(c.time)}</small></div>`}
      <div class="gos-list">${c.items.map((x) => `<div class="gos-it">
        <div class="gos-hd"><b>${citedText(x.head, g.evidence)}</b><small>${citedText(x.meta, g.evidence)}</small></div>
        <div class="gos-subt">${citedText(x.title, g.evidence)}</div>
        <p>${citedText(x.body, g.evidence)}</p>
      </div>`).join("")}</div>
      <button type="button" class="k-btn sm ghost block gos-more" data-a="gosRead" data-cat="${esc(c.key)}">阅读全文</button>
    </div>`).join("")}</div>
    ${evidence ? `<div class="li-cites"><small>参考资讯出处：</small>${evidence}</div>` : ""}
    ${archived ? "</details>" : ""}</div>`;
  return content;
}

async function openColumnHistory(m) {
  if (!E.userCan(E.cur(), "canViewGossip", m.matchDate)) return;
  const uid = E.cur().id;
  const res = await E.getMatchCardArticle(m.id, "history");
  if (uid !== E.cur().id || !E.userCan(E.cur(), "canViewGossip", m.matchDate)) return;
  if (!res?.ok || !res.reports?.length) return toast(res?.msg || "暂无已归档的赛前专栏");
  const body = res.reports.map((g, i) => {
    const time = beijingTime(g.at, true);
    return `<details ${i === 0 ? "open" : ""}><summary>${time ? esc(time) + " 北京时间" : "早期研判"}${g.analysis?.method ? " · " + methodLabel(g.analysis) : ""}${g.direction ? " · 正式方向 " + esc(g.direction) : ""}</summary>${columnView(g, g.spf)}${g.change ? `<p>${esc(g.change)}</p>` : ""}
      <div class="gr-body">${(g.cards || []).map(c => {
        const full = g.articles?.[c.key];
        const text = full?.paragraphs?.length ? full.paragraphs : c.fullParagraphs || [];
        return `<h4>${citedText(full?.title || c.fullTitle || c.catTitle, g.evidence)}</h4>
          ${text.map(v => `<p>${citedText(v, g.evidence)}</p>`).join("")}`;
      }).join("")}</div></details>`;
  }).join("");
  modal({ title: esc(m.no + " · 历次赛前研判"), kicker: esc(team(m.home) + " vs " + team(m.away)), wide: true, cls: "gos-reader", body, actions: [{v: "__close", label: "关闭", cls: "pri"}] });
}

function openGossipArticle(m, catKey) {
  const g = matchGossip(m);
  if (!g || !E.userCan(E.cur(), "canViewGossip", m.matchDate || "")) return;
  const c = g.cards.find((x) => x.key === catKey) || g.cards[0];
  const needsExpand = m.live && matchState(E.cur(), m) === "open" && !g.archived && c.fullParagraphs.join("").length < 380;
  const paragraphs = rows => rows.map(p => `<p>${citedText(p, g.evidence)}</p>`).join("");
  const bodyId = `gr-body-${m.id}-${c.key}`;
  const titleId = `gr-title-${m.id}-${c.key}`;
  modal({
    kicker: `${c.source} · ${esc(c.catTitle)}`,
    title: `<span id="${titleId}">${citedText(c.fullTitle, g.evidence)}</span>`,
    wide: true,
    cls: "gos-reader",
    body: `<div class="gr-meta"><span class="tagb ${c.tagCls}">${esc(c.source)}</span><span class="tagb dim">${esc(m.no)} ${esc(team(m.home))} vs ${esc(team(m.away))}</span><small>${esc(c.time)}</small></div>
      <div class="gr-body" id="${bodyId}">${paragraphs(c.fullParagraphs)}${needsExpand ? `<p class="hint">正在加载全文…</p>` : ""}</div>`,
    actions: [{ v: "__close", label: "关闭全文", cls: "pri" }],
  });
  if (needsExpand) {
    const body = document.getElementById(bodyId), title = document.getElementById(titleId);
    E.getMatchCardArticle(m.id, c.key).then(res => {
      if (!body?.isConnected) return;
      if (res?.ok && res.article?.paragraphs?.length) {
        title.innerHTML = citedText(res.article.title || c.fullTitle, g.evidence);
        body.innerHTML = paragraphs(res.article.paragraphs);
      } else {
        body.innerHTML = paragraphs(c.fullParagraphs) + `<p class="hint">赛前摘要 · ${esc(c.time)}</p>`;
      }
    });
  }
}

// ---------------- 系统今日优选策略 ----------------
function dailyRows(u, groups, title) {
  const rows = groups.map(({m, plays, items, pick}, i) => {
    const g = E.userCan(u, "canViewGossip", m.matchDate) && m.llmGenerated && !staleColumn(m) && m.gossip;
    const column = g && columnView(g, g.spf);
    const reasons = [...new Set(items.map(x => x.reason).filter(Boolean))];
    return `<div class="pri-row">
      <div class="pri-rk">#${i+1}</div>
      <div class="pri-info">
        <div class="pri-m"><b>${esc(m.no)}</b><span>${esc(m.league)} · ${esc(m.ko)}</span><strong>${flag(m.home)} ${esc(team(m.home))} vs ${esc(team(m.away))} ${flag(m.away)}</strong></div>
        ${reasons.map(reason => `<p>${esc(reason)}</p>`).join("")}
        ${column ? `<details><summary>本场系统研判 · ${esc(reportTime(m))}</summary>${column}</details>` : ""}
      </div>
      <div class="pri-pick">
        <small>${plays.map(play => esc((plays.length > 1 ? PLAYS[play].name + " " : "") + E.playStatus(u, m, play))).join(" · ")}</small>
        <b>${esc(pick)}</b>
        ${items.map(x => `<em>${esc((items.length > 1 ? x.name + " " : "") + x.detail)}</em>`).join("")}
        <button class="k-btn sm ghost" data-a="jumpMatch" data-m="${m.id}">查看单场</button>
      </div>
    </div>`;
  }).join("");
  return rows ? `<div class="card wide"><div class="ch"><h4>${title}</h4></div><div class="pri-list">${rows}</div></div>` : "";
}

function dailyBreakdown(p, alternative = false) {
  const groups = E.strategyGroups(p.legs);
  if (!groups.length || groups.reduce((n,g) => n + g.items.length, 0) !== p.legs.length) return "";
  const rows = p.known === false ? [] : p.outcomes || [];
  const items = groups.map(({m, items}) => {
    const labels = items.map(x => `${x.name} ${x.detail}`).join("＋");
    return esc(m.no + " " + labels);
  });
  const risks = E.planRisks(p);
  const stats = [
    alternative && Number.isFinite(p.profit) && "整单净盈利概率 " + probability(p.profit),
    p.flat > 0 && "持平概率 " + probability(p.flat),
    p.partialLoss > 0 && "有回款仍净亏 " + probability(p.partialLoss),
    ...(alternative ? risks : risks.slice(1)).map(([label,value]) => label + " " + value),
  ].filter(Boolean);
  return `<p>${items.join("、")} · ${esc(E.passComboLabel(p.passes, groups.length))} · ${p.noteCount ? p.noteCount + " 注 · " : ""}${p.legs.some(l => l.mult) ? "" : p.mult + " 倍 · "}模拟投入 ${E.yuan(p.stake)}</p>
    ${rows.length ? `<div class="wy-cases">${rows.map(row => `<div><span>概率 ${probability(row.prob)}</span><span>回款 ${E.yuan(row.prize)}</span><b>${netLabel(row.prize - p.stake)}</b></div>`).join("")}</div>` : ""}
    ${p.known !== false && stats.length ? `<p>${stats.join(" · ")}</p>` : ""}
    ${Number.isFinite(p.maxLoss) ? `<small>整单最大损失 ${E.yuan(p.maxLoss)}　</small>` : ""}
    ${groups.length > 1 && p.known !== false ? "<small>不同场次的赛果按相互独立估算。</small>" : ""}`;
}

function netLabel(net) {
  const cents = Math.round(net * 100);
  return cents === 0 ? "持平" : `净${cents > 0 ? "盈" : "亏"} ${E.yuan(Math.abs(cents) / 100)}`;
}

function reviewScore(direction, result) {
  if (result === "取消" || !E.SIDES.includes(direction)) return "";
  return direction === result ? "命中" : "未中";
}

function columnReview(m, u) {
  const c = m.meta?.columnReview;
  if (!c?.verdict || !c.result || !c.at) return "";
  const result = E.isVoided(m) ? "取消" : c.result;
  const latest = u && E.userCan(u, "canViewGossip", m.matchDate) && m.llmGenerated && m.gossip;
  const revised = latest?.verdict && latest.verdict !== c.verdict && latest.at > c.at &&
    latest.at < Date.parse(m.koIso) && !staleColumn(m);
  const line = (label, d) => `<p><b>${label} · ${esc(d)}</b> ${reviewScore(d, result)}</p>`;
  return `<div class="wy-review"><small>${beijingTime(c.at)} 北京时间 · 赛果 ${esc(result)}</small>
    ${line("AI 首次发布", c.verdict)}
    ${c.independent ? line("独立初判", c.independent) : ""}
    ${revised ? line("AI 后续改判 " + beijingTime(latest.at), latest.verdict) : ""}
    ${c.watchFor ? `<p>赛前核验点　${esc(c.watchFor)}</p>` : ""}</div>`;
}

function firstPick(m) {
  const p = m.meta?.recommendation;
  return p?.featured && p.play === "spf" && E.SIDES[p.opt] && p.at > 0 && p.sp > 1 ? p : null;
}

function pickReview(m) {
  const p = firstPick(m);
  if (!p) return "";
  const v = p.latest;
  const result = E.isVoided(m) ? "取消" : E.SIDES[E.outcome("spf", E.result(m).ft)];
  const change = v?.at && v.featured === false ? "转观察" : v?.at && E.SIDES[v.opt] && v.sp > 1 ?
    `更新至${E.SIDES[v.opt]} SP ${v.sp.toFixed(2)}${v.opt !== p.opt && result !== "取消" ? " · 改判" + reviewScore(E.SIDES[v.opt], result) : ""}` : "";
  return `<span>${beijingTime(p.at)} 首次发布${E.SIDES[p.opt]} SP ${p.sp.toFixed(2)}${change ? `　${beijingTime(v.at)} ${change}` : ""}</span>`;
}

function publicPicks(u, only) {
  const records = (only ? [only] : MATCHES).filter(m => firstPick(m) && (E.isSettled(u,m) || E.isVoided(m)))
    .sort((a,b) => b.matchDate.localeCompare(a.matchDate) || a.no.localeCompare(b.no));
  if (!records.length) return "";
  const settled = records.filter(m => !E.isVoided(m));
  const won = settled.filter(m => E.recommendationHit(m).endsWith("方向命中")).length;
  const rows = records.map(m => {
    const result = E.isVoided(m) ? "已取消" : E.result(m).ft.join("∶") + "　" + E.recommendationHit(m);
    return `<button type="button" data-a="jumpMatch" data-m="${m.id}"><b>${esc(m.matchDate.slice(5))}　${esc(m.no)}　${esc(team(m.home))} vs ${esc(team(m.away))}　${esc(result)}</b>${pickReview(m)}</button>`;
  }).join("");
  if (only) return `<div class="wy-watch"><strong>首次精选 · 北京时间</strong>${rows}</div>`;
  const avg = settled.length && settled.reduce((s,m) => s + firstPick(m).sp, 0) / settled.length;
  return `<details class="card wide wy-watch"><summary>近期主判复盘　${settled.length} 场已结 · 命中 ${won} · 未中 ${settled.length-won} · 取消 ${records.length-settled.length}</summary><p class="hint">按首次精选统计${settled.length ? " · 平均 SP " + avg.toFixed(2) : ""} · 北京时间</p>${rows}</details>`;
}

function personalReview(u, m) {
  const bets = E.priorityStrategySim(u).records.filter(b => b.legs.some(l => l.m === m.id));
  if (!bets.length) return "";
  return `<div class="wy-review"><b>个人跟随 · 整单模拟结算</b>${bets.map(b =>
    `<p>${beijingTime(b.settledAt)}　${new Set(b.legs.map(l => l.m)).size} 场 · 投入 ${E.yuan(b.stake)} · 回款 ${E.yuan(b.payout)} · ${netLabel(b.pl)}</p>`).join("")}</div>`;
}

function sampleReview(u) {
  const m = MATCHES.filter(x => x.live && E.isSettled(u,x) && !E.isVoided(x) && (firstPick(x) || x.meta?.columnReview?.verdict))
    .sort((a,b) => b.matchDate.localeCompare(a.matchDate) || b.koIso.localeCompare(a.koIso) || a.id-b.id)[0];
  if (!m) return "";
  return `<section class="card wide wy-watch wy-sample"><strong>历史样例 · ${esc(m.matchDate)}</strong>
    <button type="button" data-a="jumpMatch" data-m="${m.id}"><b>${esc(m.no)}　${esc(team(m.home))} ${E.result(m).ft.join("∶")} ${esc(team(m.away))}　${esc(E.recommendationHit(m))}</b>${pickReview(m)}</button>${columnReview(m)}</section>`;
}

function exposure(u) {
  const w = E.wallet(u);
  const lines = [Number.isFinite(w.todayStake) && `今日模拟已用 ${E.yuan(w.todayStake)}`, `待结算 ${E.yuan(w.held)}`,
    `可用 ${E.yuan(w.available)}`];
  return `<div class="wy-exposure">${lines.filter(Boolean).map(x => `<span>${x}</span>`).join("")}</div>`;
}

function priorityCenterView(u) {
  const date = u.currentDate || DAYS[u.day]?.date || "";
  const day = E.dayInfo(date);
  const st = E.todayPriorityStrategy(u);
  const {decision:d, unlocked, plan, outdated, headline:heading, groups} = st;
  const head = `<div class="pri-head">
    <div><small class="k-kick">系统今日优选策略 · ${esc(day.label)} ${esc(day.wd)} · ${esc(E.riskLabel(u.profile.risk))}型</small>
      <h2>${esc(heading)}</h2>
      ${unlocked && !outdated && d?.reason ? `<p class="hint">${esc(d.reason)}</p>` : ""}
      ${!unlocked && d?.openCount>0 && !outdated ? `<p class="hint">本轮 ${d.openCount} 场在售。开启后查看${d.status==="recommend"?"入选依据、逐注回款与失手条件":"各场判断、未选原因与后续关注点"}。</p>` : ""}
      ${unlocked && !outdated && d?.change ? `<p class="wy-change">${esc(d.change)}</p>` : ""}</div>
    <div class="pri-hact">
      ${plan ? `<button class="k-btn pri" data-a="applyPri">一键填入计算器 · ${E.yuan(plan.stake)}</button>` : ""}
      ${!d || outdated || d.status === "data" ? '<button class="k-btn ghost" data-a="reloadFeed">刷新赛程</button>' : ""}
      ${unlocked && d?.status==="held" ? '<button class="k-btn ghost" data-a="csub" data-t="lists">查看已存方案</button>' : ""}
      <button class="k-btn ghost" data-a="exitPri">← 返回单场研判</button>
    </div>
  </div>`;
  if (!d || outdated || ["closed", "upcoming", "paused", "off_hours", "data"].includes(d.status)) return head;
  if (!unlocked) {
    const match = E.dayMatches(date).find(m => E.sellable(u, m));
    return head + (match ? gate(u, match) : "");
  }
  const games = groups.length;
  const focus = (d.focus || []).filter(f => !groups.some(g => g.m.id === f.m));
  const others = E.strategyGroups(focus);
  const research = plan && d.comparison ? dailyBreakdown(d.comparison,true) : "";
  const risk = E.planRisks(plan)[0];
  const samePrize = plan && plan.minHitPrize === plan.maxPrize;
  return `<div class="pri-page">${head}
    ${plan ? `<div class="pri-kpis">
      <div><small>模拟投入</small><b>${E.yuan(plan.stake)}</b><span>${games} 场 · ${esc(E.passComboLabel(st.passes, games))} · ${st.info.count} 注${st.info.weighted ? " · 分注" : " × " + st.mult + " 倍"}</span></div>
      <div><small>整单净盈利概率</small><b>${probability(plan.profit)}</b>${plan.hit !== plan.profit ? `<span>至少一注命中 ${probability(plan.hit)}</span>` : ""}</div>
      <div><small>${risk?.[0] || "亏损概率"}</small><b>${risk?.[1] || "—"}</b><span>${Number.isFinite(plan.maxLoss) ? "最多亏损 " + E.yuan(plan.maxLoss) : ""}</span></div>
      <div><small>${samePrize ? "命中回款" : "最高回款"}</small><b>${E.yuan(plan.maxPrize)}</b><span>${samePrize ? netLabel(plan.maxPrize - plan.stake) : "最低命中回款 " + E.yuan(plan.minHitPrize)}</span></div>
    </div>` : ""}
    <div class="cards">
      ${dailyRows(u, groups, "入选场次与选择依据")}
      ${plan ? `<div class="card wide"><div class="ch"><h4>模拟明细与盈亏条件</h4><small>当前虚拟净值 ${E.yuan(E.wallet(u).net)}</small></div>
        ${exposure(u)}${dailyBreakdown(plan)}
      </div>` : ""}
      ${dailyRows(u, others, plan ? "其他关注场次" : "关注场次")}
      ${d.contrast && !research ? `<p class="hint wide">${esc(d.contrast)}</p>` : ""}
      ${research ? `<details class="card wide wy-watch"><summary>为何选这组</summary><p>${esc(d.contrast)}</p>${research}</details>` : ""}
    </div>
  </div>`;
}

function pickName(m, leg) {
  if (leg.play === "spf") return "胜平负 · " + E.SIDES[leg.opt];
  if (leg.play === "rq") return `让球 ${m.hcap > 0 ? "+" : ""}${m.hcap} · ${PLAYS.rq.opts[leg.opt]}`;
  return PLAYS[leg.play].name + " · " + E.optLabel(m, leg.play, leg.opt);
}
function returnsView(adv) {
  if (adv?.bounds) return `<small>至少一注命中 ${E.percentSpan(adv.bounds.hit)}　整单净盈利概率 ${E.percentSpan(adv.bounds.profit)}</small>`;
  const d = adv?.distribution;
  if (!d) return Number.isFinite(adv?.profitProb) ? `<small>整单净盈利概率 ${probability(adv.profitProb)}</small>` : "";
  const parts = [["整单净盈利概率", d.profitProb], ["持平", d.evenProb], ["回款仍净亏", d.partialLossProb], ["无回款", d.noReturnProb]];
  return `<div class="wy-returns"><div class="pbar">${parts.map(([,v]) => `<i style="width:${v*100}%"></i>`).join("")}</div>
    <div>${parts.map(([k,v]) => `<span>${k} <b>${probability(v)}</b></span>`).join("")}</div></div>`;
}

function matchPlans(u, m, rec, analysis) {
  const state = matchState(u, m);
  if (state !== "open") {
    const history = state === "finished" && E.isSettled(u, m);
    const wait = {off_hours:"进入销售时段后，按新取得的报价和玩法资格复核。", paused:"复售后重新核价，已保存的模拟方案沿用原报价。", pending:"开售后核对各玩法报价和单关、过关资格。", unknown:"等待新的销售状态和玩法资格。"}[state];
    const play = primaryMarket(m);
    const market = play === "rq" ? "让球胜平负（" + (m.hcap > 0 ? "+" : "") + m.hcap + "）" : "胜平负";
    const recent = wait && E.hasQuote(m, play)
      ? `<p class="rec-why">${market} · 最近报价　${m.odds[play].map((v,i)=>["胜","平","负"][i]+" "+v.toFixed(2)).join("　")}</p>` : "";
    const first = (history || E.isVoided(m)) && publicPicks(u, m);
    const pick = m.meta?.recommendation, verdict = history && !first && E.recommendationHit(m);
    const label = verdict ? [`赛前主选 · ${pickName({ ...m, hcap: pick.hcap }, pick)}`,
      pick.sp > 1 && `SP ${Number(pick.sp).toFixed(2)}`, pick.at && `北京时间 ${beijingTime(pick.at, true)}`,
      verdict].filter(Boolean).join(" · ") : "";
    return `<section class="card wide plan-zone"><div class="ch"><h4>${history ? "赛后复盘" : "本场策略"}</h4><button class="k-btn sm ghost" disabled>${statusLabel(m, state)}</button></div>${wait ? recent + `<p class="hint">${wait}</p>` : ""}${first || (label ? `<p>${label}</p>` : "")}${history || E.isVoided(m) ? columnReview(m, u) + personalReview(u, m) : ""}</section>`;
  }
  const {decision:d, optimal:best} = rec;
  const stale = d?.status === "recommend" && !best;
  const heading = stale ? "报价或资格已变化" : best ? E.strategyGroups(best.legs)[0].pick : d?.headline || "本场暂无优选";
  const reason = stale ? "请刷新后核对最新方案。" : d?.reason;
  const risk = E.planRisks(best)[0];
  const detail = !stale && best;
  const action = best ? `<button type="button" class="k-btn pri" data-a="applyMatch" data-k="optimal" data-m="${m.id}">一键填入计算器 · ${E.yuan(best.stake)}</button>`
    : stale ? '<button class="k-btn ghost" data-a="reloadFeed">刷新赛程</button>' : "";
  const summary = `<div class="rec-card">
    <div class="rec-top"><div><span class="tagb up">本场优选 · ${esc(E.riskLabel(u.profile.risk))}型</span><h3>${esc(heading)}</h3></div>${action}</div>
    ${reason ? `<p class="rec-why">${esc(reason)}</p>` : ""}
    ${best ? `<div class="ai-grid">
      <div><small>模拟投入</small><b>${E.yuan(best.stake)}</b></div>
      <div><small>整单净盈利概率</small><b class="up">${probability(best.profit)}</b></div>
      <div><small>${risk?.[0] || "亏损概率"}</small><b>${risk?.[1] || "—"}</b></div>
      <div><small>${best.minHitPrize === best.maxPrize ? "命中回款" : "最高回款"}</small><b>${E.yuan(best.maxPrize)}</b></div>
    </div>` : ""}
    ${analysis && d?.change && !stale ? `<p class="wy-change">${esc(d.change)}</p>` : ""}
    ${detail ? `<details class="ticket-cases"><summary>逐注明细与盈亏条件</summary>
      ${esc(d.scope)}${dailyBreakdown(detail)}${d.contrast ? `<p>${esc(d.contrast)}</p>` : ""}</details>` : ""}
  </div>`;
  if (!analysis) return `<section class="card wide plan-zone">${summary}</section>`;
  // Four market examples, one unit each. Only the service decision above can be imported.
  const cp = E.comparisonPicks(m, E.matchTier(m).pick);
  const direction = best?.legs.find(l => ["spf","rq"].includes(l.play))?.play || primaryMarket(m);
  const picks = [direction, "crs", "ttg", "hafu"].map(play => {
    if (!E.hasQuote(m, play)) return {play};
    const probs = m.model[play];
    const leg = best?.legs.find(l => l.play === play);
    const ref = [cp?.play1, cp?.crs, cp?.ttg, cp?.hafu].find(p => p?.play === play);
    const opt = leg?.opt ?? ref?.opt ?? (probs?.length === PLAYS[play].opts.length && probs.every(Number.isFinite) &&
      probs.some(v => v > 0) ? probs.indexOf(Math.max(...probs)) : null);
    return opt == null ? {play} : {...E.selection(m,play,opt), p:probs?.[opt]};
  });
  const singles = picks.map(p => {
    const status = E.playStatus(u,m,p.play);
    const name = PLAYS[p.play].name;
    const chosen = p.opt != null && Calc.hasSelection(m.id,p.play,p.opt);
    const single = p.opt != null && E.canSingleLeg(m,p.play);
    const line = status === "仅过关" ? name + "仅支持与其他场次过关" : single ? "模拟投入 ¥2 · 命中回款 " + E.yuan(E.fixedPrize(2,p.sp)) : status;
    return `<div class="sg-card ${chosen ? "in-slip" : ""}">
      <div class="sg-h"><b>${name}</b><span class="tagb dim">${status}</span></div>
      ${p.opt == null ? `<p class="sg-note">${E.hasQuote(m,p.play) ? "等待概率数据" : "暂无报价"}</p>` : `
      <div class="sg-pick"><strong>${E.optLabel(m,p.play,p.opt)}</strong><em>SP ${p.sp.toFixed(2)}</em></div>
      <p class="sg-note">模型概率 ${probability(p.p)} · ${line}${chosen ? " · 已在计算器" : ""}</p>`}
    </div>`;
  }).join("");
  const available = picks.filter(p => p.opt != null && E.canSingleLeg(m,p.play));
  const pair = (label, legs, why) => {
    if (legs.length !== 2) return `<div class="mix-card"><b>${label}</b><p class="mix-cond">${why}</p></div>`;
    const info = E.planInfo(legs,["single"],1);
    const adv = E.planAdvice(u,info);
    return `<div class="mix-card"><div class="mix-h"><b>${label}</b><span class="tagb">每注 ¥2</span></div>
      <p class="mix-desc">${legs.map(l=>`<b>${pickName(m,l)} @${l.sp.toFixed(2)}</b>`).join(" + ")}</p>
      <div class="mix-kv"><div><small>模拟投入</small><b>${E.yuan(info.stake)}</b></div>
        <div><small>最高回款</small><b>${E.yuan(info.maxPrize)}</b></div>
        <div><small>最高净盈亏</small><b>${netLabel(info.maxNet)}</b></div></div>
      <p class="mix-cond">${esc(info.profitCond)}</p>${returnsView(adv)}
      <details class="ticket-cases"><summary>整单盈亏条件</summary><div class="wy-cases">${info.groups[0].map((x,i) => {
        const wins = x.wins || (x.prices.length ? [legs[i]] : []);
        return `<div><span>${wins.map(l => pickName(m,l)).join(" + ") || "未中"}</span><b>${netLabel(x.cents/100-info.stake)}</b></div>`;
      }).join("")}</div></details></div>`;
  };
  const hedge = cp && E.canSingleLeg(m,"spf") ? [cp.fav,cp.hedgeIdx].map(i => E.selection(m,"spf",i)) : [];
  return `<section class="card wide plan-zone">
    ${summary}
    <div class="sec-sub"><span>四大玩法 · 单项回款</span><small>${direction === "rq" ? "胜平负" + E.playStatus(u,m,"spf") : "各玩法独立报价"}</small></div>
    <div class="sg-grid">${singles}</div>
    <div class="sec-sub"><span>同场组合 · 模拟回款</span><small>两注独立结算</small></div>
    <div class="mix-grid">${pair("组合 A · 胜平负双选", hedge, "胜平负" + (E.canSingleLeg(m,"spf") ? "概率待核" : E.playStatus(u,m,"spf")))}
      ${pair("组合 B · 跨玩法分注",available.slice(0,2),"需两项有报价且可单关的玩法")}</div>
  </section>`;
}
function report(u, m) {
  const mDate = m.matchDate || DAYS[m.day]?.date || "";
  const open = E.isUnlocked(u, mDate);
  const dataOpen = open || E.hasDataSub(u);
  // Base data layer (lineup, odds trend, intel, standings/form) is free to browse on all matches.
  if (rtab === "lineup") return head(m, u) + rtabs(u) + lineupTab(m);
  if (rtab === "idx") return head(m, u) + rtabs(u) + indexTab(m);
  if (rtab === "intel") return head(m, u) + rtabs(u) + intelTab(m, u);
  if (rtab === "data") return head(m, u) + rtabs(u) + dataTab(m);
  const header = head(m, u) + rtabs(u);
  if (rtab === "bias") return header + (dataOpen ? biasTab(u, m) : gate(u, m));
  const analysis = open && E.userCan(u,"canViewAiAnalysis",mDate);
  if (rtab === "gossip") {
    if (!dataOpen) return header + gate(u,m);
    const brief = analysis && !E.userCan(u,"canViewGossip",mDate) ? liveBrief(u,m) : "";
    return header + brief + gossipTab(u,m);
  }
  if (rtab === "ai" && (analysis || E.userCan(u,"canUseAutoRecommend",mDate))) {
    const rec = E.matchRecommendations(u,m);
    const anim = analysis && !m.live && pendingAnimDay === dayKey(u, mDate) && canShowReasoning(u, m, mDate);
    return header + `<div class="cards wy-report ${anim ? "pre" : ""}">${matchPlans(u,m,rec,analysis)}</div>`;
  }
  if (!analysis) {
    const review = E.isSettled(u,m) || E.isVoided(m) ? publicPicks(u,m) + columnReview(m) + personalReview(u,m) : "";
    return header + (review ? `<section class="card wy-recap">${review}</section>` : gate(u,m));
  }

  const p = m.model.spf, o = m.odds.spf;
  const a = m.meta?.analysis;
  const tier = E.matchTier(m);
  const pick = tier.pick;
  const cp = E.comparisonPicks(m,pick);
  if (!cp) {
    const markets = Object.keys(PLAYS).filter(k => E.hasQuote(m,k));
    const rows = markets.map(k => `<p>${PLAYS[k].name} · ${m.odds[k].map((sp,i) => E.optLabel(m,k,i) + " " + sp.toFixed(2)).join(" / ")}</p>`);
    return header + `<div class="cards wy-report">${matchupRadar(m)}<div class="card"><h4>${rtab === "concl" ? "多维量化" : "核心量化图表"}</h4><p>${markets.length ? "已采集报价，量化数据不完整。" : "暂无报价。"}</p>${rows.join("")}</div></div>`;
  }
  const lambda = m.lambda?.length === 2 && m.lambda.every(Number.isFinite) ? m.lambda.map(v => v.toFixed(2)) : ["—","—"];
  const history = m.live ? matchHistory(m) : null;
  const recent = (rows, name) => rows.slice().reverse().map(x => team(x.home) === name ? x.ft : [x.ft[1], x.ft[0]]);
  const n = m.n;
  const fh = history ? recent(history.home, team(m.home)) : FORM[m.home].slice(0, n);
  const fa = history ? recent(history.away, team(m.away)) : FORM[m.away].slice(0, n);
  const unavailable = (title, why) => `<div class="card"><div class="ch"><h4>${title}</h4><small>数据范围</small></div><p class="hint">${why}</p></div>`;
  const avg = (f, k) => (f.reduce((s, x) => s + x[k], 0) / f.length).toFixed(2);
  const g = m.model.grid;
  const top = [cp.crs.i, cp.crs.j, cp.crs.gridP];
  const vip = E.hasVipAccess(u, mDate);



  // ==================== 板块二：数据区（保留标头，默认折叠可手动展开） ====================
  const actual = E.isSettled(u, m) ? E.result(m) : null;
  const hitI = actual?.ft ? (actual.ft[0] > actual.ft[1] ? 0 : actual.ft[0] === actual.ft[1] ? 1 : 2) : -1;
  // Board 1: 胜平负概率
  const estimated = E.quoteLabel(m, "spf") === "参考 SP";
  const hasRQ = E.quoteLabel(m, "rq") === "采集 SP";
  const basis = estimated ? (hasRQ ? "普通胜平负无报价 · 让球反推参考值" : "普通胜平负无报价 · 模型参考值") : m.live ? (a?.method === "M0" ? "竞彩 SP 去水" : "赛前模型") : "演示数据";
  const reference = vip && !estimated && /^M[1-8]$/.test(a?.method) && m.shin?.length === 3 && m.shin.every(Number.isFinite) && m.shin.some(x => x > 0);
  const probCard = `<div class="card c-prob"><div class="ch"><h4>胜平负概率分布</h4><small>${basis}</small></div>
    <div class="pbig">${p.map((x, i) => `<div class="${i === pick?.opt ? "fav" : ""} ${i === hitI ? "hit" : ""}"><small>${E.SIDES[i]}${i === hitI ? '<em class="res">赛果</em>' : ""}</small><b>${m.live ? probability(x) : `<span data-count="${x * 100}" data-dec="1">${(x * 100).toFixed(1)}</span><em>%</em>`}</b>
      ${estimated ? "" : `<span class="dv">${E.quoteLabel(m, "spf")} ${o[i].toFixed(2)}</span>`}${reference ? `<small>市场 ${probability(m.shin[i])}</small>` : ""}</div>`).join("")}</div>
    <div class="pbar">${p.map((x, i) => `<i class="b${i}" style="width:${x * 100}%"></i>`).join("")}</div>
    ${vip && pick ? `<div class="wy-other"><span>${E.SIDES.filter((_,i) => i !== pick.opt).join("与")}合计 <b>${probability(1-pick.p)}</b></span><span>${u.level === 0 ? "首日试用 · " : ""}旗舰版深度研判</span></div>` : ""}
    ${!vip ? '<button class="wy-read" data-a="plans">查看旗舰版深度研判权益 ›</button>' : ""}
    ${hasRQ ? `<p class="hint">让球 ${m.hcap > 0 ? "+" : ""}${m.hcap} · 采集 SP 与赛果概率</p>
    <div class="prow">${m.odds.rq.map((v, i) => `<span>${PLAYS.rq.opts[i]} ${v.toFixed(2)} · ${probability(m.model.rq[i])}</span>`).join("")}</div>` : ""}</div>`;

  const radarCard = matchupRadar(m);

  // Board 3: 赛前近 5 场攻防走势
  const liveFormH = m.live && m.sports?.homeForm?.length >= 3 ? m.sports.homeForm.slice(0, 5).reverse().map((x) => [x.gf, x.ga]) : null;
  const liveFormA = m.live && m.sports?.awayForm?.length >= 3 ? m.sports.awayForm.slice(0, 5).reverse().map((x) => [x.gf, x.ga]) : null;
  const trendMin = liveFormH && liveFormA ? Math.min(liveFormH.length, liveFormA.length) : 5;
  const tfh = (liveFormH && liveFormA ? liveFormH : fh).slice(-trendMin);
  const tfa = (liveFormH && liveFormA ? liveFormA : fa).slice(-trendMin);
  const trendCard = tfh.length < trendMin || tfa.length < trendMin
    ? (m.live ? "" : unavailable("3. 近 5 场攻防走势", `本站已校准主队 ${fh.length} 场、客队 ${fa.length} 场。双方各有 5 场后显示走势。`))
    : `<div class="card"><div class="ch"><h4>赛前近 ${trendMin} 场攻防走势${qtip("展示双方赛前近场历史战绩：实线为逐场进球数，虚线为失球数，蓝主橙客，用于观察近期火力走势与防线稳定性。")}</h4><small>${liveFormH && liveFormA ? "实时近期战绩" : "站内近 5 场"} · 虚线为失球</small></div>
    ${lines([
      { values: tfh.slice(-trendMin).map((x) => x[0]), color: C.home, area: true },
      { values: tfa.slice(-trendMin).map((x) => x[0]), color: C.away, area: true },
      { values: tfh.slice(-trendMin).map((x) => x[1]), color: C.home, dash: true },
      { values: tfa.slice(-trendMin).map((x) => x[1]), color: C.away, dash: true },
    ], ["近5", "近4", "近3", "近2", "近1"].slice(-trendMin), { h: 160 })}
    <div class="kv4"><div><small>${esc(team(m.home))} 场均进/失</small><b>${avg(tfh, 0)} / ${avg(tfh, 1)}</b></div><div><small>${esc(team(m.away))} 场均进/失</small><b>${avg(tfa, 0)} / ${avg(tfa, 1)}</b></div><div><small>预期进球</small><b>${lambda.join(" : ")}</b></div></div></div>`;

  // Board 4: 比分概率矩阵
  const heat = `<div class="card"><div class="ch"><h4>比分概率矩阵${qtip("基于 Dixon-Coles 修正泊松模型测算的 90 分钟常规时间比分分布，纵轴主队进球、横轴客队进球，亮框标注下方玩法示例对应的比分；悬停任意格子可看详细比分概率。")}</h4><small>对应比分 ${top[0]}:${top[1]} · ${pctS(top[2])}</small></div>
    <div class="heat-ax">横轴 ${esc(team(m.away))} 进球 →</div>
    <div class="heat"><span></span>${[0, 1, 2, 3, 4].map((j) => `<i class="hh">${j}</i>`).join("")}
    ${[0, 1, 2, 3, 4].map((i) => `<i class="hh">${i}</i>${[0, 1, 2, 3, 4].map((j) => { const v = g[i][j]; return `<b style="--a:${Math.min(1, v / Math.max(0.01, top[2]))}" class="${i === top[0] && j === top[1] ? "mx" : ""}" data-tip="${esc(team(m.home))} ${i} : ${j} ${esc(team(m.away))} · 模型概率 ${(v * 100).toFixed(1)}%">${(v * 100).toFixed(1)}</b>`; }).join("")}`).join("")}</div>
    <small class="cap">纵轴 ${esc(team(m.home))} 进球 · 单位 %</small></div>`;

  // Board 5: 总进球分布
  const ttgP = m.model.ttg, hafuP = m.model.hafu;
  const halves = hafuP.map((v, i) => [v, i]).sort((a, b) => b[0] - a[0]);
  const halfRows = rows => `<div class="hafu">${rows.map(([v, i]) => `<div><small>${PLAYS.hafu.opts[i]}</small><b>${probability(v)}</b><span>${E.hasQuote(m,"hafu") ? E.quoteLabel(m, "hafu") + " " + m.odds.hafu[i].toFixed(2) : "暂无报价"}</span></div>`).join("")}</div>`;
  const goalsCard = `<div class="card"><div class="ch"><h4>总进球分布（%）${qtip("高亮柱对应上方比分的总进球数。下方列出全场赛果相同的三种半全场组合，概率均按全部赛果计算。")}</h4><small>${pick ? "对应" : "示例"} ${cp.ttg.label} · 半全场 ${cp.hafu.label}</small></div>
    ${bars(ttgP.map((v, i) => ({ v, t: (v * 100).toFixed(1), l: PLAYS.ttg.opts[i] })), { hl: cp.ttg.opt, color: "#24405f" })}
    ${halfRows(halves.filter(([, i]) => i % 3 === cp.fav))}
    <details><summary style="cursor:pointer">对照全部半全场组合中的概率前三项</summary>${halfRows(halves.slice(0, 3))}</details></div>`;

  // Board 6: 伤停名单与关键球员（实盘仅展示真实伤停与首发/关键球员，无数据时静默隐藏）
  let players = "";
  if (!m.live) {
    players = `<div class="card"><div class="ch"><h4>关键球员与伤停${qtip("统计双方核心球员表现与赛前伤停/停赛名单，帮助判断主力缺阵对球队攻防实力的影响。")}</h4><small>本届赛前进球</small></div>
      <table class="kt"><tbody>${m.note.h.map(([nm, g]) => `<tr><td><i class="dotc h"></i>${nm}</td><td>${esc(team(m.home))}</td><td><b>${g}</b> 球</td></tr>`).join("")}${m.note.a.map(([nm, g]) => `<tr><td><i class="dotc a"></i>${nm}</td><td>${esc(team(m.away))}</td><td><b>${g}</b> 球</td></tr>`).join("")}</tbody></table>
      <div class="inj"><small>伤停</small><span>${m.note.out}</span></div></div>`;
  } else {
    const hInj = m.sports?.homeInjuries || [], aInj = m.sports?.awayInjuries || [];
    const hLd = m.sports?.homeLineup?.leaders || [], aLd = m.sports?.awayLineup?.leaders || [];
    if (hInj.length || aInj.length || hLd.length || aLd.length) {
      const ldRows = [
        ...hLd.slice(0, 3).map((p) => `<tr><td><i class="dotc h"></i>${esc(p.name)}</td><td>${esc(team(m.home))}</td><td><b>${esc(p.metric || "核心")}</b></td></tr>`),
        ...aLd.slice(0, 3).map((p) => `<tr><td><i class="dotc a"></i>${esc(p.name)}</td><td>${esc(team(m.away))}</td><td><b>${esc(p.metric || "核心")}</b></td></tr>`),
      ].join("");
      const injParts = [];
      if (hInj.length) injParts.push(`${team(m.home)}：${hInj.map(injuryLine).join("、")}`);
      if (aInj.length) injParts.push(`${team(m.away)}：${aInj.map(injuryLine).join("、")}`);
      players = `<div class="card"><div class="ch"><h4>伤停名单与关键球员</h4><small>${injParts.length ? `伤停 ${hInj.length + aInj.length} 人` : "核心数据"}</small></div>
        ${ldRows ? `<table class="kt"><tbody>${ldRows}</tbody></table>` : ""}
        ${injParts.length ? `<div class="inj"><small>伤停</small><span>${esc(injParts.join("；"))}</span></div>` : ""}</div>`;
    }
  }

  // Board 7: 官方固定奖金走势（与奖金走势页签及左侧列表 100% 同源）
  const ixSp = estimated ? null : indexData(m, "spf");
  const spPath = ixSp?.path;
  const moved = ixSp?.moves.hDiff;
  const market = ixSp && `<div class="card"><div class="ch"><h4>主胜固定奖金走势</h4><small>${m.live ? "同步 SP" : "演示 SP"}</small></div>
    ${ixSp.hasTrend ? `<div class="mk">${spark(spPath, moved <= 0 ? C.up : C.away, 300, 70)}</div>
      <div class="kv4"><div><small>首次采集</small><b>${ixSp.openSp[0].toFixed(2)}</b></div><div><small>最近采集</small><b>${ixSp.latest[0].toFixed(2)}</b></div><div><small>较首次采集</small><b class="${moved <= 0 ? "up" : "down"}">${moved > 0 ? "+" : ""}${moved.toFixed(2)}</b></div></div>`
      : `<p>当前 SP ${ixSp.latest[0].toFixed(2)}</p>`}
    <p class="hint">${ixSp.moves.trendLabel}</p></div>`;

  // Board 8: 主客场攻防效率对比
  const summarize = (rows, code, side) => {
    const games = recent(rows.filter(x => team(x[side]) === team(code)), team(code));
    const wins = games.filter(([a, b]) => a > b).length;
    const draws = games.filter(([a, b]) => a === b).length;
    return [games.length, wins, draws, games.length - wins - draws,
      games.reduce((sum, x) => sum + x[0], 0), games.reduce((sum, x) => sum + x[1], 0), wins * 3 + draws];
  };
  const spH = m.live ? m.sports?.homeStanding?.home : null;
  const spA = m.live ? m.sports?.awayStanding?.away : null;
  const hasRealSplit = Boolean(spH?.played > 0 && spA?.played > 0);
  const hmS = hasRealSplit ? [spH.played, spH.wins, spH.draws, spH.losses, spH.gf, spH.ga, spH.points] : (history ? summarize(history.home, m.home, "home") : STANDINGS[m.home][7]);
  const amS = hasRealSplit ? [spA.played, spA.wins, spA.draws, spA.losses, spA.gf, spA.ga, spA.points] : (history ? summarize(history.away, m.away, "away") : STANDINGS[m.away][8]);
  const hWinR = Math.round((hmS[1] / Math.max(1, hmS[0])) * 100), aWinR = Math.round((amS[1] / Math.max(1, amS[0])) * 100);
  const hGf = hmS[4] / Math.max(1, hmS[0]), aGf = amS[4] / Math.max(1, amS[0]);
  const hGa = hmS[5] / Math.max(1, hmS[0]), aGa = amS[5] / Math.max(1, amS[0]);
  const cmpRow = (lab, v1, v2, fmt, inv = false) => {
    const t = (inv ? 1 / Math.max(0.2, v1) + 1 / Math.max(0.2, v2) : v1 + v2) || 1;
    const w1 = v1 === v2 ? 50 : inv ? ((1 / Math.max(0.2, v1)) / t) * 100 : (v1 / t) * 100;
    return `<div class="cmpb"><span>${fmt(v1)}</span><div><i class="h" style="width:${w1.toFixed(1)}%"></i><i class="a" style="width:${(100 - w1).toFixed(1)}%"></i></div><span>${fmt(v2)}</span><small>${lab}</small></div>`;
  };
  const haEffCard = !hmS[0] || !amS[0]
    ? (m.live ? "" : unavailable("8. 主客场攻防效率对比", "对比采用主队主场与客队客场的赛前战绩，双方均有对应赛果后更新。"))
    : `<div class="card"><div class="ch"><h4>主客场攻防效率对比${qtip("对比主队主场与客队客场的胜率、场均进失球与场均积分。")}</h4><small>${hasRealSplit ? "赛季主客拆算" : (history ? "站内近 5 场" : "演示数据")} · 主场 ${hmS[0]} 场 / 客场 ${amS[0]} 场</small></div>
    ${cmpRow("主/客场胜率", hWinR, aWinR, (x) => x + "%")}
    ${cmpRow("主/客场均进球", hGf, aGf, (x) => x.toFixed(2))}
    ${cmpRow("主/客场均失球（越低越稳）", hGa, aGa, (x) => x.toFixed(2), true)}
    ${cmpRow("主/客场均积分", hmS[6] / Math.max(1, hmS[0]), amS[6] / Math.max(1, amS[0]), (x) => x.toFixed(2))}
    <div class="kv4"><div><small>${esc(team(m.home))} 主场</small><b>${hmS[1]}胜${hmS[2]}平${hmS[3]}负</b></div><div><small>${esc(team(m.away))} 客场</small><b>${amS[1]}胜${amS[2]}平${amS[3]}负</b></div><div><small>主客净胜球</small><b>${hmS[4] - hmS[5]} / ${amS[4] - amS[5]}</b></div></div></div>`;

  const boardsOpen = openFolds.has("boards");
  const boards = [probCard, radarCard, trendCard, heat, goalsCard, players, (!m.live || (!estimated && ixSp.hasTrend)) && market, haEffCard].filter(Boolean);
  const sec2Boards = `<section class="card wide fold-sec ${boardsOpen ? "open" : ""}">
    <button type="button" class="fold-hd" aria-expanded="${boardsOpen}" data-a="fold" data-k="boards">
      <div><h4>核心量化图表</h4><small>胜平负概率 / 六维雷达 / Dixon-Coles 比分矩阵 / 总进球 / 半全场</small></div>
      <span class="fold-btn">${boardsOpen ? "收起 ▲" : "展开画板 ▼"}</span>
    </button>
    ${boardsOpen ? `<div class="fold-body"><div class="cards inner">${boards.join("")}</div></div>` : ""}
  </section>`;

  const sorted = p.map((v,i) => ({v,i})).sort((a,b) => b.v - a.v);
  const [lead, next] = sorted;
  const margin = (lead.v - next.v) * 100;
  const gap = margin > 0 ? `${E.SIDES[lead.i]}领先${E.SIDES[next.i]} ${margin < .05 ? "不足 0.1" : margin.toFixed(1)} 个百分点` : "最高概率并列";
  const commonGoals = ttgP.slice(2,4).reduce((s,x) => s + x, 0);
  const sec2Concl = `<section class="card wide">
    <div class="ch"><h4>多维量化推演结论</h4><small>${basis}</small></div>
    <p>${gap} · 2–3 球 ${probability(commonGoals)}</p>
      <p>${pick ? `赛前主判 <b>${E.SIDES[pick.opt]}</b>（${probability(pick.p)}，${tier.label}）。` : ""}模拟比分 <b>${cp.crs.label}</b>（${probability(cp.crs.p)}），对应总进球 <b>${cp.ttg.label}</b>（${probability(cp.ttg.p)}），半全场 <b>${cp.hafu.label}</b>（${probability(cp.hafu.p)}）。</p>
      <p>预期进球　主队 ${lambda[0]} · 客队 ${lambda[1]}。${E.SIDES[next.i]}为${margin ? "概率第二高的赛果" : "概率并列最高的赛果"}，概率 ${probability(next.v)}。比分、总进球和半全场分别按全场样本统计。</p>
  </section>`;
  return header + `<div class="cards wy-report">${rtab === "concl" ? sec2Concl : sec2Boards}</div>`;
}

function gate(u, m) {
  if (E.isVoided(m)) return '<div class="gate"><h3>本场已取消</h3><p>如已提交模拟方案，可在清单中查看结算明细。</p></div>';
  const c = E.S.cfg;
  const curDate = u.currentDate || DAYS[u.day]?.date || "", mDate = m.matchDate || DAYS[m.day]?.date || "";
  const md = E.dayInfo(mDate), cd = E.dayInfo(curDate);
  if (E.isUnlocked(u, mDate)) return `<div class="gate"><h3>${md.label}已开启</h3><p>当前等级未开放这项功能，已开日期和积分保留。</p><button class="k-btn ghost" data-a="plans">查看套餐权益</button></div>`;
  if (mDate > curDate && !m.live) return `<div class="gate"><div class="g-ic">◷</div><h3>${md.label} ${md.wd} 开售</h3><p>该比赛日开售后即可开启分析，当前竞彩日为 ${cd.label}。</p><div class="g-odds">${m.odds.spf.map((o, i) => `<span><small>${["胜", "平", "负"][i]}</small><b>${o.toFixed(2)}</b></span>`).join("")}</div></div>`;
  if (mDate < curDate) return `<div class="gate"><div class="g-ic">✓</div><h3>${md.label} · 历史场次</h3><p>当日未开启分析。${E.isSettled(u, m) ? `全场比分 ${E.result(m).ft.join(":")}。` : "赛果尚未确认。"}</p></div>`;
  const dataView = centerMode !== "priority" && ["bias", "gossip"].includes(rtab);
  const dataButton = dataView ? '<button class="k-btn ghost lg" data-a="plans" data-service="data">查看数据会员 · 进阶数据与系统研判</button>' : "";
  const day = serviceDay(u, mDate, m);
  if (!day.available) {
    return `<div class="gate"><h3>${md.label}暂无可开启的赛事研判</h3><p>${day.summary}</p><p>积分保留，可继续查看基础数据。</p>${dataButton}</div>`;
  }
  const enough = u.points >= c.dayCost;
  const firstPkg = !enough && offersFor(u).filter(p => isPass(p) && p.points + u.points >= c.dayCost)
    .sort((a, b) => a.price - b.price)[0];
  const pending = firstPkg && pendingPackage(u, firstPkg.id);
  const direct = pending ? `<div><p class="hint">沿用原订单的价格与权益</p>${orderButton(pending)}</div>` : firstPkg
    ? `<button class="k-btn pri lg" data-a="buyPkg" data-pkg="${esc(firstPkg.id)}" data-date="${mDate}">购买${esc(offerDetails(firstPkg).title)}并开启${md.label}分析 · ¥${firstPkg.price}</button>` : "";
  return `<div class="gate">
    <div class="g-ic">⌁</div><h3>开启${md.label}赛事研判</h3>
    <p>${day.summary}</p>
    ${centerMode === "priority" ? "<p>开启后可查看选场依据、模拟回款、关键分歧和临场更新。入选方案可填入模拟计算器。</p>" : ""}
    <p class="hint">${E.hasDataSub(u) ? "数据会员已含进阶数据与系统研判。赠送和购买的积分都能开启策略。" : ""}每个竞彩日扣 ${c.dayCost} 积分，含当日更新和赛后复盘，同日重看免费。</p>
    <div class="g-pts"><span>当前积分 <b>${u.points}</b></span>${enough ? `<span>开启后 <b>${u.points - c.dayCost}</b></span>` : ""}</div>
    ${enough ? `<button class="k-btn pri lg" data-a="unlock" data-date="${mDate}">确认开启${md.label} · ${c.dayCost} 积分</button>`
      : `<div class="g-two">${direct}<button class="k-btn ghost lg" data-a="plans" data-service="strategy" data-date="${mDate}">按竞彩日选购</button></div>`}
    ${dataButton}
  </div>${sampleReview(u)}`;
}

function serviceDay(u, date, match) {
  const matches = E.dayMatches(date);
  if (!matches.length && match) matches.push(match);
  const open = matches.filter(m => E.sellable(u, m));
  const decision = date === u.currentDate && E.todayPriorityStrategy(u).decision;
  const changed = open.filter(m => m.odds?.spf).map(m => {
    const mv = spMovementBadge(m);
    return mv && esc(m.no) + " " + mv.label;
  }).filter(Boolean);
  const time = beijingTime(E.S.feed?.capturedAt);
  const summary = [`${open.length} 场可分析`, centerMode !== "priority" && decision && (decision.status === "recommend" ? "今日优选已出炉" : esc(decision.headline)),
    changed.length && `较首次采集下调：${changed.join("、")}`, time && `最近采集 ${time}（北京时间）`].filter(Boolean).join(" · ");
  return { available: open.length > 0, summary };
}

// ---------------- events ----------------
function onInput(e) { Calc.onCalcInput(e); }

async function onClick(e) {
  const a = e.target.closest("[data-a],[data-f],[data-mt]");
  if (!a) {
    const row = e.target.closest(".mr");
    if (row && !e.ctrlKey && !e.metaKey && !e.shiftKey && !e.altKey) {
      e.preventDefault?.();
      const target = "#app/" + row.dataset.mid;
      if (target !== location.hash) location.hash = target;
      selectMatch(E.cur(), MATCHES[Number(row.dataset.mid)]);
      render();
    }
    return;
  }
  const u = E.cur();
  if (a.dataset.f) {
    filter = a.dataset.f;
    resetFilters();
    render();
    $("#list").scrollTop = 0;
    $("#list .dh.cur")?.scrollIntoView?.({block:"nearest"});
    return;
  }
  if (a.dataset.mt) {
    mtab = a.dataset.mt;
    if (mtab === "me") Calc.setSub("acct");
    else if (mtab === "slip") Calc.setSub("calc");
    render(); return;
  }
  if (a.dataset.a === "csub") mtab = a.dataset.t === "acct" ? "me" : "slip";
  if (await Calc.onCalcClick(a, u)) return;
  const m = MATCHES[sel];
  switch (a.dataset.a) {
    case "unlock": {
      const targetDate = a.dataset.date || m?.matchDate || u.currentDate || DAYS[u.day]?.date || "";
      const wasOpen = E.isUnlocked(u, targetDate);
      const r = await E.unlockDay(targetDate);
      if (r?.ok) {
        const nu = E.cur();
        const dk = dayKey(nu, targetDate);
        if (!wasOpen && !seenAnimDays.has(dk)) pendingAnimDay = dk;
        toast(`已开启 ${E.dayInfo(targetDate).label} 全部分析`);
      } else toast(r?.msg || "开启失败", "err");
      render(); flush(); break;
    }
    case "reloadFeed": {
      toast("正在刷新赛程…");
      await E.init();
      render();
      if (E.S.loadError || E.S.feedOffline || E.S.feed?.failed) {
        const time = beijingTime(E.S.feed?.capturedAt);
        toast(MATCHES.some(Boolean) ? `刷新失败，保留${time ? time + " 采集的" : "上次获取的"}赛程` : "赛程加载失败，请稍后重试", "err");
      } else if (E.S.feed?.scoreFailed) toast(syncLabel(E.S)[1], "err");
      else toast(MATCHES.some(Boolean) ? "赛程已刷新" : "当前暂无赛事");
      break;
    }
    case "foldDay":
      if (expandedDays.has(a.dataset.date)) expandedDays.delete(a.dataset.date);
      else expandedDays.add(a.dataset.date);
      showMatchPanel(); render(); break;
    case "qf": setQuickFilter(a.dataset.v); break;
    case "jumpIntel": {
      rtab = "intel";
      renderReport(u);
      break;
    }
    case "toggleVenue": {
      dataVenueOnly = a.dataset.v ? a.dataset.v === "1" : !dataVenueOnly;
      renderReport(u);
      break;
    }
    case "settle": {
      const r = await E.settleDay();
      if (r?.ok) toast("当日赛果已结算");
      else toast(r?.msg || "结算失败", "err");
      render(); flush(); break;
    }
    case "next": {
      const r = await E.advanceDay();
      if (!r?.ok) { toast(r?.msg || "推进失败", "err"); break; }
      resetFilters();
      filter = "today";
      selectMatch(E.cur(), E.dayMatches(E.cur().currentDate).find(x => E.sellable(E.cur(), x)));
      location.hash = sel == null ? "#app" : "#app/" + sel;
      render(); flush(); break;
    }
    case "applyMatch": {
      if (!m || Number(a.dataset.m) !== m.id) break;
      if (!E.userCan(u, "canUseAutoRecommend", m.matchDate)) { plans(); break; }
      const rec = E.matchRecommendations(u, m), key = a.dataset.k;
      const plan = rec.singles.find(p => p.pick.play === key) || rec[key];
      if (!plan?.info?.count || !plan.legs.every(l => l.m === m.id && E.sellable(u, m, l.play) && E.canSingleLeg(m, l.play))) {
        render(); toast("本场可选玩法已更新，请重新选择", "err"); break;
      }
      if (!Calc.applyCombo(plan.legs, plan.passes, false, plan.info.stake, "match")) break;
      mtab = "slip"; render();
      toast(`已填入 ${m.no}，共 ${plan.info.count} 注 · ${E.yuan(plan.info.stake)}`);
      break;
    }
    case "dailyDetails":
      Calc.setSub("pri"); mtab = "rep"; render(); $("#rep").scrollTop = 0; break;
    case "applyPri": {
      if (!E.userCan(u, "canUseAutoRecommend", u.currentDate || "")) {
        Calc.setSub("pri"); mtab = "rep"; render();
        break;
      }
      const st = E.todayPriorityStrategy(u);
      const d = st.decision;
      if (d?.status !== "recommend" || !d.plan || st.settled || !st.info?.count || !st.sels.length
          || !st.sels.every(l => E.sellable(u, MATCHES[l.m], l.play))) {
        render(); toast("当日可选场次已更新，请核对方案", "err"); break;
      }
      if (!Calc.applyCombo(st.sels, st.passes, true, d.plan.stake)) break;
      centerMode = "match";
      mtab = "slip"; render(); toast(`已填入今日优选 · ${st.info.count} 注 · ${E.yuan(d.plan.stake)}`);
      break;
    }
    case "exitPri": rtab = "ai"; mtab = "rep"; showMatchPanel(); render(); break;
    case "jumpMatch": {
      selectMatch(u, MATCHES[Number(a.dataset.m)]); rtab = "ai";
      location.hash = "#app/" + sel; Calc.setSub("calc"); render();
      break;
    }
    case "fold": {
      const k = a.dataset.k;
      if (openFolds.has(k)) openFolds.delete(k); else openFolds.add(k);
      renderReport(u); break;
    }
    case "biasp": biasPlay = a.dataset.t; renderReport(u); break;
    case "gosHistory": await openColumnHistory(m); break;
    case "gosRead": openGossipArticle(m, a.dataset.cat); break;
    case "plans": plans(a.dataset.date, a.dataset.service); break;
    case "rtab": rtab = a.dataset.t; lastRep = null; renderReport(u); break;
    case "dsub": dataSub = a.dataset.t; renderReport(u); break;
    case "goCalc": mtab = "slip"; Calc.setSub("calc"); render(); $("#slip")?.scrollIntoView?.({ behavior: "smooth" }); break;
    case "trends": trendsModal(u); break;
    case "ixp": idxPlay = a.dataset.t; renderReport(u); break;
    case "ixv": idxView = a.dataset.t; renderReport(u); break;
    case "buyPkg": await buyPackage(a.dataset.pkg, a.dataset.date); break;
    case "order": await continueOrder(a.dataset.id); render(); break;
    case "wechatCS": openWechatCS(); break;
    case "notif": openNotifs(u); break;
    case "ledger": ledger(); break;
    case "profile": profile(); break;
    case "who": who(a); break;
  }
}

// ---------------- prompts & dynamic package payments ----------------
let dismissedGrant;
export async function flush() {
  const u = E.cur();
  if (!u?.inbox?.length || $(".k-modal")) return;
  const item = u.inbox[0];
  if (item.key === "trialLossGrant" && dismissedGrant?.uid === u.id && dismissedGrant.at === item.at) return;
  if (item.key !== "trialLossGrant") {
    const pop = await E.popInbox();
    if (!pop?.ok) return;
  }
  const c = E.S.cfg;
  const map = {
    trialWin: [{ v: "plans", label: "查看策略套餐", cls: "pri" }, { v: "x", label: "稍后", cls: "ghost" }],
    trialEnd: [{ v: "plans", label: "选购策略套餐", cls: "pri" }, { v: "x", label: "稍后", cls: "ghost" }],
    recoveryWin: [{ v: "plans", label: "查看策略套餐", cls: "pri" }, { v: "x", label: "继续使用", cls: "ghost" }],
    trialLoss: [{ v: "x", label: "继续分析", cls: "pri" }],
    trialLossGrant: [{ v: "claimGrant", label: `确认领取 ${c.recoveryPoints} 积分`, cls: "pri" }],
    packageWelcome: [{ v: "x", label: "开始使用", cls: "pri" }],
    subWelcome: [{ v: "x", label: "开始使用", cls: "pri" }],
  };
  const w = E.wallet(u);
  const stats = ["trialWin", "trialEnd", "trialLoss", "trialLossGrant", "recoveryWin"].includes(item.key)
    ? `<div class="cmp"><div><small>收益率</small><b class="${w.ret >= 0 ? "up" : "down"}">${E.pct(w.ret, true)}</b></div><div><small>命中</small><b>${w.hits}/${w.done}</b></div><div><small>最大回撤</small><b>${E.pct(w.dd)}</b></div></div><div class="eq big">${equity(E.curve(u), { w: 400, h: 90 })}</div>` : "";
  const r = await modal({ kicker: brandEn(), title: item.title, body: `<p>${esc(item.body)}</p>${stats}`, actions: map[item.key] || [{ v: "x", label: "好的", cls: "pri" }] });
  if (item.key === "trialLossGrant" && r.v !== "claimGrant") {
    dismissedGrant = {uid:u.id, at:item.at};
    return;
  }
  if (r.v === "claimGrant") {
    const gr = await E.claimTrialGrant();
    if (gr?.ok) toast(`已自动下发 ${gr.points} 积分（第 ${gr.count}/${gr.limit} 次）`);
    else { toast(gr?.msg || "领取失败", "err"); await E.refreshMe(); return; }
  } else if (r.v === "plans") {
    await plans();
  }
  render();
  setTimeout(flush, 250);
}

function pendingPackage(u, id) {
  const promo = id === "pkg_promo_1" || E.S.packages.some(p => p.id === id && isPromo(p));
  return E.S.orders.find(o => o.uid === u.id && ["pending", "review"].includes(o.status) &&
    (o.packageId === id || (promo && (o.type === "promo_pass" || o.packageId === "pkg_promo_1"))));
}
function orderTerms(o) {
  return [o.validDays > 0 && `${o.validDays} 天`, o.points > 0 && `${o.points} 积分`,
    o.evalCredits > 0 && `方案评估 ${o.evalCredits} 次`].filter(Boolean).join(" · ");
}
function orderButton(o) {
  const action = o.status === "review" ? "待核实 · 刷新状态" : "继续支付";
  return `<button class="k-btn ghost" data-a="order" data-id="${esc(o.id)}">${action}${o.unlockDate ? " · " + E.dayInfo(o.unlockDate).label + "分析" : ""}</button>`;
}
async function continueOrder(id) {
  const order = E.S.orders.find(o => o.id === id && o.uid === E.cur().id);
  if (!order) return;
  if (order.status === "review") {
    const res = await E.refreshMe();
    if (!res?.ok) return toast("订单查询失败，请稍后重试", "err");
    const current = E.S.orders.find(o => o.id === id);
    if (current?.status === "paid") return paymentComplete(current);
    toast(current?.status === "rejected" ? "订单已驳回，请联系客服核实" : "付款待核实，请勿重复支付");
    return;
  }
  if (order.status === "pending") {
    const res = await E.resumeOrder(id);
    if (!res?.ok) return toast(res?.msg || "暂时无法继续支付", "err");
    await cashier(res);
  }
}
const isPromo = p => p.cycleType === "promo_pass" || p.id === "pkg_promo_1";
const isPass = p => p.cycleType === "pass" || isPromo(p);
const passPoints = p => p.points || E.S.cfg.dayCost;
const packageService = p => isPromo(p) ? "trial" : ["eval_pack", "eval_single"].includes(p.cycleType) ? "eval"
  : !isPass(p) && p.tierId === "tier_data" ? "data" : "strategy";
function offersFor(u) {
  const used = E.hasUsedPromo(u);
  return E.S.packages.filter(p => p.enabled !== false && !(isPromo(p) && used));
}

function offerDetails(p) {
  const cost = E.S.cfg.dayCost;
  const gift = p.evalCredits > 0 ? `赠 ${p.evalCredits} 次系统方案评估，长期有效` : "";
  if (isPass(p)) {
    const points = passPoints(p), days = Math.floor(points / cost), rest = points % cost;
    const unit = days ? `任选 ${days} 个竞彩日` : `${points} 积分`;
    const single = E.S.packages.filter(x => x.enabled !== false && !isPromo(x) && x.cycleType === "pass" &&
      x.tierId === p.tierId && passPoints(x) === cost).sort((a, b) => a.price - b.price)[0];
    const saving = single && days > 1 && !isPromo(p) ? Math.round((days * single.price - p.price) * 100) / 100 : 0;
    return {
      title: `${isPromo(p) ? p.price + " 元体验卡" : "策略"} · ${unit}`,
      unit: days && !rest ? `折合每个竞彩日 ¥${(p.price / days).toFixed(2)}` : "积分长期有效",
      lines: [`到账 ${points} 积分，长期有效。每个竞彩日 ${cost} 积分，含同日更新和赛后复盘`,
        rest > 0 && (days ? `按当前成本折算后余 ${rest} 积分` : "单卡不足 1 个竞彩日，可与已有积分合用"),
        gift, isPromo(p) && "每账号限享一次", passBonus(p),
        saving > 0 && `按单日 ¥${single.price} 买 ${days} 次共 ¥${Number((days * single.price).toFixed(2))}，本卡省 ¥${saving}`],
    };
  }
  if (packageService(p) === "eval") {
    const n = p.evalCredits || 1;
    return { title: `系统方案评估 · ${n} 次`, unit: `每次 ¥${(p.price / n).toFixed(2)}`,
      lines: [!E.userCan(E.cur(), "canUsePlanEvaluate") && "当前等级未开通系统方案评估，购买次数不会开通权限", "长期有效。AI 深度解读生成并保存后计 1 次，仅量化分析不扣次", "先用今日免费次数，再用长期次数。已有报告免费回看", p.points && `另赠 ${p.points} 积分`] };
  }
  const data = packageService(p) === "data";
  const perms = E.S.tiers?.find(t => t.id === p.tierId)?.permissions;
  const scope = [perms?.canViewGossip && "专栏", perms?.canViewBias && "市场指标", perms?.canUseLiveIntel && "赛事情报"].filter(Boolean);
  return { title: p.name, unit: `${p.validDays} 天${data && p.validDays === 365 ? ` · 折合每月 ¥${(p.price / 12).toFixed(2)}` : ""}`,
    lines: [...(data ? [scope.length && `进阶数据含${scope.join("、")}`, "策略另按竞彩日开启。已有积分、已开竞彩日和评估余额保留"] : p.features || []),
      gift, p.points && `到账 ${p.points} 积分`] };
}
const offerList = details => `<ul class="ul">${details.lines.filter(Boolean).map(text => `<li>${esc(text)}</li>`).join("")}</ul>`;

async function buyPackage(pkgId, unlockDate = "", offer) {
  const c = E.S.cfg;
  const isSingleEval = pkgId === "eval_single";
  const pkg = offer || (isSingleEval ? E.singleEvaluation() : offersFor(E.cur()).find(p => p.id === pkgId));
  if (!pkg) { toast("该套餐已下架或已享用，请重新选择", "err"); return; }
  if (!isPass(pkg)) unlockDate = "";
  const hasCS = Boolean((c.csWechat || "").trim() || (c.csQr || "").trim());
  const details = offerDetails(pkg);
  const feats = offerList(details);
  const channels = [["wx", "微信支付"], ["ali", "支付宝"]].filter(([k]) =>
    E.S.payProvider === "wechat" ? k === "wx" : E.S.payProvider === "alipay" ? k === "ali" : true);
  let method = channels[0][0];
  const metaHtml = [
    details.unit,
    unlockDate && `开启 ${E.dayInfo(unlockDate).label} 分析 · 扣 ${c.dayCost} 积分`,
  ].filter(Boolean).map(text => `<span>${text}</span>`).join("");
  const r = await modal({
    kicker: "CHECKOUT", title: details.title, cls: "pay",
    body: `<div class="pay-sum"><span>应付金额</span><b>¥${Number(pkg.price).toLocaleString()}</b></div>
      <div class="pay-meta">${metaHtml}</div>
      ${unlockDate ? `<p>${serviceDay(E.cur(), unlockDate).summary}</p>` : ""}
      ${feats}
      <div class="pm">${channels.map(([k,label],i) => `<label><input type="radio" name="pm" value="${k}" ${i ? "" : "checked"}><span class="${k}">${label}</span></label>`).join("")}</div>
      ${hasCS ? `<button type="button" class="k-btn sm ghost block" data-v="cs" style="margin-top:10px">支付遇到问题？联系微信客服</button>` : ""}`,
    actions: [{ v: "pay", label: `立即支付 ¥${Number(pkg.price).toLocaleString()}`, cls: "pri block lg" }],
    onAction: (v, el) => {
      if (v === "cs") { openWechatCS(); return true; }
      if (v !== "pay") return false;
      method = el.querySelector('input[name="pm"]:checked')?.value || "wx";
      return false;
    },
  });
  if (r.v !== "pay") return;

  const quote = { ...(isPass(pkg) ? {dayCost:c.dayCost} : {}), ...(unlockDate ? { unlockDate } : {}), name: pkg.name, cycleType: pkg.cycleType, price: pkg.price,
    validDays: pkg.validDays ?? 0, points: pkg.points ?? 0, tierId: pkg.tierId || "", evalCredits: pkg.evalCredits ?? 0 };
  const created = await E.createOrder(isSingleEval ? "" : pkg.id, method, pkg.cycleType, quote);
  if (!created?.ok) {
    if (created?.status === 409) {
      await E.init();
      if ($(".k-drawer")) { closeDrawer(); plans(unlockDate, packageService(pkg)); }
    }
    toast(created?.msg || "创建订单失败", "err");
    return;
  }
  await cashier(created);
}

async function cashier(created) {
  const ord = created.order, ck = created.checkout || {};
  if (ord.status === "paid") return paymentComplete(ord);
  if (ord.status !== "pending") return toast(ord.status === "review" ? "付款待核实，请勿重复支付" : "订单已关闭");
  if (!ck.qrImageUrl && !ck.payUrl && !ck.allowMockConfirm) {
    toast("收款通道暂不可用，请联系管理员", "err");
    return;
  }
  const isWx = ord.channel === "wx", chName = isWx ? "微信" : "支付宝";
  const orderNo = ord.id;
  const qrVisual = ck.qrImageUrl ? `<img class="qr-svg" src="${esc(ck.qrImageUrl)}" alt="收款二维码">` : "";
  const qrBody = `<div class="cashier">
    <div class="cs-meta"><span>订单号 <b>${esc(orderNo)}</b></span><span>${ck.allowMockConfirm ? "模拟订单 · 请勿转账" : "等待到账确认"}</span></div>
    <div class="cs-amt"><small>${esc(ord.packageName || ord.type)}${ord.unlockDate ? " · 开启" + E.dayInfo(ord.unlockDate).label + "分析" : ""}</small><b>¥${Number(ord.amount).toLocaleString()}</b></div>
    ${orderTerms(ord) ? `<p class="hint">${esc(orderTerms(ord))}</p>` : ""}
    ${qrVisual && !ck.allowMockConfirm ? `<div class="qr-box ${isWx ? "wx" : "ali"}">${qrVisual}<i class="qr-scan"></i><div class="qr-ok"><span>✓</span><b>支付成功</b></div></div>` : ""}
    <div class="cs-st" id="cs-st"><i class="sp"></i><span>${esc(ck.message || `请使用${chName}扫一扫完成支付`)}</span></div>
    ${ck.payUrl && !ck.allowMockConfirm ? `<a class="k-btn pri block" href="${esc(ck.payUrl)}" target="_blank" rel="noopener">前往聚合收银台支付 →</a>` : ""}
  </div>`;
  const actions = [
    { v: "__close", label: "稍后支付", cls: "ghost" },
    ck.allowMockConfirm ? { v: "sim", label: `模拟${chName}支付`, cls: "pri" }
      : { v: "review", label: "我已付款，提交核实", cls: "pri" },
  ];
  let timer, busy = false, paid;
  const check = async (action, el) => {
    if (busy || !el.isConnected) return;
    busy = true;
    const button = el.querySelector(".k-acts .pri");
    button.disabled = true;
    const res = action === "review" ? await E.reviewOrder(orderNo)
      : action === "sim" ? await E.confirmOrderMock(orderNo) : await E.refreshMe();
    busy = false;
    if (!el.isConnected) return;
    button.disabled = false;
    if (!res?.ok) {
      $("#cs-st", el).textContent = res?.msg || "暂时无法确认付款，请重试";
      return;
    }
    const current = res.order || E.S.orders.find(o => o.id === orderNo);
    if (current?.status === "paid") {
      paid = current;
      closeModal();
    } else if (current?.status === "review" || current?.status === "rejected") {
      el.querySelector(".qr-box")?.remove();
      el.querySelector(".cashier a")?.remove();
      el.querySelector(".k-acts .ghost").textContent = "关闭";
      const rejected = current.status === "rejected";
      $("#cs-st", el).textContent = rejected ? "订单已驳回，如已付款请联系客服核实" : "付款待核实，请勿重复支付";
      button.hidden = true;
      if (rejected) clearInterval(timer);
    }
  };
  const dialog = modal({
    kicker: isWx ? "WECHAT PAY" : "ALIPAY CASHIER", title: `${chName}收银台`, cls: "pay cashier-dlg",
    body: qrBody, actions,
    onAction(action, el) { check(action, el); return true; },
  });
  const el = $(".cashier-dlg")?.closest(".k-modal");
  if (!ck.allowMockConfirm) timer = setInterval(() => {
    if (el?.isConnected && !document.hidden) check("poll", el);
  }, 8000);
  await dialog;
  clearInterval(timer);
  if (paid) await paymentComplete(paid);
  else render();
}
async function paymentComplete(order) {
  closeDrawer();
  await E.init();
  const date = order.unlockDate;
  const label = date && E.dayInfo(date).label;
  if (date && !E.isUnlocked(E.cur(), date)) {
    const retry = await modal({
      title: "套餐已到账", body: `<p>${label}分析尚未开启，确认开启将扣 ${E.S.cfg.dayCost} 积分。</p>`,
      actions: [{ v: "__close", label: "稍后开启", cls: "ghost" }, { v: "retry", label: `开启${label}分析`, cls: "pri" }],
    });
    if (retry.v !== "retry") return;
    const res = await E.unlockDay(date);
    if (!res?.ok) return toast(res?.msg || `${label}分析开启失败`, "err");
  }
  if (date) {
    const dk = dayKey(E.cur(), date);
    if (!seenAnimDays.has(dk)) pendingAnimDay = dk;
  }
  toast(date ? `套餐已到账，已开启${label}分析` : `${order.packageName || "套餐"}已到账`);
  render();
  setTimeout(flush, 200);
}

// 关注只属于当前会话。切换账号时丢弃前一个账号未完成的响应。
let followState;
function isFollowed(mid) {
  return followState?.uid === E.S.who && !!followState?.mids?.includes(mid);
}
function unreadCount() {
  return (E.S.notifications || []).filter(n => n.read === false).length;
}
function applyNotifications(res) {
  E.S.notifications = res.notifications || [];
  const button = $(".notif-btn"), count = unreadCount();
  if (!button) return;
  $(".ndot", button)?.remove();
  if (count) button.insertAdjacentHTML("beforeend", `<em class="ndot">${count}</em>`);
}
async function syncFollows(u, refresh = false) {
  const uid = E.S.onboarded && u?.id;
  if (followState?.uid !== uid) {
    if ($(".k-drawer .wy-history")) closeDrawer();
    followState = { uid };
  } else if (!refresh) return;
  const state = followState;
  if (!uid || state.loading || state.saving) return;
  state.loading = true;
  const res = await E.API.getFollows();
  state.loading = false;
  if (state !== followState || uid !== E.S.who) return;
  if (!res?.ok) {
    toast(res?.msg || "关注列表加载失败，请在消息中心重试", "err");
    return;
  }
  const changed = String(state.mids) !== String(res.mids || []);
  state.mids = res.mids || [];
  state.planAlerts = res.planAlerts;
  if (changed && document.body.classList.contains("mode-app")) render();
}
async function updateFollows(changes) {
  const state = followState;
  if (!state?.uid || state.uid !== E.S.who) return;
  if (state.loading || state.saving) return toast("关注设置正在同步，请稍后再试");
  if (!state.mids) return syncFollows(E.cur(), true);
  state.saving = true;
  const res = await E.API.updateFollows(changes);
  state.saving = false;
  if (state !== followState || state.uid !== E.S.who) return;
  if (!res?.ok) return toast(res?.msg || "设置保存失败", "err");
  state.mids = res.mids || [];
  state.planAlerts = res.planAlerts;
  if (changes.mid != null) {
    render();
    toast(changes.follow ? "已关注赛事" : "已取消关注，已存方案和历史保留");
  }
}
document.addEventListener("visibilitychange", () => {
  if (!document.hidden && document.body.classList.contains("mode-app")) syncFollows(E.cur(), true);
});
document.addEventListener("click", e => {
  const b = e.target.closest("[data-follow-mid],[data-archive-mid],[data-archive-plan],[data-archive]");
  if (!b) return;
  e.preventDefault();
  e.stopPropagation();
  const { followMid, archiveMid, archivePlan } = b.dataset;
  if (followMid != null) {
    const mid = Number(followMid);
    updateFollows({ mid, follow: !isFollowed(mid) });
  } else if (archivePlan != null) {
    if (!archivePlan) return toast("未记录保存单号");
    openArchive({ category: "review", view: "saved", betId: archivePlan });
  } else if (archiveMid != null) {
    openArchive({ category: "report", matchId: archiveMid });
  } else openArchive();
}, true);

const historyStyle = `<style>
.wy-history{display:grid;grid-template-columns:minmax(0,1fr);gap:12px;overflow-wrap:anywhere}
.wy-history .nf-hd,.wy-history .wy-row{display:flex;align-items:center;flex-wrap:wrap;gap:6px}
.wy-history .wy-tabs{display:grid;grid-template-columns:repeat(4,1fr);gap:4px}
.wy-history .wy-tabs button{padding:7px 0}
.wy-history select,.wy-history input:not([type=checkbox]){background:var(--p2);border:1px solid var(--ln2);color:var(--tx);font:inherit;padding:7px;border-radius:4px;min-width:0;max-width:100%;color-scheme:dark}
.wy-history form label{display:grid;gap:4px;flex:1 1 120px;min-width:0;font-size:12px;color:var(--dim)}
.wy-history .k-btn{white-space:normal;max-width:100%;height:auto;min-height:30px;line-height:1.4}
.wy-history .nf-item{min-width:0}
.wy-history .nf-item.unread{border-left:3px solid var(--blue)}
.wy-history summary{cursor:pointer;color:var(--cyan);padding:6px 0}
.wy-history .wy-copy p{font-size:14px;color:var(--tx);line-height:1.8;margin-bottom:8px;white-space:pre-line}
.wy-history .wy-copy a{color:var(--cyan)}
.wy-history .wy-leg{border-top:1px solid var(--ln);padding-top:7px}
.wy-history .wy-price{font:12px/1.8 var(--num);color:var(--tx)}
@media(max-width:360px){.wy-history .wy-tabs button{font-size:11px}.wy-history .nf-item{padding:10px}}
</style>`;

const historyTime = at => beijingTime(at, true) || "时间未记录";
function historyButton(attr, label, primary = false) {
  return `<button type="button" class="k-btn sm ${primary ? "pri" : "ghost"}" ${attr}>${esc(label)}</button>`;
}
function historyDrawer(title, kicker) {
  return drawer(title, historyStyle + '<div class="wy-history"></div>', { kicker: kicker + " · 北京时间", width: 620 });
}
function historyLink(query, label) {
  return historyButton(`data-record="${esc(new URLSearchParams(query))}"`, label);
}
function reportLink(mid, version, label) {
  return mid > 0 && version > 0 ? historyLink({ category: "report", matchId: mid, version }, label) : "";
}

const archiveCategories = { report: "系统研判", market: "盘口异动", strategy: "策略记录", review: "赛后复盘" };
const archiveViews = { first: "首次正式公开", final: "赛前最终有效", saved: "个人保存时" };
function archiveScope(q) {
  const matches = MATCHES.filter(m => m?.live);
  const leagues = [...new Set(matches.map(m => m.league))];
  return `<div class="wy-tabs">${Object.entries(archiveCategories).map(([key,label]) =>
    historyButton(`data-kind="${key}" aria-pressed="${key === q.category}"`, label, key === q.category)).join("")}</div>
    <form><div class="wy-row">
      <label>起始竞彩日<input type="date" name="from" value="${esc(q.from)}"></label>
      <label>结束竞彩日<input type="date" name="to" value="${esc(q.to)}"></label>
      <label>联赛<input name="league" list="wy-leagues" placeholder="全部联赛" value="${esc(q.league)}"></label>
      <datalist id="wy-leagues">${leagues.map(l => `<option value="${esc(l)}"></option>`).join("")}</datalist>
      <label>场次<select name="matchId"><option value="">全部场次</option>${matches.map(m => `<option value="${m.id}"${String(m.id)===String(q.matchId) ? " selected" : ""}>${esc([m.matchDate,m.no,team(m.home),team(m.away)].join(" "))}</option>`).join("")}${q.matchId && !matches.some(m=>String(m.id)===String(q.matchId)) ? `<option selected value="${esc(q.matchId)}">历史场次</option>` : ""}</select></label>
    </div><div class="wy-row" style="margin-top:10px">
      ${q.category === "review" ? `<select aria-label="版本视角" name="view">${Object.entries(archiveViews).map(([key,label]) => `<option value="${key}"${q.view === key ? " selected" : ""}>${label}</option>`).join("")}</select>` : ""}
      <span><input type="checkbox" id="wy-followed" name="followed" value="1"${q.followed ? " checked" : ""}></span><label for="wy-followed" style="flex:0 0 auto;color:var(--tx)">我的关注</label>
      <button class="k-btn sm pri">查询</button>${historyButton("data-clear","重置")}
    </div></form>`;
}
function archiveStats(s, q) {
  if (!s || !["review","strategy"].includes(q.category)) return "";
  const excluded = Object.entries(s.excluded || {}).map(([reason,n]) => esc(reason) + " " + n);
  const saved = q.view === "saved", daily = q.category === "strategy";
  return `<section class="nf-item">
    <b>${saved ? "个人保存" : daily ? "策略记录" : archiveViews[q.view]} · 全部筛选结果</b>
    <p>主判命中 ${s.hits ?? 0} / ${s.samples ?? 0}　候选比分命中 ${s.scoreHits ?? 0} / ${s.scoreSamples ?? 0}</p>
    ${saved || daily ? `<p>个人整单　盈利 ${s.profit ?? 0} · 持平 ${s.even ?? 0} · 亏损 ${s.loss ?? 0}</p>
      <p>投入 ${money(s.stake ?? 0)} · 回款 ${money(s.payout ?? 0)} · 净额 ${money(s.net ?? 0)} 元</p>` : ""}
    ${s.firstSaved ? `<small>从 ${historyTime(s.firstSaved)} 起，按保存顺序统计已结模拟单。最长连亏 ${s.losingRun} 单，最大回撤 ${money(s.drawdown)} 元${s.paidLoss ? `，其中 ${s.paidLoss} 单有回款仍亏损` : ""}。</small>` : ""}
    ${daily || s.dailySamples ? `<p>今日策略 ${s.dailySamples ?? 0} 份　盈利 ${s.dailyProfit ?? 0} · 持平 ${s.dailyEven ?? 0} · 亏损 ${s.dailyLoss ?? 0}</p>` : ""}
    <small>待结 ${s.pending ?? 0}${excluded.length ? "　排除 · " + excluded.join("，") : ""}</small>
  </section>`;
}
function archiveMarket(r) {
  const play = PLAYS[r.play], name = play?.name || r.play;
  const label = { single:"单点报价", line:"换盘", change:"同盘变化" };
  const comparable = r.source && r.at > r.previousAt && r.previousAt > 0 && r.previousPrices?.length
    && (r.play !== "rq" || (r.hcap != null && r.previousHcap != null));
  const previous = comparable && (r.status === "change" || r.status === "line");
  const quote = (at, line, prices) => {
    const hcap = r.play !== "rq" ? "" : " · 让球 " + (line == null ? "未知" : (line > 0 ? "+" : "") + line);
    const values = (prices || []).map((p,i) => `${esc(play?.opts[i])} ${p > 0 ? money(p) : "—"}`).join("　");
    return `<small>${historyTime(at)}${esc(hcap)}</small><div class="wy-price">${values || "无报价"}</div>`;
  };
  return `<b>${esc(name)} · ${esc(r.source || "来源待核")} · ${previous || r.status === "single" ? label[r.status] : "不可比较"}</b>
    ${previous ? quote(r.previousAt, r.previousHcap, r.previousPrices) : ""}${quote(r.at, r.hcap, r.prices)}`;
}
function archivedArticle(g, expanded) {
  if (!g) return "<small>未存档原文</small>";
  const para = t => t ? `<p>${citedText(t, g.evidence)}</p>` : "";
  return `<details class="wy-copy"${expanded ? " open" : ""}><summary>阅读当时原文</summary>
    ${para(g.preview)}${columnView(g, null)}
    ${(g.cards || []).map(c => `<h4>${esc(g.articles?.[c.key]?.title || c.fullTitle || c.catTitle)}</h4>
      ${(g.articles?.[c.key]?.paragraphs || (c.fullParagraphs?.length ? c.fullParagraphs : (c.items || []).flatMap(i => [i.head, i.title, i.body]))).map(para).join("")}`).join("")}
    </details>`;
}
const archiveHit = hit => hit === true ? "命中" : hit === false ? "未中" : "未判定";
const archiveResult = x => `半场 ${esc(x.ht || "—")} · 全场 ${esc(x.ft || "—")}`;
function archiveFixture(x) {
  return esc([x.no,x.home && x.away ? x.home + " vs " + x.away : ""].filter(Boolean).join("　"));
}
function archiveLegs(legs, saved) {
  const fixture = legs[0];
  const choices = legs.map(l => {
    const play = PLAYS[l.play];
    const quote = l.sp > 1 && (saved ? l.quoted === true : l.quoted !== false) ? "SP " + money(l.sp) : "报价待核";
    const line = l.play === "rq" ? "（" + (l.hcap ?? "原让球待核") + "）" : "";
    const name = l.play === "spf" ? E.SIDES[l.opt] : play?.opts[l.opt];
    return `${esc(play?.name || l.play)}${esc(line)} ${esc(name)} · ${quote}${l.mult ? " × " + l.mult + "倍" : ""}`;
  });
  const reports = legs.map(l => {
    if (l.locked) return "<small>关联研判未解锁</small>";
    const verdict = l.verdict ? `<p>当时主判 ${esc(l.verdict)} · ${archiveHit(l.hit)}</p>` : "";
    return verdict + (reportLink(l.m,l.version,"当时研判 · " + historyTime(l.version)) || (saved ? "<small>未关联研判版本</small>" : ""));
  });
  return `<section class="wy-leg"><b>${archiveFixture(fixture)}</b><p>${choices.join("＋")}</p>
    <p>${archiveResult(fixture)}</p>${[...new Set(reports)].join("")}</section>`;
}
function archiveItem(r, q) {
  const kinds = { report:"系统研判", market:"盘口异动", match:"本场", daily:"今日策略", observe:"观察", empty:"空仓", saved:"个人保存" };
  const saved = r.kind === "saved", ticket = saved || r.legs?.length;
  const mid = ticket ? null : r.matchId;
  const heading = `<div class="nf-hd"><span class="tagb">${esc(kinds[r.kind] || r.kind)}</span>
    <small>${esc([r.date,!ticket && r.league].filter(Boolean).join(" · "))}${!ticket && r.koIso ? "　开球 " + historyTime(r.koIso) : ""}</small></div>
    <b>${ticket ? esc(r.betId) : archiveFixture(r)}</b>`;
  if (r.locked) return `<article class="nf-item">${heading}<p>当前权限仅可查看档案索引 · ${esc(r.reason || "该日研判未解锁")}</p></article>`;
  const report = r.kind === "report", market = r.kind === "market";
  const links = [
    report && !r.report && reportLink(mid,r.version,"查看当时研判"),
    report && reportLink(mid,r.previousVersion,"前版 " + historyTime(r.previousVersion)),
    report && r.latestVersion !== r.version && reportLink(mid,r.latestVersion,"查看最新版"),
    mid > 0 && !market && historyLink({category:"market",matchId:mid},"盘口异动"),
    mid > 0 && q.category !== "review" && historyLink({category:"review",matchId:mid},"赛后复盘"),
    mid > 0 && !report && historyLink({category:"report",matchId:mid},"历次研判"),
    saved && q.category === "strategy" && historyLink({category:"review",view:"saved",betId:r.betId},"保存时档案")
  ].filter(Boolean).join("");
  const status = {pending:"待结", settled:"已结", excluded:"未计入", cancelled:"已撤销", void:"已取消",won:"盈利",lost:"亏损",even:"持平"}[r.status] || r.reason || r.status;
  const amounts = [["投入",r.stake],["回款",r.payout],["净额",r.net]].filter(([,v]) => v != null);
  return `<article class="nf-item">${heading}
    ${market ? archiveMarket(r) : `
      <small>${r.kind === "saved" ? "保存" : "发布"} ${historyTime(r.at || r.version)}${r.status ? " · " + esc(status) : ""}</small>
      ${r.play && r.prices?.length === 1 ? `<p>${esc(PLAYS[r.play]?.name || r.play)} · SP ${money(r.prices[0])}</p>` : ""}
      ${r.headline ? `<b>${esc(r.headline)}</b>` : ""}
      ${!ticket && r.verdict ? `<b>主判 ${esc(r.verdict)} · ${archiveHit(r.hit)}</b>` : ""}
      ${!ticket && r.scores?.length ? `<p>候选比分 ${esc(r.scores.join(" / "))} · ${archiveHit(r.scoreHit)}</p>` : ""}
      ${!ticket && (r.ft || r.ht) ? `<p>${archiveResult(r)}</p>` : ""}
      ${(r.changes || []).map(c => `<p>${esc(c)}</p>`).join("")}
      ${report && q.category === "report" ? archivedArticle(r.report, !!q.version) : ""}
      ${r.passes?.length ? `<b>${esc(r.passes.map(E.passName).join(" / "))}${r.multiple ? " × " + r.multiple + "倍" : ""}</b>` : ""}
      ${[...E.groupLegs(r.legs || []).values()].map(legs => archiveLegs(legs,saved)).join("")}
      ${amounts.length ? `<b>${amounts.map(([label,v]) => label + " " + money(v)).join(" · ")} 元</b>` : ""}
      ${r.settledAt ? `<small>结算 ${historyTime(r.settledAt)}</small>` : ""}
      ${q.category === "strategy" && r.counted === false ? "<small>历史版本，未计入统计</small>" : ""}
    `}
    ${r.reason ? `<small>${esc(r.reason)}</small>` : ""}
    ${(r.corrections || []).map(c => `<p>赛果更正 · ${esc(c)}</p>`).join("")}
    ${links ? `<div class="wy-row">${links}</div>` : ""}</article>`;
}

function openArchive(initial = {}, backToNotifs) {
  const uid = E.S.who, d = historyDrawer("赛事档案", "ARCHIVE");
  const panel = $(".wy-history", d), body = $(".k-dbody", d);
  const trail = [];
  let q;
  function filters(category) {
    const values = Object.fromEntries(new FormData($("form", panel)));
    return { category, ...Object.fromEntries(Object.entries(values).filter(([,v]) => v !== "")) };
  }
  async function show(query, position = 0, expanded = []) {
    const next = { category:"review", view:"final", ...query };
    if (next.category !== "review") delete next.view;
    q = next;
    const back = trail.length || backToNotifs ? historyButton("data-back", trail.length ? "‹ 返回列表" : "‹ 返回消息") : "";
    panel.innerHTML = back + archiveScope(q) + '<section class="wy-history" aria-live="polite">正在读取档案…</section>';
    body.scrollTop = 0;
    const result = $(".wy-history", panel);
    const res = await E.API.getArchive(q);
    if (!d.isConnected || next !== q || E.S.who !== uid) return;
    if (!Array.isArray(res?.items)) {
      result.innerHTML = `<p>${esc(res?.msg || "档案读取失败")}</p>${historyButton("data-retry", "重试")}`;
      return;
    }
    const pages = Math.ceil(res.total / res.pageSize);
    const note = q.version ? "指定原稿 · " + historyTime(Number(q.version)) : q.betId ? "保存单 " + esc(q.betId) :
      q.category === "report" ? "按发布时间列出历次研判" : "";
    const paging = pages > 1 ? `<div class="nf-hd">${historyButton(res.page > 1 ? "data-page=" + (res.page - 1) : "disabled", "上一页")}
      <small>${res.page} / ${pages} 页</small>${historyButton(res.page < pages ? "data-page=" + (res.page + 1) : "disabled", "下一页")}</div>` : "";
    result.innerHTML = `<div class="nf-hd"><small>${note}　共 ${res.total} 条</small>
      <a download class="k-btn sm ghost" href="${esc(E.API.archiveCSV(q))}">导出全部 CSV</a></div>
      ${archiveStats(res.stats,q)}${res.items.map(r => archiveItem(r,q)).join("") ||
      `<p>${q.version || q.betId ? "未找到对应原始档案" : "当前筛选暂无可查看的档案"}</p>`}${paging}`;
    const details = $$("details", result);
    for (const i of expanded) if (details[i]) details[i].open = true;
    body.scrollTop = position;
  }
  panel.onsubmit = e => {
    e.preventDefault();
    show(filters(q.category));
  };
  panel.onchange = e => {
    if (["view","followed"].includes(e.target.name)) e.target.form.requestSubmit();
  };
  panel.onclick = e => {
    const b = e.target.closest("button[type=button]");
    if (!b || uid !== E.S.who) return;
    const { kind, page, record } = b.dataset;
    if (kind) show(filters(kind));
    else if (page) show({...q,page});
    else if (record) {
      trail.push([q, body.scrollTop, $$("details", panel).flatMap((el,i) => el.open ? [i] : [])]);
      show(Object.fromEntries(new URLSearchParams(record)));
    } else if (b.hasAttribute("data-back")) {
      if (trail.length) show(...trail.pop());
      else backToNotifs();
    } else if (b.hasAttribute("data-clear")) show({category:q.category});
    else if (b.hasAttribute("data-retry")) show(q);
  };
  show(initial);
}

function openNotifs(u, tag = "", read = "", top = 0) {
  const d = historyDrawer("消息通知中心", "NOTIFICATIONS");
  const panel = $(".wy-history", d), body = $(".k-dbody", d);
  const current = () => d.isConnected && u.id === E.S.who;
  let loading = true, error = "";
  function draw(position = body.scrollTop) {
    const events = (u.events || []).slice(-4).reverse().map(([at, label, delta]) => ({
      tag: "积分变动", at, title: label + (delta ? ` (${delta > 0 ? "+" : ""}${delta} 积分)` : ""),
      body: `当前账户剩余分析积分：${u.points.toLocaleString()} 分。`
    }));
    const all = [...E.S.notifications, ...events];
    const tags = new Set(all.map(n => n.tag));
    if (tag) tags.add(tag);
    const items = all.filter(n => (!tag || n.tag === tag) && (!read || n.read === (read === "yes")));
    const alerts = followState?.planAlerts;
    panel.innerHTML = `<div class="nf-hd">${historyButton("data-record='category=review'", "赛事档案")}
      ${historyButton(loading || !unreadCount() ? "disabled" : "data-all", "全部标为已读")}
      </div><div class="wy-row">
      <select aria-label="消息分类" data-tag><option value="">全部分类</option>${[...tags].map(t => `<option${t === tag ? " selected" : ""}>${esc(t)}</option>`).join("")}</select>
      <select aria-label="阅读状态" data-read><option value="">全部状态</option><option value="no"${read === "no" ? " selected" : ""}>未读</option><option value="yes"${read === "yes" ? " selected" : ""}>已读</option></select></div>
      <div><label><input type="checkbox" data-alerts ${alerts === true ? "checked" : ""} ${alerts == null || loading ? "disabled" : ""}> 接收未结方案的相关变化</label>
      <p class="hint">主动关注的赛事仍会提醒。关闭方案提醒不影响结算通知。</p></div>
      ${loading ? '<small>同步中…</small>' : ""}
      ${error || (!loading && alerts == null) ? `<div>${esc(error || "提醒设置暂不可用")}${historyButton("data-retry","重试")}</div>` : ""}
      ${items.map(n => {
        const source = { follow: "主动关注", plan: "未结方案", both: "主动关注及未结方案" }[n.source];
        const hasMatch = n.mid != null && n.mid >= 0;
        const links = [
          n.read === false ? historyButton("data-one", "标为已读") : "",
          hasMatch && MATCHES[n.mid] ? historyButton(`data-match="${esc(n.mid)}"`, "查看比赛") : "",
          n.version ? reportLink(n.mid, n.version, "查看当时研判") : hasMatch && n.mid > 0 ? historyLink({category:"report", matchId:n.mid}, "赛事档案") : "",
          ...(n.planIds || []).map(betId => historyLink({ category:"review", view:"saved", betId }, "方案 " + betId))
        ].join("");
        return `<article class="nf-item${n.read === false ? " unread" : ""}" data-id="${esc(n.id)}">
          <div class="nf-hd"><span class="tagb">${esc(n.tag)}</span><small>${historyTime(n.at)}${n.read === false ? " · 未读" : n.read === true ? " · 已读" : ""}</small></div>
          <b>${esc(n.title)}</b><p>${esc(n.body)}</p>${source ? `<small>来源 · ${esc(source)}</small>` : ""}
          ${links ? `<div class="wy-row">${links}</div>` : ""}</article>`;
      }).join("") || (loading ? "" : "<p>当前分类暂无消息</p>")}`;
    body.scrollTop = position;
  }
  panel.onchange = async e => {
    const el = e.target;
    if (el.hasAttribute("data-alerts")) {
      el.disabled = true;
      await updateFollows({planAlerts: el.checked});
    } else {
      tag = $("[data-tag]", panel).value;
      read = $("[data-read]", panel).value;
      body.scrollTop = 0;
    }
    if (current()) draw();
  };
  panel.onclick = async e => {
    const b = e.target.closest("button");
    if (!b || !current()) return;
    const pos = body.scrollTop;
    if (b.hasAttribute("data-retry")) return openNotifs(u, tag, read, pos);
    const item = b.closest("article");
    if (b.hasAttribute("data-all") || item?.classList.contains("unread")) {
      if (loading) return toast("消息同步中，请稍后再试");
      loading = true;
      const res = await E.API.readNotifications(item ? {id: Number(item.dataset.id)} : {all:true});
      if (u.id !== E.S.who) return;
      loading = false;
      if (res?.ok) applyNotifications(res);
      else toast(res?.msg || "标记已读失败", "err");
      if (!current()) return;
      draw(pos);
    }
    if (b.dataset.record) return openArchive(Object.fromEntries(new URLSearchParams(b.dataset.record)), () => openNotifs(u, tag, read, pos));
    if (b.dataset.match != null) {
      const m = MATCHES[Number(b.dataset.match)];
      if (!m) return toast("该场已不在当前赛程，请查看赛事档案");
      selectMatch(E.cur(), m);
      location.hash = "#app/" + m.id;
      closeDrawer();
      render();
    }
  };
  draw(top);
  Promise.all([E.API.getNotifications(), syncFollows(u, true)]).then(([res]) => {
    if (!current()) return;
    if (res?.ok) applyNotifications(res);
    else error = res?.msg || "消息同步失败";
    loading = false;
    draw(top || body.scrollTop);
  });
}

function passBonus(p) {
  const amount = { pkg_day: 10, pkg_week: 30, pkg_month: 50, pkg_promo_1: 50 }[p.id] ?? E.S.cfg.dayCost;
  return `本卡余额不足再开一日，且跟随的今日优选全部结算后，累计模拟净额${p.id === "pkg_day" ? "持平或亏损" : "亏损"}，本单限补赠 ${amount} 积分一次`;
}

function packageSection(u, service, unlockDate) {
  const pkgs = offersFor(u).filter(p => packageService(p) === service);
  if (service === "eval") pkgs.unshift(E.singleEvaluation());
  let note = "";
  if (service === "trial") {
    const grant = u.events?.find(([, label]) => label === "注册赠送");
    if (grant) note = `<p class="hint">注册已赠 ${grant[2]} 积分，与体验卡分开入账。</p>`;
    if (E.hasUsedPromo(u)) return note + '<p class="hint">本账号已享用体验卡，可在订单记录查看原单权益。</p>';
    const pending = pendingPackage(u, pkgs[0]?.id || "pkg_promo_1");
    if (pending) return note + `<div class="plan"><b>${esc(pending.packageName || "体验卡")} · ¥${pending.amount}</b>
      <span>原订单 ${esc(pending.id)} · ${esc(orderTerms(pending))}</span>${orderButton(pending)}</div>`;
  }
  if (!pkgs.length) return note + '<p class="hint">当前暂无在售套餐</p>';
  const target = unlockDate && pkgs.some(isPass) && !E.isUnlocked(u, unlockDate) ? unlockDate : "";
  const day = target && serviceDay(u, target);
  const card = p => {
    const details = offerDetails(p);
    const date = isPass(p) && day?.available && passPoints(p) + u.points >= E.S.cfg.dayCost ? target : "";
    const price = Number(p.price).toLocaleString();
    return `<div class="plan" data-pkg-card="${esc(p.id)}">
      <div class="pl-h"><b>${esc(details.title)}</b></div>
      <div class="pl-p"><b>¥${price}</b>${p.originalPrice > p.price ? `<s class="pl-orig">¥${p.originalPrice}</s>` : ""}<small>${esc(details.unit)}</small></div>
      ${offerList(details)}
      <button class="k-btn pri block" data-buy-pkg="${esc(p.id)}" data-date="${date}">${date ? "购买并开启" + E.dayInfo(date).label + "分析" : "选购"} · ¥${price}</button>
    </div>`;
  };
  return note + (day ? `<p class="hint">${E.dayInfo(target).label} · ${day.summary}</p>` : "") +
    pkgs.map(card).join("") + (pkgs.some(isPass) ? `<div class="pl-shield"><b>次卡扣分与补赠</b><span>按支付顺序使用可扣足的次卡，赠送积分单独保留。每张卡分别结算，未跟随、已撤销的方案不计，待结算或待核对时暂不补赠。</span></div>` : "");
}

export function plans(unlockDate = "", service = "strategy") {
  const services = [["trial", "试用"], ["strategy", "策略"], ["data", "数据"], ["eval", "方案评估"]];
  const buildBody = () => {
    const u = E.cur(), c = E.S.cfg;
    const hasCS = Boolean((c.csWechat || "").trim() || (c.csQr || "").trim());
    const orders = E.S.orders.filter(o => o.uid === u.id).sort((a, b) => b.at - a.at);
    const date = unlockDate || u.currentDate;
    const available = Math.floor(u.points / c.dayCost), rest = u.points % c.dayCost;
    const subscription = E.hasDataSub(u)
      ? `<b>${esc(u.subUntil)}</b><small>北京时间零时到期</small>`
      : `<b>${u.subUntil ? "订阅已到期" : "未订阅"}</b>`;
    return `<div class="me">
      <div class="chips plan-services">${services.map(([key, label]) => `<button type="button" class="chip ${key === service ? "on" : ""}" data-plan-service="${key}" aria-pressed="${key === service}">${label}</button>`).join("")}</div>
      <div class="me-c">
        <div><small>当前会员</small><b>${esc(u.tierName || E.LEVELS[u.level] || "免费试用")}</b></div>
        <div><small>${E.hasFullSub(u) ? "策略及数据订阅" : "数据订阅"}</small>${subscription}</div>
        <div><small>可用策略日</small><b>${available} 个竞彩日</b><small>${u.points} 积分 · 每日 ${c.dayCost} 分${rest ? ` · 余 ${rest} 分` : ""} · 长期有效</small></div>
        <div><small>系统方案评估</small><b>${esc(E.evalBalance(u)).replace(" · ", "<br>")}</b></div>
      </div>
      ${date && E.isUnlocked(u, date) ? `<p class="hint">${E.dayInfo(date).label}策略已开启，更新与复盘免费回看。</p>` : ""}
      ${packageSection(u, service, unlockDate)}
      ${hasCS ? `<button type="button" class="k-btn ghost block cs-drawer-btn" data-drawer-cs>联系微信客服（${esc(c.csWechat || "扫码添加")}）</button>` : ""}
      <h4 class="sub">订单记录</h4>
      ${orders.length ? `<div class="olist">${orders.map(o => `<div><span>${esc(o.packageName || o.type)} · ${esc(o.id)}
        <em class="tagb ${o.status === "paid" ? "up" : "warn"}">${({ pending: "待支付", review: "待核实", paid: "已到账", rejected: "已驳回" })[o.status] || "待确认"}</em>
        ${orderTerms(o) ? `<br>${esc(orderTerms(o))}` : ""}
        ${["pending", "review"].includes(o.status) ? orderButton(o) : o.unlockDate ? ` · 申请开启 ${esc(o.unlockDate)}` : ""}</span>
        <small>${beijingTime(o.at, true)} 北京时间</small><b>¥${Number(o.amount).toLocaleString()}</b></div>`).join("")}</div>` : '<p class="hint">暂无订单</p>'}
    </div>`;
  };
  const d = drawer("套餐与权益", buildBody, { kicker: "PACKAGES", width: 560 });
  d.addEventListener("click", async (e) => {
    const tab = e.target.closest("[data-plan-service]");
    if (tab) { service = tab.dataset.planService; d.refresh(); return; }
    if (e.target.closest("[data-drawer-cs]")) { openWechatCS(); return; }
    const b = e.target.closest("[data-buy-pkg], [data-a=order]");
    if (!b) return;
    if (b.dataset.id) await continueOrder(b.dataset.id);
    else await buyPackage(b.dataset.buyPkg, b.dataset.date);
    d.refresh();
  });
  E.refreshPackagesLight().then(changed => { if (changed) d.refresh(); });
}

export function ledger() {
  const buildBody = () => {
    const u = E.cur(), w = E.wallet(u), p = u.profile;
    const rows = u.bets.slice().reverse();
    const cycleLbl = u.level >= 1 ? (p.cycle || "按月管理") : "按周管理（试用期）";
    const targetAmt = Math.round((u.initial * (p.target || 10)) / 100);
    const sim = E.priorityStrategySim(u);
    const priCmpHtml = sim.count ? `<div class="led-pri">
      <div class="lp-hd"><div><b>当前账户周期内跟随的今日优选</b><span class="tagb">已结算 ${sim.count} 单</span></div><small>实线为全部清单，虚线只计今日优选</small></div>
      <div class="lp-grid">
        <div><small>赛前模拟投入</small><b>${E.yuan(sim.stakeTotal)}</b><span>累计回款 ${E.yuan(sim.payoutTotal)}</span></div>
        <div><small>整单结算</small>${Calc.priorityProfit(sim.pl)}<span>盈利 ${sim.wins} · 持平 ${sim.ties} · 亏损 ${sim.losses}</span></div>
      </div>
    </div>` : "";
    return `<div class="led-goal">
      <div><small>建档模拟周期</small><b>${esc(cycleLbl)}</b></div>
      <div><small>周期期望涨幅</small><b class="up">+${p.target || 10}%</b></div>
      <div><small>对应目标盈利</small><b class="up">+${E.yuan(targetAmt)}</b><span>目标净值 ${E.yuan(u.initial + targetAmt)}</span></div>
    </div>
    ${priCmpHtml}
    <div class="sum s4"><div><small>虚拟资金</small><b>${E.yuan(w.net)}</b></div><div><small>收益率</small><b class="${w.ret >= 0 ? "up" : "down"}">${E.pct(w.ret, true)}</b></div><div><small>盈利单</small><b>${w.hits}/${w.done}</b></div><div><small>最大回撤</small><b>${E.pct(w.dd)}</b></div></div>
    <div class="eq big">${equity(E.curve(u), { w: 480, h: 120, compare: sim.count ? sim.curve : null })}</div>
    <h4 class="sub">投注记录</h4>
    <div class="recent">${rows.map((b) => (b.epoch !== u.epoch ? betRow(b).replace('class="br"', 'class="br arch"') : betRow(b))).join("") || `<p class="hint">暂无记录</p>`}</div>
    ${u.snapshots.length ? `<h4 class="sub">账期快照</h4>${u.snapshots.map((s) => `<div class="snap"><b>${s.label}</b><span>本金 ${E.yuan(s.initial)} → ${E.yuan(s.net)}</span><span class="${s.ret >= 0 ? "up" : "down"}">${E.pct(s.ret, true)}</span><span>${s.hits}/${s.bets} 命中</span></div>`).join("")}` : ""}
    <h4 class="sub">积分流水</h4>
    <div class="olist">${u.events.slice().reverse().map(([t, l, d]) => `<div><span>${l}</span><small>${new Date(t).toLocaleString("zh-CN", { hour12: false })}</small><b class="${d > 0 ? "up" : d < 0 ? "down" : ""}">${d > 0 ? "+" : ""}${d || "—"}</b></div>`).join("")}</div>`;
  };
  const d = drawer("虚拟账本", buildBody, { kicker: "LEDGER", width: 560 });
  if (E.S.onboarded) E.refreshMe().then(res => { if (res?.ok) d.refresh(); });
}

function budgetSummary(u, budget) {
  const remaining = budget?.remaining;
  const cap = Number.isFinite(remaining) ? remaining : Math.floor(E.stakeBounds(u).hardCap / 2) * 2;
  return `<div class="pf-kv sm"><div><small>${u.profile.fundType === "fun" ? "月度模拟预算" : "初始模拟本金"}</small><b>${E.yuan(u.initial)}</b></div><div><small>当前可用模拟余额</small><b>${E.yuan(budget?.available ?? E.wallet(u).available)}</b></div><div><small>${Number.isFinite(remaining) ? "优选剩余预算" : "自选单笔上限"}</small><b>${E.yuan(cap)}</b></div></div>`;
}

function profile() {
  const u = E.cur(), p = u.profile;
  const fam = ["毫无影响", "略有波动", "影响日常开支", "严重影响生活"][p.family] || "略有波动";
  const srcMap = { none: "平时不查阅信息", web: "常用信息源网站", app: "信息源 APP" };
  const srcTxt = p.infoSrc ? `${esc(srcMap[p.infoSrc] || p.infoSrc)}${p.infoSrcVal ? `（${esc(p.infoSrcVal)}）` : ""}` : "未设置";
  const fundLbl = FUND_TYPES.find(([k]) => k === p.fundType)?.[1] || "—";
  const freqLbl = FREQS.find(([k]) => k === p.freq)?.[1] || "—";
  const limits = Object.keys(E.RISK).flatMap(risk => {
    const limit = p.riskLimits?.[risk];
    const parts = [];
    if (limit?.maxLossRate != null) parts.push("整单亏损概率不超过 " + E.limitPercent(limit.maxLossRate));
    if (limit?.maxFullLoss != null) parts.push("整单全损概率不超过 " + E.limitPercent(limit.maxFullLoss));
    return parts.length ? [{risk, limit, summary:parts.join("，")}] : [];
  });
  const budget = E.todayPriorityStrategy(u).decision?.budget;
  const body = `<div class="prof">
    <div class="pf-top"><div class="pf-ring r-${p.risk}"><b>${esc(E.riskLabel(p.risk))}</b><small>风控档位</small></div>
    ${budgetSummary(u, budget)}</div>
    <table class="kt"><tbody>
      <tr><td>预算类型 / 模拟频率</td><td>${fundLbl} · ${freqLbl}</td></tr>
      <tr><td>待结占用 / 回撤保护</td><td>${E.yuan(budget?.held ?? E.wallet(u).held)} · ${p.drawdown}%</td></tr>
      <tr><td>${p.preference ? "选择的偏好" : "旧问卷得分"}</td><td>${p.preference ? esc(E.riskLabel(p.preference)) : p.score}</td></tr>
      <tr><td>期望收益目标</td><td>${p.target}%</td></tr><tr><td>亏损对家庭生活的影响</td><td>${fam}</td></tr>
      ${p.playPref || p.leagues ? `<tr><td>策略 / 赛事（仅展示）</td><td>${esc(p.playPref || "—")} · ${esc(p.leagues || "—")}</td></tr>` : ""}
      <tr><td>日常偏好信息源</td><td>${srcTxt}</td></tr>
    </tbody></table>
    ${p.sensitive ? '<p class="hint warn">生活开支受影响，已启用守护模式，按保守档限制投入并屏蔽营销打扰。</p>' : ""}
    ${p.chaseRisk ? '<p class="hint warn">存在追损、超预算或冲动补单倾向，单次投入受限，最高采用稳健档。</p>' : ""}
    <p class="hint">本场优选只比较当前比赛，今日优选比较当日在售场次。两者都按${esc(E.riskLabel(p.risk))}档和可用预算筛选。</p>
    ${limits.map(({risk, summary}) => `<div class="ticket-cases">
      <b>${E.riskLabel(risk)}档 · 旧限制${risk === p.risk ? "（当前生效）" : "（选择该档时生效）"}</b>
      <p class="hint">${summary}。</p>
      <button type="button" class="k-btn ghost block" data-restore-risk="${risk}">恢复该档默认规则</button>
    </div>`).join("")}
    <button class="k-btn ghost block" data-redo>重新测评</button></div>`;
  const d = drawer("个人风控档案", body, { kicker: "RISK PROFILE", width: 480 });
  for (const {risk, limit, summary} of limits) {
    const button = d.querySelector(`[data-restore-risk="${risk}"]`);
    button.onclick = async () => {
      const {v} = await modal({
        title: `恢复${E.riskLabel(risk)}档默认规则？`,
        body: `<p>将取消你此前为${E.riskLabel(risk)}档设置的限制。${summary}。</p>
          <p>原先被排除的方案可能重新入选。其他档位、金额上限和回撤保护保持不变。</p>`,
        actions: [{v:"__close",label:"取消",cls:"ghost"}, {v:"restore",label:"确认取消旧限制",cls:"pri"}],
      });
      if (v !== "restore" || E.cur()?.id !== u.id || !d.isConnected) return;
      button.disabled = true;
      const result = await E.restoreRiskLimit(u, risk, limit);
      button.disabled = false;
      if (E.cur()?.id !== u.id) return;
      if (!result?.ok) return toast(result?.msg || "恢复失败","err");
      if (d.isConnected) closeDrawer();
      render();
      toast(`已恢复${E.riskLabel(risk)}档默认规则`);
    };
  }
  d.querySelector("[data-redo]").onclick = () => { closeDrawer(); onboarding(false, u); };
}

function who() {
  const u = E.cur();
  const demos = E.S.allowDemoUsers ? (E.S.demoUsers.length ? E.S.demoUsers : []) : [];
  const body = `<div class="who">
    <div class="wu on"><i>${esc(u.name[0])}</i><div><b>${esc(u.name)}（当前登录）</b><small>${E.LEVELS[u.level]} · ${E.yuan(E.wallet(u).net)} · ${u.points} 积分</small></div></div>
    ${demos.filter((x) => x.id !== u.id).map((x) => { const w = E.wallet(x); return `<button class="wu" data-u="${x.id}"><i>${esc(x.name[0])}</i><div><b>${esc(x.name)}</b><small>演示账户 · ${E.LEVELS[x.level]} · ${E.yuan(w.net)}</small></div></button>`; }).join("")}
    <button class="wu add" data-new><i>+</i><div><b>注册新账户 / 手机登录</b><small>短信验证码登录或新用户建档</small></div></button></div>
    <div class="who-l"><a href="#admin">管理后台 →</a><a href="#home">官网首页 →</a><button data-logout>退出当前账户</button></div>`;
  const d = drawer("账户与会话", body, { kicker: "ACCOUNTS", width: 400 });
  d.addEventListener("click", async (e) => {
    const b = e.target.closest("[data-u]");
    if (b) {
      const res = await E.switchUser(b.dataset.u);
      if (res?.ok) { closeDrawer(); startSessionView(); flush(); }
    }
    if (e.target.closest("[data-new]")) { closeDrawer(); openLogin(); }
    if (e.target.closest("[data-logout]")) { if (!await E.logout()) { toast("退出失败，请检查网络并重试","err"); return; } Calc.reset(); closeDrawer(); toast("已退出登录"); location.hash = "#home"; }
    if (e.target.closest("a")) closeDrawer();
  });
}

// ---------------- onboarding ----------------
const FAMILY_IMPACT = ["毫无影响", "略有波动", "影响日常开支", "严重影响生活"];
const PREFERENCES = [
  ["保守", "减少明显亏损，留意一次失手会抵掉几次盈利"],
  ["稳健", "兼顾盈利机会、实际能赚多少和可能的损失"],
  ["激进", "接受更大起伏，关注较高回报在什么情况下能兑现"],
];
const QS = [
  ["连续几次净亏后，你通常会怎么做？", ["暂停并复盘", "按计划，不追加", "加大投入追回损失"]],
  ["今天的预算已经用完，又有想看的比赛，你会？", ["只看分析", "等下个周期", "临时追加预算"]],
  ["比赛在最后时刻反转，方案落空，你会？", ["先冷静复盘", "按原计划继续", "立刻补一单"]],
];
const CYCLES = [["周", "按周管理"], ["月", "按月管理"], ["阶段", "长期复利"]];
const FUND_TYPES = [["fun", "月度模拟预算"], ["bankroll", "长期模拟本金"]];
const FREQS = [["low", "每月 4–8 次"], ["mid", "每周 3–4 次"], ["high", "几乎每天"]];
const PLAY_PREFS = ["单关稳健", "2串1组合", "防冷对冲", "高赔博弈"];
const LEAGUE_PREFS = ["五大联赛", "欧冠欧联", "日职韩职澳超", "竞彩全赛事"];
const INFO_SRCS = [["none", "平时不查阅信息"], ["web", "常用信息源网站"], ["app", "信息源 APP"]];
function onboarding(first, editing, prefillPhone = "") {
  const isMember = !!(editing && editing.level >= 1);
  const budgetLocked = !!editing && E.epochBets(editing).length > 0;
  const base = editing ? editing.profile : null;
  const option = (value) => Number.isInteger(value) && value >= 0 && value < 4 ? value : null;
  const behavior = QS.map(([, choices], i) => {
    const answer = base?.behavior?.[i];
    return choices[answer] ? answer : null;
  });
  let verifiedFromLogin = !!prefillPhone;
  const defDD = E.S.cfg?.defaultDrawdown || 12;
  const defBudgetHint = E.S.cfg?.defaultVirtualBudget || 10000;
  const st = {
    step: 0, revealed: false, isMember,
    name: editing ? editing.name : "",
    phone: editing ? editing.phone : prefillPhone,
    smsCode: "",
    agree: !!editing,
    budget: budgetLocked ? editing.initial : (base ? base.budget : null),
    fundType: base ? E.scoreProfile(base).fundType : "fun",
    freq: FREQS.some(([k]) => k === base?.freq) ? base.freq : "mid",
    target: base ? base.target : null,
    drawdown: base && base.drawdown > 0 ? base.drawdown : defDD,
    family: option(base?.family),
    cycle: isMember ? (CYCLES.some(([, v]) => v === base.cycle) ? base.cycle : "按月管理") : "按周管理",
    playPref: PLAY_PREFS.includes(base?.playPref) ? base.playPref : "",
    leagues: base ? (LEAGUE_PREFS.includes(base.leagues) ? base.leagues : "") : "",
    infoSrc: INFO_SRCS.some(([k]) => k === base?.infoSrc) ? base.infoSrc : "",
    infoSrcVal: base ? (base.infoSrcVal || "") : "",
    infoSrcNote: base ? (base.infoSrcNote || "") : "",
    preference: base?.preference || "",
    behavior,
  };
  const cycleUnit = () => (st.isMember ? (CYCLES.find((c) => c[1] === st.cycle)?.[0] || "月") : "周");
  const profileInput = () => ({
    budget: st.budget, fundType: st.fundType, freq: st.freq, target: st.target, drawdown: st.drawdown,
    family: st.family, preference: st.preference, behavior: st.behavior, cycle: st.cycle, playPref: st.playPref, leagues: st.leagues,
    infoSrc: st.infoSrc, infoSrcVal: st.infoSrcVal, infoSrcNote: st.infoSrcNote,
  });
  const total = QS.length + 2;
  const steps = ["账户与虚拟钱包", `风控测评（${total} 题）`];
  const banner = `<div class="ob-banner">测评区分个人偏好、亏损承受能力和加码行为。追损、突破预算或冲动补单不会提高风险档位或模拟上限。</div>`;
  const view = () => `${banner}<div class="ob-steps">${steps.map((s, i) => `<span class="${i === st.step ? "on" : i < st.step ? "ok" : ""}"><i>${i < st.step ? "✓" : i + 1}</i>${s}</span>`).join("")}</div>
    <div class="ob-2"><div class="ob-form">${st.step === 0 ? stepFunds() : stepQuiz()}</div><div class="ob-prev" id="ob-prev">${preview()}</div></div>`;
  const stepFunds = () => {
    const cu = cycleUnit();
    return `<div class="ob-g">
      ${editing ? "" : `<label class="fld" data-fld="name"><span>称呼<i class="req">*</i></span><input id="ob-name" maxlength="40" placeholder="如：王先生" value="${esc(st.name)}"></label>
      <label class="fld" data-fld="phone"><span>手机号<i class="req">*</i></span><div class="ph-in"><span>+86</span><input id="ob-phone" inputmode="numeric" maxlength="11" placeholder="11 位手机号" value="${esc(st.phone)}" ${verifiedFromLogin ? "readonly" : ""}></div></label>
      ${verifiedFromLogin ? `<div class="fld wide"><div class="sms-verified">✓ 手机号已验证，请在 10 分钟内完成建档</div></div>` : `<label class="fld wide" data-fld="code"><span>短信验证码<i class="req">*</i></span><div class="sms-in"><input id="ob-code" inputmode="numeric" maxlength="6" placeholder="请输入 6 位短信验证码" value="${esc(st.smsCode)}"><button type="button" class="k-btn ghost sms-btn" id="ob-send">获取验证码</button></div></label>`}`}
      <div class="fld wide" data-fld="budget">
        ${budgetLocked ? `<span>本周期初始虚拟预算 · ${E.yuan(st.budget)}</span><small>当前账户周期已有模拟记录，初始预算已锁定。</small>` : `
        <div class="fld-hd"><span>初始虚拟投资预算<i class="req">*</i></span><div class="num-unit"><input id="ob-budget" type="number" min="100" max="100000000" step="100" placeholder="参考 ¥${defBudgetHint.toLocaleString()}" value="${st.budget ?? ""}" aria-label="初始虚拟投资预算"><em>元</em></div></div>
        <div class="chips">${[1000, 3000, 5000, 10000, 50000, 100000].map((v) => `<button type="button" class="chip ${st.budget === v ? "on" : ""}" data-ob="budget" data-val="${v}">${v >= 10000 ? v / 10000 + "万" : v.toLocaleString()}</button>`).join("")}</div>
        <input id="ob-budget-r" class="${st.budget == null ? "unset" : ""}" type="range" min="1000" max="500000" step="1000" value="${st.budget == null ? Math.min(500000, Math.max(1000, defBudgetHint)) : Math.min(500000, Math.max(1000, st.budget))}">
        <div class="rg-l"><small>¥1,000</small><small>¥500,000</small></div>`}
      </div>
      <div class="fld wide" data-fld="fundType">
        <span>这笔预算按什么周期使用？<i class="req">*</i></span>
        <div class="chips">${FUND_TYPES.map(([k, l]) => `<button type="button" class="chip ${st.fundType === k ? "on" : ""}" data-ob="fundType" data-val="${k}">${l}</button>`).join("")}</div>
      </div>
      <div class="fld wide" data-fld="freq">
        <span>计划多久做一次模拟？<i class="req">*</i></span>
        <div class="chips">${FREQS.map(([k, l]) => `<button type="button" class="chip ${st.freq === k ? "on" : ""}" data-ob="freq" data-val="${k}">${l}</button>`).join("")}</div>
        <p class="fld-tip">系统按预算类型、模拟频率和风险档位计算单次参考金额。未结算的方案占用可用余额。</p>
      </div>
      ${st.isMember ? `<div class="fld wide" data-fld="cycle"><span>模拟考核周期<i class="req">*</i></span><div class="chips">${CYCLES.map(([, l]) => `<button type="button" class="chip ${st.cycle === l ? "on" : ""}" data-ob="cycle" data-val="${l}">${l}</button>`).join("")}</div></div>` : ""}
      <div class="fld wide" data-fld="target">
        <div class="fld-hd"><span id="ob-target-lbl">期望${cu}收益率<i class="req">*</i></span><div class="num-unit"><input id="ob-target-n" type="number" min="1" max="50" step="1" placeholder="1-50" value="${st.target ?? ""}" aria-label="期望收益率"><em>%</em></div></div>
        <div class="chips">${[5, 8, 10, 15, 20].map((v) => `<button type="button" class="chip ${st.target === v ? "on" : ""}" data-ob="target" data-val="${v}">${v}%</button>`).join("")}</div>
        <input id="ob-target" class="${st.target == null ? "unset" : ""}" type="range" min="1" max="50" value="${st.target ?? 10}">
        <div class="rg-l"><small>1%</small><small>50%</small></div>
        <p class="fld-tip">收益目标用于复盘对照，不提高风险档位。</p>
      </div>
      <div class="fld wide" data-fld="infoSrc">
        <span>日常偏好信息源参考<i class="req">*</i></span>
        <div class="chips">${INFO_SRCS.map(([k, l]) => `<button type="button" class="chip ${st.infoSrc === k ? "on" : ""}" data-ob="infoSrc" data-val="${k}">${l}</button>`).join("")}</div>
        ${st.infoSrc === "web" ? `<input id="ob-src-val" maxlength="512" class="mt6" placeholder="必填：请输入常用信息源网站网址，如 https://www.sporttery.cn" value="${esc(st.infoSrcVal)}">` : st.infoSrc === "app" ? `<input id="ob-src-val" maxlength="512" class="mt6" placeholder="必填：请输入常用信息源 APP 名称，如 雷速体育、懂球帝" value="${esc(st.infoSrcVal)}">` : ""}
        <input id="ob-src-note" maxlength="512" class="mt6" placeholder="选填：其他日常看盘习惯、关注博主或补充说明" value="${esc(st.infoSrcNote)}">
      </div>
      <div class="fld wide" data-fld="playPref"><span>策略偏好（选填，仅展示）</span><div class="chips">${PLAY_PREFS.map((c) => `<button type="button" class="chip ${st.playPref === c ? "on" : ""}" data-ob="playPref" data-val="${c}">${c}</button>`).join("")}</div></div>
      <div class="fld wide" data-fld="leagues"><span>关注赛事（选填，仅展示）</span><div class="chips">${LEAGUE_PREFS.map((c) => `<button type="button" class="chip ${st.leagues === c ? "on" : ""}" data-ob="leagues" data-val="${c}">${c}</button>`).join("")}</div></div>
      ${editing ? "" : `<div class="fld wide" data-fld="agree"><div class="chk agree"><input type="checkbox" id="ob-agree" ${st.agree ? "checked" : ""}><span class="chk-txt"><label for="ob-agree">我已阅读并同意</label> <a href="#" data-legal="terms" data-agree-for="ob-agree">《用户服务协议》</a>、<a href="#" data-legal="privacy" data-agree-for="ob-agree">《隐私保护政策》</a> 与 <a href="#" data-legal="sandbox" data-agree-for="ob-agree">《虚拟沙盘模拟演练说明》</a><i class="req">*</i></span></div></div>`}</div>`;
  };
  const stepQuiz = () => `<div class="ob-q">
      <div class="q-blk" data-q="0"><p class="q">1. 如果模拟资金对应的真实金额亏损，对家庭生活的影响是？<i class="req">*</i></p><div class="qo">${FAMILY_IMPACT.map((o, i) => `<button type="button" class="${st.family === i ? "on" : ""}" data-ob="family" data-val="${i}">${o}</button>`).join("")}</div></div>
      <div class="q-blk" data-q="1">
        <p class="q">2. 比较同样投入的方案，你希望优先考虑什么？<i class="req">*</i></p>
        <div class="qo" style="grid-template-columns:minmax(0,1fr)">
          ${PREFERENCES.map(([risk, text]) => `<button type="button" class="${st.preference === risk ? "on" : ""}" data-ob="preference" data-val="${risk}">${E.riskLabel(risk)} · ${text}</button>`).join("")}
        </div>
        <p class="fld-tip">选择决定偏好档位。生活开支和行为风险可能调低实际档位，预算与回撤仍限制金额。</p>
      </div>
      ${QS.map(([q, os], k) => `<div class="q-blk" data-q="${k + 2}"><p class="q">${k + 3}. ${q}<i class="req">*</i></p><div class="qo" style="grid-template-columns:repeat(3,minmax(0,1fr))">${os.map((o, i) => `<button type="button" class="${st.behavior[k] === i ? "on" : ""}" data-ob="behavior" data-k="${k}" data-val="${i}">${o}</button>`).join("")}</div></div>`).join("")}</div>`;
  const preview = () => {
    if (!st.revealed) {
      const okAcct = editing || (!!st.name && /^1[3-9]\d{9}$/.test(st.phone) && (verifiedFromLogin || /^\d{6}$/.test(st.smsCode)) && st.agree);
      const okWallet = st.budget != null && st.budget >= 100 && st.budget <= 1e8 && st.target != null && st.target >= 1 && st.target <= 50;
      const okSrc = !!st.infoSrc && (st.infoSrc === "none" || !!st.infoSrcVal.trim());
      const ansCount = (st.family !== null ? 1 : 0) + Number(!!st.preference) + st.behavior.filter((x) => x !== null).length;
      const okQuiz = ansCount === total;
      const cu = cycleUnit();
      const items = [
        [okAcct, editing ? "账户身份已确认" : "账户信息、短信验证与协议"],
        [okWallet, okWallet ? `虚拟钱包（${E.yuan(st.budget)} · ${cu}目标 ${st.target}%）` : "虚拟预算与期望收益率（待填写）"],
        [okSrc, okSrc ? "信息源已填写" : "信息源（待填写）"],
        [okQuiz, `风控测评（已答 ${ansCount} / ${total}）`],
      ];
      const doneN = items.filter((x) => x[0]).length;
      const pct = Math.round((doneN / items.length) * 100);
      const step1Ready = okAcct && okWallet && okSrc;
      const tipText = st.step === 0
        ? (step1Ready ? "✓ 第一步信息已填全，请点击右下角「下一步」完成风控测评。" : "请补齐左侧标 * 的必填项，全部勾选并填写完成后点击「下一步」。")
        : (okQuiz ? "✓ 全部测评已完成，请点击右下角「生成用户画像」。" : `还需完成 ${total - ansCount} 道风控测评题即可生成专属画像。`);
      return `<small class="k-kick">USER PROFILE</small><h4>用户画像</h4>
        <div class="op-top"><div class="pf-ring r-lock"><b>待生成</b><small>保守 / 稳健 / 进取</small></div>
        <div class="gift"><small>${editing ? "录入进度" : "建档完成即赠"}</small><b>${editing ? pct + "%" : E.S.cfg.trialPoints}<em>${editing ? "" : " 积分"}</em></b></div></div>
        <div class="ob-prog"><div class="ob-pbar"><i style="width:${pct}%"></i></div><small>建档完成度 ${doneN} / ${items.length}</small></div>
        <ul class="ob-chk">${items.map(([ok, lbl]) => `<li class="${ok ? "ok" : ""}"><i>${ok ? "✓" : "•"}</i><span>${lbl}</span></li>`).join("")}</ul>
        <p class="ob-lock-tip ${step1Ready && st.step === 0 ? "ready" : ""}">${tipText}</p>`;
    }
    const cap = base?.cap < E.RISK[base?.risk]?.cap ? base.cap : 0;
    const p = E.scoreProfile({...profileInput(), cap});
    const simUser = { ...editing, initial: st.budget, profile: p };
    const say = { 保守: "优先考虑亏损概率和可能损失的金额。", 稳健: "兼顾整单净盈利概率和盈亏金额。", 激进: "在可承受的损失范围内，比较盈利幅度及出现概率。" }[p.risk];
    const choice = i => QS[i][1][p.behavior[i]];
    return `<small class="k-kick">USER PROFILE</small><h4>用户画像</h4>
      <div class="op-top"><div class="pf-ring r-${p.risk}"><b>${esc(E.riskLabel(p.risk))}</b><small>${p.sensitive ? "守护模式" : "风控档位"}</small></div>
      <div class="gift"><small>${editing ? "当前积分" : "注册赠额"}</small><b>${editing ? editing.points : E.S.cfg.trialPoints}<em> 积分</em></b></div></div>
      <p class="ai-say"><b>画像评估</b>${say}${p.sensitive ? " 家庭支出受影响，按保守档限制投入。" : ""}${p.chaseRisk ? " 存在追损、超预算或冲动补单倾向，已限制单次投入。" : ""}</p>
      ${budgetSummary(simUser)}
      <div class="ob-insight">
        <div><small>个人偏好</small><span>${E.riskLabel(p.preference)} · ${PREFERENCES.find(([r]) => r === p.preference)[1]}</span></div>
        <div><small>亏损承受能力</small><span>家庭影响：${FAMILY_IMPACT[p.family]} · 回撤设置 ${p.drawdown}%</span></div>
        <div><small>行为选择</small><span>连续净亏后${choice(0)} · 用完预算后${choice(1)} · 遇到反转后${choice(2)}</span></div>
        <div><small>模拟计划</small><span>${FUND_TYPES.find(([k]) => k === p.fundType)[1]} · ${p.cycle}</span></div>
      </div>`;
  };
  const acts = () => [
    ...(st.step > 0 ? [{ v: "back", label: "上一步", cls: "ghost" }] : first && !editing && E.S.allowDemoUsers ? [{ v: "demo", label: "使用演示账户", cls: "ghost" }] : []),
    { v: "next", label: st.step < 1 ? "下一步" : !st.revealed ? "生成用户画像" : editing ? "保存档案" : "确认进入分析台", cls: "pri" },
  ];
  const open = () => {
    modal({ kicker: editing ? "USER PROFILE" : "WELCOME", title: editing ? "重新测评" : "建立个人风控档案", body: view(), actions: acts(), wide: true, dismiss: !first, cls: "ob", onAction: (v) => { handle({ v }); return true; } });
    syncSmsButtons();
  };
  const read = () => {
    const v = (id) => $("#" + id)?.value;
    if (st.step === 0) {
      if (!editing) {
        if ($("#ob-name")) st.name = v("ob-name")?.trim() || "";
        if ($("#ob-phone")) st.phone = v("ob-phone")?.trim() || "";
        if (!verifiedFromLogin && $("#ob-code")) st.smsCode = v("ob-code")?.trim() || "";
        const ag = $("#ob-agree"); if (ag) st.agree = ag.checked;
      }
      if ($("#ob-budget")) {
        const bv = v("ob-budget")?.trim();
        st.budget = bv === "" || bv == null ? null : Number(bv);
      }
      if ($("#ob-target-n")) {
        const tv = v("ob-target-n")?.trim();
        st.target = tv === "" || tv == null ? null : Number(tv);
      }
      st.drawdown = st.drawdown > 0 ? st.drawdown : defDD;
      if ($("#ob-src-val")) st.infoSrcVal = v("ob-src-val")?.trim() || "";
      if ($("#ob-src-note")) st.infoSrcNote = v("ob-src-note")?.trim() || "";
    }
  };
  const fail = (selStr, msg) => {
    $$(".k-dlg.ob .ob-miss").forEach((el) => el.classList.remove("ob-miss"));
    const el = $(selStr);
    if (el) {
      el.classList.remove("shake"); void el.offsetWidth;
      el.classList.add("ob-miss", "shake");
      el.scrollIntoView({ behavior: "smooth", block: "center" });
    }
    toast(msg, "err");
  };
  const handle = async (r) => {
    if (r.v === "__close" || st.saving) return;
    read();
    if (r.v === "demo") { closeModal(); await E.switchUser(E.S.demoUsers[0]?.id || ""); render(); flush(); return; }
    if (r.v === "back") { st.step--; st.revealed = false; open(); return; }
    if (r.v === "next") {
      if (st.step === 0) {
        if (!editing && !st.name) { fail('[data-fld="name"]', "请填写您的称呼"); return; }
        if (!editing && !/^1[3-9]\d{9}$/.test(st.phone)) { fail('[data-fld="phone"]', "请填写正确的 11 位手机号"); return; }
        if (!editing && !verifiedFromLogin) {
          if (!/^\d{6}$/.test(st.smsCode)) { fail('[data-fld="code"]', "请先获取并填写 6 位短信验证码"); return; }
        }
        if (st.budget == null || !Number.isFinite(st.budget) || st.budget < 100 || st.budget > 1e8) { fail('[data-fld="budget"]', "请填写初始虚拟投资预算（100 元至 1 亿元）"); return; }
        if (st.target == null || !Number.isFinite(st.target) || st.target < 1 || st.target > 50) { fail('[data-fld="target"]', `请填写期望${cycleUnit()}收益率（1%–50%）`); return; }
        if (!st.infoSrc) { fail('[data-fld="infoSrc"]', "请选择日常偏好信息源参考"); return; }
        if (st.infoSrc === "web" && !st.infoSrcVal) { fail('[data-fld="infoSrc"]', "请填写常用信息源网站网址"); return; }
        if (st.infoSrc === "app" && !st.infoSrcVal) { fail('[data-fld="infoSrc"]', "请填写常用信息源 APP 名称"); return; }
        if (!editing && !st.agree) { fail('[data-fld="agree"]', "请先阅读并勾选同意用户协议与沙盘说明"); return; }
        st.step++; open(); return;
      }
      if (st.family === null) { fail('[data-q="0"]', "请先回答第 1 题测评"); return; }
      if (!st.preference) { fail('[data-q="1"]', "请先选择希望优先考虑的盈亏形态"); return; }
      const missQ = st.behavior.findIndex((x) => x === null);
      if (missQ >= 0) { fail(`[data-q="${missQ + 2}"]`, `请先回答第 ${missQ + 3} 题测评`); return; }
      if (!st.revealed) {
        const prev = $("#ob-prev");
        const btns = $$(".k-dlg.ob .k-acts button");
        btns.forEach((b) => (b.disabled = true));
        if (prev) await miniThink(prev, ["核对虚拟预算和可用余额", "核对个人偏好、家庭影响与行为风险", "计算风险档位和单次模拟上限"], 340);
        if (OB.st !== st) return;
        st.revealed = true;
        const current = $("#ob-prev");
        if (current) current.innerHTML = preview();
        btns.forEach((b) => (b.disabled = false));
        const nextBtn = $('.k-dlg.ob .k-acts [data-v="next"]');
        if (nextBtn) nextBtn.textContent = editing ? "保存档案" : "确认进入分析台";
        current?.scrollIntoView({ block: "nearest" });
        return;
      }
      const prof = profileInput();
      st.saving = true;
      const res = editing ? await E.updateProfile(editing, prof) : await E.addUser(st.name, st.phone, prof, st.smsCode, verifiedFromLogin);
      st.saving = false;
      if (editing) {
        const wasRe = !!editing.pendingReonboard;
        if (!res?.ok) { toast(res?.msg || "保存失败", "err"); return; }
        closeModal();
        toast(wasRe ? "个人风控档案重新校准完成" : "风控档案已更新");
        if (wasRe) setTimeout(flush, 250);
      } else {
        if (!res?.ok) {
          if (res?.status === 400) {
            verifiedFromLogin = false;
            st.smsCode = "";
            st.step = 0;
            st.revealed = false;
            open();
          }
          toast(res?.msg || "注册失败，请检查手机号与验证码", "err");
          return;
        }
        closeModal();
        startSessionView();
        toast(`注册成功 · 已赠送 ${res.user.points} 积分`);
      }
      render();
    }
  };
  open();
  OB = { st, view, read, preview };
}
let OB = null;
document.addEventListener("click", (e) => {
  const b = e.target.closest("[data-ob]");
  if (!b || !OB || OB.st.saving || !$(".k-dlg.ob")) return;
  const { st, view, read } = OB;
  read();
  const val = b.dataset.val ?? b.dataset.v;
  if (b.dataset.ob === "budget") st.budget = Number(val);
  if (b.dataset.ob === "fundType") st.fundType = val;
  if (b.dataset.ob === "freq") st.freq = val;
  if (b.dataset.ob === "target") st.target = Number(val);
  if (b.dataset.ob === "family") st.family = Number(val);
  if (b.dataset.ob === "cycle") st.cycle = val;
  if (b.dataset.ob === "playPref") st.playPref = val;
  if (b.dataset.ob === "leagues") st.leagues = val;
  if (b.dataset.ob === "infoSrc") { st.infoSrc = val; if (st.infoSrc === "none") st.infoSrcVal = ""; }
  if (b.dataset.ob === "preference") st.preference = val;
  if (b.dataset.ob === "behavior") st.behavior[Number(b.dataset.k)] = Number(val);
  const sc = $(".k-dlg.ob .ob-form")?.scrollTop || 0;
  $(".k-dlg.ob .k-body").innerHTML = view();
  syncSmsButtons();
  const f = $(".k-dlg.ob .ob-form"); if (f) f.scrollTop = sc;
});
function onObFieldChange(e) {
  if (!OB || !$(".k-dlg.ob")) return;
  const { st } = OB, id = e.target.id;
  if (id === "ob-budget") {
    const raw = e.target.value.trim();
    st.budget = raw === "" ? null : Number(raw);
    const r = $("#ob-budget-r");
    if (r) { r.classList.toggle("unset", st.budget == null); if (st.budget != null) r.value = Math.min(500000, Math.max(1000, st.budget)); }
    $$('.k-dlg.ob [data-ob="budget"]').forEach((c) => c.classList.toggle("on", Number(c.dataset.val) === st.budget));
  } else if (id === "ob-budget-r") {
    st.budget = Number(e.target.value);
    e.target.classList.remove("unset");
    const n = $("#ob-budget"); if (n) n.value = st.budget;
    $$('.k-dlg.ob [data-ob="budget"]').forEach((c) => c.classList.toggle("on", Number(c.dataset.val) === st.budget));
  } else if (id === "ob-target") {
    st.target = Number(e.target.value);
    e.target.classList.remove("unset");
    const n = $("#ob-target-n"); if (n) n.value = st.target;
    $$('.k-dlg.ob [data-ob="target"]').forEach((c) => c.classList.toggle("on", Number(c.dataset.val) === st.target));
  } else if (id === "ob-target-n") {
    const raw = e.target.value.trim();
    st.target = raw === "" ? null : Number(raw);
    const r = $("#ob-target");
    if (r) { r.classList.toggle("unset", st.target == null); if (st.target != null) r.value = st.target; }
    $$('.k-dlg.ob [data-ob="target"]').forEach((c) => c.classList.toggle("on", Number(c.dataset.val) === st.target));
  } else if (["ob-name", "ob-phone", "ob-code", "ob-src-val", "ob-src-note", "ob-agree"].includes(id)) {
    OB.read();
  } else return;
  e.target.closest?.(".ob-miss")?.classList.remove("ob-miss");
  const pv = $("#ob-prev");
  if (pv) pv.innerHTML = OB.preview();
}
document.addEventListener("input", onObFieldChange);
document.addEventListener("change", onObFieldChange);

// ---------------- official SP pre-sale trend board (走势图) ----------------
async function trendsModal(u) {
  const active = MATCHES.filter(m => m && E.sellable(u, m, "spf"));
  const rows = active.map((m) => {
    const ix = indexData(m, "spf");
    const mv = ix.moves.hDiff;
    const spOpen = ix.openSp[0], spLatest = ix.latest[0];
    const mvPct = (mv / Math.max(1.01, spOpen)) * 100;
    const homeP = ix.timeline.at(-1).prob[0];
    const hot = !ix.hasTrend ? '<span class="tagb dim">待采集</span>' : mv < -0.04 ? `<span class="tagb up">奖金下调</span>` : mv > 0.04 ? `<span class="tagb down">奖金上调</span>` : `<span class="tagb dim">奖金平稳</span>`;
    return `<tr class="tr-row" data-v="m:${m.id}">
      <td><b>${m.no}</b><small>${m.league}</small></td>
      <td><b>${team(m.home)}</b> <em>vs</em> <b>${team(m.away)}</b><small>赛前预售 · ${m.ko}</small></td>
      <td>${spOpen.toFixed(2)} → <b class="${mv <= 0 ? "up" : "down"}">${spLatest.toFixed(2)}</b><small>${mv > 0 ? "+" : ""}${mvPct.toFixed(1)}%</small></td>
      <td class="tr-sp">${spark(ix.path, mv <= 0 ? C.up : C.away, 86, 26)}</td>
      <td><span>${probability(homeP)}</span><small>${ix.moves.trendLabel}</small></td>
      <td>${hot}</td>
    </tr>`;
  }).join("");
  const r = await modal({
    kicker: "OFFICIAL SP MONITOR",
    title: "竞彩官方固定奖金（SP）赛前走势一览",
    cls: "trends",
    body: `<p class="hint">对照首次与最近采集的主胜 SP，查看最新胜平负报价经幂法去水后的主胜概率。点击任意场次直达研判。</p>
      <div class="tw"><table class="trt"><thead><tr><th>编号</th><th>对阵</th><th>主胜 SP 变动</th><th>赛前走势</th><th>主胜隐含概率</th><th>预售变动</th></tr></thead><tbody>${rows}</tbody></table></div>`,
    actions: [{ v: "__close", label: "关闭", cls: "ghost" }],
  });
  if (r.v?.startsWith("m:")) {
    selectMatch(u, MATCHES[Number(r.v.slice(2))]);
    rtab = "idx";
    location.hash = "#app/" + sel;
    render();
  }
}


// ---------------- instant floating hover tooltip ([data-tip]) ----------------
(() => {
  let tip = null, cur = null;
  const ensure = () => {
    if (!tip) { tip = document.createElement("div"); tip.id = "pl-tip"; tip.className = "pl-tip"; document.body.append(tip); }
    return tip;
  };
  const hide = () => { cur = null; tip?.classList.remove("on"); };
  document.addEventListener("pointerover", (e) => {
    const el = e.target.closest?.("[data-tip]");
    if (!el || !el.dataset.tip) { if (cur) hide(); return; }
    if (cur === el) return;
    cur = el;
    const t = ensure();
    t.textContent = el.dataset.tip;
    t.classList.add("on");
    const r = el.getBoundingClientRect(), tw = t.offsetWidth, th = t.offsetHeight;
    let x = r.left + r.width / 2 - tw / 2;
    x = Math.max(10, Math.min(window.innerWidth - tw - 10, x));
    let y = r.top - th - 8;
    if (y < 8) y = r.bottom + 8;
    t.style.transform = `translate3d(${Math.round(x)}px,${Math.round(y)}px,0)`;
  });
  document.addEventListener("pointerout", (e) => {
    if (!cur) return;
    const to = e.relatedTarget?.closest?.("[data-tip]");
    if (to !== cur) hide();
  });
  window.addEventListener("scroll", hide, true);
})();
