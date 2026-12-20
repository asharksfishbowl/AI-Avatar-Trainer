// @ts-check
/** Printable certificate of completion. */
import { api, fmtDate, h, mount } from "../lib/dom.js";

/** @param {HTMLElement} view @param {{ enrollment: any }} data */
export async function renderCertificate(view, data) {
  const res = await api(`/v1/enrollments/${encodeURIComponent(data.enrollment.id)}/certificate`).catch((err) => ({ error: err }));
  if (res.error) {
    mount(
      view,
      h(
        "div.card.empty",
        null,
        h("h2", null, "Not finished yet"),
        h("p", null, "Complete every chapter to earn your certificate."),
        h("a.btn.primary", { href: `#/learn/${data.enrollment.id}` }, "Back to the course"),
      ),
    );
    return;
  }
  const { enrollment: e, course: c, org } = res;
  const b = org?.branding || {};
  mount(
    view,
    h(
      "div.row.between.no-print",
      { style: { marginBottom: "18px" } },
      h("a.btn.ghost.sm", { href: `#/learn/${e.id}` }, "← Back to course"),
      h("button.btn.primary", { onclick: () => window.print() }, "🖨 Print or save as PDF"),
    ),
    h(
      "div.certificate",
      null,
      b.logo_url ? h("img", { src: b.logo_url, alt: "" }) : null,
      h("div.org", null, b.product_name || org?.name || ""),
      h("h1", null, "Certificate of Completion"),
      h("div", { style: { color: "#475569" } }, "This certifies that"),
      h("div.who", null, e.learner.name),
      h("div", { style: { color: "#475569" } }, "has successfully completed"),
      h("h2", { style: { margin: "10px 0 4px", fontSize: "1.5rem" } }, c.title),
      h(
        "div",
        { style: { color: "#475569" } },
        `with a final score of ${e.score}%`,
        c.credit_hours ? ` · ${c.credit_hours} ${c.credit_type || "credit"} hour${c.credit_hours === 1 ? "" : "s"}` : "",
      ),
      e.learner.employee_id ? h("div.small", { style: { color: "#64748b", marginTop: "6px" } }, `ID: ${e.learner.employee_id}`) : null,
      h(
        "div.sig",
        null,
        h("div", null, h("strong", { style: { color: "#0f172a" } }, fmtDate(e.completed_at)), h("br"), "Date completed"),
        h("div", null, h("strong", { style: { color: "#0f172a" } }, b.certificate_signer || "Training Director"), h("br"), org?.name || ""),
        h("div", null, h("strong", { style: { color: "#0f172a" } }, e.certificate_id), h("br"), `Certificate ID · course v${e.course_version}`),
      ),
    ),
  );
}
