// Shared UI primitives: modal, drawer, toast, escaping.
export const $ = (s, r = document) => r.querySelector(s);
export const $$ = (s, r = document) => [...r.querySelectorAll(s)];
export const esc = (s) => String(s ?? "").replace(/[&<>"]/g, (c) => ({ "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;" })[c]);
export const money = (n, d = 2) => Number(n).toLocaleString("zh-CN", { minimumFractionDigits: d, maximumFractionDigits: d });

let toastTimer;
export function toast(msg, kind = "") {
  let t = $("#k-toast");
  if (!t) { t = document.createElement("div"); t.id = "k-toast"; t.setAttribute("role", "status"); document.body.append(t); }
  t.className = "k-toast show " + kind;
  t.textContent = msg;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => t.classList.remove("show"), 2600);
}

// One modal at a time; resolves with the clicked action value.
export function modal({ title, body, actions = [], wide = false, kicker = "", dismiss = true, cls = "", onAction }) {
  closeModal();
  const el = document.createElement("div");
  el.className = "k-modal";
  el.dismissible = dismiss;
  el.innerHTML = `<div class="k-dlg ${wide ? "wide" : ""} ${cls}" role="dialog" aria-modal="true">
    ${dismiss ? '<button class="k-x" data-v="__close" aria-label="关闭">×</button>' : ""}
    ${kicker ? `<small class="k-kick">${kicker}</small>` : ""}
    ${title ? `<h3>${title}</h3>` : ""}<div class="k-body">${body}</div>
    ${actions.length ? `<div class="k-acts">${actions.map((a) => `<button class="k-btn ${a.cls || ""}" data-v="${a.v}">${a.label}</button>`).join("")}</div>` : ""}
  </div>`;
  document.body.append(el);
  requestAnimationFrame(() => el.classList.add("in"));
  return new Promise((res) => {
    el.addEventListener("click", (e) => {
      const b = e.target.closest("[data-v]");
      if (b && b.closest(".k-modal") === el) {
        // onAction returning true keeps the dialog open (e.g. validation failed).
        if (onAction && b.dataset.v !== "__close" && onAction(b.dataset.v, el) === true) return;
        res({ v: b.dataset.v, el }); closeModal();
      }
      else if (e.target === el && dismiss) { res({ v: "__close" }); closeModal(); }
    });
    el._res = res;
  });
}
export function closeModal() {
  const m = $$(".k-modal").at(-1);
  if (m) { m._res?.({ v: "__close" }); m.remove(); }
}

export function drawer(title, body, { kicker = "", width = 520 } = {}) {
  closeDrawer();
  const el = document.createElement("div");
  el.className = "k-drawer";
  el.innerHTML = `<aside style="--w:${width}px"><header><div><small class="k-kick">${kicker}</small><h3>${title}</h3></div><button class="k-x" data-close aria-label="关闭">×</button></header><div class="k-dbody">${typeof body === "function" ? body() : body}</div></aside>`;
  el.refresh = () => {
    if (!el.isConnected || typeof body !== "function") return;
    const panel = $(".k-dbody", el), top = panel.scrollTop;
    panel.innerHTML = body();
    panel.scrollTop = top;
  };
  document.body.append(el);
  requestAnimationFrame(() => el.classList.add("in"));
  el.addEventListener("click", (e) => { if (e.target === el || e.target.closest("[data-close]")) closeDrawer(); });
  return el;
}
export function closeDrawer() { $(".k-drawer")?.remove(); }
document.addEventListener("keydown", (e) => {
  if (e.key !== "Escape") return;
  const top = $$(".k-modal").at(-1);
  if (!top) closeDrawer();
  else if (top.dismissible !== false) closeModal();
});
