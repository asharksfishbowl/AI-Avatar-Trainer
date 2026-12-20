// @ts-check
/** Shared app state: deployment config, organizations, and white-label branding. */
import { api, h, initials, mount } from "./dom.js";

export const app = {
  /** @type {any} */
  config: { ui: { theme: "blue", mode: "light" }, themes: [], brain: {}, avatar: {} },
  /** @type {any[]} */
  orgs: [],
  /** @type {any} */
  org: null,
  /** Signed-in user, or null. @type {any} */
  me: null,

  /** @param {...string} roles */
  is(...roles) {
    return !!this.me && (this.me.role === "superadmin" || roles.includes(this.me.role));
  },
  get isSuper() {
    return this.me?.role === "superadmin";
  },
  get canAdmin() {
    return this.is("admin");
  },
  get canReport() {
    return this.is("admin", "manager");
  },

  async loadMe() {
    this.org = null;
    try {
      const res = await api("/v1/auth/me");
      this.me = res.user;
      return { signedIn: true };
    } catch (err) {
      this.me = null;
      return { signedIn: false, needsSetup: !!(/** @type {any} */ (err).data?.needs_setup) };
    }
  },

  /** Navigates, re-rendering even when the hash is unchanged. @param {string} hash */
  go(hash) {
    if (location.hash === hash) window.dispatchEvent(new HashChangeEvent("hashchange"));
    else location.hash = hash;
  },

  async refreshOrgs() {
    this.orgs = this.me ? (await api("/v1/orgs")).orgs || [] : [];
    const select = /** @type {HTMLSelectElement} */ (document.getElementById("org-select"));
    // Only platform admins work across organizations.
    select.classList.toggle("hidden", !this.isSuper);
    select.replaceChildren(
      ...this.orgs.map((o) => h("option", { value: o.id }, o.name)),
      h("option", { value: "__new" }, "+ New organization…"),
    );
    if (this.org) select.value = this.org.id;
  },

  /** @param {string} id */
  async useOrg(id) {
    if (this.org?.id === id) return this.org;
    let org = this.orgs.find((o) => o.id === id);
    if (!org) org = await api(`/v1/orgs/${encodeURIComponent(id)}`);
    this.setOrg(org);
    return org;
  },

  /** @param {any} org */
  setOrg(org) {
    this.org = org;
    const i = this.orgs.findIndex((o) => o.id === org.id);
    if (i >= 0) this.orgs[i] = org;
    localStorage.setItem("org", org.id);
    const select = /** @type {HTMLSelectElement} */ (document.getElementById("org-select"));
    select.value = org.id;
    this.applyBranding(org.branding);
  },

  /** Applies branding to the whole UI (also used for live preview). @param {any} b */
  applyBranding(b) {
    const root = document.documentElement;
    root.dataset.theme = b?.theme || this.config.ui.theme || "blue";
    root.dataset.mode = localStorage.getItem("mode") || b?.mode || this.config.ui.mode || "light";
    if (b?.accent) root.style.setProperty("--accent", b.accent);
    else root.style.removeProperty("--accent");
    if (b?.background) root.style.setProperty("--bg", b.background);
    else root.style.removeProperty("--bg");
    if (b?.avatar_background) root.style.setProperty("--avatar-bg", b.avatar_background);
    else root.style.removeProperty("--avatar-bg");
    const image = safeImageURL(b?.avatar_background_url);
    if (image) root.style.setProperty("--avatar-bg-image", `url("${cssURL(image)}")`);
    else if (b?.avatar_background) root.style.setProperty("--avatar-bg-image", "none");
    else root.style.removeProperty("--avatar-bg-image");
    const name = b?.product_name || "Training Academy";
    document.title = name;
    mount(
      /** @type {HTMLElement} */ (document.getElementById("brand")),
      b?.logo_url ? h("img", { src: b.logo_url, alt: "" }) : h("span.brand-mark", null, initials(name).slice(0, 1)),
      h("span", null, name),
    );
  },
};

/** @param {any} raw */
function safeImageURL(raw) {
  const value = String(raw || "").trim();
  if (!/^https?:\/\//i.test(value)) return "";
  if (/["'\\()\s]/.test(value)) return "";
  return value;
}

/** @param {string} value */
function cssURL(value) {
  return value.replace(/\\/g, "\\\\").replace(/"/g, '\\"');
}
