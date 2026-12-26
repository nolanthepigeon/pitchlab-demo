// Small SVG chart helpers. All return markup strings.
const f1 = (n) => Math.round(n * 10) / 10;

export function radar(axes, series, colors, size = 230) {
  const c = size / 2, r = c - 30, n = axes.length;
  // Compare the same axes on both sides. A real zero remains a point.
  const common = axes.map((_, i) => series.every(s => Number.isFinite(s?.[i])));
  const missing = axes.filter((_, i) => !common[i]);
  const count = n - missing.length;
  if (!count || !series.length) return "";
  const pt = (i, v) => {
    const a = -Math.PI / 2 + (i * 2 * Math.PI) / n;
    return [c + Math.cos(a) * r * v, c + Math.sin(a) * r * v];
  };
  let g = "";
  for (const k of [0.25, 0.5, 0.75, 1]) g += `<polygon points="${axes.map((_, i) => pt(i, k).map(f1).join(",")).join(" ")}" class="rg"/>`;
  axes.forEach((_, i) => { const [x, y] = pt(i, 1); g += `<line x1="${c}" y1="${c}" x2="${f1(x)}" y2="${f1(y)}" class="rg"/>`; });
  const norm = (v) => (v > 1.05 ? Math.min(1, v / 100) : Math.max(0, Math.min(1, v)));
  series.forEach((s, k) => {
    const pts = axes.flatMap((_, i) => common[i] ? [pt(i, norm(s[i])).map(f1).join(",")] : []);
    if (count === n && count >= 3) {
      g += `<polygon points="${pts.join(" ")}" fill="${colors[k]}" fill-opacity=".22" stroke="${colors[k]}" stroke-width="1.8" stroke-linejoin="round"/>`;
    } else {
      // A missing axis breaks the outline on both sides.
      common.forEach((present, i) => {
        const j = (i + 1) % n;
        if (!present || !common[j]) return;
        const line = [i,j].map(k => pt(k, norm(s[k])).map(f1).join(",")).join(" ");
        g += `<polyline points="${line}" fill="none" stroke="${colors[k]}" stroke-width="1.8"/>`;
      });
    }
    pts.forEach(xy => {
      const [x, y] = xy.split(",");
      g += `<circle cx="${x}" cy="${y}" r="2.6" fill="${colors[k]}"/>`;
    });
  });
  axes.forEach((a, i) => {
    const [x, y] = pt(i, 1.16);
    g += `<text x="${f1(x)}" y="${f1(y)}" text-anchor="middle" dominant-baseline="middle" class="rl${common[i] ? "" : " absent"}">${a}</text>`;
  });
  const note = missing.length ? `<small class="radar-note">双方可比 ${count} / ${n} 维 · 缺少${missing.join("、")}</small>` : "";
  return `<svg class="radar" viewBox="-16 0 ${size + 32} ${size}" role="img" aria-label="攻防雷达 · ${count} 项可比">${g}</svg>${note}`;
}

export function lines(series, labels, { h = 150, max } = {}) {
  const W = 420, H = h, px = 26, py = 14;
  const all = series.flatMap((s) => s.values);
  if (!all.length || !all.every(Number.isFinite)) return "";
  const top = max ?? Math.max(1, ...all);
  const n = Math.max(...series.map((s) => s.values.length));
  const X = (i) => px + (i * (W - px - 10)) / Math.max(1, n - 1), Y = (v) => H - py - (v / top) * (H - py * 2);
  let g = "";
  for (let k = 0; k <= top; k += Math.max(1, Math.ceil(top / 4))) g += `<line x1="${px}" x2="${W - 6}" y1="${f1(Y(k))}" y2="${f1(Y(k))}" class="gl"/><text x="${px - 8}" y="${f1(Y(k))}" class="ax" text-anchor="end" dominant-baseline="middle">${k}</text>`;
  labels.forEach((l, i) => { g += `<text x="${f1(X(i))}" y="${H - 1}" class="ax" text-anchor="middle">${l}</text>`; });
  for (const s of series) {
    const p = s.values.map((v, i) => `${f1(X(i))},${f1(Y(v))}`).join(" ");
    if (s.area) g += `<polygon points="${f1(X(0))},${f1(Y(0))} ${p} ${f1(X(s.values.length - 1))},${f1(Y(0))}" fill="${s.color}" opacity=".1"/>`;
    g += `<polyline points="${p}" fill="none" stroke="${s.color}" stroke-width="1.8" ${s.dash ? 'stroke-dasharray="4 4"' : ""}/>`;
    s.values.forEach((v, i) => { g += `<circle cx="${f1(X(i))}" cy="${f1(Y(v))}" r="2.6" fill="#05070a" stroke="${s.color}" stroke-width="1.5"/>`; });
  }
  return `<svg class="lines" viewBox="0 0 ${W} ${H}" preserveAspectRatio="none">${g}</svg>`;
}

export function spark(values, color = "#2a8dff", w = 72, h = 22) {
  if (!values || values.length < 2 || !values.every(Number.isFinite)) return '<small>待采集</small>';
  const lo = Math.min(...values), hi = Math.max(...values), span = hi - lo || 1;
  const p = values.map((v, i) => `${f1((i * w) / (values.length - 1))},${f1(h - 2 - ((v - lo) / span) * (h - 4))}`);
  const last = p.at(-1).split(",");
  return `<svg class="spark" viewBox="0 0 ${w} ${h}" width="${w}" height="${h}"><polygon points="0,${h} ${p.join(" ")} ${w},${h}" fill="${color}" opacity=".12"/><polyline points="${p.join(" ")}" fill="none" stroke="${color}" stroke-width="1.3"/><circle cx="${last[0]}" cy="${last[1]}" r="2" fill="${color}"/></svg>`;
}

export function equity(values, { w = 320, h = 90, color, compare = null } = {}) {
  const v = values.length > 1 ? values : [values[0], values[0]];
  const cmp = Array.isArray(compare) && compare.length > 1 ? compare : null;
  const all = cmp ? [...v, ...cmp] : v;
  const lo = Math.min(...all), hi = Math.max(...all), span = hi - lo || 1;
  const up = v.at(-1) >= v[0], col = color || (up ? "#20d39a" : "#ff5b6b");
  const X = (i, len) => (i * w) / Math.max(1, len - 1), Y = (x) => h - 6 - ((x - lo) / span) * (h - 14);
  const p = v.map((x, i) => `${f1(X(i, v.length))},${f1(Y(x))}`).join(" ");
  const cmpLine = cmp ? `<polyline points="${cmp.map((x, i) => `${f1(X(i, cmp.length))},${f1(Y(x))}`).join(" ")}" fill="none" stroke="#f5b841" stroke-width="1.6" stroke-dasharray="4 3" vector-effect="non-scaling-stroke"/>` : "";
  const base = f1(Y(v[0]));
  return `<svg class="equity" viewBox="0 0 ${w} ${h}" preserveAspectRatio="none"><defs><linearGradient id="eg${up ? 1 : 0}" x1="0" x2="0" y1="0" y2="1"><stop offset="0" stop-color="${col}" stop-opacity=".28"/><stop offset="1" stop-color="${col}" stop-opacity="0"/></linearGradient></defs><line x1="0" x2="${w}" y1="${base}" y2="${base}" class="gl" stroke-dasharray="3 4"/><polygon points="0,${h} ${p} ${w},${h}" fill="url(#eg${up ? 1 : 0})"/><polyline points="${p}" fill="none" stroke="${col}" stroke-width="1.8" vector-effect="non-scaling-stroke"/>${cmpLine}</svg>`;
}

export function bars(items, { color = "#2a8dff", hl = -1 } = {}) {
  const top = Math.max(...items.map((x) => x.v), 0.0001);
  return `<div class="vbars">${items.map((x, i) => `<div class="vb ${i === hl ? "hl" : ""}"><b>${x.t}</b><i style="height:${(x.v / top) * 100}%;${i === hl ? "" : `background:${color}`}"></i><small>${x.l}</small></div>`).join("")}</div>`;
}

export function donut(parts, size = 92) {
  const r = 36, c = 2 * Math.PI * r;
  let off = 0, g = "";
  for (const p of parts) {
    g += `<circle r="${r}" cx="46" cy="46" fill="none" stroke="${p.color}" stroke-width="9" stroke-dasharray="${f1(p.v * c)} ${f1(c)}" stroke-dashoffset="${f1(-off * c)}" transform="rotate(-90 46 46)"/>`;
    off += p.v;
  }
  return `<svg viewBox="0 0 92 92" width="${size}" height="${size}" class="donut"><circle r="${r}" cx="46" cy="46" fill="none" stroke="#161b22" stroke-width="9"/>${g}</svg>`;
}
