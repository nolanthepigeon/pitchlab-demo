// Operations console (#admin): independent admin auth + real SQLite-backed dashboard, CRM, users,
// dynamic packages CRUD, system config (brand / WeChat CS / sizing / AI LLM hot-config), orders & matches.
import * as E from "./engine.js?v=20261217a";
import { MATCHES, DAYS, PLAYS, team, API } from "./engine.js?v=20261217a";
import { flag } from "./data.js?v=20261217a";
import { equity } from "./charts.js?v=20261217a";
import { $, esc, money, toast, drawer, modal, closeModal } from "./ui.js?v=20261217a";

const NAV = [
  ["dash", "数据看板", "M3 13h4v4H3zM8 8h4v9H8zM13 4h4v13h-4z"],
  ["experiments", "模型实验", "M7 2h6M8 2v6l-5 8q-1 2 2 2h10q3 0 2-2l-5-8V2M6 12h8"],
  ["crm", "客户管理", "M7 8a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM1 17c0-3 3-5 6-5s6 2 6 5M14 4a3 3 0 0 1 0 6M15 12c2 .5 4 2 4 5"],
  ["users", "用户明细", "M3 3h14v14H3zM3 8h14M8 8v9"],
  ["tiers", "会员等级与权限", "M10 2l7 3v5c0 4-3 7-7 8-4-1-7-4-7-8V5z"],
  ["packages", "套餐管理", "M3 6h14v10H3zM3 10h14M7 3v3M13 3v3"],
  ["config", "系统配置", "M10 6a4 4 0 1 0 0 8 4 4 0 0 0 0-8zM10 1v3M10 16v3M1 10h3M16 10h3M3.6 3.6l2.1 2.1M14.3 14.3l2.1 2.1M3.6 16.4l2.1-2.1M14.3 5.7l2.1-2.1"],
  ["orders", "订单中心", "M4 2h12v16l-3-2-3 2-3-2-3 2zM7 7h6M7 11h6"],
  ["agents", "代理分销", "M10 3a3 3 0 1 1 0 6 3 3 0 0 1 0-6zM3 16c0-2.8 3.1-4.5 7-4.5s7 1.7 7 4.5M15.5 7.5a2.2 2.2 0 1 1 0-4.4M4.5 7.5a2.2 2.2 0 1 0 0-4.4"],
  ["matches", "赛事与赛果", "M10 2a8 8 0 1 0 0 16 8 8 0 0 0 0-16zM10 6l3 2.5-1 4H8l-1-4z"],
];
const LV = ["免费试用", "策略会员", "高级会员"];
const CYCLE_LABELS = { promo_pass: "新客体验卡", pass: "永久次卡", day: "日卡", week: "周卡", month: "月卡", year: "年卡", eval_pack: "AI 评估次数包", custom: "自定义周期" };
const ORDER_LABELS = { ...CYCLE_LABELS, eval_single: "单次评估", other: "其他" };
const ORDER_STATUS = { pending: "待支付", review: "待核实", paid: "已入账", rejected: "已驳回" };
const permanent = type => ["pass", "promo_pass", "eval_pack"].includes(type);
const orderCategory = o => o.type === "sub" ? "month" : Object.hasOwn(ORDER_LABELS, o.type) ? o.type : "other";
const orderCents = o => Math.round(o.amount * 100);
export function orderSummary(orders) {
  const paid = orders.filter(o => o.status === "paid");
  const groups = {};
  const buyers = new Set(), cardBuyers = new Set();
  let cents = 0;
  for (const o of paid) {
    const type = orderCategory(o);
    const group = groups[type] ||= { cents: 0, count: 0, buyers: new Set() };
    group.count++;
    group.cents += orderCents(o);
    group.buyers.add(o.uid);
    cents += orderCents(o);
    buyers.add(o.uid);
    if (!["eval_pack", "eval_single", "other"].includes(type) || (type === "other" && o.validDays > 0)) cardBuyers.add(o.uid);
  }
  return { paid, groups, cents, paidUsers: buyers.size, cardUsers: cardBuyers.size };
}
const PERM_META = [
  ["canViewAiAnalysis", "AI 深度研判"],
  ["canViewGossip", "4 宫格情报与全文"],
  ["canViewBias", "受注倾向"],
  ["canUseAutoRecommend", "系统优选推荐与一键填入"],
  ["canUsePlanEvaluate", "自选方案 AI 评估"],
  ["canUseLiveIntel", "外部实时信息源情报"],
];
const SRC_TYPES = { website: "网站域名/URL", x_handle: "X / Twitter 账号", rss: "公开 RSS 源" };
const LLM_PRESETS = [
  { id: "302ai", label: "302.ai 中转", sub: "稳定中转 · gpt-4o-mini", provider: "openai_compat", baseUrl: "https://api.302.ai/v1", model: "gpt-4o-mini" },
  { id: "openrouter", label: "OpenRouter（支持 :online 联网）", sub: "多模型聚合 · 原生联网", provider: "openai_compat", baseUrl: "https://openrouter.ai/api/v1", model: "x-ai/grok-4-fast:online" },
  { id: "deepseek", label: "DeepSeek 官方", sub: "高性价比中文深度解读", provider: "openai_compat", baseUrl: "https://api.deepseek.com/v1", model: "deepseek-chat" },
  { id: "xai", label: "xAI Grok 官方（搜推特+外媒）", sub: "原生 Web + X/Twitter 搜索", provider: "xai_grok", baseUrl: "https://api.x.ai/v1", model: "grok-4-fast" },
];
const CN_SITE_HINTS = ["sporttery.cn", "dongqiudi.com", "zhibo8.com", "sina.com", "163.com", "qq.com", "hupu.com"];
function intelSourceGroup(s) {
  if (s.sourceType === "x_handle") return "x";
  if (s.sourceType === "rss") return "rss";
  const val = String(s.value || "").toLowerCase();
  if (CN_SITE_HINTS.some((d) => val.includes(d)) || /[\u4e00-\u9fff]/.test(String(s.name || ""))) return "cn";
  return "foreign";
}
const SRC_GROUPS = [
  ["foreign", "权威外媒网站（website）", "自动情报请填写已获授权、带发稿时间的具体文章，栏目首页不作为证据"],
  ["x", "海外一线推特 (X) 账号（x_handle）", "切换 xAI Grok 模式后原生挂载 x_search 实时检索"],
  ["cn", "国内公开体育媒体（website）", "用于中文赛前报道；这里不替代独立的体彩赛程与 SP 同步"],
  ["rss", "公开 RSS（rss）", "公开可读不等于可在产品中转载；确认使用权限并试读后再启用"],
];
let page = "dash", crmFilter = "all", crmQ = "", detail = null, orderType = "all";
let quickOpsMsg = "", quickOpsBusy = false;
let adm = {
  authed: false,
  adminName: "",
  cfg: E.DEFAULT_CFG,
  packages: [],
  tiers: [],
  intelSources: [],
  demoMatchCount: 0,
  users: [],
  orders: [],
  matches: [],
  results: {},
  payProvider: "manual_qr",
  smsProvider: "mock",
  llmEnabled: false,
  focusUserId: "",
};

const bName = () => adm.cfg?.siteName || E.S.cfg?.siteName || "稳茵量化风控沙盘";
const bEn = () => adm.cfg?.siteEnName || E.S.cfg?.siteEnName || "WENYIN QUANT";

export async function mount(sub) {
  document.body.className = "mode-admin";
  if (sub && NAV.some((n) => n[0] === sub)) page = sub;
  const el = $("#admin");
  if (!el.dataset.ready) {
    el.dataset.ready = 1;
    el.addEventListener("click", onClick);
    el.addEventListener("change", onChange);
    el.addEventListener("submit", onSubmit);
    el.addEventListener("input", (e) => {
      if (e.target.id === "crm-q") {
        crmQ = e.target.value;
        const c = $(".ad-c");
        const pos = e.target.selectionStart;
        c.innerHTML = crm();
        const i = $("#crm-q"); i.focus(); i.setSelectionRange(pos, pos);
      }
      if (e.target.dataset.cfg === "csQr") {
        const pv = $("#adm-qr-prev");
        const url = e.target.value.trim();
        if (pv) pv.innerHTML = url ? `<img src="${esc(url)}" alt="二维码预览">` : `<span class="muted">未设置二维码</span>`;
      }
    });
  }
  const me = await API.adminMe();
  adm.authed = Boolean(me?.authenticated);
  if (!adm.authed) {
    renderLogin(el);
    return;
  }
  await refreshState();
  renderShell(el);
  return render();
}

async function refreshState() {
  const res = await API.adminState();
  if (!res?.ok) {
    if (res?.status === 401) {
      adm.authed = false;
      renderLogin($("#admin"));
    }
    return false;
  }
  adm.authed = true;
  adm.adminName = res.adminName || "admin";
  adm.cfg = { ...structuredClone(E.DEFAULT_CFG), ...(res.cfg || {}), copy: { ...E.DEFAULT_CFG.copy, ...(res.cfg?.copy || {}) } };
  adm.llmDefaults = res.llmDefaults || {};
  adm.packages = Array.isArray(res.packages) ? res.packages : [];
  adm.tiers = Array.isArray(res.tiers) ? res.tiers : [];
  adm.intelSources = Array.isArray(res.intelSources) ? res.intelSources : [];
  adm.demoMatchCount = Number(res.demoMatchCount || 0);
  adm.users = (res.users || []).map((u) => ({ ...u, bets: u.bets || [], events: u.events || [], settled: u.settled || [], snapshots: u.snapshots || [] }));
  adm.orders = res.orders || [];
  adm.matches = res.matches || [];
  adm.results = res.results || {};
  adm.payProvider = res.payProvider || "manual_qr";
  adm.smsProvider = res.smsProvider || "mock";
  adm.llmEnabled = Boolean(res.llmEnabled);
  adm.sportsStatus = res.sportsStatus || null;
  E.S.cfg = adm.cfg;
  E.S.packages = adm.packages.filter((p) => p.enabled);
  E.S.tiers = adm.tiers;
  E.S.results = adm.results;
  E.syncMatchesFromServer(adm.matches, res.days);
  E.applyBrand(adm.cfg);
  if (!adm.focusUserId || !adm.users.some((x) => x.id === adm.focusUserId)) {
    adm.focusUserId = adm.users[0]?.id || "";
  }
  return true;
}

function renderLogin(el) {
  el.innerHTML = `<div class="ad-login-wrap">
    <form class="ad-login-card" id="adm-login-form">
      <div class="ad-lg-brand">
        <svg class="gf-logo" viewBox="0 0 32 32" aria-hidden="true"><polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="none" stroke="#20d39a" stroke-width="2"/><path d="M7 11L16 15L25 11L19 20L16 25L13 20Z" fill="#20d39a"/></svg>
        <div><b>${esc(bName())} · 运营控制台</b><small>INDEPENDENT ADMIN AUTHENTICATION</small></div>
      </div>
      <p class="hint">管理员会话独立于普通用户会话，采用服务端 bcrypt 校验与 HttpOnly JWT Cookie 鉴权。</p>
      <label class="fld">管理员账号<input id="adm-user" autocomplete="username" placeholder="请输入管理员账号" required></label>
      <label class="fld">管理员密码<input id="adm-pass" type="password" autocomplete="current-password" placeholder="请输入管理员密码" required></label>
      <button type="submit" class="k-btn pri block lg">登录管理后台</button>
      <a href="#app" class="k-btn ghost block">返回用户端分析台</a>
    </form>
  </div>`;
}

function renderShell(el) {
  if (!el.querySelector(".ad")) {
    el.innerHTML = `<div class="ad"><aside class="ad-side"><a class="brand" href="#admin/dash"><svg class="gf-logo" viewBox="0 0 32 32" aria-hidden="true"><polygon points="16,2 29,9.5 29,22.5 16,30 3,22.5 3,9.5" fill="none" stroke="#20d39a" stroke-width="2"/><path d="M7 11L16 15L25 11L19 20L16 25L13 20Z" fill="#20d39a"/></svg><span class="brand-txt"><b id="ad-bname"></b><small id="ad-ben"></small></span></a><small class="ad-role" id="ad-role"></small><nav class="ad-nav"></nav>
      <div class="ad-foot"><a href="#app" class="k-btn ghost block">返回用户端</a><button class="k-btn ghost block" data-x="logout">退出管理后台</button></div></aside>
      <section class="ad-main"><header class="ad-h"></header><div class="ad-qops" id="ad-qops"></div><div class="ad-c"></div></section></div>`;
  }
  const bn = $("#ad-bname", el), be = $("#ad-ben", el), rl = $("#ad-role", el);
  if (bn) bn.textContent = bName();
  if (be) be.textContent = bEn();
  if (rl) rl.textContent = `运营控制台 · ${adm.adminName}`;
}

function render() {
  if (!adm.authed) { renderLogin($("#admin")); return; }
  renderShell($("#admin"));
  const pendingOrders = adm.orders.filter(o => o.status === "review").length;
  const pendingPayouts = agentDemo.payouts.filter((p) => p.status === "pending").length;
  $(".ad-nav").innerHTML = NAV.map(([k, l, d]) => `<a href="#admin/${k}" class="${k === page ? "on" : ""}"><svg viewBox="0 0 20 20"><path d="${d}"/></svg>${l}${k === "crm" ? `<em>${leads().length}</em>` : k === "orders" && pendingOrders ? `<em class="warn-b">${pendingOrders}</em>` : k === "agents" ? `<em class="demo-b">${pendingPayouts ? pendingPayouts : "演示"}</em>` : ""}</a>`).join("");
  const titles = {
    dash: ["数据看板", "用户转化、实收与通道状态"],
    experiments: ["模型实验", "仅统计和切换胜平负 · 让球胜平负固定使用 M0 纯赔率"],
    crm: ["客户管理", "分层筛选、销售派单与真实持久化跟进记录"],
    users: ["用户明细", "虚拟账本、会员等级、AI 评估额度、投注记录与积分流水"],
    tiers: ["会员等级与权限", "自由自定义多等级体系与 RBAC 功能权限矩阵，实时生效至前后端"],
    packages: ["套餐管理", "自由增删改策略套餐与 AI 评估次数包，支持绑定目标会员等级"],
    config: ["系统配置", "站点品牌、微信客服、试用/仓位/评估计费、AI 引擎（含 xAI Grok 原生搜索）与自定义外部信息源"],
    orders: ["订单中心", "动态套餐与评估次数包订单管理（支持人工收款码一键审核到账）"],
    agents: ["代理分销系统（功能演示）", "支持管理员开通代理、分级返佣、推广码裂变、代理商独立工作台与提现审核打款全流程"],
    matches: ["赛事与赛果", "竞彩赛程同步、AI 报告与外部赛前情报刷新、赛果校准与结算"],
  };
  const fu = focusUser(), inExperiments = page === "experiments";
  $(".ad-side").classList.toggle("mx-rail", inExperiments);
  $(".ad-h").innerHTML = `<div><small class="k-kick">ADMIN · ${page.toUpperCase()}</small><h2>${titles[page][0]}</h2><p>${titles[page][1]}</p></div>`
    + (inExperiments ? experimentTools() : `<div class="ad-hr">
      <span class="sync"><i class="dot live"></i>SMS:${adm.smsProvider} · PAY:${adm.payProvider} · AI:${adm.llmEnabled ? (adm.cfg.llmProvider === "xai_grok" ? "Grok" : "已启用") : "未启用"}</span>
      ${adm.users.length ? `<label class="who-s">当前查看用户<select data-x="who">${adm.users.map((x) => `<option value="${x.id}" ${x.id === fu?.id ? "selected" : ""}>${esc(x.name)} · ${esc(x.tierName || LV[x.level] || "试用")}</option>`).join("")}</select></label>` : ""}
    </div>`);
  const qops = $("#ad-qops");
  if (qops) qops.hidden = inExperiments;
  if (inExperiments) return loadExperiments("close");
  if (qops) {
    const liveMatchCount = adm.matches.length;
    const intelReadyCount = adm.matches.filter((m) => m.liveIntel || m.llmGenerated).length;
    qops.innerHTML = `<div class="qops-bar">
      <div class="qops-title"><small>DAILY OPS · 3 STEPS</small><b>日常运营 3 步快捷栏</b></div>
      <div class="qops-btns">
        <button type="button" class="qops-btn" data-x="syncNow" ${quickOpsBusy ? "disabled" : ""}>
          <span class="qops-num">1</span>
          <div><b>一键同步今日体彩赛程</b><small>当前在库 ${liveMatchCount} 场真实赛程</small></div>
        </button>
        <button type="button" class="qops-btn" data-x="syncSports" ${quickOpsBusy ? "disabled" : ""}>
          <span class="qops-num">2</span>
          <div><b>同步球队基本面与历史赛果</b><small>队徽/积分榜/近况/伤停/自动结算${adm.sportsStatus?.apiQuotaRemain >= 0 ? ` · AF余量 ${adm.sportsStatus.apiQuotaRemain}` : ""}</small></div>
        </button>
        <button type="button" class="qops-btn" data-x="quickRefreshAllAI" ${quickOpsBusy ? "disabled" : ""}>
          <span class="qops-num">3</span>
          <div><b>一键刷新全部 AI 情报与解读</b><small>已覆盖 ${intelReadyCount}/${liveMatchCount} 场 · ${adm.llmEnabled ? "AI 引擎已就绪" : "无 Key 时自动降级抓公开源"}</small></div>
        </button>
        <button type="button" class="qops-btn ${pendingOrders ? "has-pend" : ""}" data-x="quickPendingOrders">
          <span class="qops-num">4</span>
          <div><b>待核实收款</b><small>${pendingOrders ? `${pendingOrders} 笔付款待核实` : "暂无待核实付款"}</small></div>
          <em class="qops-badge ${pendingOrders ? "hot" : ""}">${pendingOrders}</em>
        </button>
      </div>
    </div>
    ${quickOpsMsg ? `<div class="qops-msg" id="adm-qops-msg">${esc(quickOpsMsg)}</div>` : ""}`;
  }
  const c = $(".ad-c"), top = c.scrollTop;
  c.innerHTML = { dash, crm, users, tiers, packages, config, orders, agents, matches }[page]();
  c.scrollTop = top;
}

// ---------------- data helpers ----------------
const focusUser = () => adm.users.find((x) => x.id === adm.focusUserId) || adm.users[0];
const rows = () => adm.users.map(u => ({ ...E.liveRow(u), tierName: u.tierName, opened: u.unlockedDates?.length || 0 }));
const leads = () => rows().filter((r) => !r.sensitive && r.tags.length);
const T = (o) => o.packageName || CYCLE_LABELS[o.type] || ({ member: "策略会员", day: "单日卡", week: "周卡", month: "月卡", sub: "月卡" })[o.type] || o.type;
const lvBadge = r => `<span class="lv l${r.level}">${esc(r.tierName || LV[r.level] || "试用")}</span>`;
const retCell = (x) => `<b class="${x > 0 ? "up" : x < 0 ? "down" : ""}">${E.pct(x, true)}</b>`;
const date = (t) => new Date(t).toLocaleString("zh-CN", { month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false });
const resOf = (m) => adm.results[m.id] || { ft: m.ft, ht: m.ht };

// ---------------- model experiments ----------------
const experimentPath = "/api/admin/experiments";
const experimentSlots = { day: ["24h", "开赛前 24 小时"], "6h": ["6h", "开赛前 6 小时"], "1h": ["1h", "开赛前 1 小时"], close: ["停售前", "停售前最后有效样本"] };
const experimentDays = 30;
const experimentStates = { baseline: "市场基准", collecting: "采集中", better: "优于基准", worse: "弱于基准", uncertain: "差异未定" };
let experimentReport, experimentBusy = false;
const expScore = n => Number.isFinite(n) ? (n && Math.abs(n) < .0001 ? n.toPrecision(2) : n.toFixed(4)) : "—";
const expDiff = n => (n > 0 ? "+" : "") + expScore(n);
const expPct = n => Number.isFinite(n) ? (n * 100).toFixed(1) + "%" : "—";
const expTime = at => at ? new Date(at).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai", year: "numeric", month: "2-digit", day: "2-digit", hour: "2-digit", minute: "2-digit", hour12: false }) : "—";

function experimentTools() {
  return `<div class="mx-tools">
    <div class="mx-slots" role="group" aria-label="采样时点">${Object.entries(experimentSlots).map(([slot, [short, label]]) =>
      `<button data-x="expLoad" data-slot="${slot}" aria-label="${label}" title="${label}">${short}</button>`).join("")}</div>
    <button class="k-btn ghost" data-x="expLoad"><svg width="14" height="14" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.5" aria-hidden="true"><path d="M14 7a6 6 0 1 0-1 4M14 2v5H9"/></svg>刷新</button>
  </div>`;
}

async function loadExperiments(slot, notice = "") {
  const prev = $(".mx-page");
  slot ||= prev?.dataset.slot || "close";
  const focus = prev?.dataset.model;
  experimentReport = null;
  for (const b of document.querySelectorAll(".mx-slots button")) b.setAttribute("aria-pressed", b.dataset.slot === slot);
  $(".ad-c").innerHTML = `<div class="mx-page" data-slot="${esc(slot)}"><div class="ac mx-empty" role="status">正在读取${experimentSlots[slot][1]}…</div></div>`;
  const root = $(".mx-page");
  if (focus) root.dataset.model = focus;
  const res = await API.get(experimentPath + "?slot=" + encodeURIComponent(slot));
  // A new slot or another admin page replaces this container while the request is in flight.
  if (root !== $(".mx-page")) return;
  if (res?.status === 401) {
    adm.authed = false;
    return renderLogin($("#admin"));
  }
  if (!res?.ok || !res.report) {
    root.innerHTML = `<section class="ac mx-empty" role="alert">${esc(res?.msg || "未能读取实验报告")} <button class="k-btn sm" data-x="expLoad">重试</button></section>`;
    return;
  }
  const r = experimentReport = res.report;
  const models = r.models || [];
  const active = models.find(m => m.id === r.active);
  const target = Math.max(1000, r.target || 0);
  root.innerHTML = `${notice ? `<p class="mx-notice" role="status">${esc(notice)}</p>` : ""}
    <section class="ac mx-overview">
      <div class="mx-live"><span>胜平负 · 当前正式模型</span><h3>${esc(r.active)} <b>${esc(active?.name)}</b></h3>
        <p>${r.active === "M0" ? "按真实赔率幂法去水，伤停与战绩仅用于解读。" : esc(active?.description)}</p></div>
      <div class="mx-sample">
        <div class="mx-between"><b>${experimentSlots[r.slot][1]}</b><span>采样 ${esc(r.sampled)} 场 · 待结算 ${esc(r.pending)} · 作废 ${esc(r.voided)}</span></div>
        <div class="mx-goals">${[["已结算", r.settled, target, "场"], ["竞彩日", r.days, experimentDays, "天"]].map(([label, count, goal, unit]) =>
          `<label>${label} <strong>${esc(count)}</strong> / ${goal} ${unit}<progress max="${goal}" value="${esc(count)}"></progress></label>`).join("")}</div>
      </div>
    </section>
    ${models.length ? `<div class="mx-grid">${experimentMatrix(models, r.active, target, r.settled)}<section class="ac mx-detail" aria-label="模型详情"></section></div>
      <section class="ac mx-recent"></section>` : `<section class="ac mx-empty">该时点暂无模型数据</section>`}
    ${editorialComparison(r)}
    <section class="ac mx-history"><div class="mx-between"><h3>切换记录</h3><span>北京时间</span></div>
      ${r.history?.length ? r.history.map(h => `<div class="mx-event"><time>${expTime(h.at)}</time><b>${esc(h.from)} → ${esc(h.to)}</b><p>${esc(h.reason) || "—"}</p></div>`).join("") : `<p class="mx-empty">暂无切换记录</p>`}
    </section>`;
  if (models.length) inspectExperiment(models.find(m => m.id === focus)?.id || active?.id || models[0].id);
}

function editorialComparison(r) {
  const a = r.editorial;
  if (!a) return "";
  const scored = a.scores || {};
  const rate = (w,n) => n ? w + " / " + n + "　" + expPct(w/n) : "—";
  return `<section class="ac mx-history mx-editorial">
    <div class="mx-between"><h3>AI 球评复盘</h3><span>同场同价 · 截点前最后一期</span></div>
    <p>匹配 ${a.published} 篇 · 已结 ${a.settled} 场 · 终稿观察 ${a.watch} 场 · 调整后由错转对 ${a.improved} 场、由对转错 ${a.worsened} 场</p>
    <div class="tw"><table class="at"><thead><tr><th>独立初判命中</th><th>复核终稿命中</th><th>终稿与市场分歧</th><th>终稿对</th><th>市场对</th><th>均未中</th></tr></thead>
    <tbody><tr><td>${rate(a.initialHits,a.initial)}</td><td>${rate(a.hits,a.picks)}</td><td>${a.disagreements}</td><td>${a.againstWon}</td><td>${a.marketWon}</td><td>${a.disagreements-a.marketWon-a.againstWon}</td></tr></tbody></table></div>
    <p>${scored.samples ? "独立概率配对 " + scored.samples + " 场　Brier " + expScore(scored.brier) + " / 市场 " + expScore(scored.baseBrier) + "　Log Loss " + expScore(scored.logLoss) + " / 市场 " + expScore(scored.baseLogLoss) : "赛后按独立概率与市场基准逐场配对评分。"} 观察单列，改判随赛果更新。</p>
  </section>`;
}

function hasExperimentInterval(m) {
  return m.id !== "M0" && m.days >= 2 && Number.isFinite(m.low) && Number.isFinite(m.high) && m.low <= m.delta && m.delta <= m.high;
}

function experimentState(m, target) {
  if (m.id === "M0") return "baseline";
  if (m.samples < target || m.days < experimentDays || !hasExperimentInterval(m)) return "collecting";
  if ((m.state === "better" && m.high >= 0) || (m.state === "worse" && m.low <= 0)) return "uncertain";
  return m.state;
}

function experimentMatrix(models, active, target, settled) {
  const paired = m => m.samples > 0 && m.id !== "M0" && Number.isFinite(m.delta);
  const range = Math.max(.01, ...models.filter(paired).flatMap(m => [m.low, m.high, m.delta]).filter(Number.isFinite).map(Math.abs));
  const pos = n => 50 + 50 * n / range;
  return `<section class="ac mx-matrix">
    <div class="mx-between"><h3>同场对照</h3><span>选择模型查看校准与逐场概率</span></div>
    <div class="tw"><table class="at mx-table" aria-label="模型同场对照"><thead><tr>
      <th>模型</th><th>样本 / 覆盖率</th><th>Brier ↓</th><th>Log Loss ↓</th><th>命中率</th><th>Δ Brier</th>
      <th><div class="mx-axis"><span>−${expScore(range)}</span><span>0</span><span>+${expScore(range)}</span></div></th><th>区间结论</th>
    </tr></thead><tbody>${models.map(m => {
      const ci = hasExperimentInterval(m);
      const state = experimentState(m, target);
      return `<tr data-x="expInspect" data-id="${esc(m.id)}" data-state="${esc(state)}">
        <td><button class="mx-pick" aria-pressed="false"><b>${esc(m.id)}</b>${esc(m.name)}${m.id === active ? '<i aria-label="当前正式模型" title="当前正式模型"></i>' : ""}</button></td>
        <td>${esc(m.samples)}<small>${settled ? expPct(m.coverage) : "—"}</small></td><td>${m.samples ? expScore(m.brier) : "—"}</td><td>${m.samples ? expScore(m.logLoss) : "—"}</td>
        <td>${m.samples && m.calibration?.length ? expPct(m.accuracy) : "—"}</td><td>${paired(m) ? expDiff(m.delta) : "—"}</td>
        <td><div class="mx-track">${ci ? `<i style="left:${pos(m.low)}%;width:${pos(m.high) - pos(m.low)}%"></i>` : ""}
          ${paired(m) ? `<b style="left:${pos(m.delta)}%"></b>` : ""}</div></td>
        <td><span class="mx-state">${esc(experimentStates[state])}</span></td></tr>`;
    }).join("")}</tbody></table></div>
    <p>Δ Brier = 候选模型 − 同场市场基准 M0。多分类 Brier 与 Log Loss 越低越好，负差值表示候选模型的 Brier 更低。</p>
    <p>圆点为差值，横线为按竞彩日聚类的 95% 置信区间，按 8 个模型 × 4 个时点做 Bonferroni 多重比较校正。每个模型须配对 ≥ ${target} 场、覆盖 ≥ ${experimentDays} 个竞彩日且区间不含 0 才标注优劣。</p>
    <p>覆盖率为配对样本占已结算场次的比例。观察目标和区间仅供参考，不会自动切换模型。</p>
  </section>`;
}

function experimentCalibration(bins) {
  const points = (bins || []).filter(b => b.n > 0 && Number.isFinite(b.predicted) && Number.isFinite(b.actual));
  if (!points.length) return `<p class="mx-empty">暂无可用校准样本</p>`;
  return `<div class="mx-cal">
    <svg viewBox="0 0 166 166" role="img" aria-label="概率校准图，横轴预测概率，纵轴实际频率，虚线为理想校准参考线">
      <path d="M32 12H152V132H32ZM32 72H152M92 12V132" stroke="#294056" fill="none"/>
      <path d="M32 132L152 12" stroke="#91acc8" stroke-dasharray="4 4"/>
      <text x="26" y="16" text-anchor="end">100%</text><text x="26" y="76" text-anchor="end">50%</text>
      <text x="26" y="136" text-anchor="end">0</text><text x="32" y="148" text-anchor="middle">0</text>
      <text x="92" y="148" text-anchor="middle">50%</text><text x="152" y="148" text-anchor="middle">100%</text>
      ${points.map(b => `<circle cx="${32 + 120 * b.predicted}" cy="${132 - 120 * b.actual}" r="3.6"><title>预测 ${expPct(b.predicted)} · 实际 ${expPct(b.actual)} · n=${esc(b.n)}</title></circle>`).join("")}
    </svg>
    <div><table aria-label="校准分组"><thead><tr><th>预测</th><th>实际</th><th>样本</th></tr></thead>
    <tbody>${points.map(b => `<tr><td>${expPct(b.predicted)}</td><td>${expPct(b.actual)}</td><td>${esc(b.n)}</td></tr>`).join("")}</tbody></table></div>
  </div><p>横轴为预测概率，纵轴为实际命中率。虚线为理想校准参考线。校准与命中率只统计最高概率唯一的场次。</p>`;
}

function experimentScores(m) {
  const base = m.id === "M0";
  const metrics = [
    ["Brier", m.brier, m.baseBrier, expScore],
    ["Log Loss", m.logLoss, m.baseLogLoss, expScore],
    ["收益率 ROI", m.roi, m.baseRoi, expPct],
    ["最大回撤", m.drawdown, m.baseDrawdown, n => Number.isFinite(n) ? n.toFixed(2) : "—"],
  ];
  return `<table class="mx-paired"><thead><tr><th>同场指标</th><th>${esc(m.id)}</th>${base ? "" : "<th>同场 M0</th>"}</tr></thead>
    <tbody>${metrics.map(([label, value, ref, format]) => `<tr><th>${label}</th><td>${m.samples ? format(value) : "—"}</td>
      ${base ? "" : `<td>${m.samples ? format(ref) : "—"}</td>`}</tr>`).join("")}
    ${base ? "" : `<tr><th>Δ Brier · 校正后 95% 区间</th><td colspan="2">${hasExperimentInterval(m) ? `[${expDiff(m.low)}, ${expDiff(m.high)}]` : "—"}</td></tr>`}
    </tbody></table><p>同场回放每场投入 1 单位本金，最大回撤以本金单位计。历史收益率仅供参考。</p>`;
}

function inspectExperiment(id, reveal = false) {
  const r = experimentReport;
  const m = r?.models.find(m => m.id === id);
  if (!m) return;
  const root = $(".mx-page");
  root.dataset.model = id;
  for (const row of root.querySelectorAll('[data-x="expInspect"]')) {
    $(".mx-pick", row).setAttribute("aria-pressed", row.dataset.id === id);
  }
  const current = id === r.active;
  const detail = $(".mx-detail", root);
  detail.innerHTML = `<div class="mx-info">
    <div class="mx-between"><h3><b>${esc(id)}</b> ${esc(m.name)}</h3>
      <button class="k-btn sm pri" data-x="expSwitch" data-id="${esc(id)}" ${current || !m.selectable || experimentBusy ? "disabled" : ""}>${current ? "当前正式模型" : !m.selectable ? "尚无输出" : "切换为正式模型"}</button></div>
    <p>${esc(m.description)}</p>
    <div class="mx-between"><span>评分 ${esc(m.samples)} 场 · 命中 ${esc(m.wins)} 场</span><span>${esc(m.days)} 个竞彩日</span></div>
    ${experimentScores(m)}
    </div><div class="mx-chart"><h4>概率校准</h4>${experimentCalibration(m.calibration)}</div>`;
  $(".mx-recent", root).innerHTML = experimentRecent(r.recent, id);
  if (reveal) detail.scrollIntoView({ block: "nearest" });
}

function experimentRecent(recent, id) {
  const models = id === "M0" ? ["M0"] : ["M0", id];
  return `<div class="mx-between"><h3>近期样本</h3><span>北京时间 · 主胜 / 平局 / 客胜</span></div>
    ${recent?.length ? `<div class="tw"><table class="at mx-matches"><thead><tr><th>场次</th><th>采样时间</th><th>主队 / 客队</th>
      ${models.map(key => `<th>${esc(key)} · 主胜 / 平局 / 客胜</th>`).join("")}<th>赛果</th></tr></thead>
      <tbody>${recent.map(g => `<tr><td>${esc(g.no)}</td><td>${expTime(g.at)}</td><td>${esc(g.home)} <span>vs</span> ${esc(g.away)}</td>
      ${models.map(key => {
        const p = g.predictions?.[key];
        return `<td>${p?.length === 3 ? `<div class="mx-probs">${p.map(v => `<span>${expPct(v)}</span>`).join("")}</div>` : "—"}</td>`;
      }).join("")}<td>${esc(g.result) || "待赛果"}</td></tr>`).join("")}</tbody></table></div>` : `<p class="mx-empty">该时点暂无样本</p>`}`;
}

async function switchExperiment(button) {
  const r = experimentReport;
  const m = r?.models.find(m => m.id === button.dataset.id);
  if (experimentBusy || !m?.selectable || m.id === r.active) return;
  let reason;
  const answer = await modal({
    kicker: "MODEL CHANGE", title: `确认切换胜平负 · ${esc(r.active)} → ${esc(m.id)}`,
    body: `<p>将胜平负正式模型切换为 <b>${esc(m.id)} · ${esc(m.name)}</b>，同时重新计算在售赛事的胜平负分析。让球胜平负固定使用 M0 纯赔率。已停售赛事和历史版本保留。</p>
      <label class="fld">切换依据（必填，最多 240 字）<textarea id="mx-reason" rows="3" required></textarea><span id="mx-error" class="mx-error" role="alert"></span></label>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: `确认切换至 ${esc(m.id)}`, cls: "pri" }],
    onAction: (_, el) => {
      const field = $("#mx-reason", el);
      reason = field.value.trim();
      if (!reason || [...reason].length > 240) {
        $("#mx-error", el).textContent = "请填写 1 至 240 字的切换依据";
        field.focus();
        return true;
      }
    },
  });
  if (answer.v !== "ok" || r !== experimentReport || !button.isConnected || page !== "experiments") return;
  experimentBusy = true;
  button.disabled = true;
  button.textContent = "切换中…";
  const res = await API.put(experimentPath, { model: m.id, reason, expected: r.active });
  experimentBusy = false;
  if (page !== "experiments" || !adm.authed) return;
  const notice = res?.ok ? `胜平负已切换 ${r.active} → ${m.id}` : res?.msg || "切换未确认，请核对当前正式模型";
  return loadExperiments(undefined, notice);
}

// ---------------- dashboard ----------------
function dash() {
  const R = rows(), O = adm.orders;
  const { paid: paidO, groups, cents, paidUsers, cardUsers } = orderSummary(O);
  const reg = R.length, opened = R.filter(r => r.opened > 0).length;
  const completed = adm.users.filter((u) => u.trialDone || u.snapshots.some(s => s.epoch === 0));
  const trialDone = completed.length;
  const trialWin = completed.filter(u => (u.snapshots.find(s => s.epoch === 0)?.ret ?? E.wallet(u).ret) > 0).length;
  const chinaDay = ts => Math.floor((ts + 8 * 3600000) / 864e5);
  const today = chinaDay(Date.now());
  const kpi = (l, v, s, cls = "") => `<div class="ak ${cls}"><small>${l}</small><b>${v}</b><span>${s}</span></div>`;
  const steps = [["注册建档", reg], ["开启分析", opened], ["完成试用", trialDone], ["实付用户", paidUsers], ["购卡用户", cardUsers],
    ["购买月卡", groups.month?.buyers.size || 0], ["购买年卡", groups.year?.buyers.size || 0]];
  const days = 14, buckets = Array(days).fill(0);
  for (const o of paidO) {
    const d = today - chinaDay(o.paidAt || o.at);
    if (d >= 0 && d < days) buckets[days - 1 - d] += orderCents(o);
  }
  const max = Math.max(...buckets, 1);
  const sens = R.filter((r) => r.sensitive).length, brk = adm.users.reduce((s, u) => s + (u.breakers || 0), 0);
  const pendingCount = O.filter(o => o.status === "review").length;
  const llmGenCount = adm.matches.filter((m) => m.llmGenerated).length;
  return `<div class="ak-row">
    ${kpi("注册用户", reg, `今日 +${adm.users.filter(u => chinaDay(u.created) === today).length}`)}
    ${kpi("开启分析", opened, `${E.pct(opened / Math.max(1, reg))} 激活`)}
    ${kpi("试用盈利率", E.pct(trialWin / Math.max(1, trialDone)), `${trialWin}/${trialDone} 已完成试用`)}
    ${kpi("在售套餐", adm.packages.filter((p) => p.enabled).length + " 档", `共 ${adm.packages.length} 个配置`)}
    ${kpi("AI 生成场次", `${llmGenCount}/${adm.matches.length}`, adm.llmEnabled ? "AI 研判已启用" : "AI 研判已关闭")}
    ${kpi("待核实收款", pendingCount + " 笔", `另有 ${O.filter(o => o.status === "pending").length} 笔待支付`)}
    ${kpi("实收累计营收", "¥" + money(cents / 100), `${paidO.length} 笔已付订单`, "hl")}
  </div>
  <div class="ad-g2">
    <div class="ac"><div class="ch"><h4>用户转化</h4><small>累计去重人数 · 占注册用户比例</small></div>
      <div class="funnel">${steps.map(([l, v], i) => `<div class="fn"><span>${l}</span><div><i style="width:${(v / Math.max(1, reg)) * 100}%"></i></div><b>${v}</b><em>${i ? E.pct(v / Math.max(1, reg)) : "—"}</em></div>`).join("")}</div></div>
    <div class="ac"><div class="ch"><h4>近 14 日实收</h4><small>¥${money(buckets.reduce((a, b) => a + b, 0) / 100)}</small></div>
      <div class="rev">${buckets.map((v, i) => `<div><i style="height:${(v / max) * 100}%" title="¥${money(v / 100)}"></i><small>${i % 2 ? "" : days - i - 1}</small></div>`).join("")}</div><small class="cap">横轴为距今天数</small></div>
  </div>
  <div class="ad-g2">
    <div class="ac"><div class="ch"><h4>待跟进线索</h4><a href="#admin/crm" class="lnk">全部 →</a></div>
      <table class="at"><tbody>${leads().slice(0, 7).map((r) => `<tr><td>${esc(r.name)} <span class="live">真实</span></td><td>${lvBadge(r)}</td><td>${retCell(r.ret)}</td><td>${r.tags.map((t) => `<span class="tg">${t}</span>`).join("")}</td><td>${r.sales || '<span class="muted">未分配</span>'}</td></tr>`).join("") || `<tr><td colspan="5" class="empty">暂无待跟进线索</td></tr>`}</tbody></table></div>
    <div class="ac"><div class="ch"><h4>风控与配仓概览</h4><small>全局实时配置</small></div>
      <div class="rk"><div><small>守护模式用户</small><b>${sens}</b><span>已排除出销售线索池</span></div><div><small>冷静提示触发</small><b>${brk}</b><span>超风控金额的大额投入</span></div><div><small>默认配仓 / 下限</small><b>${adm.cfg.defaultStakePct}% / ¥${adm.cfg.minStakeYuan}</b><span>小本金封顶 ${adm.cfg.smallBankrollCapPct}% · 赠分${adm.cfg.recoveryEnabled ? `开(${adm.cfg.recoveryLimit}次)` : "关"}</span></div></div></div>
  </div>`;
}

// ---------------- CRM ----------------
function crm() {
  const R = rows();
  const F = {
    all: ["全部", () => true], win: ["试用盈利", (r) => r.tags.includes("试用盈利")], low: ["积分将尽", (r) => r.tags.includes("积分将尽")],
    back: ["扭亏成功", (r) => r.tags.includes("扭亏成功")], rech: ["购卡 ≥2 次", (r) => !r.sensitive && r.recharge >= 2],
    none: ["未分配", (r) => !r.sensitive && !r.sales], prot: ["守护模式", (r) => r.sensitive],
  };
  const list = R.filter(F[crmFilter][1]).filter((r) => !crmQ || r.name.includes(crmQ) || r.phone.includes(crmQ));
  return `<div class="ac"><div class="crm-bar"><div class="fchips">${Object.entries(F).map(([k, [l, f]]) => `<button class="chip ${crmFilter === k ? "on" : ""}" data-x="cf" data-v="${k}">${l}<em>${R.filter(f).length}</em></button>`).join("")}</div><input id="crm-q" placeholder="搜索姓名 / 手机号" value="${esc(crmQ)}"></div>
  <div class="tw"><table class="at"><thead><tr><th>用户</th><th>阶段</th><th>预算</th><th>虚拟收益率</th><th>积分</th><th>开启天数</th><th>累计付款</th><th>标签</th><th>归属销售</th><th></th></tr></thead><tbody>
  ${list.map((r) => `<tr class="lv-row"><td><b>${esc(r.name)}</b><small class="ph">${r.phone}</small></td><td>${lvBadge(r)}</td><td>¥${money(r.budget, 0)}</td><td>${retCell(r.ret)}</td><td>${r.points}</td><td>${r.opened}</td><td>${r.recharge}</td>
    <td>${r.sensitive ? '<span class="tg prot">守护模式</span>' : r.tags.map((t) => `<span class="tg">${t}</span>`).join("") || '<span class="muted">—</span>'}</td>
    <td>${r.sensitive ? '<span class="muted">不分配</span>' : `<select data-x="sales" data-id="${r.id}"><option value="">未分配</option>${E.SALES.map((s) => `<option ${r.sales === s ? "selected" : ""}>${s}</option>`).join("")}</select>`}</td>
    <td>${r.sensitive ? "" : `<button class="k-btn sm ghost" data-x="follow" data-id="${r.id}">跟进</button>`} <button class="k-btn sm ghost" data-x="open" data-id="${r.id}">明细</button></td></tr>`).join("") || `<tr><td colspan="10" class="empty">无匹配客户</td></tr>`}
  </tbody></table></div></div>`;
}
function follow(id) {
  const u = adm.users.find((x) => x.id === id);
  if (!u) return;
  const r = E.liveRow(u), rec = u.crm || { tags: [], notes: [], sales: "" };
  const body = () => `<div class="me-c"><div><small>阶段</small><b>${esc(r.tierName || LV[r.level] || "试用")}</b></div><div><small>虚拟收益率</small><b class="${r.ret >= 0 ? "up" : "down"}">${E.pct(r.ret, true)}</b></div><div><small>积分</small><b>${r.points}</b></div><div><small>累计付款</small><b>${r.recharge}</b></div></div>
    <div class="tgs">${r.tags.map((t) => `<span class="tg">${t}</span>`).join("") || '<span class="muted">暂无标签</span>'}</div>
    <h4 class="sub">跟进记录</h4>
    <div class="notes">${(rec.notes || []).slice().reverse().map((n) => `<div><small>${date(n.at)} · ${esc(n.by)}</small><p>${esc(n.text)}</p></div>`).join("") || '<p class="hint">暂无跟进记录</p>'}</div>
    <textarea id="note" rows="3" placeholder="填写本次沟通内容"></textarea>
    <button class="k-btn pri block" data-add>保存跟进记录</button>`;
  const d = drawer(`${esc(r.name)} · ${r.phone}`, body(), { kicker: "FOLLOW UP", width: 480 });
  d.addEventListener("click", async (e) => {
    if (!e.target.closest("[data-add]")) return;
    const t = $("#note", d).value.trim();
    if (!t) { toast("请填写跟进内容", "err"); return; }
    const res = await API.adminUpdateCRM(id, { note: t, by: rec.sales || adm.adminName });
    if (!res?.ok) { toast(res?.msg || "保存失败", "err"); return; }
    await refreshState();
    const u2 = adm.users.find((x) => x.id === id);
    rec.notes = u2?.crm?.notes || rec.notes;
    $(".k-dbody", d).innerHTML = body();
    toast("跟进记录已持久化保存");
  });
}

// ---------------- user detail ----------------
function users() {
  if (!adm.users.length) return `<div class="ac"><p class="empty">暂无注册用户</p></div>`;
  const u = (detail && adm.users.find((x) => x.id === detail)) || focusUser();
  const w = E.wallet(u), p = u.profile;
  const bets = (u.bets || []).slice().reverse();
  const ords = adm.orders.filter((o) => o.uid === u.id);
  return `<div class="ud"><div class="ud-list">${adm.users.map((x) => `<button class="wu ${x.id === u.id ? "on" : ""}" data-x="pick" data-id="${x.id}"><i>${esc(x.name[0])}</i><div><b>${esc(x.name)}</b><small>${esc(x.tierName || LV[x.level] || "试用")} · ${E.yuan(E.wallet(x).net)}</small></div></button>`).join("")}</div>
  <div class="ud-main">
    <div class="ac"><div class="ud-top"><div><h3>${esc(u.name)} <small>${u.phone}</small></h3><div class="tgs"><span class="tg" style="border-color:${esc(u.tierBadgeColor || "#38bdf8")};color:${esc(u.tierBadgeColor || "#38bdf8")}">${esc(u.tierName || LV[u.level] || "免费试用")}</span><span class="tg">${p.risk}型</span>${p.sensitive ? '<span class="tg prot">守护模式</span>' : ""}${u.passTierId ? '<span class="tg ok">永久次卡</span>' : ""}${u.dataSubscription ? `<span class="tg ok">${u.fullSubscription ? "策略" : "数据"}订阅至 ${esc(u.subUntil)} 零时</span>` : ""}<span class="tg">竞彩日 ${E.dayInfo(u.currentDate || u.day).label}</span><span class="tg">AI评估 免${u.evalFreeRemaining ?? 0}/付${u.evalCredits ?? 0}</span></div></div>
      <div class="ud-act"><button class="k-btn sm ghost" data-x="setTier" data-id="${u.id}">调等级 / 评估额度</button><button class="k-btn sm ghost" data-x="grant" data-id="${u.id}">调整积分</button><button class="k-btn sm pri" data-x="settleUserDay" data-id="${u.id}">结算该用户当日</button></div></div>
      <div class="ak-row in">${[["虚拟资金", E.yuan(w.net)], ["收益率", E.pct(w.ret, true)], ["待结算", E.yuan(w.held)], ["命中", `${w.hits}/${w.done}`], ["最大回撤", E.pct(w.dd)], ["积分", u.points], ["累计付款", u.rechargeCount + " 次"], ["冷静提示", u.breakers + " 次"]].map(([l, v]) => `<div class="ak"><small>${l}</small><b>${v}</b></div>`).join("")}</div>
      <div class="eq big">${equity(E.curve(u), { w: 900, h: 120 })}</div></div>
    <div class="ac"><div class="ch"><h4>投注记录</h4><small>${bets.length} 笔</small></div><div class="tw"><table class="at"><thead><tr><th>时间</th><th>账期</th><th>场次</th><th>玩法 · 选项</th><th>方式</th><th>金额</th><th>SP / 注倍</th><th>状态</th><th></th></tr></thead><tbody>
      ${bets.map((b) => `<tr><td>${date(b.at)}</td><td>${b.epoch === u.epoch ? "当前" : "历史"}${b.isPriority ? ' <span class="tg ok">优先策略</span>' : ""}</td><td>${b.legs.map((l) => MATCHES[l.m] ? `${esc(MATCHES[l.m].no)} ${esc(team(MATCHES[l.m].home))}–${esc(team(MATCHES[l.m].away))}` : `归档 #${l.m}`).join("<br>")}</td><td>${b.legs.map((l) => `${PLAYS[l.play].name} · ${E.optLabel(E.ticketMatch(l), l.play, l.opt)}`).join("<br>")}</td><td>${b.notes ? b.passes.map(E.passName).join("、") : b.mode}</td><td>¥${b.stake}</td><td>${b.notes ? `${b.count}注 × ${b.multiple}倍` : b.odds.toFixed(2)}</td>
        <td>${b.status === "pending" ? '<span class="tg">待结算</span>' : b.status === "cancelled" ? '<span class="muted">已撤单</span>' : b.payout - b.stake >= 0 ? `<b class="up">+${money(b.payout - b.stake)}</b>` : `<b class="down">−${money(b.stake - b.payout)}</b>`}</td>
        <td>${b.status === "pending" && b.epoch === u.epoch ? `<button class="k-btn sm ghost" data-x="settleBet" data-id="${u.id}" data-b="${b.id}">按赛果结算</button>` : ""}</td></tr>`).join("") || `<tr><td colspan="9" class="empty">暂无投注</td></tr>`}
    </tbody></table></div></div>
    <div class="ad-g2">
      <div class="ac"><div class="ch"><h4>积分流水</h4></div><div class="olist">${(u.events || []).slice().reverse().map(([t, l, d]) => `<div><span>${esc(l)}</span><small>${date(t)}</small><b class="${d > 0 ? "up" : d < 0 ? "down" : ""}">${d > 0 ? "+" : ""}${d || "—"}</b></div>`).join("")}</div></div>
      <div class="ac"><div class="ch"><h4>订单与账期快照</h4></div><div class="olist">${ords.map((o) => `<div><span>${esc(T(o))} (${ORDER_STATUS[o.status] || esc(o.status)})</span><small>${date(o.at)}</small><b>¥${money(o.amount)}</b></div>`).join("") || '<p class="hint">暂无订单</p>'}</div>
        ${(u.snapshots || []).map((s) => `<div class="snap"><b>${esc(s.label)}</b><span>${E.yuan(s.initial)} → ${E.yuan(s.net)}</span><span class="${s.ret >= 0 ? "up" : "down"}">${E.pct(s.ret, true)}</span><span>${s.hits}/${s.bets}</span></div>`).join("")}</div>
    </div>
  </div></div>`;
}

// ---------------- membership tiers (RBAC) CRUD ----------------
function tiers() {
  const list = adm.tiers.slice().sort((a, b) => (a.sortOrder - b.sortOrder) || (a.createdAt - b.createdAt));
  return `<div class="ac">
    <div class="m-bar">
      <div><small>RBAC MEMBERSHIP TIERS</small><b>自定义会员等级与功能权限矩阵（共 ${list.length} 个等级）</b><span>可自由增删改会员等级，独立配置每日免费 AI 评估次数与 6 项功能权限开关</span></div>
      <div class="m-act"><button class="k-btn pri" data-x="tierNew">+ 新建会员等级</button></div>
    </div>
    <div class="tw"><table class="at">
      <thead><tr><th>排序</th><th>等级名称 / 徽章</th><th>每日免费评估</th>${PERM_META.map(([, l]) => `<th>${l}</th>`).join("")}<th>操作</th></tr></thead>
      <tbody>${list.map((t) => `<tr class="lv-row">
        <td class="mono">${t.sortOrder}</td>
        <td><span class="tg" style="border-color:${esc(t.badgeColor)};color:${esc(t.badgeColor)}"><b>${esc(t.name)}</b></span>${t.isDefault ? ' <span class="tg ok">默认</span>' : ""}<small class="ph">${esc(t.description || "")}</small></td>
        <td class="mono"><b>${t.dailyEvalQuota} 次/日</b></td>
        ${PERM_META.map(([k]) => `<td>${t.permissions?.[k] ? '<span class="up">✓ 开通</span>' : '<span class="muted">— 关闭</span>'}</td>`).join("")}
        <td style="white-space:nowrap">
          <button class="k-btn sm ghost" data-x="tierEdit" data-id="${esc(t.id)}">编辑</button>
          <button class="k-btn sm ghost danger" data-x="tierDel" data-id="${esc(t.id)}">删除</button>
        </td>
      </tr>`).join("") || `<tr><td colspan="10" class="empty">暂无会员等级</td></tr>`}</tbody>
    </table></div>
  </div>`;
}

async function openTierModal(existing = null) {
  const t = existing || {
    name: "", badgeColor: "#20d39a", description: "", dailyEvalQuota: 3, isDefault: false,
    sortOrder: (adm.tiers.length + 1) * 10,
    permissions: { canViewAiAnalysis: true, canViewGossip: true, canViewBias: false, canUseAutoRecommend: true, canUsePlanEvaluate: true, canUseLiveIntel: false },
  };
  let payload = null;
  const r = await modal({
    kicker: existing ? "EDIT TIER" : "NEW TIER",
    title: existing ? `编辑会员等级 · ${existing.name}` : "新建自定义会员等级",
    wide: true,
    body: `<div class="pkg-form">
      <label class="fld"><span>等级名称 *</span><input id="tr-name" value="${esc(t.name)}" placeholder="如：黄金策略版"></label>
      <label class="fld"><span>徽章颜色</span><input id="tr-color" type="color" value="${esc(t.badgeColor || "#38bdf8")}"></label>
      <label class="fld"><span>每日免费 AI 评估次数</span><input id="tr-quota" type="number" min="0" max="1000" value="${t.dailyEvalQuota ?? 1}"></label>
      <label class="fld"><span>排序值（越小越靠前）</span><input id="tr-sort" type="number" value="${t.sortOrder ?? 10}"></label>
      <label class="fld wide"><span>说明文案</span><input id="tr-desc" value="${esc(t.description || "")}" placeholder="面向用户的等级权益简介"></label>
      <div class="wide perm-grid">
        <div class="perm-hd">功能权限开关矩阵（RBAC 前后端同步校验）</div>
        ${PERM_META.map(([k, l]) => `<label class="chk"><input type="checkbox" data-tp="${k}" ${t.permissions?.[k] ? "checked" : ""}><span>${l} <small class="muted">(${k})</small></span></label>`).join("")}
      </div>
      <label class="chk wide"><input type="checkbox" id="tr-def" ${t.isDefault ? "checked" : ""}><span>设为新用户默认等级（到期后也自动回落至默认等级）</span></label>
    </div>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "save", label: "保存等级", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "save") return false;
      const name = $("#tr-name", el).value.trim();
      if (!name) { toast("请填写等级名称", "err"); return true; }
      const permissions = {};
      el.querySelectorAll("[data-tp]").forEach((cb) => { permissions[cb.dataset.tp] = cb.checked; });
      payload = {
        name,
        badgeColor: $("#tr-color", el).value || "#38bdf8",
        description: $("#tr-desc", el).value.trim(),
        dailyEvalQuota: Math.max(0, Math.round(Number($("#tr-quota", el).value) || 0)),
        sortOrder: Math.round(Number($("#tr-sort", el).value) || 10),
        isDefault: $("#tr-def", el).checked,
        permissions,
      };
      return false;
    },
  });
  if (r.v === "save" && payload) {
    const res = existing ? await API.adminUpdateTier(existing.id, payload) : await API.adminCreateTier(payload);
    if (!res?.ok) { toast(res?.msg || "保存失败", "err"); return; }
    await refreshState();
    toast(existing ? "会员等级与权限已更新并即时生效" : "新会员等级已创建");
    render();
  }
}

// ---------------- packages CRUD ----------------
function packages() {
  const list = adm.packages.slice().sort((a, b) => (a.sortOrder - b.sortOrder) || (a.createdAt - b.createdAt));
  const tierNameOf = (tid) => adm.tiers.find((t) => t.id === tid)?.name || "—";
  return `<div class="ac">
    <div class="m-bar">
      <div><small>DYNAMIC PACKAGES</small><b>策略套餐与 AI 评估次数包管理（共 ${list.length} 档 · 在售 ${list.filter((p) => p.enabled).length} 档）</b><span>支持绑定自定义会员等级或创建「AI 评估次数包」</span></div>
      <div class="m-act"><button class="k-btn pri" data-x="pkgNew">+ 新建套餐档位</button></div>
    </div>
    <div class="tw"><table class="at">
      <thead><tr><th>排序</th><th>套餐名称 / 标签</th><th>类型</th><th>关联会员等级</th><th>售价 / 原价</th><th>天数 / 积分 / 评估次</th><th>状态</th><th>操作</th></tr></thead>
      <tbody>${list.map((p, idx) => `<tr class="${p.enabled ? "lv-row" : ""}">
        <td class="mono">${p.sortOrder} <button class="k-btn sm ghost" data-x="pkgMove" data-id="${p.id}" data-d="-1" ${idx === 0 ? "disabled" : ""}>↑</button> <button class="k-btn sm ghost" data-x="pkgMove" data-id="${p.id}" data-d="1" ${idx === list.length - 1 ? "disabled" : ""}>↓</button></td>
        <td><b>${esc(p.name)}</b>${p.badge ? ` <span class="tg ok">${esc(p.badge)}</span>` : ""}</td>
        <td>${esc(CYCLE_LABELS[p.cycleType] || p.cycleType)}</td>
        <td>${p.tierId ? `<span class="tg">${esc(tierNameOf(p.tierId))}</span>` : `<span class="muted">${p.cycleType === "eval_pack" ? "不改等级" : "按套餐类型"}</span>`}</td>
        <td><b>¥${Number(p.price).toLocaleString()}</b>${p.originalPrice > p.price ? ` <s class="muted">¥${Number(p.originalPrice).toLocaleString()}</s>` : ""}</td>
        <td class="mono">${p.validDays ? `${p.validDays}天` : "永久"} / +${Number(p.points).toLocaleString()}分 / <b class="up">+${p.evalCredits || 0}次评估</b></td>
        <td>${p.enabled ? '<span class="tg ok">已上架</span>' : '<span class="tg prot">已下架</span>'}</td>
        <td style="white-space:nowrap">
          <button class="k-btn sm ghost" data-x="pkgEdit" data-id="${p.id}">编辑</button>
          <button class="k-btn sm ghost" data-x="pkgToggle" data-id="${p.id}">${p.enabled ? "下架" : "上架"}</button>
          <button class="k-btn sm ghost danger" data-x="pkgDel" data-id="${p.id}">删除</button>
        </td>
      </tr>`).join("") || `<tr><td colspan="8" class="empty">暂无套餐，请点击右上角新建</td></tr>`}</tbody>
    </table></div>
  </div>`;
}

async function openPackageModal(existing = null) {
  const p = existing || {
    name: "", cycleType: "day", price: 68, originalPrice: 0, validDays: 1, points: 68,
    tierId: "", evalCredits: 0,
    badge: "", features: ["解锁当日全部赛事 AI 量化研判"], enabled: true, sortOrder: (adm.packages.length + 1) * 10,
  };
  let payload = null;
  const dialog = modal({
    kicker: existing ? "EDIT PACKAGE" : "NEW PACKAGE",
    title: existing ? `编辑套餐 · ${existing.name}` : "新建策略套餐 / AI 评估次数包",
    wide: true,
    body: `<div class="pkg-form">
      <label class="fld"><span>套餐名称 *</span><input id="pk-name" value="${esc(p.name)}" placeholder="如：AI 方案评估 10 次包"></label>
      <label class="fld"><span>周期 / 类型</span><select id="pk-cycle">${Object.entries(CYCLE_LABELS).map(([k, l]) => `<option value="${k}" ${p.cycleType === k ? "selected" : ""}>${l} (${k})</option>`).join("")}</select></label>
      <label class="fld"><span>关联会员等级（购买生效后自动切换）</span><select id="pk-tier"><option value="">按套餐类型自动确定</option>${adm.tiers.map((t) => `<option value="${esc(t.id)}" ${p.tierId === t.id ? "selected" : ""}>${esc(t.name)}（日免 ${t.dailyEvalQuota} 次）</option>`).join("")}</select></label>
      <label class="fld"><span>售价（元）*</span><input id="pk-price" type="number" step="0.01" min="0.01" value="${p.price}"></label>
      <label class="fld"><span>划线原价（元，选填，0 不显示）</span><input id="pk-orig" type="number" step="0.01" min="0" value="${p.originalPrice || 0}"></label>
      <label class="fld"><span>有效天数（永久套餐为 0）</span><input id="pk-days" type="number" min="0" value="${p.validDays ?? 1}"></label>
      <label class="fld"><span>赠送 / 解锁积分</span><input id="pk-pts" type="number" min="0" value="${p.points ?? 0}"></label>
      <label class="fld"><span>包含 / 赠送 AI 评估次数（永久有效）</span><input id="pk-ec" type="number" min="0" value="${p.evalCredits ?? 0}"></label>
      <label class="fld"><span>推荐标签（选填，如 推荐 / 超值）</span><input id="pk-badge" value="${esc(p.badge || "")}" placeholder="留空不显示标签"></label>
      <label class="fld"><span>排序值（越小越靠前）</span><input id="pk-sort" type="number" value="${p.sortOrder ?? 10}"></label>
      <label class="fld wide"><span>权益说明（每行一条）</span><textarea id="pk-feats" rows="4" placeholder="每行输入一条权益说明">${esc((p.features || []).join("\n"))}</textarea></label>
      <label class="chk wide"><input type="checkbox" id="pk-en" ${p.enabled !== false ? "checked" : ""}><span>启用上架（在前端策略套餐页与按次购买弹窗展示）</span></label>
    </div>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "save", label: "保存套餐", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "save") return false;
      const name = $("#pk-name", el).value.trim();
      const cycleType = $("#pk-cycle", el).value;
      const price = Number($("#pk-price", el).value);
      const validDays = permanent(cycleType) ? 0 : Math.max(0, Math.round(Number($("#pk-days", el).value) || 0));
      const evalCredits = Math.max(0, Math.round(Number($("#pk-ec", el).value) || 0));
      if (!name) { toast("请填写套餐名称", "err"); return true; }
      if (!Number.isFinite(price) || price <= 0) { toast("请填写正确的售价", "err"); return true; }
      if (cycleType === "eval_pack" && evalCredits < 1) { toast("AI 评估次数包必须包含至少 1 次评估额度", "err"); return true; }
      if (!permanent(cycleType) && validDays < 1) { toast("有效天数至少为 1 天", "err"); return true; }
      payload = {
        name,
        cycleType,
        tierId: cycleType === "eval_pack" ? "" : $("#pk-tier", el).value,
        price,
        originalPrice: Math.max(0, Number($("#pk-orig", el).value) || 0),
        validDays,
        points: Math.max(0, Math.round(Number($("#pk-pts", el).value) || 0)),
        evalCredits,
        badge: $("#pk-badge", el).value.trim(),
        sortOrder: Math.round(Number($("#pk-sort", el).value) || 10),
        features: $("#pk-feats", el).value.split(/\r?\n/).map((s) => s.trim()).filter(Boolean),
        enabled: $("#pk-en", el).checked,
      };
      return false;
    },
  });
  const cycle = $("#pk-cycle"), days = $("#pk-days"), tier = $("#pk-tier");
  const syncType = () => {
    days.disabled = permanent(cycle.value);
    if (days.disabled) days.value = 0;
    tier.disabled = cycle.value === "eval_pack";
    if (tier.disabled) tier.value = "";
  };
  cycle.addEventListener("change", syncType);
  syncType();
  const r = await dialog;
  if (r.v === "save" && payload) {
    const res = existing ? await API.adminUpdatePackage(existing.id, payload) : await API.adminCreatePackage(payload);
    if (!res?.ok) { toast(res?.msg || "保存失败", "err"); return; }
    if (!await refreshState()) { toast("套餐已保存，列表刷新失败", "err"); return; }
    toast(existing ? "套餐已更新并实时生效" : "新套餐已创建并实时生效");
    render();
  }
}

// ---------------- config ----------------
const COPY_NAMES = {
  trialWin: "试用期结束 · 盈利",
  trialLoss: "试用期结束 · 亏损（补分）",
  trialLossGrant: "试用期负增长 · 自动赠分弹窗",
  trialEnd: "试用期结束 · 提示选购套餐",
  recoveryWin: "扭亏为盈",
  packageWelcome: "套餐购买成功到账",
  subWelcome: "策略套餐生效通知",
  breaker: "冷静提示",
};
function config() {
  const c = adm.cfg;
  const num = (k, l, s, step = "1") => `<label class="cf"><span>${l}</span><input type="number" step="${step}" data-cfg="${k}" value="${c[k] ?? 0}"><small>${s}</small></label>`;
  const txt = (k, l, s, ph = "") => `<label class="cf"><span>${l}</span><input data-cfg="${k}" value="${esc(c[k] ?? "")}" placeholder="${esc(ph)}"><small>${s}</small></label>`;
  return `<div class="ad-g2">
    <div class="ac"><div class="ch"><h4>站点品牌与基础文案</h4><small>持久化至 SQLite · 全站实时联动</small></div><div class="cfg">
      ${txt("siteName", "站点中文名称", "同步更新浏览器标题、首页、分析台顶栏与清单", "稳茵量化风控沙盘")}
      ${txt("siteEnName", "站点英文 / 副品牌名", "显示在品牌图标下方与引擎 HUD", "WENYIN QUANT")}
      ${txt("siteSubtitle", "首页主副标题", "首屏大标题下方核心价值标语")}
      ${txt("siteTagline", "顶部公告标语", "官网顶部公告条展示文案")}
      ${txt("aiName", "AI 助手昵称", "用于弹窗模板变量 {ai}")}
      <label class="cf"><span>页脚与播报合规免责声明</span><textarea rows="3" data-cfg="footerDisclaimer">${esc(c.footerDisclaimer || "")}</textarea><small>同步展示在首页页脚与分析台顶部循环播报条</small></label>
    </div></div>

    <div class="ac"><div class="ch"><h4>轻量微信客服配置</h4><small>留空微信号与二维码时前端自动隐藏入口</small></div><div class="cfg">
      ${txt("csWechat", "客服微信号", "用户点击可一键复制添加", "如：WenYin_Quant")}
      ${txt("csHours", "服务时间说明", "展示在客服弹窗与侧栏按钮下方", "每日 09:00 – 23:00")}
      <label class="cf"><span>微信客服二维码（图片 URL 或 Base64）</span>
        <input data-cfg="csQr" id="adm-cs-qr" value="${esc(c.csQr || "")}" placeholder="粘贴图片 URL 或点击下方上传本地二维码">
        <div class="qr-up-row">
          <label class="k-btn sm ghost" style="cursor:pointer">上传二维码图片<input type="file" id="adm-qr-file" accept="image/*" hidden></label>
          <button type="button" class="k-btn sm ghost danger" data-x="clearQr">清空二维码</button>
          <div class="adm-qr-prev" id="adm-qr-prev">${c.csQr ? `<img src="${esc(c.csQr)}" alt="二维码预览">` : `<span class="muted">未设置二维码</span>`}</div>
        </div>
        <small>支持 PNG/JPG/WebP（自动转 Base64 存入数据库），无需额外图床</small>
      </label>
    </div></div>
  </div>

  <div class="ad-g2">
    <div class="ac"><div class="ch"><h4>试用期、赠分与小本金仓位策略</h4><small>实时作用于建档、AI 推荐卡片与计算器</small></div><div class="cfg">
      ${num("trialDays", "新用户免费试用天数", "新注册用户享有的试用周期天数")}
      ${num("defaultVirtualBudget", "初始虚拟体验金参考（元）", "建档提示与默认虚拟本金参考值", "100")}
      ${num("trialPoints", "新用户注册赠送积分", "默认 340 分（5 个比赛日额度）")}
      ${num("dayCost", "每日开启分析消耗积分", "单日解锁全赛事分析所需积分")}
      <label class="cf cf-chk"><span>试用期负增长自动赠分开关</span><input type="checkbox" data-cfg-bool="recoveryEnabled" ${c.recoveryEnabled ? "checked" : ""}><small>开启后，试用账户结算出现负增长时自动弹窗补充体验积分</small></label>
      ${num("recoveryPoints", "负增长单次补充积分", "弹窗确认后自动下发的积分数量")}
      ${num("recoveryLimit", "试用期负增长赠分上限次数", "最多自动补分次数（默认 3 次）")}
      ${num("defaultDrawdown", "系统默认回撤参考（%）", "用户建档不再填写回撤题，统一由本项默认值参与风控评估")}
      ${num("tighten", "回撤保护触发线（%）", "账户回撤达到该阈值时系统自动调低建议金额")}
      ${num("defaultStakePct", "默认推荐单笔比例（%）", "大中本金下的基准建议投入比例（默认 3%）", "0.5")}
      ${num("minStakeYuan", "单笔最低建议金额下限（元）", "避免 ¥1,000–¥3,000 小本金用户算出十几二十元（默认 120 元）", "10")}
      ${num("smallBankrollCapPct", "小本金安全封顶比例（%）", "小本金场景下确保单票金额不超过本金的安全上限（默认 12%）", "0.5")}
      ${num("trialDailyEvalQuota", "试用期默认每日赠送 AI 评估次数", "每日 00:00（北京时间）自动刷新，同步更新默认试用等级")}
      ${num("singleEvalPrice", "单次付费 AI 方案评估价格（元）", "用户免费次数用完后快捷按次购买价格（如 ¥9.9）", "0.1")}
    </div></div>

    <div class="ac"><div class="ch"><h4>AI 引擎与外部联网检索热配置</h4><small>支持常见中转站一键预设 · 遇 400/422 自动兼容重试 · 无需重启</small></div><div class="cfg">
      <div class="llm-presets">
        <div class="lp-hd"><b>常用平台一键填入预设</b><small>点击下方平台自动填入接口地址与推荐模型，只需粘贴 API Key 点「测试 AI 连接」并保存即可</small></div>
        <div class="lp-grid">${LLM_PRESETS.map((pr) => {
          const active = (c.llmProvider === pr.provider) && String(c.llmBaseUrl || "").includes(pr.baseUrl.replace(/^https?:\/\//, "").split("/")[0]);
          return `<button type="button" class="lp-pill ${active ? "on" : ""}" data-x="llmPreset" data-p="${pr.id}"><b>${esc(pr.label)}</b><small>${esc(pr.sub)}</small></button>`;
        }).join("")}</div>
      </div>
      <label class="cf cf-chk"><span>启用 AI 研判引擎</span><input type="checkbox" data-cfg-bool="llmEnabled" ${c.llmEnabled ? "checked" : ""}><small>启用后用于赛事解读、外部赛前情报检索与自选方案深度可行性诊断</small></label>
      <label class="cf"><span>AI 引擎 Provider 模式</span>
        <select id="adm-llm-prov" data-cfg="llmProvider">
          <option value="openai_compat" ${c.llmProvider !== "xai_grok" ? "selected" : ""}>openai_compat（DeepSeek / 通义千问 / OpenAI / Gemini 兼容）</option>
          <option value="xai_grok" ${c.llmProvider === "xai_grok" ? "selected" : ""}>xai_grok（xAI Grok 原生 Web + X/Twitter 联网搜索）</option>
        </select>
        <small>切换至 xai_grok 后，刷新外部赛前情报将自动调用 xAI /v1/responses 挂载 web_search + x_search</small>
      </label>
      ${txt("llmBaseUrl", "API Base URL", "OpenAI兼容如 https://api.deepseek.com/v1 · Grok 默认 https://api.x.ai/v1", c.llmProvider === "xai_grok" ? "https://api.x.ai/v1" : "https://api.deepseek.com/v1")}
      <label class="cf"><span>API Key ${c.llmHasKey ? `<em class="tg ok">已配置 ${esc(c.llmApiKeyMasked || "****")}</em>` : `<em class="tg">未配置</em>`}</span>
        <input type="password" id="adm-llm-key" data-cfg="llmApiKey" value="" autocomplete="new-password" placeholder="${c.llmHasKey ? "已安全存储，留空保存不会覆盖旧 Key；填入新 Key 可替换" : "请输入 API Key（OpenAI / DeepSeek / xAI）"}">
        <small>密钥仅存于服务端 SQLite，前端公开接口永不下发</small>
      </label>
      ${txt("llmModel", "模型名称", "如 deepseek-chat / qwen-plus / grok-4-fast", c.llmProvider === "xai_grok" ? "grok-4-fast" : "deepseek-chat")}
      <label class="cf"><span>全局附加风格词（选填）</span><textarea rows="2" data-cfg="llmSystemPrompt" placeholder="选填：如强调节奏对比、语气简洁克制">${esc(c.llmSystemPrompt || "")}</textarea><small>追加至各 AI 场景指令末尾，统一调节输出文风与分析侧重</small></label>
      <details class="llm-adv">
        <summary><span>高级：分场景系统 Prompt 模板配置</span><small>默认折叠 · 点击展开可独立定制三类 AI 指令</small></summary>
        <div class="llm-adv-body">
          <div class="llm-pt">
            <div class="llm-pt-hd"><label for="adm-pm-match">1. 赛前四宫格深度解读 Prompt</label><button type="button" class="k-btn sm ghost" data-x="resetPrompt" data-k="llmPromptMatch">恢复推荐默认</button></div>
            <textarea id="adm-pm-match" rows="6" data-cfg="llmPromptMatch">${esc(c.llmPromptMatch || adm.llmDefaults?.llmPromptMatch || "")}</textarea>
            <small>控制「AI 解读」4 张卡片与「赛前看点」的角色定位、文风及分析侧重（JSON 输出结构由后端自动校验保护）</small>
          </div>
          <div class="llm-pt">
            <div class="llm-pt-hd"><label for="adm-pm-eval">2. 自选方案 AI 可行性评估 Prompt</label><button type="button" class="k-btn sm ghost" data-x="resetPrompt" data-k="llmPromptEval">恢复推荐默认</button></div>
            <textarea id="adm-pm-eval" rows="5" data-cfg="llmPromptEval">${esc(c.llmPromptEval || adm.llmDefaults?.llmPromptEval || "")}</textarea>
            <small>控制用户点击「AI 评估方案可行性」时的评估视角、风控措辞与风险点生成风格</small>
          </div>
          <div class="llm-pt">
            <div class="llm-pt-hd"><label for="adm-pm-intel">3. 外部赛前情报检索 / Grok Prompt</label><button type="button" class="k-btn sm ghost" data-x="resetPrompt" data-k="llmPromptIntel">恢复推荐默认</button></div>
            <textarea id="adm-pm-intel" rows="4" data-cfg="llmPromptIntel">${esc(c.llmPromptIntel || adm.llmDefaults?.llmPromptIntel || "")}</textarea>
            <small>控制外部新闻检索或 xAI Grok 搜索摘要的提取重点（修改后点击页面底部「保存并生效」）</small>
          </div>
        </div>
      </details>
      <div class="llm-acts">
        <button type="button" class="k-btn ghost" data-x="llmTest">测试 AI 连接</button>
        <button type="button" class="k-btn ghost" data-x="intelRefreshAll">一键刷新外部赛前情报</button>
        <button type="button" class="k-btn pri" data-x="llmGenAll">批量更新赛前 AI 研判</button>
      </div>
      <div id="adm-llm-res" class="llm-res"></div>
    </div></div>
  </div>

  <div class="ac">
    <div class="m-bar">
      <div><small>CUSTOM EXTERNAL INTEL SOURCES</small><b>预置与自定义外部新闻 / 推特(X) / 公开 RSS 信息源（共 ${adm.intelSources.length} 条 · 已启用 ${adm.intelSources.filter((x) => x.enabled).length} 条）</b><span>启用前确认可以在产品内使用并能读取近期报道。栏目首页不作为情报，来源不可用时不要补写未经核实的首发或伤停。</span></div>
      <div class="m-act"><button type="button" class="k-btn ghost" data-x="intelRefreshAll">更新未完赛场次的外部情报</button><button type="button" class="k-btn pri" data-x="srcNew">+ 新增外部信息源</button></div>
    </div>
    ${SRC_GROUPS.map(([gk, gTitle, gDesc]) => {
      const items = adm.intelSources.filter((s) => intelSourceGroup(s) === gk);
      const enCnt = items.filter((s) => s.enabled).length;
      return `<div class="src-grp">
        <div class="src-grp-hd"><b>${esc(gTitle)}</b><span>已启用 ${enCnt}/${items.length} 条 · ${esc(gDesc)}</span></div>
        <div class="tw"><table class="at">
          <thead><tr><th>名称</th><th>域名 / URL / X 账号</th><th>说明</th><th>状态</th><th>操作</th></tr></thead>
          <tbody>${items.map((s) => `<tr class="${s.enabled ? "lv-row" : ""}">
            <td><b>${esc(s.name)}</b></td>
            <td class="mono">${esc(s.value)}</td>
            <td><small>${esc(s.note || "—")}</small></td>
            <td>${s.enabled ? '<span class="tg ok">已启用</span>' : '<span class="tg prot">已停用</span>'}</td>
            <td style="white-space:nowrap">
              <button type="button" class="k-btn sm ghost" data-x="srcToggle" data-id="${esc(s.id)}">${s.enabled ? "停用" : "启用"}</button>
              <button type="button" class="k-btn sm ghost" data-x="srcEdit" data-id="${esc(s.id)}">编辑</button>
              <button type="button" class="k-btn sm ghost danger" data-x="srcDel" data-id="${esc(s.id)}">删除</button>
            </td>
          </tr>`).join("") || `<tr><td colspan="5" class="empty">该分组暂无信息源，可点击右上角新增</td></tr>`}</tbody>
        </table></div>
      </div>`;
    }).join("")}
  </div>

  <div class="ac"><div class="ch"><h4>弹窗文案</h4><small>可用变量：{name} {ret} {dd} {net} {low} {initial} {points} {remain} {pkgName} {until} {ai} {amount} {times}</small></div>
    <div class="copies">${Object.entries(c.copy).map(([k, [t, b]]) => `<div class="cp"><small>${COPY_NAMES[k] || k}</small><input data-copy="${k}" data-i="0" value="${esc(t)}"><textarea data-copy="${k}" data-i="1" rows="3">${esc(b)}</textarea></div>`).join("")}</div></div>
  <div class="cfg-bar"><button class="k-btn ghost" data-x="cfgReset">恢复默认</button><button class="k-btn pri" data-x="cfgSave">保存并生效</button></div>`;
}

// ---------------- orders (dynamic packages + manual QR audit) ----------------
function orders() {
  const { paid, groups, cents } = orderSummary(adm.orders);
  const list = adm.orders.filter(o => orderType === "all" || o.status === orderType || orderCategory(o) === orderType);
  const stBadge = st => `<span class="tg ${st === "paid" ? "ok" : st === "rejected" ? "prot" : "warn"}">${ORDER_STATUS[st] || esc(st)}</span>`;
  const types = Object.entries(ORDER_LABELS).filter(([k]) => groups[k] || adm.orders.some(o => orderCategory(o) === k));
  const filters = [["all", "全部"], ...Object.entries(ORDER_STATUS), ...types];
  const byType = types.map(([k, label]) => {
    const { cents = 0, count = 0 } = groups[k] || {};
    return `<div class="ak"><small>${label}</small><b>¥${money(cents / 100)}</b><span>${count} 笔已付</span></div>`;
  }).join("");
  const benefits = o => [
    o.points && `+${o.points} 积分`, o.evalCredits && `+${o.evalCredits} 次评估`,
    o.validDays && `+${o.validDays} 天`, o.unlockDate && `目标日 ${esc(o.unlockDate)}`
  ].filter(Boolean).join(" / ") || "—";
  return `<div class="ak-row">${byType}<div class="ak hl"><small>实收合计</small><b>¥${money(cents / 100)}</b><span>${paid.length} 笔已付 · 共 ${adm.orders.length} 笔</span></div></div>
  <div class="ac"><div class="crm-bar"><div class="fchips">${filters.map(([k, l]) => `<button class="chip ${orderType === k ? "on" : ""}" data-x="ot" data-v="${k}">${l}</button>`).join("")}</div></div>
  <div class="tw"><table class="at"><thead><tr><th>订单号</th><th>用户</th><th>套餐名称 / 渠道</th><th>金额</th><th>订单权益</th><th>下单时间</th><th>状态</th><th>操作</th></tr></thead><tbody>
  ${list.map((o) => `<tr class="lv-row"><td class="mono">${esc(o.id)}</td><td>${esc(o.name)}</td><td><b>${esc(T(o))}</b> <small class="muted">(${o.provider}/${o.channel})</small></td><td><b>¥${Number(o.amount).toLocaleString()}</b></td><td>${benefits(o)}</td><td>${date(o.at)}</td><td>${stBadge(o.status)}</td>
    <td>${(o.status === "pending" || o.status === "review") ? `<button class="k-btn sm pri" data-x="ordApprove" data-id="${o.id}">审核到账</button> <button class="k-btn sm ghost danger" data-x="ordReject" data-id="${o.id}">驳回</button>` : '<span class="muted">—</span>'}</td></tr>`).join("") || `<tr><td colspan="8" class="empty">暂无订单记录</td></tr>`}
  </tbody></table></div></div>`;
}

// ---------------- matches (with per-match AI generation status & trigger!) ----------------
function matches() {
  const u = focusUser();
  // Schedule sync and score calibration are independent of user enrollment.
  const genN = adm.matches.filter((x) => x.llmGenerated).length;
  const uDate = u?.currentDate || DAYS[u?.day]?.date || "";
  const uDayInfo = E.dayInfo(uDate);
  return `<div class="ac"><div class="m-bar"><div><small>目标结算用户</small><b>${esc(u?.name || "暂无注册用户")}</b><span>${u ? `竞彩日 ${uDayInfo.label} ${uDayInfo.wd}` : "可先同步赛事和校准赛果"} · AI 报告已生成 ${genN}/${adm.matches.length} 场</span></div>
    <div class="m-act">
      <button class="k-btn ghost ${adm.demoMatchCount ? "danger" : ""}" data-x="cleanupDemo" ${adm.demoMatchCount ? "" : "disabled"} title="仅清理旧版 20 场演示种子赛事，不影响真实体彩场次和用户账本">${adm.demoMatchCount ? `清理旧演示赛事 (${adm.demoMatchCount}场)` : "无旧演示赛事"}</button>
      <button class="k-btn ghost" data-x="llmGenAll">更新赛前研判</button><button class="k-btn ghost" data-x="syncNow">同步公开 SP</button><button class="k-btn ghost" data-x="settleDay" ${u ? "" : "disabled"}>结算当日赛果</button><button class="k-btn pri" data-x="next" ${!u || !E.hasNextDay(u) ? "disabled" : ""}>推进到下一比赛日</button></div></div>
  <div class="tw"><table class="at"><thead><tr><th>竞彩编号</th><th>赛事</th><th>对阵</th><th>开赛（北京时间）</th><th>胜/平/负 SP</th><th>半场</th><th>全场</th><th>AI 报告状态</th><th>结算</th></tr></thead><tbody>
  ${adm.matches.map((sm) => {
    const m = MATCHES[sm.id] || sm;
    const llmGen = Boolean(sm.llmGenerated);
    const voided = E.isVoided(sm);
    const confirmed = !voided && Boolean(sm.resultCalibrated || sm.settled);
    const hasHalf = confirmed && sm.htKnown !== false;
    const stage = voided ? "已取消" : confirmed ? "已完赛" : sm.meta?.liveStatus || (E.matchState(m) === "closed" ? "已停售" : sm.stage);
    const prices = sm.meta?.quotedPlays?.spf === false ? "胜平负未开" : sm.odds.spf.map(o => o.toFixed(2)).join(" / ");
    const r = resOf(m), st = u?.settled.includes(sm.id), mDate = sm.matchDate || DAYS[sm.day]?.date || "", today = mDate === uDate;
    return `<tr class="${today ? "lv-row" : ""}"><td class="mono">${sm.no}</td><td>${esc(sm.league)} · ${esc(stage)}</td><td>${flag(sm.home)} ${esc(sm.homeName || team(sm.home))} <span class="muted">vs</span> ${flag(sm.away)} ${esc(sm.awayName || team(sm.away))}</td><td class="mono">${sm.ko}</td><td class="mono">${prices}</td>
      ${voided ? '<td colspan="2">赛事已取消</td>' : `<td><span class="sc"><input data-sc="${sm.id}" data-k="ht" data-i="0" value="${hasHalf ? r.ht[0] : ""}">:<input data-sc="${sm.id}" data-k="ht" data-i="1" value="${hasHalf ? r.ht[1] : ""}"></span></td>
      <td><span class="sc"><input data-sc="${sm.id}" data-k="ft" data-i="0" value="${confirmed ? r.ft[0] : ""}">:<input data-sc="${sm.id}" data-k="ft" data-i="1" value="${confirmed ? r.ft[1] : ""}"></span>
        <button class="k-btn sm ghost" data-x="saveScore" data-m="${sm.id}">确认比分</button>
        ${!sm.isDemo && !confirmed ? `<button class="k-btn sm ghost" data-x="voidMatch" data-m="${sm.id}">赛事作废</button>` : ""}</td>`}
      <td style="white-space:nowrap">${llmGen ? '<span class="tg ok">AI 已生成</span>' : '<span class="tg">未生成</span>'} <button class="k-btn sm ghost" data-x="llmGenOne" data-m="${sm.id}">${llmGen ? "重生成" : "生成 AI"}</button> ${sm.liveIntel ? `<span class="tg ok" title="${esc(sm.liveIntel.cacheDate)}">实时情报✓</span>` : ""} <button class="k-btn sm ghost" data-x="intelRefreshOne" data-m="${sm.id}">刷新情报</button></td>
      <td>${voided ? "已作废" : confirmed && !hasHalf ? "待补半场" : st ? '<span class="up">已结算</span>' : !confirmed ? '<span class="muted">待录赛果</span>' : !u ? "已校准" : mDate <= uDate ? `<button class="k-btn sm ghost" data-x="settleM" data-m="${sm.id}">结算</button>` : '<span class="muted">未开赛</span>'}</td></tr>`;
  }).join("") || `<tr><td colspan="9" class="empty">当前暂无在售竞彩赛事，请点击上方「同步公开 SP」获取最新官方赛程</td></tr>`}
  </tbody></table></div><p class="hint">赛前研判同步更新战术看点与四栏解读。批量更新仅处理新增场次和依据发生变化的场次。</p></div>`;
}

// ---------------- events ----------------
async function onSubmit(e) {
  if (e.target.id !== "adm-login-form") return;
  e.preventDefault();
  const username = $("#adm-user")?.value?.trim() || "";
  const password = $("#adm-pass")?.value || "";
  const res = await API.adminLogin(username, password);
  if (!res?.ok) { toast(res?.msg || "登录失败", "err"); return; }
  toast("管理员登录成功");
  await refreshState();
  return render();
}

async function onClick(e) {
  const b = e.target.closest("[data-x]");
  if (!b || b.tagName === "SELECT") return;
  const x = b.dataset.x, u = focusUser();
  switch (x) {
    case "expLoad": return loadExperiments(b.dataset.slot);
    case "expInspect": return inspectExperiment(b.dataset.id, true);
    case "expSwitch": return switchExperiment(b);
    case "logout": await API.adminLogout(); adm.authed = false; toast("已退出管理后台"); renderLogin($("#admin")); break;
    case "cf": crmFilter = b.dataset.v; render(); break;
    case "ot": orderType = b.dataset.v; render(); break;
    case "follow": follow(b.dataset.id); break;
    case "open": detail = b.dataset.id; location.hash = "#admin/users"; break;
    case "pick": detail = b.dataset.id; render(); break;
    case "tierNew": await openTierModal(null); break;
    case "tierEdit": {
      const t = adm.tiers.find((y) => y.id === b.dataset.id);
      if (t) await openTierModal(t);
      break;
    }
    case "tierDel": {
      const t = adm.tiers.find((y) => y.id === b.dataset.id);
      if (!t) break;
      const r = await modal({
        kicker: "DELETE TIER", title: `删除会员等级「${t.name}」`,
        body: `<p>删除后，属于该等级的用户将自动迁移至默认等级。确认删除吗？</p>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认删除", cls: "pri" }],
      });
      if (r.v === "ok") {
        const res = await API.adminDeleteTier(t.id);
        if (!res?.ok) { toast(res?.msg || "删除失败", "err"); break; }
        await refreshState();
        toast("会员等级已删除"); render();
      }
      break;
    }
    case "setTier": {
      const t = adm.users.find((y) => y.id === b.dataset.id);
      if (!t) break;
      let payload = null;
      const r = await modal({
        kicker: "ASSIGN USER TIER", title: `调整会员等级与评估额度 · ${esc(t.name)}`,
        body: `<label class="fld">基础会员等级（永久次卡单独保留）<select id="ut-tid">${adm.tiers.map((x) => `<option value="${esc(x.id)}" ${(t.baseTierId || t.tierId) === x.id ? "selected" : ""}>${esc(x.name)}（每日免费 ${x.dailyEvalQuota} 次）</option>`).join("")}</select></label>
          <label class="fld">到期日期（YYYY-MM-DD，留空表示不限时）<input id="ut-sub" value="${esc(t.subUntil || "")}" placeholder="如 2027-01-31，留空为长期有效"></label>
          <label class="fld">付费 AI 评估次数余额<input id="ut-ec" type="number" min="0" value="${t.evalCredits ?? 0}"></label>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认保存", cls: "pri" }],
        onAction: (v, el) => {
          if (v !== "ok") return false;
          payload = {
            tierId: $("#ut-tid", el).value,
            subUntil: $("#ut-sub", el).value.trim(),
            evalCredits: Math.max(0, Math.round(Number($("#ut-ec", el).value) || 0)),
          };
          return false;
        },
      });
      if (r.v === "ok" && payload) {
        const res = await API.adminSetUserTier(t.id, payload);
        if (!res?.ok) { toast(res?.msg || "保存失败", "err"); break; }
        await refreshState();
        toast("用户会员等级与评估额度已更新"); render();
      }
      break;
    }
    case "srcNew": await openIntelSourceModal(null); break;
    case "srcEdit": {
      const s = adm.intelSources.find((y) => y.id === b.dataset.id);
      if (s) await openIntelSourceModal(s);
      break;
    }
    case "srcToggle": {
      const s = adm.intelSources.find((y) => y.id === b.dataset.id);
      if (!s) break;
      const res = await API.adminUpdateIntelSource(s.id, { ...s, enabled: !s.enabled });
      if (!res?.ok) { toast(res?.msg || "操作失败", "err"); break; }
      await refreshState();
      toast(s.enabled ? `已停用信息源「${s.name}」` : `已启用信息源「${s.name}」`);
      render(); break;
    }
    case "srcDel": {
      const s = adm.intelSources.find((y) => y.id === b.dataset.id);
      if (!s) break;
      const res = await API.adminDeleteIntelSource(s.id);
      if (!res?.ok) { toast(res?.msg || "删除失败", "err"); break; }
      await refreshState();
      toast("信息源已删除"); render(); break;
    }
    case "intelRefreshAll": {
      b.disabled = true;
      toast("正在刷新外部赛前情报（当天已采集的比赛沿用现有内容）…");
      const res = await API.adminRefreshIntel({});
      b.disabled = false;
      if (!res?.ok) { toast(res?.msg || "刷新失败", "err"); break; }
      await refreshState();
      toast(`外部情报刷新完成：新抓取 ${res.refreshed} 场 · 命中缓存 ${res.cached} 场${res.failed ? ` · 失败 ${res.failed} 场` : ""}`);
      render(); break;
    }
    case "intelRefreshOne": {
      const mid = Number(b.dataset.m);
      b.disabled = true;
      toast("正在强制刷新该场次外部赛前情报…");
      const res = await API.adminRefreshIntel({ matchId: mid, force: true });
      b.disabled = false;
      if (!res?.ok) { toast(res?.msg || "刷新失败", "err"); break; }
      await refreshState();
      toast(res.refreshed ? "该场次外部赛前情报已刷新并入库缓存" : (res.errors?.[0] || "未更新"), res.refreshed ? "" : "err");
      render(); break;
    }
    case "pkgNew": await openPackageModal(null); break;
    case "pkgEdit": {
      const p = adm.packages.find((y) => y.id === b.dataset.id);
      if (p) await openPackageModal(p);
      break;
    }
    case "pkgToggle": {
      const p = adm.packages.find((y) => y.id === b.dataset.id);
      if (!p) break;
      const res = await API.adminUpdatePackage(p.id, { ...p, enabled: !p.enabled });
      if (!res?.ok) { toast(res?.msg || "操作失败", "err"); break; }
      if (!await refreshState()) { toast("套餐状态已变更，列表刷新失败", "err"); break; }
      toast(p.enabled ? `已下架「${p.name}」` : `已上架「${p.name}」`);
      render(); break;
    }
    case "pkgMove": {
      const res = await API.adminMovePackage(b.dataset.id, Number(b.dataset.d));
      if (!res?.ok) { toast(res?.msg || "排序失败", "err"); break; }
      if (!await refreshState()) { toast("排序已保存，列表刷新失败", "err"); break; }
      toast("套餐排序已更新"); render(); break;
    }
    case "pkgDel": {
      const p = adm.packages.find((y) => y.id === b.dataset.id);
      if (!p) break;
      const r = await modal({
        kicker: "DELETE PACKAGE", title: `删除套餐「${p.name}」`,
        body: `<p>确认删除该策略套餐档位吗？已支付的历史订单记录不受影响。</p>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认删除", cls: "pri" }],
      });
      if (r.v === "ok") {
        const res = await API.adminDeletePackage(p.id);
        if (!res?.ok) { toast(res?.msg || "删除失败", "err"); break; }
        if (!await refreshState()) { toast("套餐已删除，列表刷新失败", "err"); break; }
        toast("套餐已删除"); render();
      }
      break;
    }
    case "resetPrompt": {
      const k = b.dataset.k;
      const el = document.querySelector(`[data-cfg="${k}"]`);
      const defVal = adm.llmDefaults?.[k] || "";
      if (el) {
        el.value = defVal;
        el.dispatchEvent(new Event("input", { bubbles: true }));
        toast("已恢复推荐默认 Prompt，请点击底部「保存并生效」");
      }
      break;
    }
    case "clearQr": {
      const inp = $("#adm-cs-qr");
      if (inp) { inp.value = ""; inp.dispatchEvent(new Event("input", { bubbles: true })); }
      break;
    }
    case "llmTest": {
      const box = $("#adm-llm-res");
      const provider = document.querySelector('[data-cfg="llmProvider"]')?.value || "openai_compat";
      const baseUrl = document.querySelector('[data-cfg="llmBaseUrl"]')?.value?.trim() || "";
      const apiKey = document.querySelector('[data-cfg="llmApiKey"]')?.value?.trim() || "";
      const model = document.querySelector('[data-cfg="llmModel"]')?.value?.trim() || "";
      if (box) box.innerHTML = `<span class="muted">正在测试 ${provider === "xai_grok" ? "xAI Grok" : "AI"} 接口连通性…</span>`;
      b.disabled = true;
      const res = await API.adminTestLLM({ provider, baseUrl, apiKey, model });
      b.disabled = false;
      if (res?.ok) {
        toast(`AI 连接成功（${res.latencyMs}ms）`);
        if (box) box.innerHTML = `<span class="up">✓ 连接成功 · 模型 ${esc(res.model)} · 耗时 ${res.latencyMs}ms · 回复：${esc(res.reply || "OK")}</span>`;
      } else {
        toast(res?.msg || "AI 连接测试失败", "err");
        if (box) box.innerHTML = `<span class="down">✕ 测试失败：${esc(res?.msg || "请检查 Base URL / API Key / 模型名")}</span>`;
      }
      break;
    }
    case "llmGenAll": {
      b.disabled = true;
      toast("正在检查未开赛场次，补齐缺失报告并更新依据有变化的研判…");
      const res = await API.adminGenerateLLM({});
      b.disabled = false;
      if (!res?.ok) { toast(res?.msg || "AI 生成失败，请先在系统配置启用并配置 API Key", "err"); break; }
      await refreshState();
      toast(`AI 研判更新完成：已发布 ${res.generated} 场，跳过 ${res.skipped} 场${res.failed ? `，失败 ${res.failed} 场` : ""}`);
      const box = $("#adm-llm-res");
      if (box) box.innerHTML = `<span class="up">✓ 批量更新完成：已发布 ${res.generated} 场 / 跳过 ${res.skipped} 场${res.failed ? ` / 失败 ${res.failed} 场` : ""}</span>`;
      render(); break;
    }
    case "llmGenOne": {
      const mid = Number(b.dataset.m);
      b.disabled = true;
      toast("正在调用 AI 生成该场战术看点与 4 宫格情报…");
      const res = await API.adminGenerateLLM({ matchId: mid, force: true });
      b.disabled = false;
      if (!res?.ok) { toast(res?.msg || "AI 生成失败，请检查系统配置中的 AI 引擎设置", "err"); break; }
      await refreshState();
      toast(res.generated ? "该场 AI 战术与 4 宫格情报已更新入库" : (res.errors?.[0] || "生成未完成"), res.generated ? "" : "err");
      render(); break;
    }
    case "grant": {
      const t = adm.users.find((y) => y.id === b.dataset.id);
      if (!t) break;
      let delta = 0, note = "人工调整";
      const r = await modal({
        title: `调整积分 · ${esc(t.name)}`,
        body: `<label class="fld">调整数量（负数为扣减）<input id="gp" type="number" value="68"></label><label class="fld">备注<input id="gn" value="人工调整"></label>`,
        actions: [{ v: "ok", label: "确认", cls: "pri" }],
        onAction: (v, el) => {
          delta = Math.round(Number($("#gp", el).value));
          note = $("#gn", el).value || "人工调整";
          if (!delta) { toast("请输入非零整数", "err"); return true; }
          return false;
        },
      });
      if (r.v === "ok") {
        const res = await API.adminGrantPoints(t.id, delta, note);
        if (!res?.ok) { toast(res?.msg || "调整失败", "err"); break; }
        await refreshState();
        toast("积分调整已写入数据库");
        render();
      }
      break;
    }
    case "settleBet": {
      const t = adm.users.find((y) => y.id === b.dataset.id);
      const bet = t?.bets?.find((y) => y.id === b.dataset.b);
      if (!bet) break;
      const mids = [...new Set(bet.legs.map((l) => l.m))];
      const res = await API.adminSettleUser(t.id, mids);
      if (!res?.ok) { toast(res?.msg || "结算失败", "err"); break; }
      await refreshState();
      toast("已按赛果结算"); render(); break;
    }
    case "settleUserDay": {
      const res = await API.adminSettleUser(b.dataset.id, []);
      if (!res?.ok) { toast(res?.msg || "结算失败", "err"); break; }
      await refreshState();
      toast("已结算该用户当日赛果"); render(); break;
    }
    case "settleM": {
      if (!u) break;
      const res = await API.adminSettleUser(u.id, [Number(b.dataset.m)]);
      if (!res?.ok) { toast(res?.msg || "结算失败", "err"); break; }
      await refreshState();
      toast("单场赛果已结算"); render(); break;
    }
    case "settleDay": {
      if (!u) break;
      const res = await API.adminSettleUser(u.id, []);
      if (!res?.ok) { toast(res?.msg || "结算失败", "err"); break; }
      await refreshState();
      toast("当日赛果已结算"); render(); break;
    }
    case "next": {
      if (!u) break;
      const res = await API.adminAdvanceUser(u.id);
      if (!res?.ok) { toast(res?.msg || "推进失败", "err"); break; }
      await refreshState();
      toast("已推进到下一比赛日"); render(); break;
    }
    case "voidMatch": {
      const mid = Number(b.dataset.m), m = adm.matches.find(x => x.id === mid);
      if (!m || E.isVoided(m) || m.settled || m.resultCalibrated) break;
      const choice = await modal({
        title: "确认赛事作废",
        body: `<p>${esc(m.matchDate)} · ${esc(m.no)} · ${esc(m.homeName)} vs ${esc(m.awayName)}</p><p>核对正式取消公告后确认。作废将释放本场单独投入，涉及其他场次的组合转入待核。延期赛事保留原单。</p>`,
        actions: [{ v: "__close", label: "返回", cls: "ghost" }, { v: "ok", label: "确认作废", cls: "pri" }],
      });
      if (choice.v !== "ok") break;
      b.disabled = true;
      try {
        const res = await API.adminVoidMatch(mid);
        if (!res?.ok) { toast(res?.msg || "请刷新赛事状态", "err"); break; }
        await refreshState(); toast("赛事已作废，账本已更新"); render();
      } finally { b.disabled = false; }
      break;
    }
    case "saveScore": {
      const row = b.closest("tr");
      const score = (part) => [0, 1].map(i => row.querySelector(`[data-k="${part}"][data-i="${i}"]`).value.trim());
      const ht = score("ht"), ft = score("ft");
      if (![...ht,...ft].every(v => /^\d{1,2}$/.test(v)) || ht.some((n,i) => +n > +ft[i])) {
        toast("请完整填写比分，半场进球不能超过全场", "err"); break;
      }
      b.disabled = true;
      try {
        const res = await API.adminCalibrateMatch(Number(b.dataset.m), ft.map(Number), ht.map(Number));
        if (!res?.ok) { toast(res?.msg || "比分保存失败", "err"); break; }
        await refreshState();
        toast("半场及全场比分已校准"); render();
      } finally { b.disabled = false; }
      break;
    }
    case "quickPendingOrders": {
      orderType = "review";
      page = "orders";
      location.hash = "#admin/orders";
      render();
      break;
    }
    case "quickRefreshAllAI": {
      if (quickOpsBusy) break;
      quickOpsBusy = true;
      quickOpsMsg = "步骤 1/2：正在采集外部赛前情报（当天已采集的比赛沿用现有内容）…";
      render();
      const parts = [];
      const ir = await API.adminRefreshIntel({});
      if (ir?.ok) {
        parts.push(`外部情报：新抓取 ${ir.refreshed || 0} 场、命中缓存 ${ir.cached || 0} 场${ir.failed ? `、失败 ${ir.failed} 场` : ""}`);
      } else {
        parts.push(`外部情报：${ir?.msg || "刷新未完成"}`);
      }
      if (adm.llmEnabled) {
        quickOpsMsg = `步骤 2/2：${parts[0]}；正在检查赛前资料，按变化更新 AI 深度解读…`;
        render();
        const gr = await API.adminGenerateLLM({});
        if (gr?.ok) {
          parts.push(`AI 解读：已发布 ${gr.generated || 0} 场、跳过 ${gr.skipped || 0} 场${gr.failed ? `、失败 ${gr.failed} 场` : ""}`);
        } else {
          parts.push(`AI 解读：${gr?.msg || "未生成"}`);
        }
      } else {
        parts.push("AI 解读：未启用大模型 Key（可在「系统配置」一键选择平台预设并填入 Key）");
      }
      quickOpsBusy = false;
      await refreshState();
      quickOpsMsg = "✓ 全部刷新完成 · " + parts.join(" ｜ ");
      toast(parts.join(" · "));
      render();
      break;
    }
    case "llmPreset": {
      const pr = LLM_PRESETS.find((x) => x.id === b.dataset.p);
      if (!pr) break;
      const provEl = document.querySelector('[data-cfg="llmProvider"]');
      const urlEl = document.querySelector('[data-cfg="llmBaseUrl"]');
      const modEl = document.querySelector('[data-cfg="llmModel"]');
      const enEl = document.querySelector('[data-cfg-bool="llmEnabled"]');
      if (provEl) provEl.value = pr.provider;
      if (urlEl) urlEl.value = pr.baseUrl;
      if (modEl) modEl.value = pr.model;
      if (enEl) enEl.checked = true;
      document.querySelectorAll(".lp-pill").forEach((el) => el.classList.toggle("on", el.dataset.p === pr.id));
      const box = $("#adm-llm-res");
      if (box) box.innerHTML = `<span class="up">已填入「${esc(pr.label)}」预设（${esc(pr.baseUrl)} · ${esc(pr.model)}），请粘贴 API Key 后点击「测试 AI 连接」，通过后点页面底部「保存并生效」。</span>`;
      $("#adm-llm-key")?.focus();
      toast(`已填入 ${pr.label} 预设，请粘贴 API Key 后测试连接`);
      break;
    }
    case "cleanupDemo": {
      const r = await modal({
        kicker: "CLEANUP DEMO FIXTURES",
        title: `清理旧版演示赛事（共 ${adm.demoMatchCount} 场）`,
        body: `<p>仅清理旧版内置的 <b>${adm.demoMatchCount} 场演示种子赛事</b>（ID 0–19）及其演示快照，<strong>不会删除</strong>体彩同步的真实赛事、真实用户账本与历史投注记录。确认清理吗？</p>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认清理旧演示赛事", cls: "pri" }],
      });
      if (r.v === "ok") {
        const res = await API.adminCleanupDemoMatches();
        if (!res?.ok) { toast(res?.msg || "清理失败", "err"); break; }
        await refreshState();
        quickOpsMsg = `✓ 已清理 ${res.deleted || 0} 场旧演示赛事，当前库内剩余 ${adm.matches.length} 场真实赛事。`;
        toast(`已安全清理 ${res.deleted || 0} 场旧演示赛事`);
        render();
      }
      break;
    }
    case "syncSports": {
      if (quickOpsBusy) break;
      quickOpsBusy = true;
      quickOpsMsg = "正在同步 ESPN 球队队徽/积分榜/近况/历史赛果与 API-Football 伤停数据…";
      render();
      const res = await API.adminSyncSports(false);
      quickOpsBusy = false;
      if (!res?.ok) {
        quickOpsMsg = `✕ 体育数据同步失败：${res?.msg || "请检查网络"}`;
        toast(res?.msg || "同步失败", "err");
        render(); break;
      }
      await refreshState();
      const st = res.stats || {};
      quickOpsMsg = `✓ 体育数据同步完成 · 匹配球队 ${st.teamsMatched || 0}/${st.teamsTotal || 0} · 赛果校准 ${st.resultsUpdated || 0} 场 · 伤停 ${st.injuriesSynced || 0} 条 · 增强场次 ${st.matchesEnriched || 0}`;
      toast("体育数据同步完成");
      render(); break;
    }
    case "syncNow": {
      if (quickOpsBusy) break;
      quickOpsBusy = true;
      quickOpsMsg = "正在同步竞彩赛程、固定奖金与比分…";
      render();
      toast("正在同步公开赛程 SP…");
      const res = await API.adminSync();
      quickOpsBusy = false;
      if (!res?.ok) {
        quickOpsMsg = `✕ 同步失败：${res?.msg || "请检查服务器网络"}`;
        toast(res?.msg || "同步失败", "err");
        render();
        break;
      }
      await refreshState();
      const stats = res.stats || {};
      const errors = [stats.spError, stats.scoreError, stats.apiError, stats.llmError, stats.llmFailed && `AI 失败 ${stats.llmFailed} 场`].filter(Boolean);
      const srcTag = stats.spSource === "sporttery" ? " · 竞彩直连" : stats.spSource ? " · 公开赛程" : "";
      const summary = [...errors, `新增 ${stats.spInserted || 0} 场，核对既有 ${stats.spUpdated || 0} 场，AI 更新 ${stats.llmUpdated || 0} 场${srcTag}`].join(" · ");
      quickOpsMsg = (errors.length ? "⚠ " : "✓ 体彩赛程同步完成 · ") + summary;
      toast(summary, errors.length ? "err" : "");
      render(); break;
    }
    case "ordApprove": {
      const res = await API.adminApproveOrder(b.dataset.id);
      if (!res?.ok) { toast(res?.msg || "审核失败", "err"); break; }
      await refreshState();
      toast(res.alreadyProcessed ? "订单已入账，权益未重复发放" : "已确认到账，订单权益已发放");
      render(); break;
    }
    case "ordReject": {
      const res = await API.adminRejectOrder(b.dataset.id);
      if (!res?.ok) { toast(res?.msg || "驳回失败", "err"); break; }
      await refreshState();
      toast("订单已驳回"); render(); break;
    }
    case "cfgSave": {
      const c = structuredClone(adm.cfg);
      const floatKeys = new Set(["defaultStakePct", "smallBankrollCapPct", "defaultVirtualBudget", "singleEvalPrice"]);
      document.querySelectorAll("[data-cfg]").forEach((i) => {
        const k = i.dataset.cfg;
        if (i.type === "number") {
          const n = Number(i.value);
          c[k] = floatKeys.has(k) ? (Number.isFinite(n) ? Math.max(0, n) : 0) : Math.max(0, Math.round(n || 0));
        } else {
          c[k] = i.value;
        }
      });
      document.querySelectorAll("[data-cfg-bool]").forEach((i) => { c[i.dataset.cfgBool] = i.checked; });
      document.querySelectorAll("[data-copy]").forEach((i) => { c.copy[i.dataset.copy][Number(i.dataset.i)] = i.value; });
      c.recoveryMaxCount = c.recoveryLimit;
      const res = await API.adminSaveConfig(c);
      if (!res?.ok) { toast(res?.msg || "保存失败", "err"); break; }
      await refreshState();
      toast("系统配置已持久化写入 SQLite，全站即时热生效");
      render(); break;
    }
    case "cfgReset": {
      const res = await API.adminResetConfig();
      if (!res?.ok) { toast(res?.msg || "重置失败", "err"); break; }
      await refreshState();
      toast("已恢复默认配置"); render(); break;
    }
    case "agView": {
      agentDemo.view = b.dataset.v === "portal" ? "portal" : "admin";
      if (b.dataset.id) agentDemo.activeId = b.dataset.id;
      render(); break;
    }
    case "agNew": {
      await openNewAgentModal();
      break;
    }
    case "agEditRate": {
      const ag = agentDemo.list.find((x) => x.id === b.dataset.id);
      if (ag) await openEditAgentRateModal(ag);
      break;
    }
    case "agToggle": {
      const ag = agentDemo.list.find((x) => x.id === b.dataset.id);
      if (!ag) break;
      ag.status = ag.status === "active" ? "frozen" : "active";
      toast(ag.status === "active" ? `已恢复代理「${ag.name}」正常推广权限` : `已冻结代理「${ag.name}」（演示状态）`);
      render(); break;
    }
    case "agQr": {
      const ag = agentDemo.list.find((x) => x.id === b.dataset.id);
      if (ag) openAgentQrModal(ag);
      break;
    }
    case "agCopy": {
      const txt = b.dataset.txt || "";
      try { await navigator.clipboard.writeText(txt); } catch {}
      toast(`已复制推广链接：${txt}`);
      break;
    }
    case "agSimOrder": {
      const ag = agentDemo.list.find((x) => x.id === b.dataset.id);
      if (!ag) break;
      if (ag.status !== "active") { toast("该代理当前已冻结，请先恢复启用", "err"); break; }
      simulateAgentOrder(ag);
      render(); break;
    }
    case "agWithdraw": {
      const ag = agentDemo.list.find((x) => x.id === b.dataset.id);
      if (ag) await openAgentWithdrawModal(ag);
      break;
    }
    case "agPayApprove": {
      const p = agentDemo.payouts.find((x) => x.id === b.dataset.id);
      if (!p || p.status !== "pending") break;
      const ag = agentDemo.list.find((x) => x.id === p.agentId);
      p.status = "paid";
      p.doneAt = "刚刚";
      if (ag) ag.paidOut = Math.round((ag.paidOut + p.amount) * 100) / 100;
      toast(`已批准向「${p.agentName}」打款 ¥${p.amount.toFixed(2)}（演示）`);
      render(); break;
    }
    case "agPayReject": {
      const p = agentDemo.payouts.find((x) => x.id === b.dataset.id);
      if (!p || p.status !== "pending") break;
      const ag = agentDemo.list.find((x) => x.id === p.agentId);
      p.status = "rejected";
      p.doneAt = "刚刚";
      if (ag) ag.balance = Math.round((ag.balance + p.amount) * 100) / 100;
      toast(`已驳回提现单，¥${p.amount.toFixed(2)} 已退回代理可提现余额`);
      render(); break;
    }
    case "agSaveRules": {
      const r = agentDemo.rules;
      const num = (id, def) => { const v = Number($(id)?.value); return Number.isFinite(v) ? v : def; };
      r.excludePromo1 = Boolean($("#ag-r-promo")?.checked);
      r.enableTier2 = Boolean($("#ag-r-t2")?.checked);
      r.dataRate = Math.max(0, Math.min(60, num("#ag-r-data", r.dataRate)));
      r.vipRate = Math.max(0, Math.min(60, num("#ag-r-vip", r.vipRate)));
      r.tier2Rate = Math.max(0, Math.min(20, num("#ag-r-sub", r.tier2Rate)));
      r.minWithdraw = Math.max(10, num("#ag-r-min", r.minWithdraw));
      r.settleDays = Math.max(0, Math.min(30, num("#ag-r-days", r.settleDays)));
      toast("分销分润规则已更新（演示模式实时试算生效）");
      render(); break;
    }
    case "agReset": {
      agentDemo = makeAgentDemoState();
      toast("已重置代理分销演示数据");
      render(); break;
    }
  }
}

async function onChange(e) {
  const t = e.target;
  if (t.id === "adm-qr-file") {
    const file = t.files?.[0];
    if (!file) return;
    if (file.size > 1.5 * 1024 * 1024) { toast("二维码图片请控制在 1.5MB 以内", "err"); return; }
    const reader = new FileReader();
    reader.onload = () => {
      const inp = $("#adm-cs-qr");
      if (inp) { inp.value = String(reader.result || ""); inp.dispatchEvent(new Event("input", { bubbles: true })); }
      toast("二维码图片已载入，点击「保存并生效」后持久化");
    };
    reader.readAsDataURL(file);
    return;
  }
  if (t.id === "adm-llm-prov") {
    const bu = document.querySelector('[data-cfg="llmBaseUrl"]');
    const md = document.querySelector('[data-cfg="llmModel"]');
    if (t.value === "xai_grok") {
      if (bu && (!bu.value.trim() || bu.value.includes("deepseek"))) bu.value = "https://api.x.ai/v1";
      if (md && (!md.value.trim() || md.value.includes("deepseek"))) md.value = "grok-4-fast";
    } else {
      if (bu && bu.value.includes("api.x.ai")) bu.value = "https://api.deepseek.com/v1";
      if (md && md.value.includes("grok")) md.value = "deepseek-chat";
    }
    return;
  }
  if (t.dataset.x === "who") { adm.focusUserId = t.value; detail = t.value; render(); return; }
  if (t.dataset.x === "agPick") { agentDemo.activeId = t.value; render(); return; }
  if (t.dataset.x === "sales") {
    const res = await API.adminUpdateCRM(t.dataset.id, { sales: t.value });
    if (res?.ok) { await refreshState(); toast(t.value ? `已分配给 ${t.value}` : "已取消分配"); }
    else { toast(res?.msg || "分配失败","err"); render(); }
    return;
  }
}

async function openIntelSourceModal(existing = null) {
  const s = existing || { name: "", sourceType: "website", value: "", note: "", enabled: true, sortOrder: (adm.intelSources.length + 1) * 10 };
  let payload = null;
  const r = await modal({
    kicker: existing ? "EDIT INTEL SOURCE" : "NEW INTEL SOURCE",
    title: existing ? `编辑信息源 · ${existing.name}` : "新增外部新闻 / 专家 / X 信息源",
    body: `<div class="pkg-form">
      <label class="fld"><span>信息源名称 *</span><input id="is-name" value="${esc(s.name)}" placeholder="如：BBC Sport / Fabrizio Romano"></label>
      <label class="fld"><span>来源类型 *</span><select id="is-type">${Object.entries(SRC_TYPES).map(([k, l]) => `<option value="${k}" ${s.sourceType === k ? "selected" : ""}>${l}</option>`).join("")}</select></label>
      <label class="fld wide"><span>域名 / URL / X 账号 *</span><input id="is-val" value="${esc(s.value)}" placeholder="网站填已获授权的具体新闻链接 · X账号填 @账号 · RSS 填订阅地址"></label>
      <label class="fld wide"><span>备注说明</span><input id="is-note" value="${esc(s.note || "")}" placeholder="选填：关注联赛或信息特点"></label>
      <label class="chk wide"><input type="checkbox" id="is-en" ${s.enabled !== false ? "checked" : ""}><span>启用该信息源（参与 Grok 搜索过滤或公开摘要抓取）</span></label>
    </div>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "save", label: "保存信息源", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "save") return false;
      const name = $("#is-name", el).value.trim(), val = $("#is-val", el).value.trim();
      if (!name || !val) { toast("请填写名称与地址/账号", "err"); return true; }
      payload = {
        name,
        sourceType: $("#is-type", el).value,
        value: val,
        note: $("#is-note", el).value.trim(),
        enabled: $("#is-en", el).checked,
        sortOrder: s.sortOrder || 10,
      };
      return false;
    },
  });
  if (r.v === "save" && payload) {
    const res = existing ? await API.adminUpdateIntelSource(existing.id, payload) : await API.adminCreateIntelSource(payload);
    if (!res?.ok) { toast(res?.msg || "保存失败（请检查 URL 是否为合法公网地址）", "err"); return; }
    await refreshState();
    toast(existing ? "信息源已更新" : "新信息源已添加");
    render();
  }
}

// ==================== Interactive Agent Distribution Demo (#admin/agents) ====================
const AGENT_LEVELS = [
  { key: "shop", label: "实体彩店合伙人", cls: "gold", defRate: 35, defSub: 5 },
  { key: "l1", label: "一级核心代理", cls: "up", defRate: 30, defSub: 5 },
  { key: "l2", label: "二级推广代理", cls: "dim", defRate: 20, defSub: 0 },
];
const agLvl = (k) => AGENT_LEVELS.find((x) => x.key === k) || AGENT_LEVELS[1];

function makeAgentDemoState() {
  return {
    view: "admin", // "admin" | "portal"
    activeId: "ag_01",
    seq: 105,
    rules: {
      excludePromo1: true,
      enableTier2: true,
      dataRate: 25,
      vipRate: 30,
      tier2Rate: 5,
      minWithdraw: 100,
      settleDays: 7,
    },
    list: [
      { id: "ag_01", name: "朝阳体彩018旗舰店 · 老王", phone: "138****6618", level: "shop", code: "WY018A", parentId: "", rate: 35, subRate: 5, status: "active", channel: "微信收款", invites: 148, paidUsers: 61, gmv: 14860, balance: 2846.5, paidOut: 2354.5, joined: "11-12" },
      { id: "ag_02", name: "老陈足球量化社（公众号）", phone: "139****3201", level: "l1", code: "WY8821", parentId: "", rate: 30, subRate: 5, status: "active", channel: "支付宝", invites: 215, paidUsers: 84, gmv: 18420, balance: 3412.0, paidOut: 2114.0, joined: "11-19" },
      { id: "ag_03", name: "球探小周 · 抖音矩阵", phone: "136****9045", level: "l2", code: "WY3309", parentId: "ag_02", rate: 20, subRate: 0, status: "active", channel: "微信收款", invites: 96, paidUsers: 31, gmv: 6480, balance: 896.0, paidOut: 400.0, joined: "12-01" },
      { id: "ag_04", name: "天河体育路竞彩驿站", phone: "137****5182", level: "shop", code: "WY518C", parentId: "", rate: 35, subRate: 5, status: "active", channel: "银行卡对公", invites: 74, paidUsers: 29, gmv: 5920, balance: 1472.0, paidOut: 600.0, joined: "12-06" },
      { id: "ag_05", name: "阿杰聊盘（测试渠道）", phone: "135****1174", level: "l2", code: "WY117K", parentId: "ag_01", rate: 20, subRate: 0, status: "frozen", channel: "支付宝", invites: 22, paidUsers: 4, gmv: 640, balance: 128.0, paidOut: 0, joined: "12-10" },
    ],
    customers: [
      { id: "c1", agentId: "ag_01", phone: "138****4210", nick: "张先生", tier: "尊享会员", pkg: "尊享 30 次卡", spent: 258, comm: 90.30, at: "今天 21:14" },
      { id: "c2", agentId: "ag_01", phone: "139****8831", nick: "阿强", tier: "数据会员", pkg: "数据会员 · 年卡", spent: 268, comm: 93.80, at: "今天 19:42" },
      { id: "c3", agentId: "ag_01", phone: "137****1209", nick: "老周", tier: "尊享会员", pkg: "尊享 7 次卡", spent: 78, comm: 27.30, at: "昨天 22:05" },
      { id: "c4", agentId: "ag_01", phone: "158****7742", nick: "小李", tier: "免费试用", pkg: "新客 1 元体验卡（防薅不返佣）", spent: 1, comm: 0, at: "昨天 20:18" },
      { id: "c5", agentId: "ag_02", phone: "186****3319", nick: "K先生", tier: "尊享会员", pkg: "尊享 30 次卡", spent: 258, comm: 77.40, at: "今天 20:31" },
      { id: "c6", agentId: "ag_02", phone: "135****6092", nick: "大刘", tier: "数据会员", pkg: "数据会员 · 月卡", spent: 38, comm: 11.40, at: "今天 18:10" },
      { id: "c7", agentId: "ag_03", phone: "136****2091", nick: "林哥", tier: "尊享会员", pkg: "尊享 7 次卡", spent: 78, comm: 15.60, at: "今天 21:02" },
    ],
    commissions: [
      { id: "cm1", agentId: "ag_01", type: "直推返佣", desc: "张先生（138****4210）购买 尊享 30 次卡 ¥258", rate: "35%", amount: 90.30, status: "已入账", at: "今天 21:14" },
      { id: "cm2", agentId: "ag_01", type: "直推返佣", desc: "阿强（139****8831）购买 数据会员年卡 ¥268", rate: "35%", amount: 93.80, status: "已入账", at: "今天 19:42" },
      { id: "cm3", agentId: "ag_02", type: "二级团队奖", desc: "下级代理「球探小周」成交 尊享 7 次卡 ¥78", rate: "5%", amount: 3.90, status: "已入账", at: "今天 21:02" },
      { id: "cm4", agentId: "ag_02", type: "直推返佣", desc: "K先生（186****3319）购买 尊享 30 次卡 ¥258", rate: "30%", amount: 77.40, status: "已入账", at: "今天 20:31" },
      { id: "cm5", agentId: "ag_03", type: "直推返佣", desc: "林哥（136****2091）购买 尊享 7 次卡 ¥78", rate: "20%", amount: 15.60, status: "已入账", at: "今天 21:02" },
    ],
    payouts: [
      { id: "PO26121901", agentId: "ag_01", agentName: "朝阳体彩018旗舰店 · 老王", amount: 1200.00, channel: "微信收款", account: "wx_laowang018", status: "pending", at: "今天 18:20", doneAt: "" },
      { id: "PO26121902", agentId: "ag_02", agentName: "老陈足球量化社（公众号）", amount: 1500.00, channel: "支付宝", account: "139****3201", status: "pending", at: "今天 16:05", doneAt: "" },
      { id: "PO26121708", agentId: "ag_04", agentName: "天河体育路竞彩驿站", amount: 600.00, channel: "银行卡对公", account: "招行尾号 8812", status: "paid", at: "12-17 14:30", doneAt: "12-17 15:10" },
    ],
  };
}
let agentDemo = makeAgentDemoState();
if (typeof document !== "undefined") {
  document.addEventListener("change", (e) => {
    if (e.target?.id === "ag-n-lvl") {
      const lv = agLvl(e.target.value);
      const rEl = $("#ag-n-rate"), sEl = $("#ag-n-sub");
      if (rEl) rEl.value = String(lv.defRate);
      if (sEl) sEl.value = String(lv.defSub);
    }
  });
}

function agentLink(code) {
  const origin = (typeof location !== "undefined" && location.origin && location.origin !== "null") ? location.origin : "http://43.161.203.18";
  return `${origin}/?ref=${code}`;
}

function demoQrSvg(seed) {
  let h = 2166136261;
  for (let i = 0; i < seed.length; i++) { h ^= seed.charCodeAt(i); h = Math.imul(h, 16777619); }
  const n = 21;
  const cells = [];
  const finder = (ox, oy) => {
    for (let y = 0; y < 7; y++) for (let x = 0; x < 7; x++) {
      const on = x === 0 || x === 6 || y === 0 || y === 6 || (x >= 2 && x <= 4 && y >= 2 && y <= 4);
      if (on) cells.push(`<rect x="${ox + x}" y="${oy + y}" width="1" height="1"/>`);
    }
  };
  finder(0, 0); finder(n - 7, 0); finder(0, n - 7);
  for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) {
    const inF = (x < 8 && y < 8) || (x >= n - 8 && y < 8) || (x < 8 && y >= n - 8);
    if (inF) continue;
    h = Math.imul(h ^ (x * 37 + y * 91 + 17), 2654435761);
    if ((h >>> 28) & 1) cells.push(`<rect x="${x}" y="${y}" width="1" height="1"/>`);
  }
  return `<svg class="ag-qr-svg" viewBox="-2 -2 ${n + 4} ${n + 4}" aria-label="专属推广二维码"><rect x="-2" y="-2" width="${n + 4}" height="${n + 4}" fill="#fff" rx="2"/><g fill="#08131d">${cells.join("")}</g></svg>`;
}

function simulateAgentOrder(ag) {
  const samples = [
    { pkg: "尊享会员 · 30 次卡", price: 258, isData: false, tier: "尊享会员" },
    { pkg: "数据会员 · 年卡", price: 268, isData: true, tier: "数据会员" },
    { pkg: "尊享会员 · 7 次卡", price: 78, isData: false, tier: "尊享会员" },
    { pkg: "数据会员 · 月卡", price: 38, isData: true, tier: "数据会员" },
  ];
  const pick = samples[agentDemo.seq % samples.length];
  agentDemo.seq++;
  const phone = `13${5 + (agentDemo.seq % 4)}****${String(1000 + (agentDemo.seq * 73) % 9000)}`;
  const nick = ["新客陈先生", "彩民老赵", "小吴看球", "周先生", "林先生"][agentDemo.seq % 5];
  const comm = Math.round(pick.price * (ag.rate / 100) * 100) / 100;
  ag.invites += 1;
  ag.paidUsers += 1;
  ag.gmv = Math.round((ag.gmv + pick.price) * 100) / 100;
  ag.balance = Math.round((ag.balance + comm) * 100) / 100;
  agentDemo.customers.unshift({ id: "c" + agentDemo.seq, agentId: ag.id, phone, nick, tier: pick.tier, pkg: pick.pkg, spent: pick.price, comm, at: "刚刚" });
  agentDemo.commissions.unshift({ id: "cm" + agentDemo.seq, agentId: ag.id, type: "直推返佣", desc: `${nick}（${phone}）购买 ${pick.pkg} ¥${pick.price}`, rate: `${ag.rate}%`, amount: comm, status: "已入账", at: "刚刚" });
  let extra = "";
  if (agentDemo.rules.enableTier2 && ag.parentId) {
    const parent = agentDemo.list.find((x) => x.id === ag.parentId);
    if (parent && parent.status === "active") {
      const pRate = parent.subRate || agentDemo.rules.tier2Rate;
      const pComm = Math.round(pick.price * (pRate / 100) * 100) / 100;
      parent.balance = Math.round((parent.balance + pComm) * 100) / 100;
      agentDemo.commissions.unshift({ id: "cm_p" + agentDemo.seq, agentId: parent.id, type: "二级团队奖", desc: `下级代理「${ag.name}」成交 ${pick.pkg} ¥${pick.price}`, rate: `${pRate}%`, amount: pComm, status: "已入账", at: "刚刚" });
      extra = ` · 上级「${parent.name}」同步获二级管理奖 +¥${pComm.toFixed(2)}`;
    }
  }
  toast(`模拟成交：${nick} 购买「${pick.pkg} ¥${pick.price}」→ 佣金 +¥${comm.toFixed(2)} 已实时入账${extra}`);
}

async function openNewAgentModal() {
  let payload = null;
  const parents = agentDemo.list.filter((x) => x.level !== "l2");
  const r = await modal({
    kicker: "NEW AGENT · DEMO",
    title: "开通新代理商 / 实体彩店渠道",
    body: `<div class="pkg-form">
      <label class="fld"><span>代理商 / 渠道名称 *</span><input id="ag-n-name" placeholder="如：浦东体彩066店 / 老赵推球"></label>
      <label class="fld"><span>联系人手机号 *</span><input id="ag-n-phone" maxlength="11" placeholder="11 位手机号"></label>
      <label class="fld"><span>代理级别 *</span><select id="ag-n-lvl">${AGENT_LEVELS.map((l) => `<option value="${l.key}">${l.label}（默认直推 ${l.defRate}%）</option>`).join("")}</select></label>
      <label class="fld"><span>直推返佣比例（%）</span><input id="ag-n-rate" type="number" min="1" max="60" value="35"></label>
      <label class="fld"><span>二级团队管理奖（%）</span><input id="ag-n-sub" type="number" min="0" max="20" value="5"></label>
      <label class="fld"><span>上级归属代理（选填）</span><select id="ag-n-parent"><option value="">平台直签（无上级）</option>${parents.map((p) => `<option value="${p.id}">${esc(p.name)} (${p.code})</option>`).join("")}</select></label>
      <label class="fld wide"><span>结算打款方式</span><select id="ag-n-ch"><option value="微信收款">微信零钱 / 商户号</option><option value="支付宝">支付宝</option><option value="银行卡对公">银行卡 / 对公账户</option></select></label>
    </div>
    <p class="hint" style="margin-top:8px">开通后将自动生成唯一专属邀请码与推广链接，代理商可立即登录独立工作台查看客户转化与发起提现。</p>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "立即开通代理商", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "ok") return false;
      const name = $("#ag-n-name", el).value.trim();
      const phone = $("#ag-n-phone", el).value.trim();
      if (!name) { toast("请填写代理商名称", "err"); return true; }
      if (!phone) { toast("请填写联系人手机号", "err"); return true; }
      payload = {
        name,
        phone: phone.length === 11 ? `${phone.slice(0, 3)}****${phone.slice(7)}` : phone,
        level: $("#ag-n-lvl", el).value,
        rate: Math.max(1, Math.min(60, Number($("#ag-n-rate", el).value) || 30)),
        subRate: Math.max(0, Math.min(20, Number($("#ag-n-sub", el).value) || 0)),
        parentId: $("#ag-n-parent", el).value,
        channel: $("#ag-n-ch", el).value,
      };
      return false;
    },
  });
  if (r.v === "ok" && payload) {
    agentDemo.seq++;
    const code = `WY${String(1000 + (agentDemo.seq * 37) % 8999)}`;
    const id = `ag_${agentDemo.seq}`;
    agentDemo.list.unshift({
      id, ...payload, code, status: "active",
      invites: 0, paidUsers: 0, gmv: 0, balance: 0, paidOut: 0, joined: "刚刚",
    });
    agentDemo.activeId = id;
    toast(`已开通代理「${payload.name}」· 专属邀请码 ${code} 已生成`);
    render();
  }
}

async function openEditAgentRateModal(ag) {
  let next = null;
  const r = await modal({
    kicker: "ADJUST COMMISSION",
    title: `调整返佣比例 · ${ag.name}`,
    body: `<div class="pkg-form">
      <label class="fld"><span>直推返佣比例（%）</span><input id="ag-e-rate" type="number" min="1" max="60" value="${ag.rate}"></label>
      <label class="fld"><span>二级团队管理奖（%）</span><input id="ag-e-sub" type="number" min="0" max="20" value="${ag.subRate}"></label>
    </div>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "保存调整", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "ok") return false;
      next = {
        rate: Math.max(1, Math.min(60, Number($("#ag-e-rate", el).value) || ag.rate)),
        subRate: Math.max(0, Math.min(20, Number($("#ag-e-sub", el).value) || 0)),
      };
      return false;
    },
  });
  if (r.v === "ok" && next) {
    ag.rate = next.rate; ag.subRate = next.subRate;
    toast(`已更新「${ag.name}」返佣比例为直推 ${ag.rate}% / 二级 ${ag.subRate}%`);
    render();
  }
}

function openAgentQrModal(ag) {
  const link = agentLink(ag.code);
  modal({
    kicker: "AGENT INVITE POSTER",
    title: `专属推广码与裂变海报 · ${ag.name}`,
    wide: true,
    body: `<div class="ag-qr-wrap">
      <div class="ag-poster">
        <div class="ag-ps-top"><small>${esc(bEn())}</small><b>${esc(bName())}</b><span>新客专享 1 元体验 5 次 · AI 量化研判与风控沙盘</span></div>
        ${demoQrSvg(ag.code + link)}
        <div class="ag-ps-code">专属邀请码 <b>${esc(ag.code)}</b></div>
        <small>扫码注册自动永久绑定代理归属（直推返佣 ${ag.rate}%）</small>
      </div>
      <div class="ag-qr-info">
        <label class="fld"><span>专属推广链接（发微信群 / 朋友圈 / 抖音私信）</span><input readonly value="${esc(link)}"></label>
        <p class="hint">客户通过此二维码或链接注册后，系统自动写入终身推荐归属；后续购买「数据会员」或「尊享 1/7/30 次卡」均自动按 ${ag.rate}% 实时分润至该代理商账户。</p>
      </div>
    </div>`,
    actions: [
      { v: "copyCode", label: "复制邀请码", cls: "ghost" },
      { v: "copyLink", label: "一键复制推广链接", cls: "pri" },
      { v: "__close", label: "关闭预览", cls: "ghost" },
    ],
    onAction: (v) => {
      if (v === "copyLink") {
        navigator.clipboard?.writeText(link).catch(() => {});
        toast(`已复制推广链接：${link}`);
        return true;
      }
      if (v === "copyCode") {
        navigator.clipboard?.writeText(ag.code).catch(() => {});
        toast(`已复制专属邀请码：${ag.code}`);
        return true;
      }
      return false;
    },
  });
}

async function openAgentWithdrawModal(ag) {
  const minW = agentDemo.rules.minWithdraw || 100;
  if (ag.balance < minW) {
    toast(`当前可提现余额 ¥${ag.balance.toFixed(2)}，未满最低提现门槛 ¥${minW}`, "err");
    return;
  }
  let payload = null;
  const r = await modal({
    kicker: "AGENT WITHDRAWAL · DEMO",
    title: `代理商发起提现 · ${ag.name}`,
    body: `<div class="pkg-form">
      <label class="fld"><span>本次提现金额（最高 ¥${ag.balance.toFixed(2)}）*</span><input id="ag-w-amt" type="number" min="${minW}" max="${ag.balance.toFixed(2)}" step="10" value="${Math.min(ag.balance, Math.max(minW, Math.floor(ag.balance / 100) * 100))}"></label>
      <label class="fld"><span>收款方式</span><select id="ag-w-ch"><option value="微信收款" ${ag.channel === "微信收款" ? "selected" : ""}>微信收款</option><option value="支付宝" ${ag.channel === "支付宝" ? "selected" : ""}>支付宝</option><option value="银行卡对公" ${ag.channel === "银行卡对公" ? "selected" : ""}>银行卡 / 对公</option></select></label>
      <label class="fld wide"><span>收款账号 / 微信号 *</span><input id="ag-w-acc" value="${esc(ag.phone)}" placeholder="请输入收款账号"></label>
    </div>
    <p class="hint" style="margin-top:8px">提交后将实时进入「管理员总控 → 提现打款审核队列」，可切回管理员视角体验一键审核打款闭环。</p>`,
    actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "提交提现申请", cls: "pri" }],
    onAction: (v, el) => {
      if (v !== "ok") return false;
      const amt = Number($("#ag-w-amt", el).value);
      const acc = $("#ag-w-acc", el).value.trim();
      if (!Number.isFinite(amt) || amt < minW || amt > ag.balance + 0.01) {
        toast(`提现金额须在 ¥${minW} 至 ¥${ag.balance.toFixed(2)} 之间`, "err");
        return true;
      }
      if (!acc) { toast("请填写收款账号", "err"); return true; }
      payload = { amount: Math.round(amt * 100) / 100, channel: $("#ag-w-ch", el).value, account: acc };
      return false;
    },
  });
  if (r.v === "ok" && payload) {
    agentDemo.seq++;
    ag.balance = Math.round((ag.balance - payload.amount) * 100) / 100;
    agentDemo.payouts.unshift({
      id: `PO261219${agentDemo.seq}`,
      agentId: ag.id, agentName: ag.name,
      amount: payload.amount, channel: payload.channel, account: payload.account,
      status: "pending", at: "刚刚", doneAt: "",
    });
    toast(`提现申请 ¥${payload.amount.toFixed(2)} 已提交！切回「管理员总控视角」即可审批打款`);
    render();
  }
}

function agents() {
  const list = agentDemo.list;
  const payouts = agentDemo.payouts;
  const r = agentDemo.rules;
  const totalGmv = list.reduce((s, a) => s + a.gmv, 0);
  const totalBal = list.reduce((s, a) => s + a.balance, 0);
  const totalInv = list.reduce((s, a) => s + a.invites, 0);
  const totalPaidU = list.reduce((s, a) => s + a.paidUsers, 0);
  const pendPayouts = payouts.filter((p) => p.status === "pending");
  const curAg = list.find((x) => x.id === agentDemo.activeId) || list[0];

  const switcher = `<div class="ag-banner">
    <div class="ag-b-l">
      <span class="tagb gold">演示预览 · 定制分销模块</span>
      <b>双视角交互演示：</b>
      <div class="ag-tabs">
        <button type="button" class="${agentDemo.view === "admin" ? "on" : ""}" data-x="agView" data-v="admin">1. 管理员总控视角（开通 / 调佣 / 审批打款）</button>
        <button type="button" class="${agentDemo.view === "portal" ? "on" : ""}" data-x="agView" data-v="portal" data-id="${curAg.id}">2. 代理商独立工作台视角（推广码 / 模拟出单 / 提现）</button>
      </div>
    </div>
    <div class="ag-b-r">
      ${agentDemo.view === "portal" ? `<label class="ag-sel">当前模拟代理<select data-x="agPick">${list.map((a) => `<option value="${a.id}" ${a.id === curAg.id ? "selected" : ""}>${esc(a.name)} (${a.code})</option>`).join("")}</select></label>` : `<button type="button" class="k-btn pri sm" data-x="agNew">+ 开通新代理商</button>`}
      <button type="button" class="k-btn ghost sm" data-x="agReset">重置演示数据</button>
    </div>
  </div>`;

  if (agentDemo.view === "portal") {
    const lv = agLvl(curAg.level);
    const link = agentLink(curAg.code);
    const myCusts = agentDemo.customers.filter((c) => c.agentId === curAg.id);
    const myComms = agentDemo.commissions.filter((c) => c.agentId === curAg.id);
    const myPays = payouts.filter((p) => p.agentId === curAg.id);
    const subAgents = list.filter((x) => x.parentId === curAg.id);
    return `${switcher}
    <div class="ag-portal-hd">
      <div class="ag-ph-l">
        <div class="ag-ph-t"><h3>${esc(curAg.name)}</h3><span class="tagb ${lv.cls}">${lv.label}</span><span class="tagb ${curAg.status === "active" ? "up" : "down"}">${curAg.status === "active" ? "推广正常" : "已冻结"}</span></div>
        <p>专属邀请码 <b>${esc(curAg.code)}</b> · 直推返佣 <b class="up">${curAg.rate}%</b>${curAg.subRate ? ` · 二级团队管理奖 <b class="up">${curAg.subRate}%</b>` : ""} · 推广链接 <code>${esc(link)}</code></p>
      </div>
      <div class="ag-ph-act">
        <button type="button" class="k-btn ghost sm" data-x="agCopy" data-txt="${esc(link)}">复制推广链接</button>
        <button type="button" class="k-btn ghost sm" data-x="agQr" data-id="${curAg.id}">生成推广二维码</button>
        <button type="button" class="k-btn pri sm" data-x="agSimOrder" data-id="${curAg.id}">▶ 模拟新客扫码下单</button>
        <button type="button" class="k-btn pri sm" data-x="agWithdraw" data-id="${curAg.id}">申请佣金提现</button>
      </div>
    </div>
    <div class="ak-row">
      <div class="ak"><small>累计拉新注册</small><b>${curAg.invites} 人</b><span>裂变邀请码 ${esc(curAg.code)}</span></div>
      <div class="ak"><small>付费转化人数</small><b>${curAg.paidUsers} 人</b><span>转化率 ${((curAg.paidUsers / Math.max(1, curAg.invites)) * 100).toFixed(1)}%</span></div>
      <div class="ak"><small>名下累计成交</small><b>¥${money(curAg.gmv, 0)}</b><span>${subAgents.length ? `含 ${subAgents.length} 位下级代理团队` : "直推渠道业绩"}</span></div>
      <div class="ak hi"><small>可提现佣金余额</small><b class="up">¥${money(curAg.balance)}</b><span>累计已打款 ¥${money(curAg.paidOut)}</span></div>
    </div>
    <div class="ad-grid">
      <div class="card">
        <div class="ch"><h4>名下客户转化明细</h4><small>扫码注册终身锁客 · 共 ${myCusts.length} 条示例</small></div>
        <table class="at"><thead><tr><th>客户</th><th>会员等级</th><th>购买套餐</th><th>实付</th><th>贡献佣金</th><th>时间</th></tr></thead><tbody>
          ${myCusts.length ? myCusts.map((c) => `<tr><td><b>${esc(c.nick)}</b><br><small class="muted">${esc(c.phone)}</small></td><td><span class="tagb dim">${esc(c.tier)}</span></td><td>${esc(c.pkg)}</td><td>¥${c.spent}</td><td class="${c.comm > 0 ? "up" : "muted"}"><b>${c.comm > 0 ? `+¥${c.comm.toFixed(2)}` : "¥0.00"}</b></td><td><small>${esc(c.at)}</small></td></tr>`).join("") : `<tr><td colspan="6" class="empty">点击右上角「▶ 模拟新客扫码下单」即可实时演示客户成交与佣金入账</td></tr>`}
        </tbody></table>
      </div>
      <div class="card">
        <div class="ch"><h4>实时分润流水 & 提现记录</h4><small>自动结算 · 满 ¥${r.minWithdraw} 可提</small></div>
        <table class="at"><thead><tr><th>类型</th><th>订单说明</th><th>比例</th><th>金额</th><th>状态</th></tr></thead><tbody>
          ${myComms.length ? myComms.slice(0, 8).map((m) => `<tr><td><span class="tagb ${m.type.includes("二级") ? "gold" : "up"}">${esc(m.type)}</span></td><td>${esc(m.desc)}<br><small class="muted">${esc(m.at)}</small></td><td>${esc(m.rate)}</td><td class="up"><b>+¥${m.amount.toFixed(2)}</b></td><td>${esc(m.status)}</td></tr>`).join("") : `<tr><td colspan="5" class="empty">暂无分润流水，点击「▶ 模拟新客扫码下单」体验实时入账</td></tr>`}
        </tbody></table>
        ${myPays.length ? `<h5 class="ag-subh">本代理提现记录</h5><div class="ag-mini-pays">${myPays.map((p) => `<div><span><b>${p.id}</b> · ${esc(p.channel)}（${esc(p.account)}）</span><small>${esc(p.at)}</small><b>¥${p.amount.toFixed(2)}</b><em class="tagb ${p.status === "paid" ? "up" : p.status === "rejected" ? "down" : "warn"}">${p.status === "paid" ? "已打款" : p.status === "rejected" ? "已驳回" : "待审核"}</em></div>`).join("")}</div>` : ""}
      </div>
    </div>`;
  }

  // Admin overview perspective
  const sampleVip = (258 * (r.vipRate / 100)).toFixed(2);
  const sampleData = (268 * (r.dataRate / 100)).toFixed(2);
  const sampleSub = (258 * (r.tier2Rate / 100)).toFixed(2);
  return `${switcher}
  <div class="ak-row">
    <div class="ak"><small>已签约代理商</small><b>${list.length} 家</b><span>启用 ${list.filter((x) => x.status === "active").length} 家 · 含彩店与自媒体</span></div>
    <div class="ak hi"><small>分销累计成交 GMV</small><b class="up">¥${money(totalGmv, 0)}</b><span>占比全站核心拉新渠道</span></div>
    <div class="ak"><small>裂变拉新 / 付费</small><b>${totalInv} / ${totalPaidU}</b><span>综合付费转化 ${((totalPaidU / Math.max(1, totalInv)) * 100).toFixed(1)}%</span></div>
    <div class="ak"><small>待结算佣金池</small><b>¥${money(totalBal)}</b><span>T+${r.settleDays} 冷静期后可提现</span></div>
    <div class="ak ${pendPayouts.length ? "warn" : ""}"><small>待审核提现申请</small><b>${pendPayouts.length} 笔</b><span>${pendPayouts.length ? `合计 ¥${money(pendPayouts.reduce((s, p) => s + p.amount, 0))}` : "全部已处理"}</span></div>
  </div>
  <div class="card wide">
    <div class="ch"><h4>代理商管理列表（支持一键开通、生成推广码、切入代理端工作台）</h4><button type="button" class="k-btn pri sm" data-x="agNew">+ 开通新代理商</button></div>
    <div class="t-wrap"><table class="at"><thead><tr><th>代理商 / 渠道</th><th>级别 & 归属</th><th>邀请码</th><th>返佣比例</th><th>拉新 / 付费</th><th>累计成交</th><th>可提现佣金</th><th>状态</th><th>操作</th></tr></thead><tbody>
      ${list.map((a) => {
        const lv = agLvl(a.level);
        const parent = a.parentId ? list.find((x) => x.id === a.parentId) : null;
        return `<tr>
          <td><b>${esc(a.name)}</b><br><small class="muted">${esc(a.phone)} · ${esc(a.channel)} · ${a.joined}入驻</small></td>
          <td><span class="tagb ${lv.cls}">${lv.label}</span>${parent ? `<br><small class="muted">上级：${esc(parent.name.slice(0, 8))}</small>` : ""}</td>
          <td><code>${esc(a.code)}</code></td>
          <td><b>直推 ${a.rate}%</b>${a.subRate ? `<br><small class="muted">二级 ${a.subRate}%</small>` : ""}</td>
          <td>${a.invites} / <b>${a.paidUsers}</b></td>
          <td><b>¥${money(a.gmv, 0)}</b></td>
          <td class="up"><b>¥${money(a.balance)}</b><br><small class="muted">已提 ¥${money(a.paidOut, 0)}</small></td>
          <td><span class="tagb ${a.status === "active" ? "up" : "down"}">${a.status === "active" ? "正常" : "已冻结"}</span></td>
          <td class="ag-ops">
            <button type="button" class="k-btn sm pri" data-x="agView" data-v="portal" data-id="${a.id}">代理工作台</button>
            <button type="button" class="k-btn sm ghost" data-x="agQr" data-id="${a.id}">推广码</button>
            <button type="button" class="k-btn sm ghost" data-x="agEditRate" data-id="${a.id}">调佣</button>
            <button type="button" class="k-btn sm ghost ${a.status === "active" ? "danger" : ""}" data-x="agToggle" data-id="${a.id}">${a.status === "active" ? "冻结" : "启用"}</button>
          </td>
        </tr>`;
      }).join("")}
    </tbody></table></div>
  </div>
  <div class="ad-grid">
    <div class="card">
      <div class="ch"><h4>代理提现打款审核队列</h4><small>与代理商工作台实时联动</small></div>
      <table class="at"><thead><tr><th>单号 / 代理商</th><th>收款方式</th><th>金额</th><th>状态</th><th>审核操作</th></tr></thead><tbody>
        ${payouts.map((p) => `<tr>
          <td><b>${esc(p.agentName)}</b><br><small class="muted">${p.id} · ${esc(p.at)}</small></td>
          <td>${esc(p.channel)}<br><small class="muted">${esc(p.account)}</small></td>
          <td><b>¥${p.amount.toFixed(2)}</b></td>
          <td><span class="tagb ${p.status === "paid" ? "up" : p.status === "rejected" ? "down" : "warn"}">${p.status === "paid" ? "已打款" : p.status === "rejected" ? "已驳回" : "待审核"}</span></td>
          <td>${p.status === "pending"
            ? `<button type="button" class="k-btn sm pri" data-x="agPayApprove" data-id="${p.id}">批准打款</button> <button type="button" class="k-btn sm ghost danger" data-x="agPayReject" data-id="${p.id}">驳回</button>`
            : `<small class="muted">${esc(p.doneAt || "已处理")}</small>`}</td>
        </tr>`).join("")}
      </tbody></table>
    </div>
    <div class="card">
      <div class="ch"><h4>全局分销分润与风控规则</h4><small>支持套餐差异化返佣与防薅羊毛</small></div>
      <div class="ag-rules">
        <label class="chk"><input type="checkbox" id="ag-r-promo" ${r.excludePromo1 ? "checked" : ""}><span><b>1 元新客体验卡不参与返佣</b>（防止小号刷 1 元单薅佣金）</span></label>
        <label class="chk"><input type="checkbox" id="ag-r-t2" ${r.enableTier2 ? "checked" : ""}><span><b>开启二级裂变管理奖</b>（下级代理出单，上级享团队提成）</span></label>
        <div class="ag-r-grid">
          <label class="fld"><span>数据会员默认返佣 (%)</span><input id="ag-r-data" type="number" min="0" max="60" value="${r.dataRate}"></label>
          <label class="fld"><span>尊享次卡默认返佣 (%)</span><input id="ag-r-vip" type="number" min="0" max="60" value="${r.vipRate}"></label>
          <label class="fld"><span>二级团队管理奖 (%)</span><input id="ag-r-sub" type="number" min="0" max="20" value="${r.tier2Rate}"></label>
          <label class="fld"><span>最低提现门槛 (元)</span><input id="ag-r-min" type="number" min="10" max="10000" value="${r.minWithdraw}"></label>
          <label class="fld"><span>佣金冷静期 (天)</span><input id="ag-r-days" type="number" min="0" max="30" value="${r.settleDays}"></label>
        </div>
        <div class="ag-calc-bar"><b>实时分润试算：</b>下级购买「尊享 30 次卡 ¥258」→ 直推获佣 <b class="up">¥${sampleVip}</b>${r.enableTier2 ? `（上级团队奖 +¥${sampleSub}）` : ""}；购买「数据会员年卡 ¥268」→ 直推获佣 <b class="up">¥${sampleData}</b>。</div>
        <button type="button" class="k-btn pri" data-x="agSaveRules">保存演示分润规则</button>
      </div>
    </div>
  </div>`;
}
