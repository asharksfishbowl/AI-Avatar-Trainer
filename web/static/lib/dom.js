// @ts-check
/** Tiny DOM + API helpers shared by every view. */

/**
 * h("div.card", {onclick}, child, ...) — tag may carry .classes and #id.
 * @param {string} spec
 * @param {Record<string, any> | null} [attrs]
 * @param {...any} children
 * @returns {HTMLElement}
 */
export function h(spec, attrs, ...children) {
  const [tagAndId, ...classes] = spec.split(".");
  const [tag, id] = tagAndId.split("#");
  const el = document.createElement(tag || "div");
  if (id) el.id = id;
  if (classes.length) el.className = classes.join(" ");
  for (const [k, v] of Object.entries(attrs || {})) {
    if (v === undefined || v === null || v === false) continue;
    if (k.startsWith("on") && typeof v === "function") el.addEventListener(k.slice(2), v);
    else if (k === "class") el.className += (el.className ? " " : "") + v;
    else if (k === "style" && typeof v === "object")
      for (const [prop, val] of Object.entries(v)) {
        if (prop.startsWith("--")) el.style.setProperty(prop, String(val));
        else /** @type {any} */ (el.style)[prop] = val;
      }
    else if (k === "dataset") Object.assign(el.dataset, v);
    else if (k in el && k !== "list" && typeof v !== "string") /** @type {any} */ (el)[k] = v;
    else if (k === "value" || k === "checked" || k === "disabled" || k === "hidden") /** @type {any} */ (el)[k] = v;
    else el.setAttribute(k, v === true ? "" : String(v));
  }
  append(el, children);
  return el;
}

/** @param {HTMLElement} el @param {any[]} children */
function append(el, children) {
  for (const c of children.flat(Infinity)) {
    if (c === null || c === undefined || c === false) continue;
    el.append(c instanceof Node ? c : document.createTextNode(String(c)));
  }
}

/** @param {HTMLElement} el @param {...any} children */
export function mount(el, ...children) {
  el.replaceChildren();
  append(el, children);
  return el;
}

/**
 * @param {string} path
 * @param {{ method?: string, body?: any }} [opts]
 */
export async function api(path, opts = {}) {
  const res = await fetch(path, {
    method: opts.method || "GET",
    headers: opts.body !== undefined ? { "Content-Type": "application/json" } : undefined,
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  });
  if (res.status === 204) return null;
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    // An expired or revoked session anywhere sends the user back to sign in.
    if (res.status === 401 && !path.startsWith("/v1/auth/")) window.dispatchEvent(new Event("signed-out"));
    throw Object.assign(new Error(data?.error || `Request failed (${res.status})`), { status: res.status, data });
  }
  return data;
}

let toastTimer = 0;
/** @param {string} msg @param {"ok"|"bad"} [tone] */
export function toast(msg, tone = "ok") {
  const el = /** @type {HTMLElement} */ (document.getElementById("toast"));
  el.textContent = msg;
  el.className = `toast show ${tone === "bad" ? "bad" : ""}`;
  clearTimeout(toastTimer);
  toastTimer = window.setTimeout(() => (el.className = "toast"), tone === "bad" ? 10000 : 2600);
}

/** @param {unknown} err */
export function errMsg(err) {
  return err instanceof Error ? err.message : String(err);
}

/** Labeled form field. @param {string} label @param {HTMLElement} input @param {string} [hint] */
export function field(label, input, hint) {
  return h("label.field", null, h("span", null, label), input, hint ? h("small", null, hint) : null);
}

/**
 * Input bound to obj[key]. type "lines" edits a string[] one per line; "number" stores numbers.
 * @param {Record<string, any>} obj
 * @param {string} key
 * @param {{ type?: string, placeholder?: string, rows?: number, options?: [string,string][], onchange?: () => void }} [o]
 */
export function bind(obj, key, o = {}) {
  const type = o.type || "text";
  /** @type {any} */
  let el;
  if (type === "textarea" || type === "lines") {
    el = h("textarea", { rows: o.rows || 3, placeholder: o.placeholder || "" });
    el.value = type === "lines" ? (obj[key] || []).join("\n") : obj[key] || "";
  } else if (type === "select") {
    el = h("select", null, (o.options || []).map(([v, l]) => h("option", { value: v }, l)));
    el.value = obj[key] ?? "";
  } else if (type === "checkbox") {
    el = h("input", { type: "checkbox" });
    el.checked = !!obj[key];
  } else {
    el = h("input", { type, placeholder: o.placeholder || "" });
    el.value = obj[key] ?? "";
  }
  const write = () => {
    if (type === "lines") obj[key] = el.value.split("\n").map((/** @type {string} */ s) => s.trim()).filter(Boolean);
    else if (type === "number") obj[key] = el.value === "" ? 0 : Number(el.value);
    else if (type === "checkbox") obj[key] = el.checked;
    else obj[key] = el.value;
    o.onchange?.();
  };
  el.addEventListener(type === "select" || type === "checkbox" ? "change" : "input", write);
  return el;
}

/** @param {string} s */
export function initials(s) {
  return (s || "?")
    .split(/\s+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((w) => w[0].toUpperCase())
    .join("");
}

/** @param {string} iso */
export function fmtDate(iso) {
  if (!iso) return "—";
  return new Date(iso).toLocaleDateString(undefined, { year: "numeric", month: "short", day: "numeric" });
}

/** @param {any} course @param {string} track */
export function visibleChapters(course, track) {
  return (course.chapters || []).filter((/** @type {any} */ ch) => !ch.tracks?.length || ch.tracks.includes(track));
}

export const KIND_LABEL = /** @type {Record<string,string>} */ ({
  lesson: "Lesson",
  checkpoint: "Checkpoint",
  roleplay: "Role-play",
});

/** Opens a modal; returns a close function. @param {...any} content */
export function modal(...content) {
  const back = h("div.modal-back", null, h("div.modal", null, ...content));
  const close = () => back.remove();
  back.addEventListener("click", (e) => e.target === back && close());
  document.body.append(back);
  return close;
}
