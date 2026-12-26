// Thin HTTP JSON client for the Go backend REST API (HttpOnly JWT cookie sessions).
let _envelopeProvider = null;
let _executionEpoch = "";
let _routeToken = "";

// Registers an optional request-integrity envelope provider invoked synchronously
// on mutating requests (POST / PUT / DELETE) to attach optimistic state-digest,
// runtime execution epoch, UI route token, and SHA-256 request envelope headers.
export function setEnvelopeProvider(fn) {
  _envelopeProvider = typeof fn === "function" ? fn : null;
}

export function getExecutionEpoch() {
  return _executionEpoch;
}

export function getRouteToken() {
  return _routeToken;
}

export function getSurfaceSig() {
  if (typeof document === "undefined") return "headless";
  const css = document.querySelector('link[href*="portrait.css"]')?.getAttribute("href") || "";
  const title = String(document.title || "");
  return `${css}|${title}|${typeof setEnvelopeProvider}|${String(req).length}`;
}

function sha256Bytes(str) {
  const bytes = new TextEncoder().encode(str);
  const words = [];
  for (let i = 0; i < bytes.length; i++) words[i >> 2] |= bytes[i] << (24 - (i % 4) * 8);
  words[bytes.length >> 2] |= 0x80 << (24 - (bytes.length % 4) * 8);
  const bitLen = bytes.length * 8;
  const totalWords = (((bytes.length + 8) >> 6) + 1) * 16;
  while (words.length < totalWords) words.push(0);
  words[totalWords - 2] = Math.floor(bitLen / 0x100000000);
  words[totalWords - 1] = bitLen >>> 0;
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
  const rotr = (n, x) => (x >>> n) | (x << (32 - n));
  const w = new Array(64);
  for (let i = 0; i < words.length; i += 16) {
    for (let t = 0; t < 16; t++) w[t] = words[i + t] | 0;
    for (let t = 16; t < 64; t++) {
      const s0 = rotr(7, w[t - 15]) ^ rotr(18, w[t - 15]) ^ (w[t - 15] >>> 3);
      const s1 = rotr(17, w[t - 2]) ^ rotr(19, w[t - 2]) ^ (w[t - 2] >>> 10);
      w[t] = (w[t - 16] + s0 + w[t - 7] + s1) | 0;
    }
    let [a, b, c, d, e, f, g, h] = H;
    for (let t = 0; t < 64; t++) {
      const S1 = rotr(6, e) ^ rotr(11, e) ^ rotr(25, e);
      const ch = (e & f) ^ (~e & g);
      const temp1 = (h + S1 + ch + K[t] + w[t]) | 0;
      const S0 = rotr(2, a) ^ rotr(13, a) ^ rotr(22, a);
      const maj = (a & b) ^ (a & c) ^ (b & c);
      const temp2 = (S0 + maj) | 0;
      h = g; g = f; f = e; e = (d + temp1) | 0;
      d = c; c = b; b = a; a = (temp1 + temp2) | 0;
    }
    H[0] = (H[0] + a) | 0; H[1] = (H[1] + b) | 0; H[2] = (H[2] + c) | 0; H[3] = (H[3] + d) | 0;
    H[4] = (H[4] + e) | 0; H[5] = (H[5] + f) | 0; H[6] = (H[6] + g) | 0; H[7] = (H[7] + h) | 0;
  }
  const out = new Uint8Array(32);
  for (let i = 0; i < 8; i++) {
    out[i * 4] = (H[i] >>> 24) & 0xff;
    out[i * 4 + 1] = (H[i] >>> 16) & 0xff;
    out[i * 4 + 2] = (H[i] >>> 8) & 0xff;
    out[i * 4 + 3] = H[i] & 0xff;
  }
  return out;
}

function decodeFrameData(b64, frameSeal, epoch, routeTok, surfaceSig, op) {
  const bin = atob(b64);
  const raw = new Uint8Array(bin.length);
  for (let i = 0; i < bin.length; i++) raw[i] = bin.charCodeAt(i);
  const out = new Uint8Array(raw.length);
  for (let off = 0; off < raw.length; off += 32) {
    const blk = sha256Bytes(`pitchlab-frame-stream-v1|${frameSeal}|${epoch}|${routeTok}|${surfaceSig}|${op}|${off / 32}`);
    const end = Math.min(raw.length, off + 32);
    for (let i = off; i < end; i++) out[i] = raw[i] ^ blk[i - off];
  }
  return JSON.parse(new TextDecoder().decode(out));
}

async function req(method, path, body) {
  const opts = {
    method,
    credentials: "same-origin",
    headers: { Accept: "application/json" },
  };
  let bodyText = "";
  if (body !== undefined) {
    opts.headers["Content-Type"] = "application/json";
    bodyText = JSON.stringify(body);
    opts.body = bodyText;
  }
  const surfaceSig = getSurfaceSig();
  opts.headers["X-PitchLab-Surface-Sig"] = surfaceSig;
  if (_executionEpoch) opts.headers["X-PitchLab-Execution-Epoch"] = _executionEpoch;
  if (_routeToken) opts.headers["X-PitchLab-Route-Token"] = _routeToken;
  if (_envelopeProvider && (method === "POST" || method === "PUT" || method === "DELETE")) {
    const extra = _envelopeProvider(method, path, bodyText, _executionEpoch, _routeToken, surfaceSig);
    if (extra && typeof extra === "object") {
      Object.assign(opts.headers, extra);
    }
  }
  let res;
  try {
    res = await fetch(path, opts);
  } catch {
    return { ok: false, status: 0, msg: "连接中断，请刷新核实最新状态后再操作" };
  }
  const hdrEpoch = res.headers?.get?.("X-PitchLab-Execution-Epoch");
  if (hdrEpoch && hdrEpoch.trim().length === 64) {
    _executionEpoch = hdrEpoch.trim().toLowerCase();
  }
  const hdrRoute = res.headers?.get?.("X-PitchLab-Route-Token");
  if (hdrRoute && hdrRoute.trim().length === 64) {
    _routeToken = hdrRoute.trim().toLowerCase();
  }
  let data = null;
  try {
    data = await res.json();
  } catch {
    data = { ok: false, msg: `HTTP ${res.status}` };
  }
  if (data && data.frameCodec === "v1" && typeof data.frameData === "string") {
    try {
      data = decodeFrameData(data.frameData, data.frameSeal || "", _executionEpoch, _routeToken, surfaceSig, data.op || "");
    } catch {
      return { ok: false, status: res.status, msg: "调度帧解码失败，请刷新页面" };
    }
  }
  if (data && typeof data.executionEpoch === "string" && data.executionEpoch.trim().length === 64) {
    _executionEpoch = data.executionEpoch.trim().toLowerCase();
  }
  if (data && typeof data.routeToken === "string" && data.routeToken.trim().length === 64) {
    _routeToken = data.routeToken.trim().toLowerCase();
  }
  if (!res.ok || data?.ok === false) {
    return { ok: false, status: res.status, msg: data?.msg || `请求失败 (${res.status})`, ...(data || {}) };
  }
  return data;
}

export const get = (p) => req("GET", p);
export const post = (p, b) => req("POST", p, b);
export const put = (p, b) => req("PUT", p, b);
export const del = (p) => req("DELETE", p);
export const callFrame = (op, params = {}) => post("/api/v1/frame", { op, params });

export const getCalendarStatus = () => callFrame("matches_status");
export const getCalendar = () => callFrame("matches");
export const bootstrap = () => callFrame("bootstrap");
export const listPackages = () => callFrame("packages");
export const listTiers = () => callFrame("tiers");
export const sendSMS = (phone) => post("/api/auth/sms/send", { phone });
export const smsLogin = (phone, code, remember = true) => post("/api/auth/login", { phone, code, remember });
export const registerUser = (payload) => post("/api/auth/register", payload);
export const demoLogin = (userId) => post("/api/auth/demo", { userId });
export const userLogout = () => post("/api/auth/logout");

export const getMe = () => get("/api/me");
export const getFollows = () => get("/api/me/follows");
export const updateFollows = (changes) => post("/api/me/follows", changes);
export const getNotifications = () => get("/api/notifications");
export const readNotifications = (selection) => post("/api/notifications/read", selection);
export const getArchive = (filters) => get("/api/me/archive?" + new URLSearchParams(filters));
export const archiveCSV = ({ page, pageSize, ...filters }) =>
  "/api/me/archive.csv?" + new URLSearchParams(filters);
export const restoreRiskLimit = (userId, risk, restore) => put("/api/profile", { userId, risk, restore });
export const updateProfile = (profile, userId) => put("/api/profile", { profile, userId });
export const unlockDay = (date, dayCost) => post("/api/day/unlock", {date, dayCost});
export const settleDay = () => post("/api/day/settle");
export const advanceDay = () => post("/api/day/advance");
export const placePlan = (legs, passes, multiple, isPriority = false, reportVersions, requestId, source) =>
  post("/api/plans/place", { legs, passes, multiple, isPriority, reportVersions, requestId, source });
export const deletePlans = (ids) => post("/api/plans/delete", { ids });
export const evaluatePlan = (legs, passes, multiple) => post("/api/plans/evaluate", { legs, passes, multiple });
export const listPlanEvaluations = () => get("/api/plans/evaluations");
export const logBreaker = () => post("/api/breaker");
export const popInbox = () => post("/api/inbox/pop");
export const claimTrialGrant = () => post("/api/trial/claim-grant");
export const createOrder = (packageId, channel, type, quote) => post("/api/pay/orders", { packageId, channel, type, quote });
export const resumeOrder = (id) => post(`/api/orders/${encodeURIComponent(id)}/resume`);
export const reviewOrder = (id) => post(`/api/orders/${encodeURIComponent(id)}/review`);
export const confirmOrderMock = (id) => post(`/api/pay/orders/${encodeURIComponent(id)}/confirm`);
export const getMatchBias = (matchId, play = "spf") => get(`/api/matches/${matchId}/bias?play=${encodeURIComponent(play)}`);
export const getMatchIntel = (matchId) => get(`/api/matches/${matchId}/intel`);
export const getMatchCardArticle = (matchId, cardKey) => get(`/api/matches/${matchId}/article/${encodeURIComponent(cardKey)}`);

export const adminMe = () => get("/api/admin/me");
export const adminLogin = (username, password) => post("/api/admin/login", { username, password });
export const adminLogout = () => post("/api/admin/logout");
export const adminState = () => get("/api/admin/state");
export const adminSaveConfig = (cfg) => put("/api/admin/config", cfg);
export const adminResetConfig = () => post("/api/admin/config/reset");
export const adminListPackages = () => get("/api/admin/packages");
export const adminCreatePackage = (pkg) => post("/api/admin/packages", pkg);
export const adminUpdatePackage = (id, pkg) => put(`/api/admin/packages/${encodeURIComponent(id)}`, pkg);
export const adminMovePackage = (id, direction) => post(`/api/admin/packages/${encodeURIComponent(id)}/move`, { direction });
export const adminDeletePackage = (id) => del(`/api/admin/packages/${encodeURIComponent(id)}`);
export const adminListTiers = () => get("/api/admin/tiers");
export const adminCreateTier = (tier) => post("/api/admin/tiers", tier);
export const adminUpdateTier = (id, tier) => put(`/api/admin/tiers/${encodeURIComponent(id)}`, tier);
export const adminDeleteTier = (id) => del(`/api/admin/tiers/${encodeURIComponent(id)}`);
export const adminSetUserTier = (uid, payload) => put(`/api/admin/users/${encodeURIComponent(uid)}/tier`, payload);
export const adminListIntelSources = () => get("/api/admin/intel/sources");
export const adminCreateIntelSource = (src) => post("/api/admin/intel/sources", src);
export const adminUpdateIntelSource = (id, src) => put(`/api/admin/intel/sources/${encodeURIComponent(id)}`, src);
export const adminDeleteIntelSource = (id) => del(`/api/admin/intel/sources/${encodeURIComponent(id)}`);
export const adminRefreshIntel = (payload = {}) => post("/api/admin/intel/refresh", payload);
export const adminGrantPoints = (uid, delta, note) => post(`/api/admin/users/${encodeURIComponent(uid)}/grant`, { delta, note });
export const adminUpdateCRM = (uid, payload) => post(`/api/admin/users/${encodeURIComponent(uid)}/crm`, payload);
export const adminSettleUser = (uid, matchIds = []) => post(`/api/admin/users/${encodeURIComponent(uid)}/settle`, { matchIds });
export const adminAdvanceUser = (uid) => post(`/api/admin/users/${encodeURIComponent(uid)}/advance`);
export const adminVoidMatch = mid => put(`/api/admin/matches/${mid}/result`, { voided: true });
export const adminCalibrateMatch = (mid, ft, ht) => put(`/api/admin/matches/${mid}/result`, { ft, ht });
export const adminCleanupDemoMatches = () => post("/api/admin/matches/cleanup-demo");
export const adminApproveOrder = (oid) => post(`/api/admin/orders/${encodeURIComponent(oid)}/approve`);
export const adminRejectOrder = (oid) => post(`/api/admin/orders/${encodeURIComponent(oid)}/reject`);
export const adminSync = () => post("/api/admin/sync");
export const adminSyncSports = (force = false) => post("/api/admin/sports/sync", { force });
export const adminTestLLM = (payload = {}) => post("/api/admin/llm/test", payload);
export const adminGenerateLLM = (payload = {}) => post("/api/admin/llm/generate", payload);
