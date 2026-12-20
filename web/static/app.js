// @ts-check
/** App shell: hash router and header. */
import { api, errMsg, h, mount } from "./lib/dom.js";
import { app } from "./lib/state.js";
import { renderCatalog, renderCourse } from "./views/catalog.js";
import { renderPlayer } from "./views/player.js";
import { renderCertificate } from "./views/certificate.js";
import { renderAdmin, renderNewOrg } from "./views/admin.js";
import { renderBuilder } from "./views/builder.js";
import { renderBranding } from "./views/branding.js";
import { renderReports } from "./views/reports.js";

const view = /** @type {HTMLElement} */ (document.getElementById("view"));
const nav = /** @type {HTMLElement} */ (document.getElementById("nav"));
const orgSelect = /** @type {HTMLSelectElement} */ (document.getElementById("org-select"));
const modeToggle = /** @type {HTMLButtonElement} */ (document.getElementById("mode-toggle"));

/** @type {any} */
let cleanup = null;

/** @param {string} orgId @param {string} active */
function setNav(orgId, active) {
  if (!orgId) return mount(nav);
  const links = [
    ["catalog", `#/o/${orgId}`, "Courses"],
    ["admin", `#/o/${orgId}/admin`, "Course builder"],
    ["reports", `#/o/${orgId}/admin/reports`, "Reports"],
    ["branding", `#/o/${orgId}/admin/branding`, "Branding"],
  ];
  mount(nav, links.map(([key, href, label]) => h("a", { href, class: key === active ? "is-active" : "" }, label)));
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

  const parts = location.hash.replace(/^#\/?/, "").split("/").filter(Boolean).map(decodeURIComponent);
  try {
    if (parts[0] === "new-org") {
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
      const id = localStorage.getItem("org");
      const org = app.orgs.find((o) => o.id === id) || app.orgs[0];
      location.replace(org ? `#/o/${org.id}` : "#/new-org");
      return;
    }
    await app.useOrg(parts[1]);
    const rest = parts.slice(2);
    const orgId = app.org.id;
    if (rest[0] === "c" && rest[1]) {
      setNav(orgId, "catalog");
      cleanup = await renderCourse(view, rest[1]);
    } else if (rest[0] === "admin" && rest[1] === "c" && rest[2]) {
      setNav(orgId, "admin");
      cleanup = await renderBuilder(view, rest[2]);
    } else if (rest[0] === "admin" && rest[1] === "branding") {
      setNav(orgId, "branding");
      cleanup = renderBranding(view);
    } else if (rest[0] === "admin" && rest[1] === "reports") {
      setNav(orgId, "reports");
      cleanup = await renderReports(view);
    } else if (rest[0] === "admin") {
      setNav(orgId, "admin");
      cleanup = await renderAdmin(view);
    } else {
      setNav(orgId, "catalog");
      cleanup = await renderCatalog(view);
    }
  } catch (err) {
    mount(
      view,
      h(
        "div.card.empty",
        null,
        h("h2", null, "Something went wrong"),
        h("p", null, errMsg(err)),
        h("a.btn", { href: "#/" }, "Back to courses"),
      ),
    );
  }
}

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

window.addEventListener("hashchange", () => void route());

try {
  app.config = await api("/v1/config");
  document.documentElement.dataset.theme = app.config.ui.theme;
  document.documentElement.dataset.mode = localStorage.getItem("mode") || app.config.ui.mode;
  await app.refreshOrgs();
  await route();
} catch (err) {
  mount(view, h("div.card.empty", null, h("h2", null, "Can't reach the server"), h("p", null, errMsg(err))));
}
