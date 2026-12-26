// Official-style lottery calculator (mirrors the sporttery.cn football calculator layout),
// saved shopping lists and the virtual account tab. Lives in the terminal's right column.
import { get, getRouteToken } from "./api.js?v=20261217a";
const activeRouteBinding = () => getRouteToken() || "";
import * as E from "./engine.js?v=20261217a";
import { MATCHES, DAYS, PLAYS, team } from "./engine.js?v=20261217a";
import { equity } from "./charts.js?v=20261217a";
import { $, esc, money, toast, modal } from "./ui.js?v=20261217a";
import { miniThink } from "./think.js?v=20261217a";

let sels = [];             // [{m, play, opt, sp}]
let ctab = "spf";          // spf (胜平负+让球) | crs | ttg | hafu | mix
let passes = [];
let manualPass = false;
let mult = 1;
let imported = null;
let sub = "calc";          // pri | calc | lists | acct
let skin = localStorage.getItem("pitchlab.skin") || "dark";
const toggled = new Set(), expanded = new Set();
let draftEvaluation, owner, foldedFocus, shownFocus;

const selActive = new Set(), selHistory = new Set();
let histOpen = false;
let rerender = () => {};
let onPriority = () => {};
let onNeedUnlock = () => {};
let onEvalPurchase = () => {};
let onUpgrade = () => {};
let lastFocus = null;

export const setRender = (f) => (rerender = f);
export const setPriorityHandler = (f) => (onPriority = f);
export const setNeedUnlockHandler = (f) => (onNeedUnlock = f);
export const setEvalPurchaseHandler = (f) => (onEvalPurchase = f);
export const setUpgradeHandler = (f) => (onUpgrade = f);
export const setSub = (s) => { if (s === "calc") lastFocus = null; sub = s; onPriority(s === "pri"); };
export function reset() { sels = []; passes = []; manualPass = false; mult = 1; imported = null; toggled.clear(); expanded.clear(); shownFocus = foldedFocus = draftEvaluation = null; histOpen = false; selActive.clear(); selHistory.clear(); lastFocus = null; }
const pctS = E.probability;
const TABS = [["spf", "胜平负<br>让球胜平负"], ["crs", "比 分"], ["ttg", "总进球数"], ["hafu", "半全场"], ["mix", "混合过关"]];
const has = (m, play, opt) => sels.some((s) => s.m === m && s.play === play && s.opt === opt);
export const hasSelection = (m, play, opt) => has(m, play, opt);

function autoPass() {
  const info = E.planInfo(sels, passes, mult);
  if (manualPass) passes = passes.filter(p => info.avail.includes(p));
  else if (info.n >= 2) passes = info.passEligible ? info.avail.slice(-1) : [];
  else passes = info.avail.slice(0, 1);
}
function selectable(u, m, play) {
  return E.sellable(u, m, play) && (E.canSingleLeg(m, play) || E.canPassLeg(m, play));
}
function toggle(m, play, opt) {
  const k = sels.findIndex(s => s.m === m && s.play === play && s.opt === opt);
  if (k >= 0) sels.splice(k, 1);
  else {
    if (!selectable(E.cur(), MATCHES[m], play)) return;
    const item = E.selection(MATCHES[m], play, opt);
    if (sels.some(s => s.mult)) item.mult = mult;
    sels.push(item);
  }
  if (!sels.length) manualPass = false;
  if (sels.length === 1 && sels[0].mult) {
    mult = sels[0].mult;
    delete sels[0].mult;
  }
  autoPass();
}
function pickTabFor(items) {
  const plays = new Set(items.map((x) => x.play));
  if ([...plays].every((p) => p === "spf" || p === "rq")) return "spf";
  if (plays.size === 1) return [...plays][0];
  return "mix";
}
export function applyCombo(items, passList, fromPriority = false, targetStake = null, source) {
  const u = E.cur();
  if ((fromPriority || source === "match") && (targetStake == null || items.some(x => !(x.sp > 1) || x.play === "rq" && x.hcap == null))) {
    toast(sourceLabel(fromPriority ? "daily" : source) + "已更新，请重新核对", "err");
    return false;
  }
  if (!items.every(x => x.quoted !== false && E.sellable(u, MATCHES[x.m], x.play))) {
    toast("所选玩法暂无有效报价或销售资格，请重新核对", "err");
    return false;
  }
  const legs = items.map(x => ({ ...E.selection(MATCHES[x.m], x.play, x.opt), ...(x.mult ? { mult: x.mult } : {}) }));
  if (items.some((x,i) => (x.sp != null && x.sp !== legs[i].sp) || (x.hcap != null && x.hcap !== legs[i].hcap))) {
    toast("报价或让球已变动，请重新核对", "err");
    return false;
  }
  const passesIn = passList || ["single"];
  const base = E.planInfo(legs, passesIn, 1);
  const uniformNotes = base.notes.filter(nt => nt.length > 1 || !nt[0].mult).length;
  const fixedStake = base.stake - 2 * uniformNotes;
  const units = !uniformNotes ? 1 : targetStake == null ? E.planAdvice(u, base)?.mult
    : (targetStake - fixedStake) / (uniformNotes * 2);
  if (!base.count || legs.some(l => l.mult > E.MAX_MULT) || base.passes.length !== passesIn.length || !Number.isInteger(units) || units < 1 || units > E.MAX_MULT
      || (targetStake != null && fixedStake + units * uniformNotes * 2 !== targetStake)) {
    toast("该组合已更新，请重新选择", "err");
    return false;
  }
  const final = E.planInfo(legs, passesIn, units);
  if (!final.count || (targetStake != null && final.stake !== targetStake)) {
    toast(final.overflow ? '单票金额上限为 ' + E.MAX_TICKET_STAKE + ' 元' : '请重新核对方案金额', "err");
    return false;
  }
  if (base.weighted) for (const l of legs) l.mult ||= units;
  sels = legs;
  passes = base.passes;
  manualPass = true;
  mult = units;
  // Compare with the imported ticket, not the last click. A no-op or undo
  // must still pass the current recommendation check at submission.
  imported = fromPriority || source === "match"
    ? {source:fromPriority ? "daily" : "match", legs:legs.map(l => ({...l})), passes:[...passes], multiple:mult}
    : null;
  sub = "calc"; onPriority(false);
  ctab = pickTabFor(sels);
  for (const it of sels) { expanded.add(it.m); toggled.add(MATCHES[it.m].matchDate || DAYS[MATCHES[it.m].day]?.date); }
  lastFocus = null;
  return true;
}

function resizedPlan(s, info, target) {
  const units = Math.floor(target / 2);
  if (units < info.count) return null;
  if (!info.weighted) return { legs: s, multiple: Math.floor(units / info.count) };
  // Reserve one unit per note. All parlay notes share one multiplier.
  const extra = units - info.count, original = info.stake / 2 - info.count;
  const parlays = info.count - s.length;
  const add = parlays && original ? Math.floor(extra * (info.multiple - 1) / original) : 0;
  const left = extra - parlays * add;
  const weights = s.map(x => (x.mult || info.multiple) - 1);
  const sum = weights.reduce((v, w) => v + w, 0);
  const shares = weights.map(w => sum ? left * w / sum : left / s.length);
  const legs = s.map((x, i) => ({ ...x, mult: 1 + Math.floor(shares[i]) }));
  let rest = left - shares.reduce((v, x) => v + Math.floor(x), 0);
  const order = shares.map((x, i) => ({ i, frac: x % 1 })).sort((a, b) => b.frac - a.frac);
  for (const {i} of order) {
    if (!rest) break;
    legs[i].mult++;
    rest--;
  }
  return { legs, multiple: 1 + add };
}

function currentSelections(u, legs) {
  return legs.every(l => {
    const m = MATCHES[l.m];
    return E.sellable(u, m, l.play) && m.odds[l.play][l.opt] === l.sp
      && (l.play !== "rq" || l.hcap === m.hcap);
  });
}

// ---------------- view ----------------
const coverageLabel = (adv) => adv.bounds ? E.percentSpan(adv.bounds.hit) : adv.hitProb == null ? "跨玩法重叠，无法确定" : pctS(adv.hitProb);
function exposureText(u) {
  const w = E.wallet(u);
  return `今日投入 ${E.yuan(w.todayStake)} · 待结算占用 ${E.yuan(w.held)} · 可用 ${E.yuan(w.available)}`;
}

function distributionText(adv) {
  if(adv.bounds) return "整单净盈利概率 "+E.percentSpan(adv.bounds.profit)+" · 同场两项按结果重叠计算";
  const d = adv.distribution;
  if (!d) return adv.profitProb === 0 ? "最高回款未超过投入" : "整单净盈利概率暂时无法确定";
  return [`整单净盈利概率 ${pctS(d.profitProb)}`, d.evenProb > 0 && `持平 ${pctS(d.evenProb)}`,
    d.partialLossProb > 0 && `有回款仍净亏 ${pctS(d.partialLossProb)}`, `无回款 ${pctS(d.noReturnProb)}`].filter(Boolean).join(" · ");
}
export function calcView(u, focusId) {
  if (owner != null && owner !== u.id) reset();
  owner = u.id;
  if (sub !== "calc") lastFocus = null;
  if (shownFocus !== focusId) {
    shownFocus = focusId;
    foldedFocus = null;
    const m = MATCHES[focusId];
    if (m) toggled.add(m.matchDate || DAYS[m.day]?.date);
  }
  const activeCount = u.plans.filter((p) => !E.planStatus(u, p).settled).length;
  const top = `<div class="cx-top"><div class="cx-sub">
    <button class="pri-tab ${sub === "pri" ? "on" : ""}" data-a="csub" data-t="pri"><i class="pri-spark">★</i>系统今日优选策略</button>
    <button class="${sub === "calc" ? "on" : ""}" data-a="csub" data-t="calc">计算器</button>
    <button class="${sub === "lists" ? "on" : ""}" data-a="csub" data-t="lists">清单${activeCount ? `<em>${activeCount}</em>` : ""}</button>
    <button class="${sub === "acct" ? "on" : ""}" data-a="csub" data-t="acct">账户</button>
  </div>
    <button class="cx-skin" data-a="cskin" title="切换为体彩官网配色，便于对照"><i class="${skin === "official" ? "on" : ""}"></i>官网</button></div>`;
  if (sub === "pri") return `<div class="cx sk-${skin}">${top}<div class="cx-scroll pad">${prioritySideView(u)}</div></div>`;
  if (sub === "lists") return `<div class="cx sk-${skin}">${top}<div class="cx-scroll">${listsView(u)}</div></div>`;
  if (sub === "acct") return `<div class="cx sk-${skin}">${top}<div class="cx-scroll pad">${walletView(u)}</div></div>`;
  return `<div class="cx sk-${skin}">${top}
    <div class="cx-head"><span>足球计算器</span><small>虚拟演练 · 在售玩法</small></div>
    <div class="cx-tabs">${TABS.map(([k, l]) => `<button class="${ctab === k ? "on" : ""}" data-a="ctab" data-t="${k}">${l}</button>`).join("")}</div>
    <div class="cx-scroll" id="cx-scroll">${daysView(u, focusId)}</div>
    ${barView(u)}
  </div>`;
}

function prioritySideView(u) {
  const {decision:d, plan, unlocked, outdated, headline, groups} = E.todayPriorityStrategy(u);
  const head = `<div class="ps-hd"><span class="tagb up">${esc(E.riskLabel(u.profile.risk))}型</span><b>${esc(headline)}</b></div>`;
  const back = '<button class="k-btn ghost block" data-a="exitPri">返回单场研判</button>';
  if (!unlocked || !d || outdated) {
    const action = !d || outdated ? '<button class="k-btn ghost" data-a="reloadFeed">刷新赛程</button>'
      : !["closed","upcoming","data","paused","off_hours"].includes(d.status) ? '<button class="k-btn ghost" data-a="dailyDetails">查看当日分析权益</button>' : "";
    return `<div class="pri-side">${head}${action}${back}</div>`;
  }
  const values = plan ? [
    ["过关方式", E.passComboLabel(plan.passes, groups.length)],
    ["模拟投入", E.yuan(plan.stake)],
    ["整单净盈利概率", pctS(plan.profit)],
    ...E.planRisks(plan),
    ...(plan.hit !== plan.profit ? [["至少一注命中", pctS(plan.hit)]] : []),
    ...(plan.minHitPrize === plan.maxPrize ? [["命中回款", E.yuan(plan.maxPrize)]]
      : [["最低命中回款", E.yuan(plan.minHitPrize)], ["最高回款", E.yuan(plan.maxPrize)]]),
    ...(Number.isFinite(plan.maxLoss) ? [["最大损失", E.yuan(plan.maxLoss)]] : []),
  ] : !d.openCount ? [] : [
    ["在售场次", d.openCount], ["胜平负可单关", d.singleCount], ["胜平负可过关", d.passCount],
  ].filter(([,v]) => Number.isInteger(v));
  const focus = ["closed", "upcoming", "paused", "off_hours", "data"].includes(d.status) ? [] : d.focus || [];
  const rows = (plan ? groups : E.strategyGroups(focus)).map(({m, plays, items, name}) => {
    const play = plays.length === 1 ? PLAYS[plays[0]].name : "多玩法";
    return `<div class="ps-it">
      <div><small>${esc(m.no)} · ${esc(play)}</small><b>${esc(team(m.home))} vs ${esc(team(m.away))}</b>
        ${!plan ? `<small>${plays.map(p => esc(E.playStatus(u,m,p))).join(" · ")}</small>` : ""}</div>
      <div class="r"><strong>${esc(name)}</strong>${items.map(x => `<small>${esc((items.length > 1 ? x.name + " " : "") + x.detail)}</small>`).join("")}</div>
    </div>`;
  }).join("");
  return `<div class="pri-side">
    ${head}
    ${d.reason ? `<p class="hint">${esc(d.reason)}</p>` : ""}
    ${d.change ? `<p class="hint">${esc(d.change)}</p>` : ""}
    ${values.length ? `<div class="ps-sum">${values.map(([k,v]) => `<div><small>${k}</small><b>${esc(v)}</b></div>`).join("")}</div>` : ""}
    ${plan ? `<button class="k-btn pri block" data-a="applyPri">一键填入计算器 · ${E.yuan(plan.stake)}</button>` : ""}
    ${rows ? `<div class="ps-list">${plan ? "" : "<b>关注场次</b>"}${rows}</div>` : ""}
    ${rows ? '<button class="k-btn ghost block" data-a="dailyDetails">查看研判依据</button>' : ""}
    <button class="k-btn ghost block" data-a="profile">查看风控档案</button>
    ${back}
  </div>`;
}

function daysView(u, focusId) {
  const curDate = u.currentDate || DAYS[u.day]?.date || "";
  let html = "";
  for (const d of DAYS) {
    if (d.date < curDate && !sels.some(l => MATCHES[l.m]?.matchDate === d.date)) continue;
    const ms = E.dayMatches(d.date).filter(m => E.sellable(u,m) || m.id === focusId || sels.some(l => l.m === m.id));
    if (!ms.length) continue;
    const hide = !toggled.has(d.date);
    html += `<div class="cx-day"><span${d.date === curDate ? ' class="up"' : ""}>${d.date === curDate ? "今天 · " : ""}${d.wd} ${d.date} · 共 ${ms.length} 场</span><button data-a="cday" data-d="${d.date}"><i></i>${hide ? "展开" : "隐藏"}</button></div>`;
    if (!hide) html += ms.map((m) => matchView(u, m, m.id === focusId)).join("");
  }
  return html || `<div class="cx-empty"><b>当前暂无在售竞彩赛事</b><p>新场次开售后可在这里选择玩法。</p></div>`;
}

function cell(m, play, i, label, ai) {
  const on = has(m.id, play, i);
  return `<button ${on || selectable(E.cur(),m,play) ? "" : "disabled"} title="${E.playStatus(E.cur(),m,play)}" class="cx-o ${on ? "on" : ""}" data-a="cpick" data-m="${m.id}" data-p="${play}" data-i="${i}"><span>${label}</span><b>${E.hasQuote(m,play) ? m.odds[play][i].toFixed(2) : "—"}</b>${ai ? '<i class="ai">精选</i>' : ""}</button>`;
}
function playBadge(u,m,play) {
  const status = E.playStatus(u,m,play);
  return `<small class="cx-rule${E.sellable(u,m,play) && E.canSingleLeg(m,play) ? " single" : ""}" title="${PLAYS[play].name} · ${status}">${status}</small>`;
}
function spfRows(u, m, renderCell) {
  const h = m.hcap;
  const row = (play, tag, cls) => `<div class="cx-r3"><span class="hc ${cls}">${tag}${playBadge(u,m,play)}</span>${["胜", "平", "负"].map((l, i) => renderCell(play,i,l)).join("")}</div>`;
  return row("spf", "0", "") + row("rq", E.hasQuote(m,"rq") ? (h > 0 ? "+" : "") + h : "—", h < 0 ? "neg" : "pos");
}
function gridView(m, play, best) {
  const opts = PLAYS[play].opts, isBest = (i) => best?.play === play && best.opt === i;
  if (play === "crs") {
    const group = (from, to, wide) => `<div class="cx-crs">${opts.slice(from, to).map((o, k) => { const i = from + k; return cell(m, play, i, o, isBest(i)).replace('class="cx-o', `class="cx-o${o.includes("其他") ? " span" + wide : ""}`); }).join("")}</div>`;
    return group(0, 13, 2) + group(13, 18, 3) + group(18, 31, 2);
  }
  return `<div class="cx-g cx-${play}">${opts.map((o, i) => cell(m, play, i, play === "ttg" ? o : o, isBest(i))).join("")}</div>`;
}
function matchView(u, m, focus) {
  const open = focus ? foldedFocus !== m.id : expanded.has(m.id);
  const tier = open && E.sellable(u,m) && E.userCan(u,"canViewAiAnalysis",m.matchDate) ? E.matchTier(m) : null;
  const pick = tier?.pick;
  const value = tier?.featured && E.sellable(u, m, pick.play) ? pick : null;
  const picked = sels.filter((s) => s.m === m.id).length;
  const resultView = ctab === "spf" || ctab === "mix";
  const visible = (resultView ? ["spf","rq"] : [ctab]).filter(k=>E.sellable(u,m,k));
  const allSingle = visible.length === (resultView ? 2 : 1) && visible.every(k=>E.canSingleLeg(m,k));
  const passOnly = visible.length === (resultView ? 2 : 1) && visible.every(k=>E.playStatus(u,m,k)==="仅过关");
  let body = !open ? "" : resultView
    ? spfRows(u,m,(play,i,label) => cell(m,play,i,label,value?.play===play && value.opt===i))
    : gridView(m, ctab, value);
  if (open && ctab === "mix") body += `<button class="cx-more" data-a="cmore" data-m="${m.id}">更多选项${picked ? ` · 已选 ${picked}` : ""}<i></i></button>`;
  return `<div class="cx-m ${focus ? "focus" : ""}" id="cxm-${m.id}">
    <button type="button" class="cx-mh" style="width:100%;text-align:left;color:inherit;background:transparent" data-a="cmatch" data-m="${m.id}" aria-expanded="${open}">${allSingle ? '<i class="dan" title="当前玩法可单关">单</i>' : passOnly ? '<i class="dan off" title="当前玩法仅过关">串</i>' : ""}<div class="no"><b>${m.no}</b><small>${m.ko}</small></div><span class="lg" style="overflow-wrap:anywhere">${esc(m.league)}</span><div class="vs"><b>${team(m.home)}</b><em>VS</em><b>${team(m.away)}</b></div><span>${picked ? `<span class="pk">${picked}</span>` : ""}${open ? "▴" : "▾"}</span></button>
    ${E.sellable(u,m) ? "" : `<small class="hint cx-market">${esc(E.playStatus(u,m,ctab === "mix" ? "spf" : ctab))}</small>`}
    ${!open || resultView ? "" : `<small class="hint cx-market">${PLAYS[ctab].name} ${playBadge(u,m,ctab)}</small>`}
    ${open ? `<div class="cx-body">${body}</div>` : ""}
  </div>`;
}

function barView(u) {
  const info = E.planInfo(sels, passes, mult);
  const passText = info.passes.length ? E.passComboLabel(info.passes, info.n) + (info.weighted ? "（单关分注）" : "") : sels.length ? (info.avail.length ? "请选择" : info.passEligible ? "需再选1场" : "需调整选项") : "过关选择";
  const issues = sels.map((l,i) => {
    const m = MATCHES[l.m];
    const issue = !m ? "已归档" : !E.sellable(u,m,l.play) ? E.playStatus(u,m,l.play)
      : l.play === "rq" && m.hcap !== l.hcap ? `让球 ${l.hcap} → ${m.hcap}`
      : m.odds[l.play][l.opt] !== l.sp ? `SP ${l.sp.toFixed(2)} → ${m.odds[l.play][l.opt].toFixed(2)}`
      : passes.some(p => p === "single" ? !E.canSingleLeg(m,l.play) : !E.canPassLeg(m,l.play)) ? E.playStatus(u,m,l.play) : "";
    return issue ? `<button class="lnk" data-a="cremove" data-i="${i}">${esc(m?.no || l.m)} ${esc(savedOption(l))} · ${esc(issue)} · 移除</button>` : "";
  }).join("");
  const ready = info.count && !issues;
  const hint = issues || (info.invalidMultiple ? "请核对单关分注与过关倍数"
    : info.overflow ? `单票最高 ${E.MAX_TICKET_STAKE} 元，请减少选项或倍数`
    : sels.length && !info.avail.length ? passHint(info) : "");
  const legsHtml = info.weighted ? `<div class="cx-legs" style="max-height:24vh;overflow:auto">
    <div class="cx-legs-hd"><span>单关逐注设置倍数${info.sizes.length ? " · 串关共用下方倍数" : ""}</span><button type="button" data-a="cuniform">改统一倍数</button></div>
    ${sels.map((s, idx) => {
      const m = E.ticketMatch(s);
      const legStake = E.noteUnits([s], mult) * 2;
      return `<div class="cx-leg-row" data-leg-row="${idx}">
        <div class="cx-leg-n"><b>${E.optLabel(m, s.play, s.opt)}</b><small>${PLAYS[s.play].name} @${s.sp.toFixed(2)}</small></div>
        <div class="cx-lmul-box">
          <button type="button" data-a="clegmul" data-idx="${idx}" data-d="-1">−</button>
          <input class="cx-lmul" data-leg-idx="${idx}" type="number" inputmode="numeric" min="1" max="${E.MAX_MULT}" value="${s.mult}">
          <button type="button" data-a="clegmul" data-idx="${idx}" data-d="1">+</button>
          <span>倍</span>
        </div>
        <div class="cx-leg-amt"><b>¥${legStake}</b></div>
      </div>`;
    }).join("")}
  </div>` : "";
  const mulCtl = info.weighted && !info.sizes.length
    ? `<div class="cx-mul split-tag"><span>逐注设置</span><b>${info.count}单</b></div>`
    : `<div class="cx-mul"><button data-a="cmul" data-d="-1">−</button><input id="cmul" type="number" inputmode="numeric" min="1" max="${E.MAX_MULT}" value="${mult}"><button data-a="cmul" data-d="1">+</button><span>倍</span></div>`;
  const canEval = E.userCan(u, "canUsePlanEvaluate");
  const quotaTxt = canEval
    ? E.evalBalance(u)
    : `当前等级未开通 · <a href="#" data-a="ceval_upg">查看权益</a>`;
  return `<div class="cx-bar">
    <div class="cx-b1"><button class="cx-sel" data-a="csub" data-t="calc"><i>${new Set(sels.map((s) => s.m)).size}</i>已选</button><button class="cx-pass" data-a="cpass" ${sels.length ? "" : "disabled"}>${passText}</button><button class="cx-clr" data-a="cclear" ${sels.length ? "" : "disabled"}>清 空</button></div>
    ${legsHtml}
    <div class="cx-b2">${mulCtl}
      <div class="cx-amt"><span>${sels.length ? sourceLabel(ticketSource({legs:sels,passes,multiple:mult})) + " · " : ""}模拟投入：<b>${issues ? "—" : money(info.stake, 0)}</b> 元（${issues ? "—" : info.count} 注）</span><span>最高回款：<b class="hot">${issues ? "—" : money(info.maxPrize)}</b> 元</span></div></div>
    ${hint ? `<div class="cx-ai-line" style="max-height:5em;overflow:auto">${hint}</div>` : ""}
    <div class="cx-eval-q"><span>${quotaTxt}</span><button type="button" class="lnk" data-a="cevalhist">评估历史</button></div>
    <button class="cx-go" data-a="cplan" ${ready ? "" : "disabled"}>查看方案</button>
  </div>`;
}

// ---------------- plan sheet ----------------
function isWeightedLegs(legs) {
  return Array.isArray(legs) && legs.some((l) => Number(l.mult) > 0);
}
function savedOption(l) {
  if (l.play === "rq" && l.hcap == null) return PLAYS.rq.opts[l.opt] + "（原让球待核）";
  return E.optLabel(E.ticketMatch(l), l.play, l.opt);
}
function savedPrice(l) {
  return l.quoted === false ? "（无实报 SP）" : `@${l.sp.toFixed(2)}`;
}
function ticketRows(legs, includeUnits = false) {
  const byM = E.groupLegs(legs);
  return [...byM.entries()].sort((a, b) => a[0] - b[0]).map(([mid, ls]) => {
    const line = ls.find(l => l.play === "rq");
    const m = E.ticketMatch(line || ls[0]);
    const byPlay = {};
    for (const l of ls) (byPlay[l.play] ||= []).push(l);
    return {
      m,
      lines: Object.entries(byPlay).map(([p, arr]) => `${PLAYS[p].name}${p === "rq" ? (line.hcap == null ? "（原让球待核）" : `(${m.hcap > 0 ? "+" : ""}${m.hcap})`) : ""}：${arr.map((l) => {
        const source = l.quoted == null ? (m.live === false ? "演示" : "来源未记录") : l.quoted ? "采集" : "历史参考";
        return `${PLAYS[p].opts[l.opt]}${savedPrice(l)}（${source}）${includeUnits && l.mult ? ` 单关×${l.mult}倍` : ""}`;
      }).join(" / ")}`),
    };
  });
}
function shortTeam(name) {
  const t = String(team(name) || "");
  return t.length > 5 ? t.slice(0, 5) : t;
}
function shortNo(no) {
  const s = String(no || "");
  const m = s.match(/(\d{3})$/);
  return m ? m[1] : s;
}
function ticketBreakdown(p, u = null, bet = null) {
  if (!bet && p.betId) bet = (u || E.cur()).bets.find(b => b.id === p.betId);
  const cancelled = bet?.status === "cancelled";
  const hasVoid = p.legs.some(l => E.isVoided(MATCHES[l.m]));
  const hold = cancelled ? "已取消 · 占用已释放"
    : bet?.status === "pending" && bet.reviewReason ? bet.reviewReason
    : hasVoid && bet?.status === "pending" ? "已剔除取消场次，等待其余场次赛果" : "";
  const info = E.planInfo(bet?.legs || p.legs || [], p.passes || [], Math.max(1, Number(p.multiple) || 1), { historical: !!(bet || p.betId || p.id) });
  if (p.maxPrize != null) info.maxPrize = p.maxPrize;
  const weighted = info.weighted;
  const legState = (l) => {
    const m = MATCHES[l.m];
    if (!m || !u || !E.isSettled(u, m)) return { settled: false, hit: null, score: "" };
    const r = E.result(m);
    if (!Array.isArray(r?.ft) || r.ft.length < 2) return { settled: false, hit: null, score: "" };
    const hcap = l.hcap;
    if ((l.play === "hafu" && !m.htKnown) || (l.play === "rq" && l.hcap == null)) return { settled: false, hit: null, score: "" };
    const hit = E.outcome(l.play, r.ft, r.ht, hcap) === l.opt;
    return { settled: true, hit, score: `${r.ft[0]}:${r.ft[1]}` };
  };
  // Use the recorded expansion, including tickets saved under earlier limits.
  const recorded = bet?.notes?.length && bet.legs?.length
    ? bet.notes.map(indices => indices.map(i => bet.legs[i])) : info.notes;
  const notes = recorded.map((nt) => {
    const units = E.noteUnits(nt, info.multiple);
    const stake = 2 * units;
    const active = nt.filter(l => !E.isVoided(MATCHES[l.m]));
    const comboSp = active.reduce((acc, l) => acc * l.sp, 1);
    const prize = active.length ? E.notePrize(stake, active.map(l => l.sp), info.legacy) : stake;
    const states = active.map(legState);
    let status = "pending";
    if (cancelled) status = "cancelled";
    else if (!active.length) status = "refund";
    else if (hold && active.length !== nt.length) status = "review";
    else if (states.some((x) => x.settled && !x.hit)) status = "miss";
    else if (states.length && states.every((x) => x.settled && x.hit)) status = "hit";
    const groupKey = nt.length === 1 ? "single" : `${nt.length}x1`;
    const label = nt.length === 1
      ? (() => {
          const l = nt[0], m = E.ticketMatch(l);
          return `${m.no} ${shortTeam(m.home)} · ${PLAYS[l.play].name} · ${savedOption(l)}${savedPrice(l)}`;
        })()
      : nt.map((l) => {
          const m = E.ticketMatch(l);
          return `${shortNo(m.no)}${shortTeam(m.home)}(${PLAYS[l.play].name}·${savedOption(l)}${savedPrice(l)})`;
        }).join(" × ");
    return { nt, units, stake, comboSp, prize, status, groupKey, label };
  });
  const groupMap = new Map();
  for (const row of notes) {
    if (!groupMap.has(row.groupKey)) groupMap.set(row.groupKey, []);
    groupMap.get(row.groupKey).push(row);
  }
  const groups = [...groupMap.entries()].map(([key, list]) => {
    const name = E.passName(key);
    const subStake = list.reduce((s, x) => s + x.stake, 0);
    return { key, name, list, subStake };
  });
  const passFriendly = E.passComboLabel(p.passes, info.n);
  const headline = hold || (hasVoid ? "取消场次按原票剔除，其余场次按原报价结算" : weighted
    ? `单关分注 ${p.legs.length} 笔${info.sizes.length ? `，串关 ${notes.length - p.legs.length} 笔 × ${info.multiple} 倍` : ""}，总投入 ¥${money(p.stake, 0)}`
    : notes.length === 1
      ? `共 1 张票 · ${p.multiple} 倍，投入 ¥${money(p.stake, 0)}，猜中返 ¥${money(info.maxPrize)}`
      : `本单共 ${notes.length} 笔，平均每笔投 ¥${money(2 * (Number(p.multiple) || 1), 0)}（${p.multiple} 倍），总投入 ¥${money(p.stake, 0)}`);
  const isSettledAll = !hold && (bet ? bet.status !== "pending" : notes.length > 0 && notes.every(x => x.status !== "pending"));
  const hitNotes = notes.filter((x) => x.status === "hit");
  const refund = notes.filter(x => x.status === "refund").reduce((s,x) => s+x.stake,0);
  const sumPay = bet && bet.status !== "pending" ? Number(bet.payout || 0) : Math.round(hitNotes.reduce((s, x) => s + x.prize, refund) * 100) / 100;
  const net = cancelled ? 0 : hold ? null : Math.round((sumPay - Number(p.stake || 0)) * 100) / 100;
  return { info, weighted, notes, groups, passFriendly, headline, isSettledAll, hitNotes, sumPay, net, legState, hold, refund, hasVoid };
}
function noteAmount(n, hold) {
  const base = `${n.units}倍 投¥${n.stake}`;
  if (n.status === "cancelled") return base + " · 已撤销";
  if (n.status === "refund") return base + " · 原额退回";
  if (n.status === "review" || hold && n.status === "pending") return base + " · 待核";
  const pay = n.status === "miss" ? 0 : n.prize;
  const state = n.status === "pending" ? "若中" : n.status === "hit" ? "命中" : "未中";
  return `${base} · ${state}返¥${money(pay)} · 本注净额 ¥${money(pay - n.stake)}`;
}
export function ticketText(p) {
  const rows = ticketRows(p.legs);
  const bd = ticketBreakdown(p,E.cur());
  const weighted = bd.weighted;
  const siteName = E.S.cfg?.siteName || "稳茵量化风控沙盘";
  const detailLines = ["── 逐注金额明细 ──", ...bd.notes.map(n => `  [${E.passName(n.groupKey)}] ${n.label} | ${noteAmount(n,bd.hold)}`)];
  return [
    `【${siteName} · 虚拟演练清单】`,
    `竞彩足球 · ${ticketDate(p)}${p.at ? " · 北京时间 " + beijing(p.at) : ""}`,
    "────────────",
    ...rows.flatMap((r) => [`${r.m.no} ${team(r.m.home)} VS ${team(r.m.away)}`, ...r.lines.map((x) => "  " + x)]),
    "────────────",
    bd.headline,
    ...detailLines,
    "────────────",
    `过关方式：${bd.passFriendly}${weighted ? "（逐注设置倍数）" : ""}`,
    weighted ? `单关逐注设置倍数 ${p.legs.length} 笔${bd.info.sizes.length ? `，串关 ${p.multiple} 倍` : ""}` : `倍数：${p.multiple}倍`,
    `注数：${p.count}注　模拟投入：${p.stake}元${bd.hold ? "" : `　最高返还：${money(bd.info.maxPrize)}元`}`,
    ...(bd.isSettledAll ? [`实际回款 ¥${money(bd.sumPay)} · 整单净额 ¥${money(bd.net)}`] : []),
    "按清单记录的 SP 计算",
  ].join("\n");
}
function ticketHtml(p, extra = "", u = null, bet = null) {
  const rows = ticketRows(p.legs);
  const bd = ticketBreakdown(p, u, bet);
  const weighted = bd.weighted;
  const matchBadge = (mid) => {
    const m = MATCHES[mid];
    if (E.isVoided(m)) return '<em class="tk-res">已取消</em>';
    if (!m || !u || !E.isSettled(u, m)) return `<small>${E.ticketMatch({ m: mid }).ko}</small>`;
    const r = E.result(m);
    const sc = Array.isArray(r?.ft) && r.ft.length >= 2 ? `${r.ft[0]}:${r.ft[1]}` : "已完赛";
    const legsForM = (p.legs || []).filter((l) => l.m === mid);
    const results = legsForM.map(bd.legState);
    if (results.some(x => !x.settled)) return `<em class="tk-res">${sc} · 待确认</em>`;
    const anyHit = results.some(x => x.hit);
    return `<em class="tk-res ${anyHit ? "up" : "down"}">${sc} · ${anyHit ? "✓ 猜中" : "✗ 未中"}</em>`;
  };
  const renderGroups = () => bd.groups.map((g) => `<div class="tk-grp">
    <div class="tk-gh"><b>${g.name} · ${g.list.length} 笔（小计 ¥${money(g.subStake, 0)}）</b></div>
    ${g.list.map((n) => {
      const spTxt = n.nt.length > 1 && n.nt.every(l => l.quoted !== false) ? ` · 串赔 ${n.comboSp.toFixed(2)}` : "";
      return `<div class="tk-nr ${n.status}"><span class="tk-nl" style="overflow-wrap:anywhere">${esc(n.label)}${spTxt}</span><span class="tk-nv" style="white-space:normal">${noteAmount(n,bd.hold)}</span></div>`;
    }).join("")}
  </div>`).join("");
  let footBox = "";
  if (bd.isSettledAll) {
    const hitSum = bd.hasVoid
      ? '已按有效场次结算，退回 ¥' + money(bd.refund) + '，共回款 ¥' + money(bd.sumPay) + '，净额 ¥' + money(bd.net)
      : bd.hitNotes.length
      ? `${bd.notes.length} 笔中 <b>${bd.hitNotes.length}</b> 笔（${bd.hitNotes.map((x) => "¥" + money(x.prize)).join(" + ")}）= 回款 <b>¥${money(bd.sumPay)}</b>，减本金 ¥${money(p.stake, 0)} = <b class="${bd.net >= 0 ? "up" : "down"}">${bd.net >= 0 ? `净赚 +¥${money(bd.net)}` : `净亏 -¥${money(-bd.net)}`}</b>`
      : `共 ${bd.notes.length} 笔均未命中，回款 ¥0.00，净亏 <b class="down">-¥${money(p.stake, 0)}</b>`;
    footBox = `<div class="tk-calc"><b>算账明细：</b>${hitSum}</div>`;
  }
  const notesBody = !p.id && bd.notes.length <= 24
    ? renderGroups()
    : `<details class="tk-det"><summary>展开 ${bd.notes.length} 注回款与净额</summary>${renderGroups()}</details>`;
  return `<div class="tk">
    ${rows.map((r) => `<div class="tk-m"><div class="tk-h"><b>${r.m.no}</b><span>${team(r.m.home)} <em>VS</em> ${team(r.m.away)}</span>${matchBadge(r.m.id)}</div>${r.lines.map((x) => `<div class="tk-l">${esc(x)}</div>`).join("")}</div>`).join("")}
    <div class="tk-sum"><div><small>过关方式</small><b class="nowrap">${esc(bd.passFriendly)}${weighted ? "(分注)" : ""}</b></div><div><small>倍数</small><b class="nowrap">${weighted ? (bd.info.sizes.length ? `单关分注 · 串关${p.multiple}倍` : "逐注设置") : `${p.multiple} 倍`}</b></div><div><small>注数</small><b class="nowrap">${p.count} 笔</b></div><div><small>模拟投入</small><b class="nowrap">¥${money(p.stake, 0)}</b></div>${bd.hold ? "" : `<div class="w"><small>最高回款</small><b class="hot">¥${money(bd.info.maxPrize)}</b></div>`}</div>
    ${bd.notes.length ? `<div class="tk-notes">${bd.hold ? `<div class="tk-nhd">${esc(bd.hold)}</div>` : ""}${notesBody}${footBox}</div>` : ""}
    ${extra}
  </div>`;
}
async function copyText(t) {
  try { await navigator.clipboard.writeText(t); }
  catch {
    const ta = document.createElement("textarea"); ta.value = t; document.body.append(ta); ta.select();
    try { document.execCommand("copy"); } catch {} ta.remove();
  }
  toast("清单已复制，可粘贴到备忘录对照出票");
}

const beijing = at => new Date(at).toLocaleString("zh-CN", { timeZone: "Asia/Shanghai", hour12: false });
function sameTicket(a,b) {
  return a && b && a.multiple === b.multiple && a.passes.length === b.passes.length &&
    a.passes.every(p => b.passes.includes(p)) && a.legs.length === b.legs.length &&
    a.legs.every(l => b.legs.some(x => x.m === l.m && x.play === l.play && x.opt === l.opt &&
      x.sp === l.sp && (x.mult || 0) === (l.mult || 0) && (x.play !== "rq" || x.hcap === l.hcap)));
}
function ticketSource(ticket, origin = imported) {
  return sameTicket(ticket, origin) ? origin.source : undefined;
}
function sourceLabel(source) {
  return source === "match" ? "本场优选" : source === "daily" ? "今日优选" : "自选方案";
}
function recordedSource(p) {
  return p.isPriority ? "daily" : p.source === "match" ? "match" : undefined;
}
function recordedLabel(p) {
  const source = recordedSource(p);
  return source ? sourceLabel(source) + " · " : "";
}
function currentRecommendation(u, source, ticket) {
  const current = source === "match" ? E.matchRecommendations(u, MATCHES[ticket.legs[0].m]).optimal
    : E.todayPriorityStrategy(u).plan;
  if (current && sameTicket(ticket, {...current, multiple:current.mult})) return current;
  toast(sourceLabel(source) + "已更新，请重新核对", "err");
  return null;
}
function readableReport(u, mid) {
  const m = MATCHES[mid], g = m?.gossip;
  if (m?.live && m.llmGenerated && E.userCan(u,"canViewGossip",m.matchDate) &&
      g?.verdict && g.matchDate === m.matchDate && g.koIso === m.koIso && Number.isSafeInteger(g.at) && g.at > 0 && g.at <= Date.now()) return g;
}
function reportChoices(u, legs, versions) {
  return [...new Set(legs.map(l => l.m))].map(mid => {
    const g = readableReport(u, mid);
    if (!g) return "";
    return `<label class="hint" style="display:block;margin-top:8px;overflow-wrap:anywhere"><input type="checkbox" data-report="${mid}" value="${g.at}" ${versions?.[mid] === g.at ? "checked" : ""}> 我已阅读并采用 ${esc(MATCHES[mid].no)} ${beijing(g.at)}（北京时间）的系统研判 · ${esc(g.verdict)}</label>`;
  }).join("");
}
function optedReports(el) {
  const checked = el?.querySelectorAll("[data-report]:checked");
  if (checked?.length) return Object.fromEntries([...checked].map(c => [c.dataset.report, Number(c.value)]));
}

async function openPlan(u) {
  const info = E.planInfo(sels, passes, mult);
  if (info.overflow) { toast(`单票最高 ${E.MAX_TICKET_STAKE} 元，请减少选项或倍数`, "err"); return; }
  if (!info.count) return;
  if (!currentSelections(u, sels)) { toast("场次或报价已更新，请重新选择", "err"); return; }
  const p = { legs: sels.map(l => ({...l})), passes: info.passes, multiple: mult, count: info.count, stake: info.stake, maxPrize: info.maxPrize };
  const source = ticketSource(p);
  const plan = source && currentRecommendation(u, source, p);
  if (source && !plan) return;
  const adv = !source && E.planAdvice(u, info);
  const stats = plan ? ["整单净盈利概率 " + pctS(plan.profit), ...E.planRisks(plan).map(pair=>pair.join(" "))].join(" · ")
    : distributionText(adv) + " · 至少一注命中 " + coverageLabel(adv);
  const sizing = !adv ? "" : !adv.mult ? "最低投入超过预算参考额，可减少选项。"
    : info.weighted ? `整单参考 ${E.yuan(adv.suggestStake)}（单关逐注设置倍数）。`
    : `<button class="lnk" data-v="size">按预算参考调整为 ${adv.mult} 倍（${E.yuan(adv.suggestStake)}）</button>`;
  const advHtml = `<div class="tk-ai"><b>${sourceLabel(source)}</b> · ${stats}<br>${esc(info.profitCond)}。
    ${adv ? `<br>${sizing}${adv.tightened ? "已按回撤调整。" : ""}自选单笔上限 ${E.yuan(E.stakeBounds(u).hardCap)}。` : ""}
    <br>${exposureText(u)}</div>`;
  const evaluated = draftEvaluation?.userId === u.id && sameTicket(p,draftEvaluation);
  const cost = evaluated ? "原报告免费回看，规则诊断与 AI 解读分别标注。" :
    `${draftEvaluation ? "方案已变更，" : ""}已有 AI 解读免费回看。首次生成或重试成功用 1 次，优先用今日免费次数。规则诊断不计次。${E.evalBalance(u)}`;
  const r = await modal({
    kicker: "BETTING PLAN", title: "模拟方案", cls: `plan-sheet sk-${skin}`,
    body: ticketHtml(p, advHtml + reportChoices(u,p.legs) + `<p class="hint">${cost}</p>`, u),
    actions: [
      { v: "eval", label: evaluated ? (draftEvaluation.provider === "quant" ? "查看规则诊断" : "查看 AI 解读") : "系统方案评估", cls: "ghost block" },
      { v: "place", label: "确认模拟方案", cls: "pri block" },
    ],
  });
  if (E.cur()?.id !== u.id) return;
  if (r.v === "__close") return;
  if (ticketSource(p) !== source || !sameTicket(p,{legs:sels,passes,multiple:mult})) return toast("方案已变更，请重新核对","err");
  const versions = optedReports(r.el);
  if (r.v === "size" && adv) {
    mult = adv.mult;
    rerender();
    return openPlan(E.cur());
  }
  if (r.v === "eval") {
    await openPlanEvaluate(E.cur(),versions);
  } else if (r.v === "place") {
    await submit(E.cur(), p.legs, p.passes, p.multiple, undefined, versions);
  }
}

function evaluationCharge(ev) {
  if (ev.quotaSource === "none") return "规则诊断，未扣次数";
  if (ev.quotaSource === "free") return "已用当日免费次数 1 次";
  if (ev.quotaSource === "credit") return "已用长期次数 1 次";
  return "次数记录未提供";
}

async function openPlanEvaluate(u, versions, retry = false) {
  const info = E.planInfo(sels, passes, mult);
  if (!info.count || info.overflow) { toast("请先选择有效的方案选项", "err"); return; }
  if (!currentSelections(u, sels)) { toast("场次或报价已更新，请重新选择", "err"); return; }
  const legs = sels.map(l => ({ ...l }));
  const p = {legs, passes:info.passes, multiple:info.multiple};
  const source = ticketSource(p);
  if (source && !currentRecommendation(u, source, p)) return;
  if (!retry && draftEvaluation?.userId === u.id && sameTicket(p,draftEvaluation)) {
    return readEvaluation(u, draftEvaluation.id, p, info, versions);
  }
  if (!E.userCan(u, "canUsePlanEvaluate")) {
    const allowed = E.tiersWithPerm("canUsePlanEvaluate");
    const r = await modal({
      kicker: "MEMBERSHIP REQUIRED", title: "升级会员等级解锁系统方案评估",
      body: `<p>当前等级 <b>${esc(u.tierName || "免费试用")}</b> 暂未开通「系统方案评估」功能。${allowed.length ? `升级至 <b>${esc(allowed.join(" / "))}</b> 即可使用。` : ""}</p>`,
      actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "upg", label: "查看套餐权益", cls: "pri" }],
    });
    if (r.v === "upg") onUpgrade();
    return;
  }

  // Show lightweight loading modal while server computes deterministic metrics & AI diagnosis.
  modal({
    kicker: "PLAN REVIEW", title: "正在评估" + sourceLabel(source), cls: "eval-dlg",
    dismiss: false,
    body: `<div class="eval-loading"><p class="hint">正在核对各注的命中条件、回款和整单盈亏，并结合赛前资料解释风险…</p><div class="eval-slot"></div></div>`,
    actions: [],
  });
  const slot = $(".k-modal .eval-slot");
  if (slot) miniThink(slot, ["校验竞彩官方固定奖金与过关组合", "计算整单命中概率与风险等级", "结合战绩与伤停解释风险"], 320);

  const loader = $(".k-modal");
  const res = await E.evaluatePlan(u, legs, info.passes, info.multiple);
  if (loader && loader !== $(".k-modal")) return;
  loader?.remove();
  if (E.cur()?.id !== u.id) return;

  if (!res?.ok) {
    if (res?.status === 402) {
      const offers = [E.singleEvaluation(res.singleEvalPrice), ...(res.evalPackages ?? E.S.packages)
        .filter(p => p.enabled !== false && p.cycleType === "eval_pack" && p.evalCredits > 0)];
      const choice = await modal({
        kicker: "AI PLAN REVIEW", title: "加购 AI 自选评估",
        body: `<p>今日免费次数和长期次数已用完。深度解读会分析整单盈利条件与薄弱环节，完成后计次。历史报告免费回看。</p>
          <div class="eval-buy-list">
            ${offers.map(p => `<div class="eb-card"><div><b>${p.evalCredits} 次深度解读</b><small>长期有效 · 每次 ¥${(p.price / p.evalCredits).toFixed(2)}</small></div><button class="k-btn pri sm" data-v="${esc(p.id)}">¥${Number(p.price).toFixed(2)} 选购</button></div>`).join("")}
          </div>`,
        actions: [{ v: "__close", label: "返回方案", cls: "ghost" }],
      });
      const offer = offers.find(p => p.id === choice.v);
      if (offer) onEvalPurchase(offer.cycleType === "eval_single" ? "eval_single" : "package", offer.id, offer);
      return;
    }
    if (res?.status === 403) {
      toast(res.msg || "当前会员等级无权使用此功能", "err");
      return;
    }
    toast(res?.msg || "未取得报告，请从评估历史核对", "err");
    return;
  }

  const ev = res.evaluation;
  if (!ev || (ev.userId && ev.userId !== u.id) || (ev.legs && !sameTicket(p,ev))) return toast("评估与当前方案不符","err");
  if (ev.id) draftEvaluation = {...p, userId:u.id, id:ev.id, provider:ev.provider};
  rerender();
  await showEvaluation(ev, info, legs, versions);
}

async function readEvaluation(u, id, p, info, versions) {
  const res = await get("/api/plans/evaluations?id=" + encodeURIComponent(id));
  if (E.cur()?.id !== u.id) return;
  const ev = res?.ok && res.evaluations?.find(ev => ev.id === id && ev.userId === u.id && sameTicket(p,ev));
  if (!ev) return toast(res?.msg || "未找到对应报告，请查评估历史","err");
  await showEvaluation({...ev,reused:true},info,p.legs,versions);
}

async function showEvaluation(ev, info, legs, versions) {
  const m = ev.metrics, d = ev.diagnosis;
  const nu = E.cur();
  if (info && (!currentSelections(nu,legs) || !E.planInfo(legs,info.passes,info.multiple).count)) info = null;
  const riskCls = m.riskScore >= 75 ? "down" : m.riskScore >= 55 ? "warn" : "up";
  const provLabel = ev.provider === "xai_grok" ? "xAI Grok 解读" : ev.provider === "openai_compat" ? "AI 解读" : "模拟回款与风险测算";
  const affordable = m.suggestedStake >= 2 * m.noteCount;
  const needAdjust = info && !ev.reused && m.suggestedStake >= 2 * info.count && m.stake > m.suggestedStake && m.suggestedStake <= E.wallet(nu).available;
  const canRetry = info && ev.provider === "quant" && E.userCan(nu,"canUsePlanEvaluate");
  const bodyHtml = `<div class="eval-rep">
    <div class="ev-sec">
      <div class="ev-sh"><b>① 模拟盈亏与风险</b><small>${beijing(ev.createdAt)} 北京时间</small></div>
      <div class="ev-grid">
        <div><small>整单净盈利概率</small><b>${m.bounds ? E.percentSpan(m.bounds.profit) : m.profitProbUnavailable ? "—" : pctS(m.profitProb)}</b><span>至少一注命中 ${m.bounds ? E.percentSpan(m.bounds.hit) : m.hitProbUnavailable ? "—" : pctS(m.jointHitProb)}</span></div>
        <div><small>投入占本金比例</small><b class="${m.bankrollSharePct > 10 ? "down" : ""}">${m.stake > 0 && m.bankrollSharePct < 0.1 ? "&lt;0.1" : m.bankrollSharePct.toFixed(1)}%</b><span>模拟投入 ¥${money(m.stake, 0)}（${m.noteCount}注）</span></div>
        <div><small>综合风险评分</small><b class="${riskCls}">${m.riskScore} / 100</b><span>${esc(m.riskLevel)}</span></div>
        <div><small>风控参考额</small><b>¥${money(m.suggestedStake, 0)}</b><span>${!affordable ? "可用额度不足" : m.stake > m.suggestedStake ? "高于参考额" : "未超过参考额"}</span></div>
      </div>
      <div class="ev-cond"><b>净盈利条件</b> ${esc(m.profitCondition)}（最高回款 ¥${money(m.maxPrize)}）</div>
      ${info ? `<div class="ev-cond">当前账户 · ${exposureText(nu)}</div>` : ""}
      ${d.selections?.length ? `<details><summary>评估时选项与逐注金额</summary>${[...d.selections,...(d.notes || [])].map(x=>`<p>${esc(x)}</p>`).join("")}</details>` : ""}
    </div>
    <div class="ev-sec">
      <div class="ev-sh"><b>② ${ev.provider === "quant" ? "方案规则诊断" : "AI 解读"}</b><span class="tagb ${riskCls}">${esc(d.verdict)}</span><small>${provLabel}</small></div>
      <p class="ev-sum">${esc(d.summary)}</p>
      <div class="ev-sub"><b>核心风险点</b><ul>${(d.riskPoints || []).map((x) => `<li>${esc(x)}</li>`).join("")}</ul></div>
      <div class="ev-sub"><b>模拟投入建议</b><p>${esc(d.sizingAdvice)}</p></div>
      ${d.intelEvidence?.length ? `<div class="ev-sub"><b>关联赛前报道</b><ul>${d.intelEvidence.map((x) =>
      `<li><a class="lnk" href="${esc(x.url)}" target="_blank" rel="noopener">${esc(x.source)} · ${esc(x.title)}</a> <small>${esc(x.publishedAt)}</small></li>`).join("")}</ul></div>` :
      (d.intelNotes || []).length ? `<div class="ev-sub"><b>数据范围</b><ul>${d.intelNotes.map((x) => `<li>${esc(x)}</li>`).join("")}</ul></div>` : ""}
    </div>
    ${canRetry ? `<p class="hint">本稿仅含规则诊断。重试成功生成新 AI 解读才用 1 次，优先使用今日免费次数。</p>` : ""}
    ${info ? reportChoices(nu,legs,versions) : ""}
    <div class="ev-foot-note">${ev.reused ? "本次免费回看 · 原评估" : ""}${evaluationCharge(ev)} · ${E.evalBalance(nu)}</div>
  </div>`;

  const acts = [{ v: "__close", label: info ? "返回修改" : "关闭", cls: "ghost" }];
  if (canRetry) acts.push({ v: "retry", label: "重试 AI 解读 · 成功用 1 次", cls: "ghost" });
  if (needAdjust) {
    acts.push({ v: "adopt_bet", label: `下调至 ${E.yuan(m.suggestedStake)} 并按自选提交`, cls: "ghost" });
  }
  if (info && m.stake <= E.wallet(nu).available) acts.push({ v: "bet_now", label: `确认模拟投注 · ¥${money(m.stake, 0)}`, cls: "pri" });

  const act = await modal({
    kicker: "AI FEASIBILITY REPORT", title: ev.provider === "quant" ? "方案规则诊断" : "系统方案评估 · AI 解读", wide: true, cls: "eval-dlg plan-sheet",
    body: bodyHtml,
    actions: acts,
  });
  if (!info || E.cur()?.id !== nu.id) return;
  if (act.v === "retry" && canRetry) {
    if (!sameTicket(ev,{legs:sels,passes,multiple:mult})) return toast("方案已变更，请重新核对","err");
    return openPlanEvaluate(E.cur(),optedReports(act.el),true);
  }
  if (act.v === "bet_now") {
    await submit(E.cur(), legs, info.passes, info.multiple, undefined, optedReports(act.el));
  } else if (act.v === "adopt_bet") {
    const resized = resizedPlan(legs, info, m.suggestedStake);
    if (!resized) { toast("建议额不足以保留全部选项", "err"); return; }
    await submit(E.cur(), resized.legs, info.passes, resized.multiple, undefined, optedReports(act.el));
  }
}

async function openEvalHistory() {
  const uid = E.cur().id;
  const res = await E.listPlanEvaluations();
  if (E.cur()?.id !== uid) return;
  if (!res?.ok) return toast(res?.msg || "评估历史读取失败","err");
  const list = (res.evaluations || []).filter(ev => ev.userId === uid);
  const r = await modal({
    kicker: "EVALUATION HISTORY", title: "方案评估历史 · 免费回看", wide: true,
    body: list.length ? `<div class="ev-hist">${list.map((ev,i) => `<div class="ev-hrow">
      <div class="ev-hh"><b>${esc(ev.diagnosis.verdict)}</b><small>${beijing(ev.createdAt)} 北京时间 · ${ev.provider === "quant" ? "" : "AI 解读 · "}${evaluationCharge(ev)}</small></div>
      <p>${esc(ev.diagnosis.selections?.join("；") || ev.diagnosis.summary)}</p>
      <button class="lnk" data-v="${i}">查看报告 · 投入 ¥${money(ev.stake,0)}</button>
    </div>`).join("")}</div>` : `<p class="hint">暂无方案评估记录</p>`,
    actions: [{ v: "__close", label: "关闭", cls: "pri" }],
  });
  const ev = list[Number(r.v)];
  if (ev && E.cur()?.id === uid) await showEvaluation({...ev,reused:true});
}

async function submit(u, s, ps, m, saved, reportVersions) {
  if (E.cur()?.id !== u.id) return false;
  if (!s.every(l => MATCHES[l.m])) { toast("部分赛事已归档", "err"); return false; }
  const origin = saved ? {...saved, source:recordedSource(saved)} : imported;
  const info = E.planInfo(s, ps, m);
  const w = E.wallet(u), adv = E.planAdvice(u, info);
  if (!adv || info.passes.length !== ps.length || !currentSelections(u, s)) {
    toast("方案已失效，请核对场次和选项", "err"); return false;
  }
  const refMult = adv.mult;
  const recent = E.epochBets(u).filter((b) => b.status !== "pending").sort((x, y) => y.settledAt - x.settledAt);
  const streak = recent.length >= 2 && recent[0].payout < recent[0].stake && recent[1].payout < recent[1].stake;
  const hot = !adv.capMult || info.stake >= w.net * 0.35 || (!info.weighted && m > adv.capMult && info.stake > adv.capStake * 1.15) || (info.weighted && info.stake > adv.capStake * 1.15) || (streak && info.stake > adv.suggestStake * 2);
  if (hot && info.stake <= w.available) {
    const ticket = {legs:s, passes:info.passes, multiple:m};
    const before = ticketSource(ticket, origin);
    if (before && !currentRecommendation(E.cur(), before, ticket)) return false;
    await E.breakerLog(u);
    const c = E.S.cfg.copy.breaker;
    const ratio = adv.suggestStake ? (info.stake / adv.suggestStake).toFixed(1) : null;
    const body = !ratio ? "最低投入超过本单风控参考额，可减少选项。" : c[1].replace("{amount}", money(info.stake, 0)).replace("{times}", ratio).replace("{pct}", E.pct(info.stake / w.net));
    const reference = before ? "" : `<div><small>建议投入</small><b class="up">¥${money(adv.suggestStake, 0)}</b></div>`;
    const r = await modal({ kicker: "RISK CONTROL", title: c[0], cls: "breaker",
      body: `<p>${before ? "请核对当前余额和本次模拟投入，修改后按自选方案提交。" : body}</p>
        <div class="cmp"><div><small>本次投入</small><b class="down">¥${money(info.stake, 0)}</b></div>${reference}<div><small>虚拟资金</small><b>${E.yuan(w.net)}</b></div></div>`,
      actions: [before ? {v:"__close", label:"返回修改", cls:"pri"} : adv.capMult ? { v: "adopt", label: info.weighted ? `按风控比例缩减至 ¥${money(adv.suggestStake, 0)}` : `按建议 ${refMult} 倍提交`, cls: "pri" } : null,
        { v: "go", label: "仍按原方案提交", cls: "ghost" }].filter(Boolean) });
    if (r.v !== "adopt" && r.v !== "go") return false;
    if (r.v === "adopt") {
      const resized = resizedPlan(s, info, adv.suggestStake);
      if (!resized) return false;
      s = resized.legs;
      m = resized.multiple;
    }
  }
  const final = E.planInfo(s, info.passes, m);
  if (!final.count || !currentSelections(u, s)) { toast("请重新核对场次、报价及倍数", "err"); return false; }
  if (E.cur()?.id !== u.id) return false;
  if (final.stake > E.wallet(E.cur()).available) { toast("可用余额不足", "err"); return false; }
  const ticket = {legs:s, passes:info.passes, multiple:m};
  const source = ticketSource(ticket, origin);
  if (source && !currentRecommendation(E.cur(), source, ticket)) return false;
  if (reportVersions && !Object.entries(reportVersions).every(([mid,at]) =>
    s.some(l => l.m === Number(mid)) && readableReport(E.cur(),Number(mid))?.at === at)) {
    toast("研判版本或查看权限已变更，请重新确认","err"); return false;
  }
  const res = await E.placePlan(E.cur(), s, info.passes, m, saved, source === "daily", reportVersions, source === "match" ? source : undefined);
  if (!res?.ok) { toast(res?.msg || "提交失败", "err"); return false; }
  toast(`已提交 ${res.count} 注 · ${E.yuan(res.total)}`);
  if (!saved) { draftEvaluation = null; sels = []; passes = []; manualPass = false; mult = 1; imported = null; }
  rerender();
  return true;
}

// ---------------- pass chooser & more-options sheet ----------------
function passHint(info) {
  if (!info.passEligible) return info.avail.length ? "所选玩法仅可按单关计算" : "所选玩法没有共同可用的投注方式，请分开选择";
  return info.n < 2 ? "请选择另一场支持过关的比赛" : "请在过关选择中确认组合";
}
async function openPass() {
  const info = E.planInfo(sels, passes, mult);
  if (!info.avail.length) { toast(passHint(info), "err"); return; }
  let pick = [...info.passes];
  const body = () => `<p class="hint">已选 ${info.n} 场比赛，最高可选 ${info.avail.at(-1) ? E.passName(info.avail.at(-1)) : "—"}${info.limit < 8 ? `（含比分/半全场/总进球，最多 ${info.limit} 串 1）` : ""}${info.passEligible ? "" : "（含不可过关的玩法）"}。${info.avail.length > 1 ? "可多选。" : ""}</p>
    <div class="pass-g">${info.avail.map((p) => `<button class="${pick.includes(p) ? "on" : ""}" data-v="p:${p}">${E.passName(p)}</button>`).join("")}</div>`;
  const r = await modal({
    kicker: "PASS TYPE", title: "过关选择", body: body(), cls: `pass-sheet sk-${skin}`,
    actions: [{ v: "ok", label: "确定", cls: "pri block" }],
    onAction: (v, el) => {
      if (v.startsWith("p:")) { const p = v.slice(2); pick = pick.includes(p) ? pick.filter((x) => x !== p) : [...pick, p]; $(".k-body", el).innerHTML = body(); return true; }
      if (v === "ok" && !pick.length) { toast("请至少选择一种过关方式", "err"); return true; }
      return false;
    },
  });
  if (r.v === "ok") {
    passes = pick;
    manualPass = true;
    if (!passes.includes("single")) {
      for (const s of sels) delete s.mult;
    }
    rerender();
  }
}
async function openMore(u, mid) {
  const m = MATCHES[mid];
  const sec = (title, html) => `<h5 class="ms-t">${title}</h5>${html}`;
  const cellV = (play, i, label) => `<button ${has(mid,play,i) || selectable(u,m,play) ? "" : "disabled"} class="cx-o ${has(mid, play, i) ? "on" : ""}" data-v="t:${play}:${i}"><span>${label}</span><b>${E.hasQuote(m,play) ? m.odds[play][i].toFixed(2) : "—"}</b></button>`;
  const body = () => {
    const spf = spfRows(u,m,cellV);
    const crs = [[0, 13], [13, 18], [18, 31]].map(([a, b]) => `<div class="cx-crs">${PLAYS.crs.opts.slice(a, b).map((o, k) => cellV("crs", a + k, o).replace('class="cx-o', `class="cx-o${o === "平其他" ? " span3" : o.includes("其他") ? " span2" : ""}`)).join("")}</div>`).join("");
    const n = sels.filter((s) => s.m === mid).length;
    return `<div class="ms-h"><b>已选 ${n} 项</b><span>${m.no} · ${m.ko} · ${m.league}</span><div class="vs"><b>${team(m.home)}</b><em>VS</em><b>${team(m.away)}</b></div></div>
      ${sec("胜平负 / 让球胜平负", spf)}${sec("比分 " + playBadge(u,m,"crs"), crs)}${sec("进球数 " + playBadge(u,m,"ttg"), `<div class="cx-g cx-ttg">${PLAYS.ttg.opts.map((o, i) => cellV("ttg", i, o)).join("")}</div>`)}${sec("半全场 " + playBadge(u,m,"hafu"), `<div class="cx-g cx-hafu">${PLAYS.hafu.opts.map((o, i) => cellV("hafu", i, o)).join("")}</div>`)}`;
  };
  await modal({
    kicker: "MORE OPTIONS", title: "", body: body(), cls: `more-sheet sk-${skin}`,
    actions: [{ v: "ok", label: "确定", cls: "pri block lg" }],
    onAction: (v, el) => {
      if (v.startsWith("t:")) { const [, play, i] = v.split(":"); toggle(mid, play, Number(i)); const b = $(".k-body", el), st = el.querySelector(".k-dlg").scrollTop; b.innerHTML = body(); el.querySelector(".k-dlg").scrollTop = st; return true; }
      return false;
    },
  });
  rerender();
}

// ---------------- lists (进行中清单 + 历史清单) & Canvas PNG export ----------------
function saveTicketImage(p) {
  const bd = ticketBreakdown(p,E.cur());
  const rows = ticketRows(p.legs,bd.notes.length > 16);
  const lines = rows.flatMap((r) => [{ type: "m", text: `${r.m.no}  ${team(r.m.home)} VS ${team(r.m.away)}  (${r.m.ko})` }, ...r.lines.map((l) => ({ type: "l", text: l }))]);
  const noteLines = bd.notes.length <= 16
    ? [{ type: "sh", text: `每笔出票与金额明细（${bd.headline}）` }, ...bd.notes.map((n) => ({
        type: "n",
        left: `[${E.passName(n.groupKey)}] ${n.label}${n.nt.length > 1 && n.nt.every(l => l.quoted !== false) ? ` · 串赔${n.comboSp.toFixed(2)}` : ""}`,
        right: noteAmount(n,bd.hold),
      }))]
    : [{ type: "sh", text: bd.headline }, ...bd.groups.map((g) => ({
        type: "n", left: `${g.name}（${g.list.length} 笔）`, right: `小计 ¥${money(g.subStake, 0)}`,
      }))];
  const W = 760, H = 280 + lines.length * 34 + noteLines.length * 28;
  const cv = document.createElement("canvas");
  cv.width = W; cv.height = H;
  const ctx = cv.getContext("2d");
  // Crisp light receipt card suitable for saving to phone album & offline store reference
  ctx.fillStyle = "#ffffff";
  ctx.fillRect(0, 0, W, H);
  // Top brand gradient header
  const grad = ctx.createLinearGradient(0, 0, W, 0);
  grad.addColorStop(0, "#0b2239"); grad.addColorStop(1, "#0d4a3a");
  ctx.fillStyle = grad;
  ctx.fillRect(0, 0, W, 86);
  const siteName = E.S.cfg?.siteName || "稳茵量化风控沙盘";
  const siteEn = E.S.cfg?.siteEnName || "WENYIN QUANT";
  ctx.fillStyle = "#20d39a";
  ctx.font = "700 22px system-ui, 'PingFang SC', 'Microsoft YaHei', sans-serif";
  ctx.fillText(`${siteName} · 竞彩足球参考清单`, 28, 42);
  ctx.fillStyle = "#b8d6ea";
  ctx.font = "500 13px system-ui, 'PingFang SC', 'Microsoft YaHei', sans-serif";
  ctx.fillText(`${siteEn}  |  保存时间 ${beijing(p.at)} 北京时间`, 28, 68);

  let y = 118;
  for (const row of lines) {
    if (row.type === "m") {
      ctx.fillStyle = "#f2f6fa";
      ctx.fillRect(24, y - 22, W - 48, 30);
      ctx.fillStyle = "#12263a";
      ctx.font = "700 15px system-ui, 'PingFang SC', 'Microsoft YaHei', sans-serif";
      ctx.fillText(row.text, 34, y - 1);
    } else {
      ctx.fillStyle = "#334455";
      ctx.font = "500 14px 'SF Mono', Consolas, 'Microsoft YaHei', sans-serif";
      ctx.fillText("  " + row.text, 34, y - 2, W - 68);
    }
    y += 34;
  }

  y += 6;
  for (const nl of noteLines) {
    if (nl.type === "sh") {
      ctx.fillStyle = "#0e3050";
      ctx.font = "700 13px system-ui, 'PingFang SC', 'Microsoft YaHei', sans-serif";
      ctx.fillText(nl.text, 28, y);
    } else {
      ctx.fillStyle = "#2b3e52";
      ctx.font = "500 12px 'SF Mono', Consolas, 'Microsoft YaHei', sans-serif";
      ctx.fillText(nl.left, 30, y, W - 76 - ctx.measureText(nl.right).width);
      ctx.fillStyle = "#0a7a52";
      ctx.font = "700 12px 'SF Mono', Consolas, 'Microsoft YaHei', sans-serif";
      const tw = ctx.measureText(nl.right).width;
      ctx.fillText(nl.right, W - 30 - tw, y);
    }
    y += 28;
  }

  // Summary box
  y += 4;
  ctx.strokeStyle = "#d5e0ea"; ctx.lineWidth = 1.5;
  ctx.strokeRect(24, y, W - 48, 86);
  ctx.fillStyle = "#f8fbfe"; ctx.fillRect(25, y + 1, W - 50, 84);
  const weighted = bd.weighted;
  ctx.fillStyle = "#5a6b7c"; ctx.font = "500 13px system-ui, 'Microsoft YaHei', sans-serif";
  ctx.fillText(`过关方式：${bd.passFriendly}    ${weighted ? (bd.info.sizes.length ? `单关分注 · 串关${p.multiple}倍` : "逐注设置") : `倍数：${p.multiple} 倍`}    注数：${p.count} 笔`, 40, y + 28);
  ctx.fillStyle = "#12263a"; ctx.font = "700 18px system-ui, 'Microsoft YaHei', sans-serif";
  ctx.fillText(`总投入：¥${money(p.stake, 0)}`, 40, y + 62);
  ctx.fillStyle = "#d92b3a";
  if (bd.isSettledAll) ctx.fillText(`回款 ¥${money(bd.sumPay)} · 整单净额 ¥${money(bd.net)}`, 295, y + 62, W - 338);
  else if (!bd.hold) ctx.fillText(`最高可返：¥${money(bd.info.maxPrize)}`, 320, y + 62);

  ctx.fillStyle = "#8a99a8"; ctx.font = "500 11px system-ui, 'Microsoft YaHei', sans-serif";
  ctx.fillText("虚拟沙盘演练清单 · 按记录的 SP 计算", 28, H - 16);

  const a = document.createElement("a");
  a.download = `quant-ticket-${p.id.slice(-5)}.png`;
  a.href = cv.toDataURL("image/png");
  a.click();
  toast("清单图片已生成并开始保存到相册 / 下载目录");
}

function ticketDate(p) {
  const dates = [...new Set(p.legs.map(l => MATCHES[l.m]?.matchDate))].sort();
  if (dates.some(d => !d)) return "日期待核";
  return dates.length === 1 ? dates[0] : "跨日 " + dates.join("、");
}

function planLinks(p) {
  return `<div class="pl-act" style="flex-wrap:wrap">
    ${p.evaluationId ? `<button class="lnk" data-a="lreport" data-id="${esc(p.id)}">${p.evaluationProvider === "quant" ? "查看规则诊断" : "查看方案报告"} · 免费</button>` : ""}
    <button class="lnk" data-a="lcopy" data-id="${esc(p.id)}">复制逐注明细</button>
    ${p.betId ? `<button class="lnk" data-archive-plan="${esc(p.betId)}">保存时研判与复盘</button>` : ""}
  </div>`;
}
function listsView(u) {
  const active = [], history = [];
  for (const p of u.plans) {
    const info = E.planStatus(u, p);
    (info.settled ? history : active).push({ p, ...info });
  }
  if (!active.length && !history.length) {
    return `<div class="cx-empty"><b>还没有投注清单</b><button class="lnk" data-a="cevalhist">评估历史</button><p>在计算器里选好比赛与过关方式，点击「查看方案 → 确认模拟方案」，将自动生成进行中清单并同步到虚拟账户。</p><button class="k-btn pri" data-a="csub" data-t="calc">去计算器选号</button></div>`;
  }
  const sections = new Map();
  for (const entry of active) {
    const date = ticketDate(entry.p);
    if (!sections.has(date)) sections.set(date, []);
    sections.get(date).push(entry);
  }
  const allHistChecked = history.length > 0 && history.every((x) => selHistory.has(x.p.id));
  const actSelN = active.filter((x) => selActive.has(x.p.id)).length;
  const histSelN = history.filter((x) => selHistory.has(x.p.id)).length;

  const activeHtml = `<div class="pl-sec">
    <div class="pl-bar">
      <b>进行中清单 <em>${active.length}</em></b>
      ${actSelN ? `<button class="k-btn sm ghost danger" data-a="ldelbulk" data-g="act">移除选中 (${actSelN})</button>` : ""}
    </div>
    ${active.length ? [...sections.entries()].sort(([a],[b]) => a.localeCompare(b)).map(([date, entries]) => {
      const checkedAll = entries.every(({p}) => selActive.has(p.id));
      return `<div class="pl-bar"><b>${esc(date)} · ${entries.length} 单</b>
        <div class="pl-bar-r"><label class="pl-chk"><input type="checkbox" data-a="lall" data-g="act" data-date="${esc(date)}" ${checkedAll ? "checked" : ""}><span>全选本组</span></label>
        ${!actSelN && /^\d{4}-\d{2}-\d{2}$/.test(date) ? `<button class="k-btn sm ghost danger" data-a="ldelbulk" data-g="act" data-date="${date}">移除当日清单</button>` : ""}
        </div></div>${entries.map(({ p, bet }) => {
      const checked = selActive.has(p.id);
      const st = bet ? `<em class="st s-p">${bet.reviewReason ? "待核" : "待开奖"}</em>` : `<em class="st">进行中</em>`;
      return `<div class="pl-card">
        <div class="pl-ch"><label class="pl-chk"><input type="checkbox" data-a="lchk" data-g="act" data-id="${p.id}" ${checked ? "checked" : ""}><b>${recordedLabel(p)}${beijing(p.at)}</b></label>${st}</div>
        ${ticketHtml(p, "", u, bet)}${planLinks(p)}
        <div class="pl-act">
          <button class="k-btn sm pri" data-a="lsaveimg" data-id="${p.id}">一键保存相册</button>
          <button class="k-btn sm ghost danger" data-a="ldelone" data-id="${p.id}">移除本单</button>
        </div>
      </div>`;
    }).join("")}`;
    }).join("") : `<div class="pl-empty-s">暂无进行中的模拟投注单</div>`}
  </div>`;

  const historyHtml = `<div class="pl-sec hist ${histOpen ? "open" : ""}">
    <div class="pl-bar clk" data-a="lhisttog">
      <b>历史清单 <em>${history.length}</em></b>
      <span class="pl-tog">${histOpen ? "收起 ▲" : "展开查看 ▼"}</span>
    </div>
    ${histOpen ? (history.length ? `<div class="pl-bar sub">
      <label class="pl-chk"><input type="checkbox" data-a="lall" data-g="hist" ${allHistChecked ? "checked" : ""}><span>全选历史</span></label>
      <button class="k-btn sm ghost danger" data-a="ldelbulk" data-g="hist">${histSelN ? `移除选中 (${histSelN})` : "移除历史清单"}</button>
    </div>` + history.map(({ p, bet }) => {
      const checked = selHistory.has(p.id);
      let st = `<em class="st">已开奖</em>`;
      if (bet?.status === "cancelled") st = '<em class="st s-n">已取消 · 占用已释放</em>';
      else if (bet) {
        const pl = Math.round((bet.payout - bet.stake) * 100) / 100;
        if (pl > 0.005) st = `<em class="st s-w">回款 ¥${money(bet.payout)} · 净赚 +¥${money(pl)}</em>`;
        else if (bet.payout > 0 && Math.abs(pl) <= 0.005) st = `<em class="st s-n">回款 ¥${money(bet.payout)} / 持平 ¥0.00</em>`;
        else if (bet.payout > 0 && pl < -0.005) st = `<em class="st s-l">回款 ¥${money(bet.payout)} / 净亏 -¥${money(-pl)}</em>`;
        else st = `<em class="st s-l">未中奖 · 净亏 -¥${money(bet.stake)}</em>`;
      }
      return `<div class="pl-card arch">
        <div class="pl-ch"><label class="pl-chk"><input type="checkbox" data-a="lchk" data-g="hist" data-id="${p.id}" ${checked ? "checked" : ""}><b>${recordedLabel(p)}${beijing(p.at)}</b></label>${st}</div>
        ${ticketHtml(p, "", u, bet)}${planLinks(p)}
        <div class="pl-act"><button class="k-btn sm pri" data-a="lsaveimg" data-id="${p.id}">保存图片</button><button class="k-btn sm ghost danger" data-a="ldelhist" data-id="${p.id}">移除本单</button></div>
      </div>`;
    }).join("") : `<div class="pl-empty-s">暂无已开奖历史清单</div>`) : ""}
  </div>`;

  return `<div class="pl-bar"><b>模拟清单</b><button class="lnk" data-a="cevalhist">评估历史</button></div>` + activeHtml + historyHtml;
}
export function betRow(b) {
  const first = E.ticketMatch(b.legs[0]);
  let label, pick, right;
  if (b.notes) {
    const groups = E.groupLegs(b.legs);
    const weighted = b.passes.includes("single") && isWeightedLegs(b.legs);
    label = E.passComboLabel(b.passes, groups.size) + (weighted ? "（分注）" : "");
    pick = [...groups.values()].map(legs => {
      const choices = legs.map(l => `${PLAYS[l.play].name}·${savedOption(l)}${savedPrice(l)}${l.mult ? `×${l.mult}倍` : ""}`);
      return E.ticketMatch(legs[0]).no + " " + choices.join("＋");
    }).join(" / ");
    right = weighted ? `单关分注${b.passes.length > 1 ? " · 串关" + b.multiple + "倍" : ""} · ${b.count}注 · ¥${b.stake}` : `${b.count}注 × ${b.multiple}倍 · ¥${b.stake}`;
  } else {
    label = b.legs.length > 1 ? `${b.legs.length}串1 · ${b.legs.map((l) => E.ticketMatch(l).no).join(" + ")}` : `${first.no} ${team(first.home)} vs ${team(first.away)}`;
    pick = b.legs.map((l) => `${PLAYS[l.play].name}·${savedOption(l)}`).join(" / ");
    right = `¥${b.stake} × ${b.odds.toFixed(2)}`;
  }
  const pl = Math.round((b.payout - b.stake) * 100) / 100;
  let st;
  if (b.status === "cancelled") st = '<em class="st s-n">已取消 · 占用已释放</em>';
  else if (b.status === "pending") {
    let pendLabel = b.reviewReason || "待结算";
    if (!b.reviewReason && first?.koIso) {
      const diffMin = Math.round((Date.parse(first.koIso) - Date.now()) / 60000);
      if (Number.isFinite(diffMin)) {
        if (diffMin > 1440) pendLabel = `${Math.floor(diffMin / 1440)}天后开赛`;
        else if (diffMin >= 60) pendLabel = `${Math.floor(diffMin / 60)}h${diffMin % 60 ? (diffMin % 60) + "m" : ""}后开赛`;
        else if (diffMin > 0) pendLabel = `${diffMin}m后开赛`;
        else pendLabel = "待完赛结算";
      }
    }
    st = `<em class="st s-p">${esc(pendLabel)}</em>`;
  }
  else if (pl > 0.005) st = `<em class="st s-w">+¥${money(pl)}</em>`;
  else if (Math.abs(pl) <= 0.005) st = `<em class="st s-n">持平 ¥0.00</em>`;
  else if (b.payout > 0) st = `<em class="st s-l">回款 ¥${money(b.payout)} / 净亏 -¥${money(-pl)}</em>`;
  else st = `<em class="st s-l">-¥${money(-pl)}</em>`;
  return `<div class="br"><div><small>${recordedLabel(b)}${label}${b.at ? " · " + beijing(b.at) + " 北京时间" : ""}</small><b>${esc(pick)}</b></div><div class="r"><span>${right}</span>${st}</div></div>`;
}
export function priorityProfit(pl) {
  if (pl === 0) return "<b>持平 ¥0.00</b>";
  return `<b class="${pl > 0 ? "up" : "down"}">${pl > 0 ? "净盈 +" : "净亏 -"}${E.yuan(Math.abs(pl))}</b>`;
}
function walletView(u) {
  const w = E.wallet(u), bets = E.epochBets(u).slice().reverse();
  const sim = E.priorityStrategySim(u);
  const priBanner = sim.count ? `<div class="wal-pri-cmp">
    <span><i class="dash-dot"></i>今日优选 · 已结算 ${sim.count} 单</span>
    ${priorityProfit(sim.pl)}
  </div>` : "";
  return `<div class="wal">
    <div class="bs-h"><b>虚拟账户</b><span>${E.LEVELS[u.level] || "试用期"} · 本金 ${E.yuan(u.initial)}</span><button class="lnk" data-a="ledger">账本 →</button></div>
    <div class="eq">${equity(E.curve(u), { w: 340, h: 74, compare: sim.count ? sim.curve : null })}</div>
    ${priBanner}
    <div class="sum s4"><div><small>可用</small><b>${money(w.available, 0)}</b></div><div><small>待结算</small><b>${money(w.held, 0)}</b></div><div><small>盈利单</small><b>${w.hits}/${w.done}</b></div><div><small>最大回撤</small><b>${E.pct(w.dd)}</b></div></div>
    <div class="recent">${bets.slice(0, 12).map(betRow).join("") || `<div class="leg empty">暂无投注记录</div>`}</div>
  </div>`;
}

// ---------------- events ----------------
export function onCalcInput(e) {
  if (e.target.classList?.contains("cx-lmul")) {
    const idx = Number(e.target.dataset.legIdx);
    if (sels[idx]) {
      sels[idx].mult = Math.max(1, Math.min(E.MAX_MULT, Math.round(Number(e.target.value) || 1)));
      const bar = $(".cx-bar");
      if (bar) {
        const pos = e.target.selectionStart;
        bar.outerHTML = barView(E.cur());
        const i = document.querySelector(`.cx-lmul[data-leg-idx="${idx}"]`);
        if (i) { i.focus(); try { i.setSelectionRange(pos, pos); } catch {} }
      }
    }
    return true;
  }
  if (e.target.id !== "cmul") return false;
  mult = Math.max(1, Math.min(E.MAX_MULT, Math.round(Number(e.target.value) || 1)));
  const bar = $(".cx-bar");
  if (bar) {
    const pos = e.target.selectionStart;
    bar.outerHTML = barView(E.cur());
    const i = $("#cmul"); i.focus(); try { i.setSelectionRange(pos, pos); } catch {}
  }
  return true;
}
export async function onCalcClick(a, u) {
  switch (a.dataset.a) {
    case "csub": {
      if (a.dataset.t === "pri" && !E.isUnlocked(u, u.currentDate || u.day)) {
        onNeedUnlock(u);
        return true;
      }
      sub = a.dataset.t; onPriority(sub === "pri"); rerender();
      return true;
    }
    case "cskin": skin = skin === "official" ? "dark" : "official"; localStorage.setItem("pitchlab.skin", skin); rerender(); return true;
    case "ctab": ctab = a.dataset.t; lastFocus = null; rerender(); return true;
    case "cmatch": {
      const id = Number(a.dataset.m);
      const open = a.getAttribute("aria-expanded") !== "true";
      if (id === shownFocus) foldedFocus = open ? null : id;
      if (open) expanded.add(id); else expanded.delete(id);
      rerender(); return true;
    }
    case "cremove": {
      const l = sels[Number(a.dataset.i)];
      if (l) { toggle(l.m,l.play,l.opt); rerender(); }
      return true;
    }
    case "cday": { const d = a.dataset.d; toggled.has(d) ? toggled.delete(d) : toggled.add(d); rerender(); return true; }
    case "cpick": toggle(Number(a.dataset.m), a.dataset.p, Number(a.dataset.i)); rerender(); return true;
    case "cmore": await openMore(u, Number(a.dataset.m)); return true;
    case "cpass": await openPass(); return true;
    case "cclear": draftEvaluation = null; sels = []; passes = []; manualPass = false; mult = 1; imported = null; rerender(); return true;
    case "cmul": mult = Math.max(1, Math.min(E.MAX_MULT, mult + Number(a.dataset.d))); rerender(); return true;
    case "cmulset": mult = Number(a.dataset.v); rerender(); return true;
    case "clegmul": {
      const idx = Number(a.dataset.idx);
      if (sels[idx]) {
        sels[idx].mult = Math.max(1, Math.min(E.MAX_MULT, (Number(sels[idx].mult) || 1) + Number(a.dataset.d)));
        rerender();
      }
      return true;
    }
    case "cuniform": {
      const avgM = Math.max(1, Math.round(sels.reduce((acc, x) => acc + (Number(x.mult) || 1), 0) / Math.max(1, sels.length)));
      for (const s of sels) delete s.mult;
      mult = avgM;
      rerender();
      return true;
    }
    case "cplan": await openPlan(u); return true;
    case "ceval": await openPlanEvaluate(u); return true;
    case "lreport": {
      const p = u.plans.find(x => x.id === a.dataset.id);
      if (p?.evaluationId) await readEvaluation(u,p.evaluationId,p);
      return true;
    }
    case "cevalhist": await openEvalHistory(); return true;
    case "ceval_upg": onUpgrade(); return true;
    case "lhisttog": histOpen = !histOpen; rerender(); return true;
    case "lchk": {
      const set = a.dataset.g === "hist" ? selHistory : selActive;
      const id = a.dataset.id;
      if (set.has(id)) set.delete(id); else set.add(id);
      rerender(); return true;
    }
    case "lall": {
      const isHist = a.dataset.g === "hist";
      const set = isHist ? selHistory : selActive;
      const list = u.plans.filter(p => E.planStatus(u, p).settled === isHist && (isHist || ticketDate(p) === (a.dataset.date || u.currentDate)));
      const allOn = list.length > 0 && list.every((p) => set.has(p.id));
      list.forEach((p) => (allOn ? set.delete(p.id) : set.add(p.id)));
      rerender(); return true;
    }
    case "lsaveimg": {
      const p = u.plans.find((x) => x.id === a.dataset.id);
      if (p) saveTicketImage(p);
      return true;
    }
    case "ldelone": {
      const id = a.dataset.id;
      const r = await modal({
        kicker: "DELETE TICKET", title: "从清单移除本单",
        body: `<p>全部场次均未开赛可撤销并退回虚拟资金。已有场次开赛时，仅从清单移除，仍按赛果结算。</p>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认移除", cls: "pri" }],
      });
      if (r.v === "ok" && E.cur()?.id === u.id) {
        const res = await E.deletePlanAndBet(u, id);
        if (!res?.ok) { toast(res?.msg || "删除失败", "err"); return true; }
        selActive.delete(id);
        toast(res.refunded ? `本单已撤销，退回虚拟资金 ${E.yuan(res.refunded)}` : "已从清单移除");
        rerender();
      }
      return true;
    }
    case "ldelhist": {
      const id = a.dataset.id;
      const res = await E.deletePlanAndBet(u, id);
      if (!res?.ok) { toast(res?.msg || "删除失败", "err"); return true; }
      selHistory.delete(id);
      toast("已移除历史清单，账本记录保留");
      rerender();
      return true;
    }
    case "ldelbulk": {
      const isHist = a.dataset.g === "hist";
      const set = isHist ? selHistory : selActive;
      const group = u.plans.filter((p) => E.planStatus(u, p).settled === isHist);
      const chosen = group.filter((p) => set.has(p.id));
      const date = a.dataset.date || u.currentDate;
      const targets = chosen.length ? chosen : isHist ? group : group.filter(p => ticketDate(p) === date);
      if (!targets.length) return true;
      const dates = [...new Set(targets.map(ticketDate))].join("、");
      const r = await modal({
        kicker: "BULK DELETE", title: isHist ? "移除历史清单" : "移除进行中清单",
        body: `<p>竞彩日 ${esc(dates)}，确认移除 ${targets.length} 单？${isHist ? "保留已结算盈亏。" : "全部场次未开赛的方案撤销并释放占用，已开赛的方案仅移除展示，继续结算。"}</p>`,
        actions: [{ v: "__close", label: "取消", cls: "ghost" }, { v: "ok", label: "确认移除", cls: "pri" }],
      });
      if (r.v === "ok" && E.cur()?.id === u.id) {
        const res = await E.deletePlansBulk(u, targets.map((x) => x.id));
        if (!res?.ok) { toast(res?.msg || "删除失败", "err"); return true; }
        targets.forEach((x) => set.delete(x.id));
        toast(res.refunded ? `已移除 ${res.count} 单，退回虚拟资金 ${E.yuan(res.refunded)}` : `已移除 ${res.count} 条清单`);
        rerender();
      }
      return true;
    }
    case "lcopy": { const p = u.plans.find((x) => x.id === a.dataset.id); if (p) { copyText(ticketText(p)); const t = a.textContent; a.textContent = "已复制 ✓"; setTimeout(() => { if (document.body.contains(a)) a.textContent = t; }, 1800); } return true; }
    case "lplace": { const p = u.plans.find((x) => x.id === a.dataset.id); if (p) await submit(u, p.legs.map((l) => ({ ...l })), p.passes, p.multiple, p); return true; }
    case "ldel": { await E.deletePlanAndBet(u, a.dataset.id); toast("清单已删除"); rerender(); return true; }
  }
  return false;
}
// Bring the focused match into view inside the calculator list when selection changes.
export function syncFocus(focusId) {
  if (sub !== "calc" || lastFocus === focusId) return;
  lastFocus = focusId;
  const row = document.getElementById("cxm-" + focusId), box = $("#cx-scroll");
  if (!row || !box) return;
  const scroll = () => {
    const head = box.querySelector(".cx-day")?.offsetHeight || 0;
    box.scrollTop += row.getBoundingClientRect().top - box.getBoundingClientRect().top - head - 4;
  };
  if (box.clientHeight) scroll();
  else requestAnimationFrame(scroll);
}
