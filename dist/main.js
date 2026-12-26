// Router: #home (landing), #app[/id|/plans|/ledger] (terminal), #admin[/page].
import * as E from "./engine.js?v=20261217a";
import * as Term from "./term.js?v=20261217a";
import * as Admin from "./admin.js?v=20261217a";
import { MATCHES, team, flag } from "./data.js?v=20261217a";
import { modal, esc } from "./ui.js?v=20261217a";

const examples = [
  ["01", "核对单场", "在赛程中选择一场比赛，查看开球时间、停售时间和可用玩法。", "app", "查看赛事"],
  ["02", "比较方案", "打开本场研判，比较每个选项的投入、命中回款和整单净盈亏。", "app", "进入分析台"],
  ["03", "复盘资金变化", "查看已结算的模拟记录，对照投入、回款和虚拟资金曲线。", "app/ledger", "打开账本"],
];

let homeSig = "";
function home() {
  document.body.className = "mode-site";
  E.applyBrand(E.S.cfg);
  const c = E.S.cfg;
  const sig = `${E.S.feed?.revision}|${c.siteName}|${c.siteEnName}|${c.siteSubtitle}|${c.trialPoints}|${c.trialDays}|${c.dayCost}|${(E.S.packages || []).map((p) => `${p.id}:${p.price}`).join(",")}`;
  const el = document.getElementById("home");
  if (el.dataset.ready && homeSig === sig) return;
  el.dataset.ready = 1;
  homeSig = sig;
  const siteName = esc(c.siteName || "稳茵量化风控沙盘");
  const siteEn = esc(c.siteEnName || "WENYIN QUANT");
  const siteSub = esc(c.siteSubtitle || "分析赛事概率，管理模拟投入，复盘资金变化");
  const guide = document.querySelector('a[href="#home-reviews"]');
  if (guide) guide.textContent = "使用示例";
  const seen = new Set(), teams = [];
  for (const m of MATCHES) if (m) for (const t of [m.home, m.away]) if (!seen.has(t)) { seen.add(t); teams.push(t); }
  const marks = teams.map((t) => `<a href="#app">${flag(t)}${esc(team(t))}</a>`).join("");
  const previewMs = MATCHES.filter(m => E.sellable(E.cur(), m)).slice(0, 3);
  const previewRows = previewMs.length ? previewMs.map((m, idx) => {
    const play = ["spf", "rq"].find(p => E.sellable(E.cur(), m, p));
    const quote = play ? (play === "rq" ? "让球 " + m.hcap + " · " : "") + m.odds[play].map(x => x.toFixed(2)).join(" / ") : "查看玩法";
    return `<a href="#app/${m.id}" class="pm-row ${idx === 0 ? "on" : ""}"><b>${esc(m.no)}</b><span>${esc(team(m.home))} vs ${esc(team(m.away))}</span><em>${quote}</em></a>`;
  }).join("") : '<div class="pm-row">当前暂无开售赛事</div>';
  const cards = [["app", "赛事研判", "概率分布、比分矩阵与单场策略"], ["app/ledger", "虚拟账本", "模拟记录、资金曲线与最大回撤"], ["app/plans", "策略套餐", "查看当前权益与可选套餐"]];
  el.innerHTML = `<section class="hero"><match-film class="scene"><video muted loop playsinline preload="metadata" poster="matchday.webp" aria-hidden="true"></video></match-film><button class="film-control" type="button" aria-label="暂停首屏视频" title="暂停首屏视频">Ⅱ</button>
    <div class="hero-top"><h1><span class="mask"><span>${siteName}</span></span></h1><p class="hero-sub">${siteSub}</p></div>
    <div class="cta"><div class="cta-row"><button class="btn primary flip" type="button" data-home-reg>免费注册 · 领 ${c.trialPoints} 积分</button><a class="btn outline flip" href="#app">进入分析台</a></div><p>${siteEn} · 按虚拟预算与风险偏好，比较单场方案和跨场组合。</p></div></section>
  <section class="frame kpi-bar">
    <div><b>赛前概率与 AI 研判</b><small>读懂三项报价，看清攻防对位与变数</small></div>
    <div><b>5 种玩法分析</b><small>胜平负、让球、比分、总进球和半全场</small></div>
    <div><b>动态配仓</b><small>根据虚拟预算与风险档位计算建议金额</small></div>
    <div><b>注册赠 ${c.trialPoints} 积分</b><small>按竞彩日开启分析，同日不重复扣分</small></div>
  </section>
  ${marks ? `<section class="frame"><div class="strip"><div class="track">${marks}${marks.replaceAll("<a ", '<a tabindex="-1" aria-hidden="true" ')}</div></div></section>` : ""}
  <section id="home-value" class="frame h-sec">
    <div class="sec-head"><small>RISK ANALYSIS</small><h2>命中一注，整单能赚多少？</h2><p>用一组同场双选演练，比较不同赛果下的资金变化。</p></div>
    <div class="val-grid">
      <div class="cmp-col bad">
        <div class="cmp-tag">示例 · 两注单关</div>
        <ul>
          <li><b>主胜 · 固定奖金 SP 1.25</b><span>模拟投入 32 元，命中回款 40 元。</span></li>
          <li><b>平局 · SP 4.80</b><span>模拟投入 8 元，命中回款 38.40 元。</span></li>
        </ul>
      </div>
      <div class="cmp-col good">
        <div class="cmp-tag">整单投入 40 元</div>
        <ul>
          <li><b>主胜 · 持平</b><span>回款 40 元，与总投入相同。</span></li>
          <li><b>平局 · 净亏 1.60 元</b><span>回款 38.40 元，扣除两注投入。</span></li>
          <li><b>客胜 · 净亏 40 元</b><span>两注均未命中。</span></li>
        </ul>
      </div>
      <div class="curve-card"><a class="btn outline" href="#app">进入分析台调整倍数 →</a></div>
    </div>
  </section>
  <section id="home-preview" class="frame h-sec prev-sec">
    <div class="sec-head"><small>TERMINAL PREVIEW</small><h2>${siteName}分析台</h2><p>从赛程查看赛前资料和模型判断，按实际开放的玩法生成模拟方案。</p></div>
    <div class="prev-grid">
      <div class="prev-mock">
        <div class="pm-bar"><i></i><i></i><i></i><span>${siteEn} · 分析台预览</span><em>${E.S.allowDemoUsers ? "演示" : "赛程"}</em></div>
        <div class="pm-cols">
          <div class="pm-col">
            <small>开售赛事</small>
            ${previewRows}
            <div class="pm-badge">选择比赛查看详情</div>
          </div>
          <div class="pm-col mid">
            <small>本场分析</small>
            <div class="pm-cards">
              <div><em>单关</em><b>投入与回款</b></div>
              <div><em>胜平负组合</em><b>胜负方向与平局</b></div>
              <div><em>跨玩法组合</em><b>比较同场选项</b></div>
              <div><em>方案评估</em><b>命中与盈利概率</b></div>
            </div>
            <div class="pm-tabs"><span>AI 研判</span><span>阵容</span><span>奖金走势</span><span>情报</span><span>数据</span><span class="vip">受注倾向</span><span class="vip">AI 解读</span></div>
          </div>
          <div class="pm-col">
            <small>系统今日优选策略</small>
            <div class="pm-pri"><b>当日可选方案</b><span>根据风险档位和可用场次生成方案，填入计算器后可查看逐注明细。</span></div>
            <a class="btn primary flip" href="#app" style="width:100%;min-height:38px;font-size:13px">立即体验分析台 →</a>
          </div>
        </div>
      </div>
      <div class="prev-feats">
        <div><b>01 · 按竞彩日开启</b><span>使用 ${c.dayCost} 积分开启一个竞彩日，同日可切换场次。</span></div>
        <div><b>02 · 本场策略</b><span>查看本场可用单关和组合，核对金额及回款。</span></div>
        <div><b>03 · 赛前资料</b><span>对照阵容、伤停、历史战绩和固定奖金变化。</span></div>
        <div><b>04 · 方案复盘</b><span>选择今日优先策略或自行组合，在虚拟账本中查看结算结果。</span></div>
      </div>
    </div>
  </section>
  <section id="home-reviews" class="frame h-sec">
    <div class="sec-head"><small>QUICK START</small><h2>使用示例</h2></div>
    <div class="rev-grid">${examples.map(([n, title, text, href, action]) => `<article class="rev-card"><div class="rev-top"><span class="rev-av">${n}</span><b>${title}</b></div><p>${text}</p><a class="rev-badge" href="#${href}">${action} →</a></article>`).join("")}</div>
  </section>
  <section class="tiles frame">${cards.map(([href, t, d], i) => `<a class="tile" data-art="${i}" style="--photo:url(card${i}.webp)" href="#${href}"><canvas class="ascii" aria-hidden="true"></canvas><div><h3>${t}</h3><p>${d}</p></div></a>`).join("")}</section>
  <section class="frame h-cta">
    <div><small>START WITH ${c.trialPoints} FREE POINTS</small><h2>建立个人风控档案</h2><p>设置虚拟预算与风险偏好，完成建档后获得 ${c.trialPoints} 积分。</p></div>
    <div class="cta-row"><button class="btn primary flip" type="button" data-home-reg>免费注册建档</button><button class="btn outline" type="button" data-home-login>已有账户登录</button></div>
  </section>
  <match-sequence id="home-tech" class="frame"></match-sequence>`;
  el.querySelectorAll(".tile").forEach((tile) => tile.addEventListener("pointerenter", () => {
    const im = new Image();
    im.onload = () => {
      const c = tile.querySelector("canvas"), w = (c.width = 330), h = (c.height = 396), ctx = c.getContext("2d");
      ctx.drawImage(im, 0, 0, w, h);
      const data = ctx.getImageData(0, 0, w, h).data;
      ctx.fillStyle = "#060c10"; ctx.fillRect(0, 0, w, h); ctx.font = "8px monospace";
      for (let y = 0; y < h; y += 7) for (let x = 0; x < w; x += 5) {
        const p = (y * w + x) * 4, b = (data[p] + data[p + 1] * 2 + data[p + 2]) / 4;
        ctx.fillStyle = `rgb(${Math.min(255, b + 48)},${Math.min(255, b + 64)},${Math.min(255, b + 78)})`;
        ctx.fillText(" .:-=+*#%@"[Math.floor(b / 26)], x, y + 6);
      }
    };
    im.src = `card${tile.dataset.art}.webp`;
  }, { once: true }));
}

function openHomePlans() {
  const c = E.S.cfg;
  const pkgs = (E.S.packages || []).filter((p) => p.enabled !== false);
  const pkgCards = pkgs.map((p) => {
    const isEval = p.cycleType === "eval_pack";
    const pass = ["pass", "promo_pass"].includes(p.cycleType);
    const duration = isEval ? `${p.evalCredits || 1} 次评估` : pass ? "次卡积分长期有效" : `${p.validDays} 天有效`;
    const sub = duration + (p.points ? ` · ${Number(p.points).toLocaleString()} 积分` : "");
    return `<div class="hp-card ${p.badge ? "hl" : ""}">
        <div class="hp-hd"><b>${esc(p.name)}</b><span>${esc(p.badge || duration)}</span></div>
        <div class="hp-pr"><b>¥${Number(p.price).toLocaleString()}</b>${p.originalPrice > p.price ? `<s class="hp-orig">¥${Number(p.originalPrice).toLocaleString()}</s>` : ""}<small>${sub}</small></div>
        <ul>${(p.features || []).map((f) => `<li>${esc(f)}</li>`).join("")}</ul>
      </div>`;
  }).join("");
  const body = `<p class="hint" style="margin-bottom:14px">${esc(c.siteName)} · 完成建档可获 ${c.trialPoints} 积分，按竞彩日开启研判。</p>
    <div class="hp-grid dyn">
      <div class="hp-card">
        <div class="hp-hd"><b>新用户免费试用</b><span>注册即享</span></div>
        <div class="hp-pr"><b>¥0</b><small>赠 ${c.trialPoints} 积分</small></div>
        <ul><li>查看基础赛事数据</li><li>使用模拟计算器和虚拟账本</li><li>按需选购数据会员、策略套餐和评估次数</li></ul>
      </div>
      ${pkgCards}
    </div>`;
  modal({
    kicker: "PACKAGES & PRICING",
    title: `${c.siteName} · 策略套餐与资费说明`,
    body,
    wide: true,
    cls: "hp-dlg",
    actions: [
      { v: "__close", label: "先看看首页", cls: "ghost" },
      { v: "reg", label: `免费注册领 ${c.trialPoints} 积分`, cls: "ghost" },
      { v: "app", label: "进入分析台选购", cls: "pri" },
    ],
  }).then((r) => {
    if (r.v === "reg") { Term.mount(undefined, { skipAuto: true }); history.replaceState(null, "", "#app"); Term.openRegister(false); }
    else if (r.v === "app") { location.hash = "#app/plans"; }
  });
  E.refreshPackagesLight();
}

function route() {
  const hash = location.hash.slice(1);
  if (["home-value", "home-preview", "home-reviews", "home-tech"].includes(hash)) {
    home();
    requestAnimationFrame(() => document.getElementById(hash)?.scrollIntoView({ behavior: "smooth", block: "start" }));
    return;
  }
  const [r, sub] = hash.split("/");
  if (r === "admin") return Admin.mount(sub);
  if (r === "app") {
    if (sub === "plans" || sub === "ledger") {
      Term.mount();
      if (E.S.onboarded) (sub === "plans" ? Term.plans : Term.ledger)();
      history.replaceState(null, "", "#app");
      return;
    }
    return Term.mount(sub === undefined ? undefined : Number(sub));
  }
  if (!hash || r === "home" || !E.S.onboarded) {
    if (E.S.ready) E.init().then(() => { if (document.body.classList.contains("mode-site")) home(); }).catch(() => {});
    home(); window.scrollTo(0, 0); if (r !== "home") history.replaceState(null, "", "#home"); return;
  }
  location.replace("#app");
}
window.addEventListener("hashchange", route);
document.querySelector("[data-hide]").addEventListener("click", () => { document.getElementById("announcement").hidden = true; document.documentElement.style.setProperty("--notice", "0px"); });

// Landing page register, login, plans & lightweight WeChat CS entry points.
document.addEventListener("click", (e) => {
  if (e.target.closest("[data-open-cs]")) {
    e.preventDefault();
    Term.openWechatCS();
  } else if (e.target.closest("[data-home-plans]")) {
    e.preventDefault();
    openHomePlans();
  } else if (e.target.closest("[data-home-reg]")) {
    Term.mount(undefined, { skipAuto: true });
    history.replaceState(null, "", "#app");
    Term.openRegister(false);
  } else if (e.target.closest("[data-home-login]")) {
    Term.mount(undefined, { skipAuto: true });
    history.replaceState(null, "", "#app");
    Term.openLogin();
  }
});

// Letter-flip on landing buttons.
document.addEventListener("pointerover", (e) => {
  const b = e.target.closest(".flip");
  if (!b || b.contains(e.relatedTarget) || b.dataset.busy || matchMedia("(prefers-reduced-motion:reduce)").matches) return;
  const label = b.textContent; b.dataset.busy = "1"; b.textContent = "";
  const anims = [...label].map((ch, i) => { const s = document.createElement("span"); s.textContent = ch; s.className = "glyph"; b.append(s); return s.animate([{ transform: "rotateX(0)" }, { transform: "rotateX(88deg)", offset: 0.45 }, { transform: "rotateX(-15deg)", offset: 0.8 }, { transform: "none" }], { duration: 400, delay: i * 12 }); });
  Promise.all(anims.map((a) => a.finished.catch(() => {}))).then(() => { b.textContent = label; delete b.dataset.busy; });
});
E.init().then(() => route());
