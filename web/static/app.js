// @ts-check
/** App shell: hash router, sign-in gate, and header. */
import { api, errMsg, h, initials, mount } from "./lib/dom.js";
import { app } from "./lib/state.js";
import { renderCatalog, renderCourse } from "./views/catalog.js";
import { renderPlayer } from "./views/player.js";
import { renderCertificate } from "./views/certificate.js";
import { renderAdmin, renderNewOrg } from "./views/admin.js";
import { renderBuilder } from "./views/builder.js";
import { renderBranding } from "./views/branding.js";
import { renderReports } from "./views/reports.js";
import { renderPeople } from "./views/people.js";
import { renderAccount, renderInvite, renderLogin, renderSetup, roleLabel, signOut } from "./views/auth.js";

const view = /** @type {HTMLElement} */ (document.getElementById("view"));
const nav = /** @type {HTMLElement} */ (document.getElementById("nav"));
const account = /** @type {HTMLElement} */ (document.getElementById("account"));
const orgSelect = /** @type {HTMLSelectElement} */ (document.getElementById("org-select"));
const modeToggle = /** @type {HTMLButtonElement} */ (document.getElementById("mode-toggle"));
const navToggle = /** @type {HTMLButtonElement} */ (document.getElementById("nav-toggle"));

/** @type {any} */
let cleanup = null;
let needsSetup = false;

/** @param {string} orgId @param {string} active */
function setNavOpen(open) {
  document.body.classList.toggle("nav-open", open);
  navToggle.setAttribute("aria-expanded", open ? "true" : "false");
  navToggle.setAttribute("aria-label", open ? "Close menu" : "Open menu");
  navToggle.textContent = open ? "✕" : "☰";
}

function setNav(orgId, active) {
  setNavOpen(false);
  const signedIn = !!(orgId && app.me);
  navToggle.classList.toggle("hidden", !signedIn);
  if (!signedIn) return mount(nav);
  const links = [
    ["catalog", `#/o/${orgId}`, "Courses", true],
    ["admin", `#/o/${orgId}/admin`, "Course builder", app.canAdmin],
    ["people", `#/o/${orgId}/admin/people`, "People", app.canAdmin],
    ["reports", `#/o/${orgId}/admin/reports`, "Reports", app.canReport],
    ["branding", `#/o/${orgId}/admin/branding`, "Branding", app.canAdmin],
  ];
  mount(
    nav,
    links.filter((l) => l[3]).map(([key, href, label]) =>
      h("a", { href, class: key === active ? "is-active" : "", onclick: () => setNavOpen(false) }, label),
    ),
  );
}

function drawAccount() {
  const me = app.me;
  if (!me) return mount(account);
  const menu = h(
    "div.account-menu.hidden",
    null,
    h("div.account-who", null, h("strong", null, me.name), h("div.muted.small", null, me.email), h("span.pill.accent", null, roleLabel(me.role))),
    h("a", { href: "#/account" }, "Account & password"),
    h("button", { onclick: () => void signOut() }, "Sign out"),
  );
  const toggle = h(
    "button.avatar-btn",
    {
      title: me.name,
      "aria-haspopup": "menu",
      onclick: (/** @type {Event} */ e) => {
        e.stopPropagation();
        menu.classList.toggle("hidden");
      },
    },
    initials(me.name),
  );
  mount(account, toggle, menu);
}
document.addEventListener("click", () => account.querySelector(".account-menu")?.classList.add("hidden"));

/** Where to land after sign-in or on "#/". */
function home() {
  if (!app.isSuper) return app.me.org_id ? `#/o/${app.me.org_id}` : "#/account";
  const id = localStorage.getItem("org");
  const org = app.orgs.find((o) => o.id === id) || app.orgs[0];
  return org ? `#/o/${org.id}` : "#/new-org";
}

/** @param {string} msg */
function forbidden(msg) {
  mount(view, h("div.card.empty", null, h("h2", null, "You don't have access to this page"), h("p", null, msg), h("a.btn", { href: "#/" }, "Back to courses")));
}

async function route() {
  try {
    if (typeof cleanup === "function") cleanup();
  } catch {
    /* ignore */
  }
  cleanup = null;
  view.classList.remove("wide");
  window.scrollTo(0, 0);
  drawAccount();

  const parts = location.hash.replace(/^#\/?/, "").split("/").filter(Boolean).map(decodeURIComponent);
  try {
    // Pages that work without signing in.
    if (parts[0] === "invite" && parts[1]) {
      setNav("", "");
      await renderInvite(view, parts[1]);
      return;
    }
    if (!app.me) {
      setNav("", "");
      if (needsSetup) {
        if (parts[0] !== "setup") return location.replace("#/setup");
        return renderSetup(view);
      }
      if (parts[0] !== "login") {
        if (parts.length) sessionStorage.setItem("after-login", location.hash);
        return location.replace("#/login");
      }
      return renderLogin(view);
    }
    needsSetup = false;
    if (parts[0] === "login" || parts[0] === "setup") {
      const next = sessionStorage.getItem("after-login");
      sessionStorage.removeItem("after-login");
      return location.replace(next || home());
    }

    if (parts[0] === "account") {
      if (app.me.org_id && !app.org) await app.useOrg(app.me.org_id);
      setNav(app.org?.id || "", "");
      renderAccount(view);
      return;
    }
    if (parts[0] === "new-org") {
      if (!app.isSuper) return forbidden("Only platform administrators can create organizations.");
      setNav(app.org?.id || "", "");
      cleanup = renderNewOrg(view, !app.orgs.length);
      return;
    }
    if (parts[0] === "learn" && parts[1]) {
      const data = await api(`/v1/enrollments/${encodeURIComponent(parts[1])}`);
      await app.useOrg(data.enrollment.org_id);
      setNav(app.org.id, "catalog");
      if (parts[2] === "certificate") cleanup = await renderCertificate(view, data);
      else {
        view.classList.add("wide");
        cleanup = await renderPlayer(view, data);
      }
      return;
    }
    if (parts[0] !== "o" || !parts[1]) {
      location.replace(home());
      return;
    }
    await app.useOrg(parts[1]);
    const rest = parts.slice(2);
    const orgId = app.org.id;
    const adminOnly = "Ask an administrator in your organization if you need access.";
    if (rest[0] === "c" && rest[1]) {
      setNav(orgId, "catalog");
      cleanup = await renderCourse(view, rest[1]);
    } else if (rest[0] === "admin" && rest[1] === "reports") {
      setNav(orgId, "reports");
      if (!app.canReport) return forbidden(adminOnly);
      cleanup = await renderReports(view);
    } else if (rest[0] === "admin" && !app.canAdmin) {
      setNav(orgId, "");
      forbidden(adminOnly);
    } else if (rest[0] === "admin" && rest[1] === "c" && rest[2]) {
      setNav(orgId, "admin");
      cleanup = await renderBuilder(view, rest[2]);
    } else if (rest[0] === "admin" && rest[1] === "branding") {
      setNav(orgId, "branding");
      cleanup = renderBranding(view);
    } else if (rest[0] === "admin" && rest[1] === "people") {
      setNav(orgId, "people");
      cleanup = await renderPeople(view);
    } else if (rest[0] === "admin") {
      setNav(orgId, "admin");
      cleanup = await renderAdmin(view);
    } else {
      setNav(orgId, "catalog");
      cleanup = await renderCatalog(view);
    }
  } catch (err) {
    if (/** @type {any} */ (err)?.status === 401) return;
    mount(
      view,
      h(
        "div.card.empty",
        null,
        h("h2", null, /** @type {any} */ (err)?.status === 404 ? "Not found" : "Something went wrong"),
        h("p", null, errMsg(err)),
        h("a.btn", { href: "#/" }, "Back to courses"),
      ),
    );
  }
}

// A request came back 401: the session expired or was revoked.
window.addEventListener("signed-out", () => {
  if (!app.me) return;
  app.me = null;
  void app.refreshOrgs().then(() => app.go("#/login"));
});

orgSelect.addEventListener("change", () => {
  if (orgSelect.value === "__new") {
    orgSelect.value = app.org?.id || "";
    app.go("#/new-org");
    return;
  }
  app.go(`#/o/${orgSelect.value}`);
});

modeToggle.addEventListener("click", () => {
  const next = document.documentElement.dataset.mode === "dark" ? "light" : "dark";
  localStorage.setItem("mode", next);
  document.documentElement.dataset.mode = next;
});

navToggle.addEventListener("click", (e) => {
  e.stopPropagation();
  setNavOpen(!document.body.classList.contains("nav-open"));
});
document.addEventListener("click", (e) => {
  if (!document.body.classList.contains("nav-open")) return;
  const t = /** @type {Node} */ (e.target);
  if (nav.contains(t) || navToggle.contains(t)) return;
  setNavOpen(false);
});
window.addEventListener("keydown", (e) => {
  if (e.key === "Escape") setNavOpen(false);
});
window.matchMedia("(min-width: 961px)").addEventListener("change", (e) => {
  if (e.matches) setNavOpen(false);
});

window.addEventListener("hashchange", () => void route());

if (location.search) history.replaceState(null, "", "/" + location.hash);

try {
  app.config = await api("/v1/config");
  document.documentElement.dataset.theme = app.config.ui.theme;
  document.documentElement.dataset.mode = localStorage.getItem("mode") || app.config.ui.mode;
  needsSetup = !!(await app.loadMe()).needsSetup;
  await app.refreshOrgs();
  await route();
} catch (err) {
  mount(view, h("div.card.empty", null, h("h2", null, "Can't reach the server"), h("p", null, errMsg(err))));
}
