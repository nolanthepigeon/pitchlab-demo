// Authoritative client state bridge over Go backend REST API + pure quantitative view helpers.
import { MATCHES, DAYS, PLAYS, outcome, rng, team, consistentPicks, marketPick, syncMatchPathFromSnapshots, ensureDynamicTeam } from "./data.js?v=20261217a";
import * as API from "./api.js?v=20261217a";

// Official fixed-prize rounding rule: round and cap each two-yuan note, then multiply.
export function fixedPrize(stake, ...prices) {
  return notePrize(stake, prices);
}

export function notePrize(stake, prices, legacy = false) {
  if (!legacy && (!Number.isInteger(stake / 2) || stake < 2 || stake > 2 * MAX_MULT || !prices.length || prices.length > 8)) return 0;
  let n = legacy ? 100n : 2000n, d = 1n;
  for (const value of legacy ? [stake, ...prices] : prices) {
    if (!Number.isFinite(value) || value < 0) return 0;
    const [base, exp = "0"] = String(value).split("e");
    const [whole, fraction = ""] = base.split(".");
    const scale = fraction.length - Number(exp);
    n *= BigInt(whole + fraction);
    if (scale > 0) d *= 10n ** BigInt(scale);
    else if (scale < 0) n *= 10n ** BigInt(-scale);
  }
  if (legacy) return Number((n + d / 2n) / d) / 100;
  const millis = n / d, digit = millis % 10n;
  let cents = millis / 10n;
  if (digit > 5n || (digit === 5n && cents % 2n === 1n)) cents++;
  const limit = prices.length >= 6 ? 1000000 : prices.length >= 4 ? 500000 : prices.length >= 2 ? 200000 : 100000;
  return Math.min(Number(cents), limit * 100) * (stake / 2) / 100;
}

export const LEVELS = ["免费试用", "策略会员", "尊享月卡"];
export const SIDES = ["主胜", "平局", "客胜"];
export const RISK = {
  保守: { kelly: 0.25, cap: 0.02, desc: "保守型 · 优先控制损失" },
  稳健: { kelly: 0.33, cap: 0.03, desc: "稳健型 · 兼顾盈利概率和回款" },
  激进: { kelly: 0.5, cap: 0.05, desc: "进取型 · 关注收益空间" },
};

export const DEFAULT_PACKAGES = [
  { id: "pkg_promo_1", name: "1 元体验卡", cycleType: "promo_pass", price: 1, validDays: 0, points: 50, tierId: "tier_vip", evalCredits: 2, badge: "每账号限享一次", features: ["任选 5 个竞彩日，积分长期有效", "赠 2 次 AI 方案评估"], enabled: true, sortOrder: 5 },
  { id: "pkg_data_month", name: "数据会员 · 月卡", cycleType: "month", price: 38, validDays: 30, points: 0, tierId: "tier_data", evalCredits: 0, features: ["30 天进阶数据与系统研判", "每日策略另用积分开启，保留已有权益"], enabled: true, sortOrder: 15 },
  { id: "pkg_data_year", name: "数据会员 · 年卡", cycleType: "year", price: 268, validDays: 365, points: 0, tierId: "tier_data", evalCredits: 5, features: ["365 天进阶数据与系统研判，赠 5 次系统方案评估", "每日策略另用积分开启，保留已有权益"], enabled: true, sortOrder: 20 },
  { id: "pkg_day", name: "策略 · 任选 1 个竞彩日", cycleType: "pass", price: 15, validDays: 0, points: 10, tierId: "tier_vip", evalCredits: 1, features: ["积分长期有效，含当日更新与赛后复盘", "赠 1 次 AI 方案评估"], enabled: true, sortOrder: 30 },
  { id: "pkg_week", name: "策略 · 任选 7 个竞彩日", cycleType: "pass", price: 78, validDays: 0, points: 70, tierId: "tier_vip", evalCredits: 5, features: ["积分长期有效，可分开使用", "赠 5 次系统方案评估"], enabled: true, sortOrder: 40 },
  { id: "pkg_month", name: "策略 · 任选 30 个竞彩日", cycleType: "pass", price: 258, validDays: 0, points: 300, tierId: "tier_vip", evalCredits: 20, features: ["积分长期有效，可分开使用", "赠 20 次 AI 方案评估"], enabled: true, sortOrder: 50 },
  { id: "pkg_eval_5", name: "AI 方案评估 5 次包", cycleType: "eval_pack", price: 19.9, validDays: 0, points: 0, tierId: "", evalCredits: 5, features: ["5 次自选方案深度解读，长期有效", "分析盈利条件和薄弱环节"], enabled: true, sortOrder: 60 },
];

export const DEFAULT_CFG = {
  siteName: "稳茵量化风控沙盘",
  siteEnName: "WENYIN QUANT",
  siteSubtitle: "从赛前报价读懂赛果概率，按个人预算模拟不同方案的盈亏",
  siteTagline: "竞彩足球 AI 研判与虚拟资产量化管理",
  footerDisclaimer: "",
  aiName: "稳茵 AI",
  csWechat: "WenYin_Quant",
  csHours: "每日 09:00 – 23:00（赛事日实时在线）",
  csQr: "",
  trialDays: 1,
  defaultVirtualBudget: 10000,
  dayCost: 10,
  trialPoints: 10,
  recoveryEnabled: true,
  recoveryPoints: 50,
  recoveryLimit: 3,
  recoveryMaxCount: 3,
  defaultDrawdown: 12,
  defaultStakePct: 3.0,
  minStakeYuan: 10,
  smallBankrollCapPct: 20.0,
  tighten: 10,
  memberFee: 0,
  subFee: 258,
  llmProvider: "openai_compat",
  trialDailyEvalQuota: 1,
  singleEvalPrice: 5.9,
  copy: {
    trialWin: ["试用期战报", "{name}，免费试用期已完成。虚拟账户收益率 {ret}，最大回撤 {dd}。可按需选购单日、周度或月度策略卡继续全程研判。"],
    trialLoss: ["账户复盘", "本轮试用虚拟账户收益率 {ret}。短期波动在概率赛事中很常见，系统已为您补充 {points} 积分，并按当前回撤收紧了建议金额。"],
    trialLossGrant: ["试用期风控护航 · 免费补充积分", "监测到您的试用虚拟账户当前出现负增长（收益率 {ret}）。短期波动在概率赛事中属正常现象，点击下方确认后系统将自动为您发放 {points} 积分（剩余可领取次数 {remain} 次）。"],
    trialEnd: ["试用期已完成", "虚拟账户收益率 {ret}。欢迎按需选购适合您的策略套餐卡，持续体验全量量化研判与风控追踪。"],
    recoveryWin: ["逆袭战报 · 虚拟账户重回盈利", "感谢您始终信任 {ai}！您的虚拟账户已从阶段低点 {low} 稳步回升至 {net}（收益率 {ret}）。长期纪律配仓与冷静风控正在兑现复利价值，继续保持节奏！"],
    packageWelcome: ["套餐已生效", "您购买的「{pkgName}」已成功入账！已发放 {points} 积分，权益有效期至 {until}，祝您模拟演练顺利。"],
    subWelcome: ["策略套餐已生效", "已发放 {points} 积分，有效期至 {until}。"],
    breaker: ["冷静提示", "本次投入 {amount} 元，是建议金额的 {times} 倍。连续波动后盲目放大投入，是资金曲线最常见的回撤来源，建议参考系统风控金额执行。"],
  },
};

export function scoreProfile(p) {
  const dd = p.drawdown > 0 ? p.drawdown : (S?.cfg?.defaultDrawdown || DEFAULT_CFG.defaultDrawdown);
  const canonical = name => name === "进取" ? "激进" : name;
  const previous = canonical(p.risk);
  const preference = canonical(p.preference);
  let risk = preference, s = 0, complete = p.behavior?.length === 3;
  let chaseRisk = p.behavior?.includes(2) || false;
  if (!preference) {
    const ans = p.answers || [];
    const answer = i => Number.isInteger(ans[i]) && ans[i] >= 0 && ans[i] <= 3 ? ans[i] : 0;
    s = 2 * (answer(2) + answer(6)) + (dd >= 30 ? 3 : dd >= 15 ? 2 : dd >= 8 ? 1 : 0);
    complete = ans.length === 7;
    risk = ans.length < 7 && RISK[previous] ? previous : s <= 5 ? "保守" : s <= 10 ? "稳健" : "激进";
    chaseRisk = answer(0) >= 2 || answer(3) >= 2 || answer(5) >= 3;
  } else if (!complete || !RISK[preference]) risk = "保守";
  if (RISK[previous]?.cap < RISK[risk].cap) risk = previous;
  const sensitive = p.family >= 2 || (!complete && !!p.sensitive);
  if (!complete && p.chaseRisk) chaseRisk = true;
  if (sensitive) risk = "保守";
  else if (chaseRisk && risk === "激进") risk = "稳健";
  const cap = Math.min(p.cap > 0 ? p.cap : Infinity, sensitive ? 0.01 : chaseRisk ? 0.02 : RISK[risk].cap);
  const fundType = (p.fundType === "fun" || p.fundType === "bankroll") ? p.fundType : (p.family === 0 && Number(p.budget) <= 3000 ? "fun" : "bankroll");
  const freq = (p.freq === "low" || p.freq === "mid" || p.freq === "high") ? p.freq : "mid";
  return { ...p, preference, drawdown: dd, fundType, freq, score: s, risk, sensitive, chaseRisk, cap, kelly: RISK[risk].kelly };
}

function makePlaceholderUser() {
  const prof = scoreProfile({ budget: 10000, target: 15, drawdown: 12, family: 0, answers: [1, 1, 1, 1, 1, 1, 1], cycle: "按周管理" });
  return {
    id: "guest", name: "访客", phone: "", created: Date.now(),
    profile: prof, level: 0, points: DEFAULT_CFG.trialPoints, epoch: 0, initial: 10000, low: 10000,
    day: 1, currentDate: DAYS[1]?.date || "", unlocked: [], unlockedDates: [], settled: [], bets: [], events: [],
    rechargeCount: 0, recoveryUsed: {}, recoveryMode: false, trialDone: false,
    trialGrantCount: 0, lastGrantDay: -1, pendingReonboard: false,
    snapshots: [], subUntil: "", nudgedDay: -1, inbox: [], breakers: 0, plans: [],
  };
}

export let S = {
  v: 5,
  ready: false,
  cfg: structuredClone(DEFAULT_CFG),
  packages: [],
  tiers: [],
  who: "guest",
  users: [makePlaceholderUser()],
  demoUsers: [],
  orders: [],
  notifications: [],
  crm: {},
  results: {},
  onboarded: false,
  allowDemoUsers: false,
  smsProvider: "mock",
  payProvider: "manual_qr",
  isAdmin: false,
  adminName: "",
};

export function applyBrand(cfg = S.cfg) {
  const c = cfg || DEFAULT_CFG;
  const name = c.siteName || DEFAULT_CFG.siteName;
  const en = c.siteEnName || DEFAULT_CFG.siteEnName;
  const tag = c.siteTagline || DEFAULT_CFG.siteTagline;
  const disc = c.footerDisclaimer || "";
  document.title = `${name} · ${en}`;
  document.querySelectorAll("[data-brand-name]").forEach((el) => (el.textContent = name));
  document.querySelectorAll("[data-brand-en]").forEach((el) => (el.textContent = en));
  document.querySelectorAll("[data-brand-pair]").forEach((el) => (el.textContent = `${name} · ${en}`));
  document.querySelectorAll("[data-brand-tagline]").forEach((el) => (el.textContent = tag));
  document.querySelectorAll("[data-brand-disc]").forEach((el) => { el.textContent = disc; el.hidden = !disc; });
  const hasCS = Boolean((c.csWechat || "").trim() || (c.csQr || "").trim());
  document.querySelectorAll("[data-open-cs]").forEach((el) => (el.hidden = !hasCS));
}

const listeners = new Set();
export const onChange = (f) => listeners.add(f);
function emit() { listeners.forEach((f) => f()); }

// Live backend bias cache (Plan 2 synthetic from SQLite sp_snapshots + real bets, or Plan 1 commercial).
const biasCache = new Map();
const biasInflight = new Set();
let biasVersion = 0;
export function clearBiasCache() { biasVersion++; biasCache.clear(); biasInflight.clear(); }
export function getCachedBias(matchId, play = "spf") {
  return biasCache.get(`${matchId}:${play}`) || null;
}
export function prefetchMatchBias(matchId, play = "spf", onReady) {
  const k = `${matchId}:${play}`;
  if (biasCache.has(k) || biasInflight.has(k)) return;
  biasInflight.add(k);
  const version = biasVersion;
  API.getMatchBias(matchId, play).then((res) => {
    if (version !== biasVersion) return;
    biasInflight.delete(k);
    if (res?.ok && res.bias) {
      biasCache.set(k, res.bias);
      onReady?.(res.bias);
    }
  }).catch(() => biasInflight.delete(k));
}

function normalizeUser(u) {
  if (!u) return null;
  u.plans ||= [];
  u.bets ||= [];
  u.events ||= [];
  u.snapshots ||= [];
  u.inbox ||= [];
  u.unlocked ||= [];
  u.currentDate = u.currentDate || DAYS[u.day]?.date || DAYS[1]?.date || new Date().toISOString().slice(0, 10);
  if (!Array.isArray(u.unlockedDates) || !u.unlockedDates.length) {
    u.unlockedDates = u.unlocked.map((d) => DAYS[d]?.date).filter(Boolean);
  }
  const curIdx = DAYS.findIndex((d) => d.date === u.currentDate);
  if (curIdx >= 0) u.day = curIdx;
  u.settled ||= [];
  u.recoveryUsed ||= {};
  u.trialGrantCount ||= 0;
  if (u.lastGrantDay === undefined) u.lastGrantDay = -1;
  u.pendingReonboard = Boolean(u.pendingReonboard);
  if (u.profile && !u.profile.risk) u.profile = scoreProfile(u.profile);
  return u;
}

// The static fixtures are exclusively for the demo. Rebuild by stable ID on
// every response, including empty calendars and previously unseen matches.
const demoFixtures = structuredClone(MATCHES);
MATCHES.length = 0;
export function syncMatchesFromServer(serverMatches, serverDays) {
  if (Array.isArray(serverDays) && serverDays.length > 0) {
    DAYS.length = 0;
    for (const sd of serverDays) DAYS.push({ date: sd.date, label: sd.label, wd: sd.wd });
  }
  MATCHES.length = 0;
  clearBiasCache();
  if (!Array.isArray(serverMatches)) return;
  for (const sm of serverMatches) {
    ensureDynamicTeam(sm.home, sm.homeName, sm.league, 1660, sm.meta?.homeLogo || sm.meta?.sports?.homeLogo || "", sm.meta?.sports?.homeColor || "");
    ensureDynamicTeam(sm.away, sm.awayName, sm.league, 1660, sm.meta?.awayLogo || sm.meta?.sports?.awayLogo || "", sm.meta?.sports?.awayColor || "");
    let local = sm.isDemo && demoFixtures[sm.id] ? structuredClone(demoFixtures[sm.id]) : null;
    if (!local) {
      local = {
        id: sm.id, day: sm.day, seq: sm.seq, matchDate: sm.matchDate || DAYS[sm.day]?.date || "",
        no: sm.no, ko: sm.ko, koIso: sm.koIso || "", home: sm.home, away: sm.away,
        league: sm.league || "竞彩足球", stage: sm.stage || "竞彩赛前",
        ft: sm.ft, ht: sm.ht, hcap: sm.hcap, n: 5,
        resultCalibrated: Boolean(sm.resultCalibrated), settled: Boolean(sm.settled),
        lambda: sm.model?.lambda,
        model: sm.model?.model || {},
        odds: sm.odds || {},
        path: [],
        spSnapshots: sm.spSnapshots || {},
        note: { key: "", tac: ["", ""], out: "待确认", h: [], a: [] },
        h2h: sm.meta?.h2h || [],
      };
      }
    MATCHES[sm.id] = local;
    local.live = !sm.isDemo;
    const meta = local.meta = sm.meta || {};
    local.voided = isVoided(sm);
    const { saleEnd, saleOpen, salePlays, singlePlays, passPlays, quotedPlays, liveScore, liveStatus } = meta;
    Object.assign(local, { saleEnd, saleOpen, saleStatus: meta.saleStatus, salePlays, singlePlays, passPlays, quotedPlays, liveScore, liveStatus });
    local.htKnown = sm.htKnown ?? meta.htKnown ?? (!local.live && !!local.ht);
    local.gossip = sm.gossip;
    local.officialRQ = quotedPlays?.rq ?? !!meta.officialRQ;
    local.singleKnown = !!meta.singleKnown;
    local.singleSpf = singlePlays?.spf ?? (local.singleKnown && !!meta.singleSpf);
    local.singleRq = singlePlays?.rq ?? (local.singleKnown && !!meta.singleRq);
    local.spSource = sm.meta?.source || "";
    local.sports = sm.meta?.sports || null;
    local.sportsReady = Boolean(sm.meta?.sportsReady);
    if (local.live || meta.radar) local.radar = meta.radar ?? null;
    if (Array.isArray(sm.meta?.h2h)) local.h2h = sm.meta.h2h;
    if (local.live) {
      local.note = { key: "", preview: "", tac: ["", ""], out: "", h: [], a: [], ...sm.meta?.note };
      local.note.tac ||= ["", ""];
    }
    if (Number.isInteger(sm.day)) local.day = sm.day;
    if (sm.matchDate) local.matchDate = sm.matchDate;
    else if (DAYS[local.day]?.date) local.matchDate = DAYS[local.day].date;
    if (sm.no) local.no = sm.no;
    if (sm.ko) local.ko = sm.ko;
    if (sm.koIso) local.koIso = sm.koIso;
    if (Number.isInteger(sm.hcap)) local.hcap = sm.hcap;
    if (sm.odds) local.odds = sm.odds;
    local.resultCalibrated = !local.voided && Boolean(sm.resultCalibrated);
    local.settled = Boolean(sm.settled);
    if (sm.model?.model) {
      local.model = sm.model.model;
      local.lambda = sm.model.lambda || local.lambda;
      local.elo = sm.model.elo || local.elo;
      local.shin = sm.model.shin || local.shin;
      local.shinRq = sm.model.shinRq || local.shinRq;
      local.rawSpf = sm.model.rawSpf || local.rawSpf;
      local.relEdge = sm.model.relEdge;
    }
    if (sm.spSnapshots && (sm.spSnapshots.spf || sm.spSnapshots.rq)) {
      local.spSnapshots = sm.spSnapshots;
    }
    if (local.live) {
      // Keep model-derived values out of the quote arrays used by all client views.
      local.odds = Object.fromEntries(Object.keys(PLAYS).map(play =>
        [play, hasQuote(local, play) ? local.odds[play] : []]));
    }
    if (local.odds.spf.length) syncMatchPathFromSnapshots(local);
    if (sm.ft) local.ft = sm.ft;
    if (sm.ht) local.ht = sm.ht;
    if (local.voided) {
      local.liveStatus = "已取消";
      local.saleOpen = local.htKnown = false;
      local.ft = local.ht = local.liveScore = null;
    }
    if (sm.meta?.note) {
      if (sm.meta.note.key) local.note.key = sm.meta.note.key;
      if (sm.meta.note.preview) local.note.preview = sm.meta.note.preview;
      if (Array.isArray(sm.meta.note.tac) && sm.meta.note.tac.length >= 2) local.note.tac = sm.meta.note.tac;
      if (sm.meta.note.out) local.note.out = sm.meta.note.out;
    }
    if (sm.gossip && sm.gossip.cards) local._gossip = sm.gossip;
    else delete local._gossip;
    if (sm.liveIntel && sm.liveIntel.summary) local.liveIntel = sm.liveIntel;
    else delete local.liveIntel;
    local.llmGenerated = Boolean(sm.llmGenerated);
  }
}

function setActiveUser(u, orders) {
  const nu = normalizeUser(u);
  if (!nu) return;
  bootstrapVersion++;
  if (nu.id !== S.who) {
    clearBiasCache();
    S.notifications = [];
    S.users = S.demoUsers.slice();
    for (const m of MATCHES.filter(Boolean)) { delete m._gossip; delete m.liveIntel; }
  }
  const idx = S.users.findIndex((x) => x.id === nu.id);
  if (idx >= 0) S.users[idx] = nu;
  else S.users.unshift(nu);
  S.who = nu.id;
  S.onboarded = true;
  if (Array.isArray(orders)) S.orders = orders;
  emit();
}

let bootstrapVersion = 0;
// Only reload the full account and calendar after a change. A later login,
// unlock or explicit reload always takes precedence over a background request.
let checkingCalendar = false;
export async function checkCalendar(ready = () => true) {
  if (checkingCalendar || !ready()) return;
  checkingCalendar = true;
  const version = bootstrapVersion;
  try {
    const res = await API.getCalendarStatus();
    if (version !== bootstrapVersion || !ready()) return;
    if (!res?.ok || !res.feed?.revision) {
      if (!S.feedOffline) {
        S.feedOffline = true;
        emit();
      }
      return;
    }
    if (res.feed.revision !== S.feed?.revision || S.loadError || S.feedOffline) {
      await init(ready);
    } else {
      S.feed = res.feed;
    }
  } finally {
    checkingCalendar = false;
  }
}

export async function init(ready = () => true) {
  const version = ++bootstrapVersion;
  const res = await API.bootstrap();
  if (version !== bootstrapVersion || !ready()) return S;
  if (!res?.ok) {
    S.ready = true;
    S.loadError = res?.msg || '赛事服务暂不可用';
    emit();
    return S;
  }
  S.loadError = '';
  S.feed = res.feed;
  S.feedOffline = false;
  S.cfg = { ...structuredClone(DEFAULT_CFG), ...(res.cfg || {}), copy: { ...DEFAULT_CFG.copy, ...(res.cfg?.copy || {}) } };
  S.packages = Array.isArray(res.packages) ? res.packages : [];
  S.tiers = Array.isArray(res.tiers) ? res.tiers : S.tiers;
  S.results = res.results || {};
  S.notifications = res.notifications || [];
  S.allowDemoUsers = Boolean(res.allowDemoUsers);
  S.smsProvider = res.smsProvider || "mock";
  S.payProvider = res.payProvider || "manual_qr";
  S.isAdmin = Boolean(res.isAdmin);
  S.adminName = res.adminName || "";
  S.demoUsers = (res.demoUsers || []).map(normalizeUser).filter(Boolean);
  syncMatchesFromServer(res.matches, res.days);
  applyBrand(S.cfg);

  if (res.me) {
    const me = normalizeUser(res.me);
    const others = S.demoUsers.filter((x) => x.id !== me.id);
    S.users = [me, ...others];
    S.who = me.id;
    S.orders = res.orders || [];
    S.onboarded = true;
  } else {
    S.users = S.demoUsers.length ? [...S.demoUsers] : [makePlaceholderUser()];
    S.who = S.users[0].id;
    S.orders = [];
    S.onboarded = false;
  }
  S.ready = true;
  emit();
  return S;
}

export async function refreshMe() {
  const res = await API.getMe();
  if (res?.ok && res.user) {
    if (res.notifications) S.notifications = res.notifications;
    if (Array.isArray(res.tiers)) S.tiers = res.tiers;
    setActiveUser(res.user, res.orders);
  }
  return res;
}

export async function refreshPackagesLight() {
  const [meRes, pkgRes] = await Promise.all([
    S.onboarded ? API.getMe().catch(() => null) : Promise.resolve(null),
    API.listPackages().catch(() => null),
  ]);
  let changed = false;
  if (pkgRes?.ok && Array.isArray(pkgRes.packages)) {
    S.packages = pkgRes.packages;
    for (const key of ["dayCost","singleEvalPrice"]) if(pkgRes[key]>0)S.cfg[key] = pkgRes[key];
    changed = true;
  }
  if (meRes?.ok && meRes.user) {
    if (meRes.notifications) S.notifications = meRes.notifications;
    if (Array.isArray(meRes.tiers)) S.tiers = meRes.tiers;
    setActiveUser(meRes.user, meRes.orders);
    changed = true;
  } else if (changed) {
    emit();
  }
  return changed;
}

export async function getMatchCardArticle(matchId, cardKey) {
  return API.getMatchCardArticle(matchId, cardKey);
}

export function save() { /* Authoritative persistence lives in SQLite via Go REST API */ }
export async function reset() { return init(); }

export const cur = () => S.users.find((u) => u.id === S.who) || S.users[0];
export const byId = (id) => S.users.find((u) => u.id === id);
export const isVoided = m => m?.voided === true || m?.meta?.voided === true;
export const result = m => isVoided(m) ? {ft:null, ht:null} : S.results[m.id] || { ft: m.ft, ht: m.ht };
export function dayInfo(dateOrIdx) {
  if (typeof dateOrIdx === "string") {
    const hit = DAYS.find((d) => d.date === dateOrIdx);
    if (hit) return hit;
    const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(dateOrIdx);
    if (m) {
      const wds = ["周日", "周一", "周二", "周三", "周四", "周五", "周六"];
      const dt = new Date(`${m[1]}-${m[2]}-${m[3]}T12:00:00+08:00`);
      return { date: dateOrIdx.slice(0, 10), label: `${Number(m[2])}月${Number(m[3])}日`, wd: wds[dt.getDay()] || "" };
    }
  }
  if (typeof dateOrIdx === "number" && DAYS[dateOrIdx]) return DAYS[dateOrIdx];
  return DAYS[1] || DAYS[0] || { date: new Date().toISOString().slice(0, 10), label: "当日", wd: "" };
}
export const dayMatches = (dateOrIdx) => {
  const dt = typeof dateOrIdx === "string" ? dateOrIdx : DAYS[dateOrIdx]?.date;
  return MATCHES.filter((m) => m && (dt ? m.matchDate === dt : m.day === dateOrIdx))
    .sort((a, b) => (a.seq - b.seq) || String(a.no).localeCompare(b.no, "zh-CN", { numeric: true }));
};
export const isSettled = (u, m) => !!m && !isVoided(m) && (m.settled || (m.live && m.resultCalibrated) || !!u.settled?.includes(m.id));
export function hasActiveSub(u) {
  if (!u || !u.subUntil) return false;
  const today = new Date(Date.now() + 8 * 3600000).toISOString().slice(0, 10);
  return u.subUntil > today && (u.dataSubscription ?? u.level >= 1);
}
export const hasDataSub = (u) => hasActiveSub(u);
export function singleEvaluation(price = S.cfg.singleEvalPrice) {
  return { id: "eval_single", name: "单次 AI 方案可行性评估", cycleType: "eval_single",
    price: Number(price || DEFAULT_CFG.singleEvalPrice), validDays: 0, points: 0, tierId: "", evalCredits: 1 };
}
export const hasFullSub = (u) => hasActiveSub(u) && (u.fullSubscription ?? (u.dataSubscription == null && (u.baseTierId || u.tierId) !== "tier_data"));
export const hasUsedPromo = (u) => (S.orders || []).some((o) => o.uid === u?.id && (o.packageId === "pkg_promo_1" || o.type === "promo_pass") && o.status === "paid");
export const isUnlocked = (u, dateOrIdx) => {
  if (hasFullSub(u)) return true;
  const dt = typeof dateOrIdx === "string" ? dateOrIdx : DAYS[dateOrIdx]?.date;
  if (dt && Array.isArray(u.unlockedDates)) return u.unlockedDates.includes(dt);
  return Boolean(u.unlocked?.includes(dateOrIdx));
};
export function canSingleLeg(m, play) {
  if (!m || isVoided(m)) return false;
  if (!m.live) return true;
  if (!availablePlay(m, play) || matchState(m) !== "open") return false;
  if (m.singlePlays) return m.singlePlays[play] === true;
  if (play === "spf" || play === "rq") return !!(m.singleKnown && (play === "spf" ? m.singleSpf : m.singleRq));
  return false;
}

export function canPassLeg(m, play) {
  return !!m && !isVoided(m) && (!m.live || (m.passPlays?.[play] === true && availablePlay(m, play) && matchState(m) === "open"));
}

export function hasQuote(m, play) {
  const board = m.odds?.[play];
  if (m.live && m.quotedPlays?.[play] !== true) return false;
  if (play === "rq" && (!Number.isInteger(m.hcap) || !m.hcap)) return false;
  return Array.isArray(board) && board.length === PLAYS[play].opts.length && board.every(sp => Number.isFinite(sp) && sp > 1);
}

export function quoteLabel(m, play) {
  return !m.live ? "演示 SP" : hasQuote(m, play) ? "采集 SP" : "参考 SP";
}

function availablePlay(m, play) {
  return (!m.salePlays || m.salePlays[play] === true) && hasQuote(m, play);
}

export const stateLabels = {
  open: "开售中", pending: "待开售", paused: "暂停销售", off_hours: "非销售时段",
  unknown: "销售状态待确认", closed: "已停售", live: "比赛中", finished: "已完赛", voided: "已取消",
};

export function matchState(m) {
  if (isVoided(m)) return "closed";
  if (m.settled || (m.live && m.resultCalibrated) || /完赛|已结束|比赛结束/.test(m.liveStatus)) return "finished";
  if (!m.live) return "open";
  const now = Date.now(), kickoff = Date.parse(m.koIso);
  if (/取消|推迟|延期|中断|腰斩/.test(m.liveStatus)) return "closed";
  if (/比赛中|进行中|半场|中场|加时|点球/.test(m.liveStatus) || kickoff <= now) return "live";
  if (!Number.isFinite(kickoff) || (m.saleEnd && !(Date.parse(m.saleEnd) > now)) || (m.liveStatus && m.liveStatus !== "未开赛")) return "closed";
  if (m.saleStatus && m.saleStatus !== "open") return Object.hasOwn(stateLabels, m.saleStatus) ? m.saleStatus : "unknown";
  if (m.saleOpen !== true || S.feedOffline || S.loadError || !Object.keys(PLAYS).some(play => availablePlay(m, play))) return "unknown";
  return "open";
}

export function sellable(u, m, play) {
  return !!m && matchState(m) === "open" && !isSettled(u, m)
    && (m.matchDate || DAYS[m.day]?.date || "") >= (u.currentDate || DAYS[u.day]?.date || "")
    && (play ? canSingleLeg(m, play) || canPassLeg(m, play)
      : Object.keys(PLAYS).some(k => canSingleLeg(m, k) || canPassLeg(m, k)));
}

export function playStatus(u, m, play) {
  const state = matchState(m);
  if (state !== "open") return stateLabels[state];
  if (!hasQuote(m, play)) return "暂无报价";
  if (!availablePlay(m, play)) return "未开售";
  if (canSingleLeg(m, play)) return m.passPlays?.[play] === false ? "仅单关" : "可单关";
  const known = m.singlePlays ? typeof m.singlePlays[play] === "boolean" : ["spf", "rq"].includes(play) && m.singleKnown;
  if (canPassLeg(m, play)) return known ? "仅过关" : "单关待确认";
  return known && m.passPlays?.[play] === false ? "未开售" : "资格待确认";
}

export function recommendationHit(m) {
  const pick = m.meta?.recommendation;
  if (!pick || pick.featured === false || !isSettled(cur(), m) || !Number.isInteger(pick.opt) || !PLAYS[pick.play]?.opts?.[pick.opt]) return "";
  const {ft, ht} = result(m);
  if (!ft || (pick.play === "rq" && pick.hcap == null) || (pick.play === "hafu" && !m.htKnown)) return "";
  const hit = outcome(pick.play, ft, ht, pick.hcap) === pick.opt;
  if (pick.play === "spf") return SIDES[pick.opt] + (hit ? "方向命中" : "方向未中");
  return hit ? "命中主推" : "主推未中";
}

export const hasNextDay = (u) => MATCHES.some((m) => m.matchDate > (u.currentDate || DAYS[u.day]?.date || ""));
export const epochBets = (u) => (u.bets || []).filter((b) => b.epoch === u.epoch && b.status !== "cancelled");
export function userCan(u, permKey, matchDate = "") {
  if (!u) return false;
  const date = matchDate || u.currentDate || u.day;
  const granted = u.permissions?.[permKey];
  if (permKey === "canViewAiAnalysis" || permKey === "canUseAutoRecommend") {
    return isUnlocked(u, date) && (granted ?? !u.permissions);
  }
  if (["canViewGossip", "canViewBias", "canUseLiveIntel"].includes(permKey)) {
    if (!hasDataSub(u) && !isUnlocked(u, date)) return false;
    if (!u.permissions) return u.subUntil ? hasDataSub(u) : u.level > 0 || (u.unlockedDates?.length === 1 && date === u.currentDate);
    return !!granted || (permKey !== "canUseLiveIntel" && u.tierId === "tier_trial" && !u.subUntil && u.unlockedDates?.length === 1 && date === u.currentDate);
  }
  if (typeof granted === "boolean") return granted;
  if (permKey === "canUsePlanEvaluate") return true;
  return hasVipAccess(u, date);
}
export function tiersWithPerm(permKey) {
  return (S.tiers || []).filter((t) => t.permissions && t.permissions[permKey]).map((t) => t.name);
}
export function hasVipAccess(u, matchDate = "") {
  return userCan(u, "canViewGossip", matchDate) || userCan(u, "canViewBias", matchDate);
}
export function evalBalance(u) {
  return `今日免费余 ${u.evalFreeRemaining ?? 0}/${u.evalDailyLimit ?? 0} 次 · 长期余 ${u.evalCredits ?? 0} 次`;
}

export function wallet(u) {
  const bets = epochBets(u);
  const start = Date.parse((u.currentDate || DAYS[u.day]?.date) + "T00:00:00+08:00");
  let pl = 0, held = 0, todayStake = 0, hits = 0, done = 0;
  for (const b of bets) {
    if (b.at >= start && b.at < start + 86400000) todayStake += b.stake;
    if (b.status === "pending") held += b.stake;
    else { pl += b.payout - b.stake; done++; if (b.status === "won") hits++; }
  }
  const net = u.initial + pl;
  let peak = u.initial, dd = 0, eq = u.initial;
  for (const b of bets.filter((b) => b.status !== "pending").sort((x, y) => x.settledAt - y.settledAt)) {
    eq += b.payout - b.stake; peak = Math.max(peak, eq); dd = Math.max(dd, (peak - eq) / peak);
  }
  if (net > peak) peak = net;
  const curDD = peak > 0 && net < peak ? (peak - net) / peak : 0;
  return { initial: u.initial, peak, pl, held, todayStake, net, available: net - held, ret: pl / Math.max(1, u.initial), dd, curDD, hits, done, count: bets.length };
}
function settledBets(u) {
  return epochBets(u).filter(b => b.status === "won" || b.status === "lost" || b.status === "even").sort((a, b) => a.settledAt - b.settledAt);
}
export function curve(u) {
  const pts = [u.initial];
  for (const b of settledBets(u)) pts.push(Math.round((pts.at(-1) + b.payout - b.stake) * 100) / 100);
  return pts;
}

// ---------- confidence tier, staking & multi-scheme calculators ----------
export function matchTier(m) {
  const analysis = m.meta?.analysis;
  const watch = (note, pick = null) => ({ code: "mid", label: "观察", cls: "mid", factor: 0.62,
    featured: false, pick, score: 0, note });
  if (isVoided(m)) return watch("比赛已取消。");
  const { play, opt, reason } = analysis || {};
  if (play !== "spf" || ![0, 1, 2].includes(opt)) {
    return watch(reason || "暂无已发布的胜平负主判。");
  }
  const odds = m.odds.spf, probs = m.model.spf;
  if (quoteLabel(m, play) !== "采集 SP" || odds?.length !== 3 || !odds.every(sp => Number.isFinite(sp) && sp > 1)) {
    return watch("胜平负缺少完整的三项报价。");
  }
  if (probs?.length !== 3 || !probs.every(Number.isFinite)) return watch("胜平负概率待更新。");
  const pick = marketPick(m, play, opt);
  // Keep the published direction for every comparison. Never promote a watch locally.
  const archived = (m.settled || m.resultCalibrated) && analysis.method === "power";
  const other = probs[(opt + 1) % 3] + probs[(opt + 2) % 3];
  if (analysis.featured !== true) return watch(reason || "本场列入观察。", pick);
  if (!archived && (pick.p <= 0.5 || pick.p <= other)) return watch("主判概率未超过 50%。", pick);
  return { code: "high", label: archived ? "赛前精选" : "精选", cls: "hi", factor: 0.85,
    featured: true, pick, score: pick.p, note: reason || (archived ? "按赛前发布时的记录展示。" : "主判概率超过 50%。") };
}

// Dynamic stake sizing anchored on Mental Accounting (fundType: fun vs bankroll) x Frequency (low/mid/high) x Risk tier.
export function stakeBounds(u, customNet = null) {
  const w = wallet(u), c = S.cfg || DEFAULT_CFG, prof = u?.profile || {};
  const balance = customNet ?? w.net;
  const budget = prof.budget > 0 ? prof.budget : balance;
  const net = Math.min(balance, budget);
  const avail = customNet != null ? customNet : w.available;
  if (net <= 0 || avail < 2) return { targetBase: 0, hardCap: 0, minFloor: 0, tightened: false, riskMult: 1, fundType: "bankroll", freq: "mid" };
  const risk = prof.risk || "稳健";
  const fundType = (prof.fundType === "fun" || prof.fundType === "bankroll")
    ? prof.fundType
    : ((prof.family ?? 0) === 0 && Number(prof.budget || 0) <= 3000 ? "fun" : "bankroll");
  const freq = prof.freq === "high" ? "high" : prof.freq === "low" ? "low" : "mid";
  // ComputeStakeBounds gives low and medium frequency the same budget.
  const basePct = fundType === "fun" ? (freq === "high" ? 0.03 : 0.055) : (freq === "high" ? 0.0175 : 0.0275);
  const riskMult = prof.sensitive ? 0.65 : risk === "保守" ? 0.85 : risk === "激进" ? 1.15 : 1.0;
  const fundCap = fundType === "fun" ? (c.smallBankrollCapPct > 0 ? c.smallBankrollCapPct / 100 : 0.20)
    : Math.min(0.08, prof.cap > 0 ? prof.cap : 0.08);
  const capPct = Math.min(fundCap, prof.sensitive ? 0.01 : prof.chaseRisk ? 0.02 : 1);
  const minFloor = 0;
  const tightened = w.curDD * 100 >= (c.tighten > 0 ? c.tighten : 10);
  const hardCap = Math.min(avail, net * capPct);
  let targetBase = net * basePct * riskMult * ((c.defaultStakePct > 0 ? c.defaultStakePct : 3) / 3);
  if (fundType === "bankroll" && risk === "激进") {
    targetBase = Math.min(targetBase, net * 0.045);
  }
  if (tightened) targetBase *= 0.70;
  targetBase = Math.min(hardCap, targetBase);
  return { targetBase, hardCap, minFloor: Math.min(minFloor, hardCap), tightened, riskMult, fundType, freq };
}

// Use the same budget once for the whole slip. Round down to a playable multiple.
function ticketSize(b, count, manual = false) {
  const cost = 2 * count;
  const capMult = cost > 0 ? Math.min(MAX_MULT, Math.floor(Math.min(b.hardCap, MAX_TICKET_STAKE) / cost)) : 0;
  const mult = Math.min(capMult, Math.max(manual ? 1 : 0, Math.floor(b.targetBase / cost)));
  return { mult, capMult, suggestStake: mult * cost, capStake: capMult * cost, tightened: b.tightened };
}

export function suggest(u, p, odds) {
  const w = wallet(u);
  const edge = p * odds - 1;
  const b = stakeBounds(u);
  if (b.hardCap < 2) return { stake: 0, pct: 0, edge, tightened: false, hardCap: 0 };
  const stake = ticketSize(b, 1).suggestStake;
  return { stake, pct: stake / Math.max(1, w.net), edge, tightened: b.tightened, hardCap: Math.floor(b.hardCap / 2) * 2 };
}

export function bestPick(m, u = cur()) {
  const tier = matchTier(m), { pick } = tier;
  if (!tier.featured || !sellable(u, m, pick.play) || !canSingleLeg(m, pick.play)) return null;
  return {
    play: pick.play, i: pick.opt, p: pick.p, odds: pick.sp,
    ev: pick.p * pick.sp - 1, relEdge: pick.relEdge, tier,
  };
}

// Keep the published direction first, including when the draw leads.
export function dutchingPlan(u, m, customBudget = null, cp = consistentPicks(m, matchTier(m).pick)) {
  const spfP = m.model.spf, spfO = m.odds.spf;
  const { fav: i1, hedgeIdx: i2 } = cp;
  const o1 = spfO[i1], o2 = spfO[i2];
  const b = stakeBounds(u);
  const rawBudget = customBudget ?? ticketSize(b, 2).suggestStake;
  const n = Math.min(2 * MAX_MULT, Math.floor(Math.min(rawBudget, b.hardCap) / 2));
  if (n < 2 || !(o1 > 1 && o2 > 1)) return null;
  // Same integer allocation as BuildSingleSideDrawHedge. The smaller
  // return peaks at one of the adjacent units around the equal-return split.
  const p1 = Math.round(fixedPrize(2, o1) * 100), p2 = Math.round(fixedPrize(2, o2) * 100);
  let m1, m2;
  for (let units = n; units >= 2; units--) {
    const lo = Math.max(1, units - MAX_MULT), hi = Math.min(MAX_MULT, units - 1);
    let a = Math.max(lo, Math.min(hi, Math.floor(units * p2 / (p1 + p2))));
    const b = Math.min(hi, a + 1);
    const floorPay = i => Math.min(i * p1, (units - i) * p2);
    if (floorPay(b) > floorPay(a)) a = b;
    const covered = floorPay(a) >= 200 * units;
    if (units === n || covered) {
      m1 = a;
      m2 = units - a;
    }
    if (covered) break;
  }
  const total = (m1 + m2) * 2;
  const pay1 = fixedPrize(m1 * 2, o1), pay2 = fixedPrize(m2 * 2, o2);
  const net1 = Math.round((pay1 - total) * 100) / 100, net2 = Math.round((pay2 - total) * 100) / 100;
  const bothProfit = net1 >= 0 && net2 >= 0;
  const profitCond = `${SIDES[i1]}回款 ${yuan(pay1)}，${SIDES[i2]}回款 ${yuan(pay2)}，其余赛果无回款。`;
  return {
    i1, i2, o1, o2, p1: spfP[i1], p2: spfP[i2],
    s1: m1 * 2, s2: m2 * 2, m1, m2, total,
    coverP: spfP[i1] + spfP[i2],
    pay1, net1, pay2, net2, bothProfit, profitCond,
    legs: [
      { m: m.id, play: "spf", opt: i1, sp: o1, mult: m1 },
      { m: m.id, play: "spf", opt: i2, sp: o2, mult: m2 },
    ],
  };
}

export function selection(m, play, opt) {
  return {
    m: m.id, play, opt, sp: m.odds[play][opt],
    ...(play === "rq" ? { hcap: m.hcap } : {}),
    ...(m.live ? { quoted: quoteLabel(m, play) === "采集 SP" } : {}),
  };
}

export function comparisonPicks(m, pick) {
  const model = m.model;
  if (!model?.grid || !Array.from({length: 6}, (_, i) => model.grid[i]).every(row =>
      row?.length >= 6 && row.slice(0, 6).every(Number.isFinite))) return null;
  if (!Object.entries(PLAYS).every(([key, play]) => model[key]?.length === play.opts.length &&
      model[key].every(Number.isFinite) && model[key].some(p => p > 0))) return null;
  return consistentPicks(m, pick);
}

export function matchRecommendations(u, m) {
  const d = u.dailyDecision?.matches?.[m.id];
  const decision = userCan(u,"canUseAutoRecommend",m.matchDate) ? strategyDecision(u, d, m.matchDate) : null;
  const plan = decision?.status === "recommend" && decision.plan;
  const info = plan?.legs?.every(l => l.m === m.id) && currentPlanInfo(u, plan, m.matchDate);
  const optimal = info ? { ...plan, info, multiple: plan.mult } : null;
  // Keep examples out of the action keys used by applyMatch.
  return { decision, optimal, singles: [] };
}

export function ticketMatch(leg) {
  const m = MATCHES[leg.m] || {id: leg.m, no: `归档 #${leg.m}`, home: "未知主队", away: "未知客队", ko:"", league:"归档", hcap: 0};
  return leg.hcap == null ? m : {...m, hcap: leg.hcap};
}

export const optLabel = (m, play, i) => {
  const o = PLAYS[play].opts[i];
  if (play === "rq") return `${o}(${m.hcap > 0 ? "+" : ""}${m.hcap})`;
  if (play === "ttg") return o + "球";
  return o;
};

export const daysInMonth = (date) => { const [y, mo] = date.split("-").map(Number); return new Date(y, mo, 0).getDate(); };
export const yuan = (n) => "¥" + Number(n).toLocaleString("zh-CN", { minimumFractionDigits: 2, maximumFractionDigits: 2 });
export const pct = (x, sign) => (sign && x > 0 ? "+" : "") + (x * 100).toFixed(1) + "%";
export function probability(p) {
  if (!Number.isFinite(p)) return "—";
  const label = pct(p);
  if (label !== "50.0%" || p === 0.5) return label;
  return p > 0.5 ? "＞50.0%" : "＜50.0%";
}
export function directionLabel({pick, label, featured}) {
  if (!pick) return "本场观察";
  const why = !featured && pick.p <= 0.5 ? "（未超过 50%）" : "";
  return `${label} · ${SIDES[pick.opt]} ${probability(pick.p)}${why}`;
}

// ---------- official-style plan math ----------
export const PASS_LIMIT = { spf: 8, rq: 8, ttg: 6, crs: 4, hafu: 4 };
export const MAX_NOTES = 5000;
export const passName = (p) => (p === "single" ? "单关" : p.replace("x", "串"));
export function passComboLabel(passes, matchCount = 0) {
  const arr = Array.isArray(passes) ? passes : [];
  if (arr.length === 2 && arr.includes("2x1") && arr.includes("3x1") && (!matchCount || matchCount === 3)) {
    return "3串4";
  }
  return arr.map(passName).join("、");
}
export const MAX_MULT = 50;
export const MAX_TICKET_STAKE = 6000;

export const noteUnits = (nt, multiple) => nt.length === 1 && nt[0].mult > 0 ? nt[0].mult : multiple;
const probOf = l => MATCHES[l.m]?.model?.[l.play]?.[l.opt];

// A one-goal handicap can name the exact complement of a selected
// ordinary result. The two prices must refer to the same event partition.
function ticketProbability(l, group) {
  if (l.play==="rq" && ((l.hcap===-1 && l.opt===2) || (l.hcap===1 && l.opt===0))) {
    const other=group.find(x=>x.play==="spf" && x.opt===2-l.opt);
    if(other) return 1-probOf(other);
  }
  return probOf(l);
}

// One match has one result. Collapse scores producing the same set of winning legs.
function matchOutcomes(list, single, multiple, legacy) {
  const m = MATCHES[list[0].m], markets = new Set(list.map(l => l.play));
  const state = (legs, p) => ({
    prices: legs.map(l => l.sp).sort((a, b) => b - a),
    cents: single ? legs.reduce((sum, l) => sum + Math.round(100 * notePrize(2 * (l.mult || multiple), [l.sp], legacy)), 0) : 0,
    p,
  });
  if (markets.size === 1) {
    const rows = list.map(l => state([l], probOf(l)));
    const mass = rows.reduce((v, x) => v + x.p, 0);
    if (list.length < PLAYS[list[0].play].opts.length) rows.push(state([], Math.max(0, 1 - mass)));
    if (mass > 1 + 1e-6 || (list.length === PLAYS[list[0].play].opts.length && mass < 1 - 1e-6)) {
      for (const row of rows) row.p = null;
    }
    return rows;
  }
  const hc = list.find(l => l.play === "rq")?.hcap ?? m?.hcap ?? 0;
  const grid = !m?.model?.marketGoals && markets.size === 2 && markets.has("ttg") && markets.has("crs") && m?.model?.grid;
  const bound = Math.max(10, Math.abs(hc) + 7, grid?.length - 1 || 0);
  const rows = new Map();
  for (let h = 0; h <= bound; h++) for (let a = 0; a <= bound; a++) {
    const ft = [h, a], halves = [[0, 0]];
    if (markets.has("hafu")) {
      if (h) halves.push([1, 0]);
      if (a) halves.push([0, 1]);
    }
    for (const ht of halves) {
      const wins = list.filter(l => outcome(l.play, ft, ht, hc) === l.opt);
      const key = wins.map(l => l.play + l.opt).join(",");
      if (!rows.has(key)) rows.set(key, { ...state(wins, grid ? 0 : null), wins });
      if (grid) rows.get(key).p += grid[h]?.[a] || 0;
    }
  }
  const events = [...rows.values()];
  if (grid && Math.abs(events.reduce((s, x) => s + x.p, 0) - 1) < 1e-6) return events;
  // The marginal equations determine identical, disjoint or nested outcomes.
  for (const x of events) x.p = null;
  let progress;
  do {
    progress = false;
    for (const l of [null, ...list]) {
      const set = l ? events.filter(x => x.wins.includes(l)) : events;
      const missing = set.filter(x => x.p == null);
      const left = (l ? ticketProbability(l,list) : 1) - set.reduce((s, x) => s + x.p, 0);
      if (left < -1e-6 || (!missing.length && left > 1e-6)) {
        for (const x of events) x.p = null;
        return events;
      }
      if (missing.length === 1 && Number.isFinite(left)) {
        missing[0].p = Math.max(0, left);
        progress = true;
      }
    }
  } while (progress);
  return events;
}

// Each parlay uses one winning option per distinct match. Round each note separately.
function returnCents(states, sizes, mult, legacy) {
  let total = states.reduce((s, x) => s + x.cents, 0);
  function add(start, left, prices) {
    if (!left) { total += Math.round(100 * notePrize(2 * mult, prices, legacy)); return; }
    for (let i = start; i <= states.length - left; i++) {
      for (const sp of states[i].prices) add(i + 1, left - 1, [...prices, sp]);
    }
  }
  for (const size of sizes) add(0, size, []);
  return total;
}

function prizeRange(groups, sizes, mult, k, legacy) {
  const forced = groups.filter(g => g.every(x => x.prices.length));
  const live = groups.map(g => g.filter(x => x.prices.length));
  if (!sizes.length) {
    const min = g => Math.min(...g.map(x => x.cents));
    return [forced.length ? forced.reduce((v, g) => v + min(g), 0) : Math.min(...live.map(min)),
      live.reduce((v, g) => v + Math.max(...g.map(x => x.cents)), 0)];
  }
  // Complete expansion is monotone in both single payout and sorted winning prices.
  function extreme(groups, largest) {
    const fixed = [], vary = [];
    for (const group of groups) {
      // For a complete set of doubles, a lower single return can be
      // outweighed even by the least favourable choice of every partner.
      function dominates(x, y) {
        if (x.cents >= y.cents && y.prices.every((sp, i) => x.prices[i] >= sp)) return true;
        if (sizes.length !== 1 || sizes[0] !== 2) return false;
        let delta = x.cents - y.cents;
        for (const other of groups) {
          if (other === group) continue;
          let worst = Infinity;
          for (const partner of other) {
            let diff = 0;
            for (const sp of partner.prices) {
              for (const a of x.prices) diff += Math.round(100 * notePrize(2 * mult, [a, sp], legacy));
              for (const b of y.prices) diff -= Math.round(100 * notePrize(2 * mult, [b, sp], legacy));
            }
            worst = Math.min(worst, diff);
          }
          delta += worst;
        }
        return delta >= 0;
      }
      const better = (x, y) => largest ? dominates(x, y) : dominates(y, x);
      const choices = group.filter((x, i) => !group.some((y, j) => j !== i && better(y, x) && (j < i || !better(x, y))));
      if (choices.length === 1) fixed.push(choices[0]);
      else vary.push(choices);
    }
    // Identical fixtures can exchange choices without changing a payout.
    const key = g => g.map(x => [x.cents, ...x.prices].join(",")).join("|");
    const branches = vary.map(rows => ({rows, key:key(rows)})).sort((a,b) => a.key.localeCompare(b.key));
    const upper = branches.map(({rows}) => ({
      cents: Math.max(...rows.map(x => x.cents)),
      prices: Array.from({length:Math.max(...rows.map(x => x.prices.length))},
        (_,j) => Math.max(...rows.map(x => x.prices[j] || 0))),
    }));
    let best = largest ? 0 : Infinity;
    function visit(i, start) {
      if (i === branches.length) {
        const cents = returnCents(fixed, sizes, mult, legacy);
        best = largest ? Math.max(best, cents) : Math.min(best, cents);
        return;
      }
      const {rows, key} = branches[i];
      const same = key === branches[i+1]?.key;
      if (largest && best && !same && returnCents([...fixed,...upper.slice(i)], sizes, mult, legacy) <= best) return;
      for (let j = start; j < rows.length; j++) {
        fixed.push(rows[j]);
        visit(i + 1, same ? j : 0);
        fixed.pop();
      }
    }
    visit(0, 0);
    return best;
  }
  // Minimum positive payout occurs with only mandatory wins or just enough hits.
  let low = Infinity;
  if (forced.length >= k) low = extreme(forced, false);
  else {
    const optional = groups.filter(g => !forced.includes(g)).map(g => g.filter(x => x.prices.length));
    const choose = (start, left) => {
      if (!left) { low = Math.min(low, extreme(forced, false)); return; }
      for (let i = start; i <= optional.length - left; i++) {
        forced.push(optional[i]);
        choose(i + 1, left - 1);
        forced.pop();
      }
    };
    choose(0, k - forced.length);
  }
  return [low, extreme(live, true)];
}

function netDistribution(info, hitProb) {
  if (hitProb == null) return null;
  const noReturnProb = 1 - hitProb;
  if (info.minHitPrize > info.stake) return { noReturnProb, partialLossProb: 0, evenProb: 0, profitProb: hitProb };
  if (info.maxPrize < info.stake) return { noReturnProb, partialLossProb: hitProb, evenProb: 0, profitProb: 0 };
  // Price vectors stay grouped by fixture. Equal vectors are interchangeable
  // because each selected pass includes every subset of the given size.
  const cost = info.stake * 100, parlays = info.sizes.length > 0;
  let dist = [{ cents: 0, winners: [], p: 1 }], profit = 0;
  for (const group of info.groups) {
    const next = new Map();
    for (const x of group) {
      if (!x.p) continue;
      const vector = parlays && x.prices.length ? x.prices.join(",") : "";
      for (const row of dist) {
        const cents = row.cents + x.cents, p = row.p * x.p;
        if (cents > cost) { profit += p; continue; }
        const winners = vector ? [...row.winners, vector].sort() : row.winners;
        const key = parlays ? cents + "|" + winners.join("|") : cents;
        const prev = next.get(key);
        if (prev) prev.p += p;
        else next.set(key, {cents, winners, p});
      }
    }
    if (parlays && next.size > MAX_NOTES) return null;
    dist = [...next.values()];
  }
  let partialLossProb = 0, evenProb = 0;
  for (const {cents, winners, p} of dist) {
    const states = winners.map(s => ({prices: s.split(",").map(Number), cents: 0}));
    const pay = cents + (parlays ? returnCents(states, info.sizes, info.multiple, info.legacy) : 0);
    if (pay > cost) profit += p;
    else if (pay === cost) evenProb += p;
    else if (pay > 0) partialLossProb += p;
  }
  return { noReturnProb, partialLossProb, evenProb, profitProb: Math.min(1, profit) };
}

export function groupLegs(sels) {
  const byM = new Map();
  for (const s of sels) { if (!byM.has(s.m)) byM.set(s.m, []); byM.get(s.m).push(s); }
  return byM;
}

export function planInfo(sels, passes, multiple, opts = null) {
  const byM = groupLegs(sels);
  const ms = [...byM.keys()].sort((a, b) => a - b);
  const n = ms.length;
  const limit = Math.min(8, ...sels.map((s) => PASS_LIMIT[s.play]));
  const singleEligible = n > 0 && (opts?.historical || sels.every((s) => canSingleLeg(MATCHES[s.m], s.play)));
  const passEligible = n > 0 && (opts?.historical || sels.every(s => canPassLeg(MATCHES[s.m], s.play)));
  const avail = singleEligible ? ["single"] : [];
  if (passEligible) for (let k = 2; k <= Math.min(n, limit); k++) avail.push(k + "x1");
  const invalidMultiple = !opts?.historical && (![multiple, ...sels.map(s => s.mult || 1)]
    .every(v => Number.isInteger(v) && v >= 1 && v <= MAX_MULT) || sels.some(s => s.mult > 0) && !passes.includes("single"));
  const duplicate = !opts?.historical && new Set(sels.map(l => [l.m,l.play,l.opt].join("/"))).size !== sels.length;
  const stale = !opts?.historical && sels.some(l => {
    const m = MATCHES[l.m];
    return !m || !(l.sp > 1) || m.live && (m.odds?.[l.play]?.[l.opt] !== l.sp || l.play === "rq" && l.hcap !== m.hcap);
  });
  const valid = !invalidMultiple && !stale && !duplicate && passes.every(p => avail.includes(p)) && new Set(passes).size === passes.length ? passes.slice() : [];
  const notes = [];
  const counts = [1, ...Array(8).fill(0)];
  for (const group of byM.values()) {
    for (let k = 8; k > 0; k--) counts[k] = Math.min(MAX_NOTES + 1, counts[k] + counts[k - 1] * group.length);
  }
  const size = (p) => p === "single" ? 1 : Number(p[0]);
  const units = valid.reduce((sum, p) => sum + (p === "single"
    ? sels.reduce((n, s) => n + (s.mult || multiple), 0) : counts[size(p)] * multiple), 0);
  const overflow = !opts?.historical && 2 * units > MAX_TICKET_STAKE;
  function expand(start, left, row) {
    if (!left) { notes.push(row); return; }
    for (let i = start; i <= ms.length - left; i++) {
      for (const s of byM.get(ms[i])) expand(i + 1, left - 1, [...row, s]);
    }
  }
  if (!overflow) for (const p of valid) {
    if (p === "single") { for (const s of sels) notes.push([s]); }
    else expand(0, size(p), []);
  }
  const single = valid.includes("single");
  const weighted = single && sels.some(s => s.mult > 0);
  const mixed = [...byM.values()].some(group => new Set(group.map(s => s.play)).size > 1);
  const sizes = valid.filter(p => p !== "single").map(size);
  const k = single ? 1 : Math.min(...sizes);
  const stake = notes.reduce((sum, nt) => sum + 2 * noteUnits(nt, multiple), 0);
  const legacy = !!opts?.historical && !sels[0]?.perUnitPrize;
  const groups = notes.length ? ms.map(id => matchOutcomes(byM.get(id), single, multiple, legacy)) : [];
  const [lo, hi] = notes.length ? prizeRange(groups, sizes, multiple, k, legacy) : [0, 0];
  const maxPrize = hi / 100, minHitPrize = lo / 100;
  const maxNet = (hi - stake * 100) / 100, minHitNet = (lo - stake * 100) / 100;
  const netText = net => net > 0 ? "净赚 " + yuan(net) : net < 0 ? "净亏 " + yuan(-net) : "持平";
  const profitCond = !notes.length ? "" : lo === hi ? "命中回款 " + yuan(maxPrize) + "，" + netText(maxNet)
    : "最低命中回款 " + yuan(minHitPrize) + "（" + netText(minHitNet) + "），最高回款 " + yuan(maxPrize) + "（" + netText(maxNet) + "）";
  return {
    mixed, multiple, byM, ms, n, limit, avail, passEligible, legacy, passes: valid, notes, count: notes.length, stale, invalidMultiple,
    groups, sizes, k, weighted, stake, maxPrize, minHitPrize, minHitNet, maxNet, profitCond, overflow,
  };
}

// For two overlapping selections the marginals bound P(A and B).
// Profit and loss are linear in this one unknown, so both extrema occur
// at the endpoints. Do not assume independence within a fixture.
function overlapRange(info) {
  const g=info.groups[0];
  if (info.n!==1 || info.count!==2 || g?.length!==4 || !info.mixed) return null;
  const [a,b]=info.notes.map(note=>probOf(note[0]));
  if (![a,b].every(x=>Number.isFinite(x) && x>=0 && x<=1)) return null;
  const ends=[Math.max(0,a+b-1),Math.min(a,b)].map(both=>{
    let hit=0, profit=0, downside=0;
    for(const row of g) {
      const wins=row.wins;
      const p=Math.max(0, wins.length===2 ? both : !wins.length ? 1-a-b+both
        : (wins[0]===info.notes[0][0] ? a : b)-both);
      const net=row.cents-info.stake*100;
      if (wins.length) hit+=p;
      if (net>0) profit+=p;
      else downside-=p*net;
    }
    return {hit,profit,loss:downside/(info.stake*100)};
  });
  const range=key=>ends.map(r=>r[key]).sort((x,y)=>x-y);
  return {hit:range("hit"),profit:range("profit"),loss:range("loss")};
}

export function percentSpan(range) {
  const [a,b] = range.map(v=>pct(v));
  return a===b ? a : a+"–"+b;
}
export function planAdvice(u, info) {
  if (!info.count) return null;
  let expected = 0;
  for (const nt of info.notes) {
    const payout = notePrize(2 * noteUnits(nt, info.multiple), nt.map(s => s.sp), info.legacy);
    expected += payout * nt.reduce((x, s) => x * ticketProbability(s,info.byM.get(s.m)), 1);
  }
  // A full k-of-n expansion wins as soon as k distinct matches win.
  const k = info.k, dp = [1, ...Array(k).fill(0)];
  let hitProb = null;
  if (info.groups.every(g => g.every(row => Number.isFinite(row.p)))) {
    for (const g of info.groups) {
      const p = Math.min(1, g.reduce((s, x) => s + (x.prices.length ? x.p : 0), 0));
      dp[k] += dp[k - 1] * p;
      for (let i = k - 1; i > 0; --i) dp[i] = dp[i] * (1 - p) + dp[i - 1] * p;
      dp[0] *= 1 - p;
    }
    hitProb = Math.min(1, dp[k]);
  }
  return {
    evPct: expected / info.stake - 1, hitProb,
    bounds:hitProb==null ? overlapRange(info) : null,
    get distribution() { return netDistribution(info, hitProb); },
    get profitProb() { return info.maxNet <= 0 ? 0 : netDistribution(info, hitProb)?.profitProb ?? null; },
    ...ticketSize(stakeBounds(u), info.count, true),
  };
}

export function planStatus(u, p) {
  const bet = p.betId ? u.bets.find((b) => b.id === p.betId) : null;
  const settled = bet ? bet.status !== "pending" : p.legs.every((l) => isSettled(u, MATCHES[l.m]));
  return { bet, settled };
}


function strategyDecision(u, d, date) {
  if (!d || d.day !== date || d.risk !== u.profile?.risk) return null;
  const limits = u.profile.riskLimits?.[d.risk];
  const plan = d.status === "recommend" && d.plan;
  // Compare the original probabilities, including zero caps, before formatting.
  if (plan && limits) {
    const reasons = [];
    for (const [name, cap, value] of [["全损",limits.maxFullLoss,plan.fullLoss],["亏损",limits.maxLossRate,plan.loss]]) {
      if (cap == null) continue;
      if (plan.known === false || !Number.isFinite(value)) reasons.push(`无法核实整单${name}概率是否符合你此前设置的 ${limitPercent(cap)} 上限`);
      else if (value > cap) reasons.push(`整单${name}概率 ${limitPercent(value)} 超过你此前设置的 ${limitPercent(cap)}`);
    }
    if (reasons.length) return {day:date, risk:d.risk, status:"risk", headline:"暂无符合风险上限的方案", reason:reasons.join("，")+"。"};
  }
  return d;
}

export const limitPercent = v => v.toLocaleString("zh-CN", {style:"percent", maximumSignificantDigits:15});
export const riskLabel = risk => risk === "激进" ? "进取" : risk;

export function planRisks(plan) {
  if (!plan || plan.known === false) return [];
  const risks = [];
  if (Number.isFinite(plan.loss)) risks.push(["亏损概率", probability(plan.loss)]);
  if (Number.isFinite(plan.fullLoss) && probability(plan.fullLoss) !== probability(plan.loss))
    risks.push(["全损概率", probability(plan.fullLoss)]);
  return risks;
}

export function strategyGroups(legs, focus = []) {
  const valid = legs.filter(l => {
    const m = MATCHES[l.m];
    return m && PLAYS[l.play]?.opts?.[l.opt] != null && l.quoted !== false && hasQuote(m,l.play)
      && m.odds[l.play][l.opt] === l.sp && (l.play !== "rq" || l.hcap == null || l.hcap === m.hcap);
  });
  return [...groupLegs(valid)].map(([id, group]) => {
    const m = MATCHES[id];
    const plays = [...new Set(group.map(l => l.play))];
    const items = group.map(l => {
      const f = focus.find(x => x.m === id && x.play === l.play && x.opt === l.opt && x.sp === l.sp) || l;
      const option = l.play === "spf" ? SIDES[l.opt] : optLabel(m, l.play, l.opt);
      const name = plays.length === 1 ? option : PLAYS[l.play].name + " · " + option;
      const detail = ["SP " + l.sp.toFixed(2), Number.isFinite(f.prob) && "单项概率 " + probability(f.prob),
        l.mult && l.mult + " 倍"].filter(Boolean).join(" · ");
      return {name, detail, reason:f.reason};
    });
    const name = items.map(x => x.name).join("＋");
    return {m, plays, items, name, pick:plays.length === 1 ? PLAYS[plays[0]].name + " · " + name : name};
  });
}

// The account response carries one decision for its own calendar day.
export function priorityAvailable(u) {
  return todayPriorityStrategy(u).info.count > 0;
}

function currentPlanInfo(u, plan, date) {
  if (!plan?.legs?.length || !plan.passes?.length || !plan.legs.every(l =>
    MATCHES[l.m]?.matchDate === date && sellable(u,MATCHES[l.m],l.play) && l.quoted !== false)) return null;
  // planInfo also checks current prices, handicap, mode eligibility and ticket limits.
  const info = planInfo(plan.legs, plan.passes, plan.mult);
  if (!info.count || info.overflow || info.stake !== plan.stake || info.maxPrize !== plan.maxPrize ||
      (plan.noteCount != null && info.count !== plan.noteCount)) return null;
  return info;
}

export function todayPriorityStrategy(u) {
  const date = u.currentDate || DAYS[u.day]?.date || "";
  const decision = strategyDecision(u, u.dailyDecision, date);
  const unlocked = userCan(u,"canUseAutoRecommend",date);
  const recommended = decision?.status === "recommend";
  const plan = recommended && unlocked && decision.plan;
  const info = currentPlanInfo(u, plan, date);
  const outdated = recommended && unlocked && !info;
  const groups = info ? strategyGroups(plan.legs, decision.focus || []) : [];
  const headline = outdated ? "方案已变化，请刷新赛程" : recommended ? !unlocked ? "今日优选已出炉"
    : "今日优选｜" + groups.map(g => g.m.no + " " + g.name).join("、") : decision?.headline || "等待数据更新";
  const empty = { date, day:u.day, decision, unlocked, outdated, headline, groups, plan:info ? plan : null,
    risk:u.profile?.risk, settled:decision?.status === "closed",
    picks:[], sels:[], passes:[], mult:0, info:{count:0, stake:0, maxPrize:0} };
  if (!info) return empty;
  return { ...empty, info, sels:plan.legs, passes:plan.passes, mult:plan.mult,
    picks:plan.legs.map(l=>({m:MATCHES[l.m],pick:{...l,p:probOf(l)}})) };
}

export function priorityStrategySim(u) {
  const planIds = new Set((u.plans || []).filter(p => p.isPriority && p.betId).map(p => p.betId));
  const records = [], curve = [u.initial];
  let stake = 0, payout = 0, wins = 0, losses = 0;
  // Follow the account's settlement order. A custom ticket moves only the account line.
  for (const b of settledBets(u)) {
    if (b.isPriority || planIds.has(b.id)) {
      const cost = Math.round(b.stake * 100), paid = Math.round(b.payout * 100);
      stake += cost;
      payout += paid;
      if (paid > cost) wins++;
      if (paid < cost) losses++;
      records.push({ ...b, pl: (paid - cost) / 100 });
    }
    curve.push((Math.round(u.initial * 100) + payout - stake) / 100);
  }
  const pl = (payout - stake) / 100, count = records.length;
  return { days: new Set(records.map(b => b.day)).size, initial: u.initial, net: curve.at(-1), pl,
    ret: pl / Math.max(1, u.initial), stakeTotal: stake / 100, payoutTotal: payout / 100,
    count, wins, losses, ties: count - wins - losses, records, curve };
}

export const dayDone = (u) => {
  const ms = dayMatches(u.currentDate || u.day);
  return ms.length ? ms.every(m => isVoided(m) || isSettled(u, m)) : hasNextDay(u);
};

// ---------- Authoritative Backend API Mutations ----------

export async function sendSMS(phone) {
  return API.sendSMS(phone);
}

export async function smsLogin(phone, code, remember = true) {
  const res = await API.smsLogin(phone, code, remember);
  if (res?.ok && !res.needRegister && res.user) {
    setActiveUser(res.user, res.orders);
  }
  return res;
}

export async function addUser(name, phone, profile, code = "", skipSmsOnce = false) {
  const res = await API.registerUser({ name, phone, code, skipSmsOnce, profile });
  if (res?.ok && res.user) {
    setActiveUser(res.user, res.orders || []);
  }
  return res;
}

export async function switchUser(id) {
  const res = await API.demoLogin(id);
  if (res?.ok && res.user) {
    setActiveUser(res.user, res.orders || []);
  }
  return res;
}

export async function logout() {
  if (!(await API.userLogout())?.ok) return false;
  S.onboarded = false;
  S.users = [makePlaceholderUser()];
  S.who = "guest";
  S.notifications = S.orders = [];
  syncMatchesFromServer([], []);
  await init();
  return true;
}

export async function restoreRiskLimit(u, risk, previous) {
  const res = await API.restoreRiskLimit(u.id, risk, previous);
  if (res?.ok && res.user?.id === u.id && cur()?.id === u.id) setActiveUser(res.user);
  return res;
}

export async function updateProfile(u, profile) {
  const res = await API.updateProfile(profile, u.id);
  if (res?.ok && res.user?.id === u.id && cur()?.id === u.id) setActiveUser(res.user);
  return res;
}

export async function unlockDay(targetDate = "") {
  const res = await API.unlockDay(targetDate || cur().currentDate, S.cfg.dayCost);
  if (res?.status === 409) await refreshPackagesLight();
  if (res?.ok && res.user) {
    const calendar = await API.getCalendar();
    if (calendar?.ok) syncMatchesFromServer(calendar.matches, calendar.days);
    setActiveUser(res.user);
  }
  return res;
}

function requestLegs(sels) {
  return sels.map(({m, play, opt, sp, mult, hcap}) => ({
    m, play, opt, sp,
    ...(play === "rq" ? {hcap: hcap ?? MATCHES[m]?.hcap} : {}),
    ...(mult > 0 ? {mult} : {}),
  }));
}

let pendingConfirmation;
export async function placePlan(u, sels, passes, multiple, _fromPlan, isPriority = false, reportVersions, source) {
  const legs = requestLegs(sels);
  // If the connection breaks after reservation, retry the same receipt.
  const intent = JSON.stringify([u.id,legs,passes,multiple,isPriority,reportVersions,source]);
  if (pendingConfirmation?.intent !== intent) {
    const id = Array.from(crypto.getRandomValues(new Uint32Array(4))).join("-");
    pendingConfirmation = {intent,id};
  }
  const attempt = pendingConfirmation;
  const res = await API.placePlan(legs, passes, multiple, isPriority, reportVersions, attempt.id, source);
  if (pendingConfirmation === attempt && (res?.ok || (res?.status >= 400 && res.status < 500))) pendingConfirmation = null;
  if (cur()?.id !== u.id) return {ok:false,msg:"已切换账户，请在原账户查看清单"};
  if (res?.ok && res.user) {
    clearBiasCache();
    setActiveUser(res.user);
  }
  return res;
}

export async function deletePlanAndBet(u, id) {
  const res = await API.deletePlans([id]);
  if (res?.ok && res.user) {
    clearBiasCache();
    setActiveUser(res.user);
  }
  return res;
}

export async function deletePlansBulk(u, ids) {
  const res = await API.deletePlans(ids);
  if (res?.ok && res.user) {
    clearBiasCache();
    setActiveUser(res.user);
  }
  return res;
}

export async function evaluatePlan(u, sels, passes, multiple) {
  const legs = requestLegs(sels);
  const res = await API.evaluatePlan(legs, passes, multiple);
  if (cur()?.id !== u.id) return {ok:false,msg:"已切换账户，请在原账户查看评估"};
  if (res?.ok && res.user) {
    setActiveUser(res.user);
  }
  return res;
}

export async function listPlanEvaluations() {
  return API.listPlanEvaluations();
}

export async function getMatchIntel(matchId) {
  return API.getMatchIntel(matchId);
}

export async function settleDay() {
  const res = await API.settleDay();
  if (res?.ok && res.user) setActiveUser(res.user);
  return res;
}

export async function advanceDay() {
  const res = await API.advanceDay();
  if (res?.ok && res.user) setActiveUser(res.user);
  return res;
}

export async function claimTrialGrant() {
  const res = await API.claimTrialGrant();
  if (res?.ok && res.user) setActiveUser(res.user);
  return res;
}

export async function popInbox() {
  const res = await API.popInbox();
  if (res?.ok && res.user) setActiveUser(res.user);
  return res;
}

export async function breakerLog() {
  await API.logBreaker();
}

async function updateOrder(request) {
  const owner = S.who;
  const res = await request;
  if (res?.ok && res.order && owner === S.who) {
    S.orders = [res.order, ...S.orders.filter(o => o.id !== res.order.id)];
  }
  return res;
}
export const createOrder = (...args) => updateOrder(API.createOrder(...args));
export const resumeOrder = id => updateOrder(API.resumeOrder(id));
export const reviewOrder = id => updateOrder(API.reviewOrder(id));

export async function confirmOrderMock(orderId) {
  const res = await API.confirmOrderMock(orderId);
  if (res?.ok && res.user) setActiveUser(res.user, res.orders);
  return res;
}

// ---------- synthetic customer base supplement for Admin analytics ----------
const SURN = "王李张刘陈杨黄赵吴周徐孙马朱胡郭何高林罗郑梁谢宋唐许韩冯邓曹彭曾肖田董";
export function crowd() {
  const R = rng("crowd-7"), out = [];
  for (let i = 0; i < 36; i++) {
    const lvl = R() < 0.58 ? 0 : R() < 0.62 ? 1 : 2;
    const budget = [1000, 2000, 3000, 5000, 8000, 10000, 20000, 50000][Math.floor(R() ** 1.6 * 8)];
    const ret = (R() + R() + R() - 1.62) * 0.35;
    const family = R() < 0.13 ? 2 + Math.floor(R() * 2) : Math.floor(R() * 2);
    const recharge = lvl === 0 ? 0 : lvl === 2 ? 4 + Math.floor(R() * 3) : Math.floor(R() * 5);
    const points = lvl === 0 ? [340, 272, 204, 136, 68, 0][Math.floor(R() * 6)] : Math.floor(R() * 12) * 68;
    const regDays = Math.floor(R() ** 1.3 * 40);
    const sensitive = family >= 2;
    const tags = [];
    if (!sensitive) {
      if (lvl === 0 && points === 0 && ret > 0) tags.push("试用盈利");
      if (points > 0 && points <= 68) tags.push("积分将尽");
      if (lvl === 0 && points === 0 && ret <= 0 && R() < 0.35) tags.push("扭亏成功");
      if (recharge >= 3 && lvl === 1) tags.push(`充值 ${recharge} 次`);
    }
    out.push({
      id: "c" + i, name: SURN[Math.floor(R() * SURN.length)] + (R() < 0.7 ? "先生" : "女士"),
      phone: `1${3 + Math.floor(R() * 7)}${Math.floor(R() * 10)}****${String(Math.floor(R() * 1e4)).padStart(4, "0")}`,
      level: lvl, budget, ret, points, recharge, sensitive, tags, regDays,
      opened: lvl === 0 ? Math.min(5, Math.round((340 - points) / 68)) : 5 + recharge,
      sales: sensitive ? "" : R() < 0.45 ? SALES[Math.floor(R() * SALES.length)] : "",
      synthetic: true,
    });
  }
  return out;
}
export const SALES = ["王磊", "陈静", "刘洋", "赵敏"];

export function liveRow(u) {
  const w = wallet(u), r = u.crm || S.crm[u.id] || { tags: [], notes: [], sales: "" };
  let tags = u.profile.sensitive ? [] : [...(r.tags || [])];
  if (u.level >= 1) tags = tags.filter((t) => t !== "试用盈利" && t !== "扭亏成功");
  if (u.level === 2) tags = tags.filter((t) => !t.startsWith("充值"));
  if (!u.profile.sensitive && u.points > 0 && u.points <= S.cfg.dayCost && !tags.includes("积分将尽")) tags.push("积分将尽");
  return {
    id: u.id, name: u.name, phone: u.phone, level: u.level, budget: u.profile.budget, ret: w.ret, points: u.points,
    recharge: u.rechargeCount, sensitive: u.profile.sensitive, tags, regDays: Math.floor((Date.now() - u.created) / 864e5),
    opened: (u.events || []).filter((e) => String(e[1]).startsWith("开启")).length, sales: r.sales || "", live: true,
  };
}

// Synchronous FIPS 180-4 SHA-256 helper used to sign optimistic state-version
// client mutation envelopes without blocking on async WebCrypto calls.
function sha256Hex(input) {
  const bytes = new TextEncoder().encode(String(input ?? ""));
  const K = [
    0x428a2f98, 0x71374491, 0xb5c0fbcf, 0xe9b5dba5, 0x3956c25b, 0x59f111f1, 0x923f82a4, 0xab1c5ed5,
    0xd807aa98, 0x12835b01, 0x243185be, 0x550c7dc3, 0x72be5d74, 0x80deb1fe, 0x9bdc06a7, 0xc19bf174,
    0xe49b69c1, 0xefbe4786, 0x0fc19dc6, 0x240ca1cc, 0x2de92c6f, 0x4a7484aa, 0x5cb0a9dc, 0x76f988da,
    0x983e5152, 0xa831c66d, 0xb00327c8, 0xbf597fc7, 0xc6e00bf3, 0xd5a79147, 0x06ca6351, 0x14292967,
    0x27b70a85, 0x2e1b2138, 0x4d2c6dfc, 0x53380d13, 0x650a7354, 0x766a0abb, 0x81c2c92e, 0x92722c85,
    0xa2bfe8a1, 0xa81a664b, 0xc24b8b70, 0xc76c51a3, 0xd192e819, 0xd6990624, 0xf40e3585, 0x106aa070,
    0x19a4c116, 0x1e376c08, 0x2748774c, 0x34b0bcb5, 0x391c0cb3, 0x4ed8aa4a, 0x5b9cca4f, 0x682e6ff3,
    0x748f82ee, 0x78a5636f, 0x84c87814, 0x8cc70208, 0x90befffa, 0xa4506ceb, 0xbef9a3f7, 0xc67178f2,
  ];
  const H = [0x6a09e667, 0xbb67ae85, 0x3c6ef372, 0xa54ff53a, 0x510e527f, 0x9b05688c, 0x1f83d9ab, 0x5be0cd19];
  const l = bytes.length;
  const total = (((l + 9 + 63) >> 6) << 6);
  const msg = new Uint8Array(total);
  msg.set(bytes);
  msg[l] = 0x80;
  const bitLen = l * 8;
  const view = new DataView(msg.buffer);
  view.setUint32(total - 8, Math.floor(bitLen / 0x100000000), false);
  view.setUint32(total - 4, bitLen >>> 0, false);
  const w = new Uint32Array(64);
  const rotr = (x, n) => (x >>> n) | (x << (32 - n));
  for (let off = 0; off < total; off += 64) {
    for (let i = 0; i < 16; i++) w[i] = view.getUint32(off + i * 4, false);
    for (let i = 16; i < 64; i++) {
      const s0 = rotr(w[i - 15], 7) ^ rotr(w[i - 15], 18) ^ (w[i - 15] >>> 3);
      const s1 = rotr(w[i - 2], 17) ^ rotr(w[i - 2], 19) ^ (w[i - 2] >>> 10);
      w[i] = (w[i - 16] + s0 + w[i - 7] + s1) >>> 0;
    }
    let [a, b, c, d, e, f, g, h] = H;
    for (let i = 0; i < 64; i++) {
      const S1 = rotr(e, 6) ^ rotr(e, 11) ^ rotr(e, 25);
      const ch = (e & f) ^ (~e & g);
      const t1 = (h + S1 + ch + K[i] + w[i]) >>> 0;
      const S0 = rotr(a, 2) ^ rotr(a, 13) ^ rotr(a, 22);
      const maj = (a & b) ^ (a & c) ^ (b & c);
      const t2 = (S0 + maj) >>> 0;
      h = g; g = f; f = e; e = (d + t1) >>> 0;
      d = c; c = b; b = a; a = (t1 + t2) >>> 0;
    }
    H[0] = (H[0] + a) >>> 0; H[1] = (H[1] + b) >>> 0; H[2] = (H[2] + c) >>> 0; H[3] = (H[3] + d) >>> 0;
    H[4] = (H[4] + e) >>> 0; H[5] = (H[5] + f) >>> 0; H[6] = (H[6] + g) >>> 0; H[7] = (H[7] + h) >>> 0;
  }
  return H.map((x) => x.toString(16).padStart(8, "0")).join("");
}

API.setEnvelopeProvider((method, reqPath, bodyText, liveEpoch, liveRoute, surfaceSig) => {
  const cleanPath = String(reqPath || "").split("?")[0];
  const expectedState = String(S?.user?.stateDigest || "").trim().toLowerCase();
  const epoch = String(liveEpoch || S?.user?.executionEpoch || API.getExecutionEpoch() || "").trim().toLowerCase();
  const route = String(liveRoute || API.getRouteToken() || "").trim().toLowerCase();
  const bodySha = sha256Hex(bodyText || "");
  const envSeed = `pitchlab-client-envelope-v5|${String(method || "").toUpperCase()}|${cleanPath}|${expectedState}|${epoch}|${route}|${bodySha}`;
  return {
    "X-PitchLab-Expected-State": expectedState,
    "X-PitchLab-Execution-Epoch": epoch,
    "X-PitchLab-Route-Token": route,
    "X-PitchLab-Surface-Sig": String(surfaceSig || ""),
    "X-PitchLab-Client-Envelope": sha256Hex(envSeed),
  };
});

export { MATCHES, DAYS, PLAYS, team, outcome, API };
