// High-impact accelerator-style AI reasoning overlay (~20s multi-stage launch sequence).
// Inspired by UU/VK accelerator HUD logic: full-stage spotlight, large reactor emblem,
// counter-rotating calibrated rings, live telemetry counters, and streaming formula log.
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function reactor(canvas) {
  const ctx = canvas.getContext("2d");
  const N = 48, pts = Array.from({ length: N }, (_, i) => {
    const phi = Math.acos(1 - (2 * (i + 0.5)) / N), th = Math.PI * (1 + Math.sqrt(5)) * i;
    return [Math.sin(phi) * Math.cos(th), Math.cos(phi), Math.sin(phi) * Math.sin(th)];
  });
  let raf = 0, t0 = performance.now(), progress = 0, locked = false, alive = true;

  function frame(now) {
    if (!alive) return;
    const dpr = Math.min(2, devicePixelRatio || 1), w = canvas.clientWidth, h = canvas.clientHeight;
    if (canvas.width !== Math.round(w * dpr)) { canvas.width = Math.round(w * dpr); canvas.height = Math.round(h * dpr); }
    ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    ctx.clearRect(0, 0, w, h);

    const t = (now - t0) / 1000, cx = w / 2, cy = h / 2, R = Math.min(w, h) * 0.42;
    const accent = locked ? "32,211,154" : "42,141,255";
    const glow = locked ? "72,255,195" : "73,198,255";

    // Ambient reactor aura
    const aura = ctx.createRadialGradient(cx, cy, R * 0.15, cx, cy, R * 1.15);
    aura.addColorStop(0, `rgba(${accent},${0.22 + Math.sin(t * 3) * 0.05})`);
    aura.addColorStop(0.55, `rgba(${accent},0.06)`);
    aura.addColorStop(1, "rgba(0,0,0,0)");
    ctx.fillStyle = aura;
    ctx.beginPath(); ctx.arc(cx, cy, R * 1.15, 0, Math.PI * 2); ctx.fill();

    // 60 calibrated outer ticks (light up with progress, like UU/VK accelerator dial)
    const ticks = 60, lit = Math.round(progress * ticks);
    for (let i = 0; i < ticks; i++) {
      const a = -Math.PI / 2 + (i / ticks) * Math.PI * 2;
      const major = i % 5 === 0;
      const r1 = R * (major ? 0.90 : 0.94), r2 = R * 1.02;
      ctx.beginPath();
      ctx.moveTo(cx + Math.cos(a) * r1, cy + Math.sin(a) * r1);
      ctx.lineTo(cx + Math.cos(a) * r2, cy + Math.sin(a) * r2);
      ctx.strokeStyle = i < lit ? `rgba(${glow},${major ? 0.95 : 0.72})` : `rgba(120,160,205,${major ? 0.25 : 0.12})`;
      ctx.lineWidth = major ? 2 : 1.1;
      ctx.stroke();
    }

    // Counter-rotating segmented accelerator rings
    ctx.save();
    ctx.translate(cx, cy);
    ctx.rotate(t * (0.9 + progress * 1.4));
    for (let k = 0; k < 4; k++) {
      const a0 = k * (Math.PI / 2) + 0.12, a1 = a0 + 0.95;
      ctx.beginPath(); ctx.arc(0, 0, R * 0.82, a0, a1);
      ctx.strokeStyle = `rgba(${glow},0.48)`; ctx.lineWidth = 2.5; ctx.lineCap = "round"; ctx.stroke();
    }
    ctx.restore();

    ctx.save();
    ctx.translate(cx, cy);
    ctx.rotate(-t * (1.2 + progress * 1.8));
    ctx.setLineDash([8, 10]);
    ctx.beginPath(); ctx.arc(0, 0, R * 0.72, 0, Math.PI * 2);
    ctx.strokeStyle = `rgba(${accent},0.45)`; ctx.lineWidth = 1.6; ctx.stroke();
    ctx.setLineDash([]);
    ctx.restore();

    // Main luminous progress arc
    ctx.beginPath();
    ctx.arc(cx, cy, R * 0.86, -Math.PI / 2, -Math.PI / 2 + Math.PI * 2 * progress);
    ctx.strokeStyle = `rgba(${glow},0.98)`;
    ctx.lineWidth = 4;
    ctx.lineCap = "round";
    ctx.shadowColor = `rgba(${glow},0.85)`;
    ctx.shadowBlur = 14;
    ctx.stroke();
    ctx.shadowBlur = 0;

    // Radar sweep cone
    const sweep = t * 2.4;
    const g = ctx.createConicGradient ? ctx.createConicGradient(sweep, cx, cy) : null;
    if (g) {
      g.addColorStop(0, `rgba(${glow},0.26)`);
      g.addColorStop(0.16, `rgba(${glow},0)`);
      g.addColorStop(1, `rgba(${glow},0)`);
      ctx.fillStyle = g;
      ctx.beginPath(); ctx.arc(cx, cy, R * 0.78, 0, Math.PI * 2); ctx.fill();
    }

    // Orbiting neural mesh behind emblem
    const ry = t * 0.7, rx = 0.4 + Math.sin(t * 0.5) * 0.15, sr = R * 0.56;
    const proj = pts.map(([x, y, z]) => {
      const x1 = x * Math.cos(ry) + z * Math.sin(ry), z1 = -x * Math.sin(ry) + z * Math.cos(ry);
      const y1 = y * Math.cos(rx) - z1 * Math.sin(rx), z2 = y * Math.sin(rx) + z1 * Math.cos(rx);
      return [cx + x1 * sr, cy + y1 * sr, z2];
    });
    for (let i = 0; i < N; i++) for (let j = i + 1; j < N; j++) {
      const d = Math.hypot(proj[i][0] - proj[j][0], proj[i][1] - proj[j][1]);
      if (d < sr * 0.45) {
        const al = (1 - d / (sr * 0.45)) * 0.25 * ((proj[i][2] + proj[j][2] + 2) / 4);
        ctx.strokeStyle = `rgba(${glow},${al})`; ctx.lineWidth = 0.8;
        ctx.beginPath(); ctx.moveTo(proj[i][0], proj[i][1]); ctx.lineTo(proj[j][0], proj[j][1]); ctx.stroke();
      }
    }
    proj.forEach(([x, y, z], i) => {
      const s = 1.1 + (z + 1) * 1.1;
      ctx.fillStyle = i % 7 === 0 ? `rgba(32,211,154,${0.4 + (z + 1) * 0.3})` : `rgba(170,225,255,${0.25 + (z + 1) * 0.25})`;
      ctx.beginPath(); ctx.arc(x, y, s, 0, Math.PI * 2); ctx.fill();
    });

    // Inner dark glass plate for crisp center emblem
    ctx.beginPath(); ctx.arc(cx, cy, R * 0.46, 0, Math.PI * 2);
    ctx.fillStyle = "rgba(6, 12, 20, 0.82)";
    ctx.fill();
    ctx.strokeStyle = `rgba(${glow},0.42)`; ctx.lineWidth = 1.5; ctx.stroke();

    raf = requestAnimationFrame(frame);
  }
  raf = requestAnimationFrame(frame);
  return {
    set: (p) => (progress = p),
    lock: () => (locked = true),
    stop: () => { alive = false; cancelAnimationFrame(raf); },
  };
}

// Full-stage ~20s accelerator launch overlay (no skip button).
export function runReasoning(host, { title = "AI 量化引擎推演中", engine = "WENYIN QUANT-CORE v3", steps, fast = false }) {
  const el = document.createElement("div");
  el.className = "think";
  el.innerHTML = `<div class="think-in">
    <div class="think-stage">
      <div class="think-orb">
        <canvas></canvas>
        <div class="think-core">
          <svg class="think-ico" viewBox="0 0 64 64" aria-hidden="true">
            <defs><linearGradient id="pl-g" x1="0" y1="0" x2="1" y2="1"><stop offset="0%" stop-color="#20d39a"/><stop offset="100%" stop-color="#2a8dff"/></linearGradient></defs>
            <polygon points="32,4 58,19 58,45 32,60 6,45 6,19" fill="none" stroke="url(#pl-g)" stroke-width="2.4" opacity=".75"/>
            <g class="bolt">
              <path d="M32 14L48 28L32 50L16 28Z" fill="url(#pl-g)" opacity=".22"/>
              <path d="M14 22L32 30L50 22L38 40L32 50L26 40Z" fill="url(#pl-g)"/>
              <circle cx="32" cy="23" r="3.2" fill="#e9fff7"/>
            </g>
            <path class="done-ck" d="M20 33l8 8 16-18" fill="none" stroke="#20d39a" stroke-width="4.5" stroke-linecap="round" stroke-linejoin="round"/>
          </svg>
          <div class="think-pct"><b>0</b><small>%</small></div>
        </div>
      </div>
      <div class="think-phase"><i class="pdot"></i><span>量化引擎推演中</span></div>
      <div class="think-metrics">
        <div><small>推演进度</small><b id="tm-src">0%</b></div>
        <div><small>推演用时</small><b id="tm-sec">0.0s</b></div>
      </div>
    </div>
    <div class="think-log">
      <div class="think-h"><small>${engine}</small><b>${title}</b><span class="think-dots"><i></i><i></i><i></i></span></div>
      <ol></ol>
      <div class="think-bar"><i></i></div>
      <div class="think-foot"><span>正在核对赛前报价、比赛方向与方案明细…</span><b id="tm-step">0 / ${steps.length}</b></div>
    </div>
  </div>`;
  document.body.append(el);

  const ol = el.querySelector("ol");
  const pct = el.querySelector(".think-pct b");
  const bar = el.querySelector(".think-bar i");
  const phaseEl = el.querySelector(".think-phase span");
  const tmSrc = el.querySelector("#tm-src"), tmSec = el.querySelector("#tm-sec"), tmStep = el.querySelector("#tm-step");
  const o = reactor(el.querySelector("canvas"));
  const startT = performance.now();

  const setP = (p) => {
    const cl = Math.min(1, Math.max(0, p));
    o.set(cl);
    pct.textContent = Math.round(cl * 100);
    bar.style.width = cl * 100 + "%";
    phaseEl.textContent = cl >= 1 ? "量化推演完成" : "量化引擎推演中";
    tmSrc.textContent = Math.round(cl * 100) + "%";
    tmSec.textContent = ((performance.now() - startT) / 1000).toFixed(1) + "s";
  };

  const done = (async () => {
    for (let i = 0; i < steps.length; i++) {
      const s = steps[i];
      const li = document.createElement("li");
      li.className = "cur";
      li.innerHTML = `<i class="sp"></i><div><span class="act">${s.act}</span> <b>${s.what}</b><em></em></div>`;
      ol.append(li);
      ol.scrollTop = ol.scrollHeight;
      tmStep.textContent = `${i + 1} / ${steps.length}`;
      const ms = fast ? 40 : s.ms ?? 1800;
      const t0 = performance.now();
      while (performance.now() - t0 < ms) {
        setP((i + (performance.now() - t0) / ms) / steps.length);
        await sleep(30);
      }
      li.classList.remove("cur");
      li.classList.add("ok");
      li.querySelector(".sp").className = "ck";
      if (s.done) li.querySelector("em").textContent = s.done;
      setP((i + 1) / steps.length);
    }
    o.lock();
    el.classList.add("locked");
    await sleep(fast ? 0 : 750);
    el.classList.add("out");
    await sleep(fast ? 0 : 420);
    o.stop();
    el.remove();
  })();
  return done;
}

// Compact inline version for dialogs (plan evaluation, profile generation).
export async function miniThink(host, lines, ms = 360) {
  const box = document.createElement("div");
  box.className = "think-mini";
  host.append(box);
  for (const l of lines) {
    const row = document.createElement("div");
    row.innerHTML = `<i class="sp"></i><span>${l}</span>`;
    box.append(row);
    await sleep(ms);
    row.classList.add("ok");
    row.querySelector(".sp").className = "ck";
  }
  await sleep(180);
  box.remove();
}

// Smoothly counts up every [data-count] element inside container.
export function countUp(container, ms = 680) {
  const els = [...container.querySelectorAll("[data-count]")];
  const t0 = performance.now();
  function tick(now) {
    const k = Math.min(1, (now - t0) / ms), ease = 1 - (1 - k) ** 3;
    for (const el of els) {
      const target = Number(el.dataset.count), dec = Number(el.dataset.dec || 0);
      el.textContent = (target * ease).toFixed(dec);
    }
    if (k < 1) requestAnimationFrame(tick);
  }
  if (els.length) requestAnimationFrame(tick);
}
