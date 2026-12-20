// @ts-check
/** Admin home: the org's courses, templates, and creating organizations. */
import { api, errMsg, fmtDate, h, mount, toast } from "../lib/dom.js";
import { app } from "../lib/state.js";

/** @param {HTMLElement} view */
export async function renderAdmin(view) {
  const org = app.org;
  const [{ courses }, { templates }] = await Promise.all([api(`/v1/orgs/${org.id}/courses?all=1`), api("/v1/templates")]);

  /** @param {string} templateId */
  async function create(templateId) {
    try {
      const c = await api(`/v1/orgs/${org.id}/courses`, { method: "POST", body: { template_id: templateId } });
      toast("Course created as a draft");
      app.go(`#/o/${org.id}/admin/c/${c.id}`);
    } catch (err) {
      toast(errMsg(err), "bad");
    }
  }

  mount(
    view,
    h(
      "div.page-head",
      null,
      h("div", null, h("h1", null, "Course builder"), h("p.muted", null, `Create and edit ${org.name}'s training courses.`)),
    ),
    noAuthNotice(),
    h(
      "div.card.flat",
      { style: { marginBottom: "24px" } },
      courses.length
        ? h(
            "table",
            null,
            h("tr", null, h("th", null, "Course"), h("th", null, "Status"), h("th", null, "Chapters"), h("th", null, "Version"), h("th", null, "Updated"), h("th", null, "")),
            courses.map((/** @type {any} */ c) =>
              h(
                "tr.clickable",
                { onclick: () => app.go(`#/o/${org.id}/admin/c/${c.id}`) },
                h("td", null, h("strong", null, c.title), c.subtitle ? h("div.muted.small", null, c.subtitle) : null),
                h("td", null, h("span.pill", { class: c.status === "published" ? "ok" : "warn" }, c.status === "published" ? "Published" : "Draft")),
                h("td", null, String(c.chapters.length)),
                h("td", null, `v${c.version}`),
                h("td", null, fmtDate(c.updated_at)),
                h("td", null, h("span.btn.sm", null, "Edit")),
              ),
            ),
          )
        : h("div.empty", null, "No courses yet. Start from a template below."),
    ),
    h("h2", null, "Start a new course"),
    h(
      "div.grid.cards",
      null,
      templates.map((/** @type {any} */ t) =>
        h(
          "div.card.stack",
          null,
          h("h3", null, t.title),
          h("p.muted.small", null, t.summary),
          h("div.meta", null, t.audiences),
          h("button.btn.primary", { onclick: () => create(t.id) }, t.id === "blank" ? "Start blank" : "Use this template"),
        ),
      ),
    ),
  );
}

export function noAuthNotice() {
  return h(
    "div.notice.warn",
    { style: { marginBottom: "18px" } },
    "Admin pages are not password-protected yet. Keep this server on a private network until sign-in is added.",
  );
}

/** @param {HTMLElement} view @param {boolean} first */
export function renderNewOrg(view, first) {
  const o = { name: "", industry: "corporate", branding: { product_name: "", theme: app.config.ui.theme || "blue" } };
  const name = /** @type {HTMLInputElement} */ (h("input", { placeholder: "e.g. Riverside Police Department", required: true }));
  const product = /** @type {HTMLInputElement} */ (h("input", { placeholder: "e.g. Riverside PD Academy" }));
  const industry = /** @type {HTMLSelectElement} */ (
    h(
      "select",
      null,
      [
        ["law_enforcement", "Law enforcement"],
        ["legal", "Law firm / legal"],
        ["corporate", "Corporate / HR"],
        ["healthcare", "Healthcare"],
        ["other", "Other"],
      ].map(([v, l]) => h("option", { value: v, selected: v === "corporate" }, l)),
    )
  );
  const withCourse = /** @type {HTMLInputElement} */ (h("input", { type: "checkbox", checked: true }));
  mount(
    view,
    h(
      "form.card.stack",
      {
        style: { maxWidth: "560px", margin: "0 auto" },
        onsubmit: async (/** @type {Event} */ e) => {
          e.preventDefault();
          o.name = name.value.trim();
          o.industry = industry.value;
          o.branding.product_name = product.value.trim() || `${o.name} Academy`;
          try {
            const org = await api("/v1/orgs", { method: "POST", body: o });
            if (withCourse.checked) {
              const c = await api(`/v1/orgs/${org.id}/courses`, { method: "POST", body: { template_id: "de-escalation" } });
              c.status = "published";
              await api(`/v1/courses/${c.id}`, { method: "PUT", body: c });
            }
            await app.refreshOrgs();
            app.setOrg(org);
            toast(`${org.name} is ready`);
            app.go(`#/o/${org.id}/admin/branding`);
          } catch (err) {
            toast(errMsg(err), "bad");
          }
        },
      },
      h("h1", null, first ? "Welcome! Set up your organization" : "New organization"),
      h("p.muted", null, "Each organization gets its own courses, branding, learners and reports."),
      h("label.field", null, h("span", null, "Organization name"), name),
      h("label.field", null, h("span", null, "Academy name shown to learners"), product),
      h("label.field", null, h("span", null, "Industry"), industry),
      h("label.row", null, withCourse, "Include the De-escalation starter course"),
      h("div.row.end", null, first ? null : h("a.btn", { href: "#/" }, "Cancel"), h("button.btn.primary", { type: "submit" }, "Create organization")),
    ),
  );
}
