// @ts-check
/** Completion reports, CSV export, and per-learner audit trail. */
import { api, fmtDate, h, modal, mount } from "../lib/dom.js";
import { app } from "../lib/state.js";

/** @param {HTMLElement} view */
export async function renderReports(view) {
  const org = app.org;
  const rep = await api(`/v1/orgs/${org.id}/report`);
  const rows = rep.enrollments || [];
  let filter = "";
  let courseFilter = "";

  const tbody = h("tbody");
  const draw = () => {
    const q = filter.toLowerCase();
    const list = rows.filter(
      (/** @type {any} */ r) =>
        (!courseFilter || r.course_id === courseFilter) &&
        (!q || `${r.learner_name} ${r.learner_email} ${r.employee_id || ""}`.toLowerCase().includes(q)),
    );
    mount(
      tbody,
      list.length
        ? list.map((/** @type {any} */ r) =>
            h(
              "tr.clickable",
              { onclick: () => showEnrollment(r.enrollment_id) },
              h("td", null, h("strong", null, r.learner_name), h("div.muted.small", null, r.learner_email)),
              h("td", null, r.course_title, h("div.muted.small", null, `v${r.course_version}${r.track ? ` · ${r.track.replace(/_/g, " ")}` : ""}`)),
              h(
                "td",
                null,
                h("span.pill", { class: r.status === "completed" ? "ok" : "accent" }, r.status === "completed" ? "Completed" : `${r.progress_pct}%`),
              ),
              h("td", null, r.status === "completed" ? `${r.score}%` : "—"),
              h("td", null, fmtDate(r.started_at)),
              h("td", null, fmtDate(r.completed_at), r.certificate_id ? h("div.muted.small", null, r.certificate_id) : null),
            ),
          )
        : h("tr", null, h("td", { colspan: 6 }, h("div.empty", null, rows.length ? "No matches." : "No learners yet. Invite people from the People page."))),
    );
  };
  draw();

  const t = rep.totals || {};
  const rate = t.enrollments ? Math.round(((t.completed || 0) / t.enrollments) * 100) : 0;
  mount(
    view,
    h(
      "div.page-head",
      null,
      h("div", null, h("h1", null, "Reports"), h("p.muted", null, "Who started, who finished, scores and certificates.")),
      h("a.btn.primary", { href: `/v1/orgs/${org.id}/report.csv`, download: `${org.id}-completions.csv` }, "⬇ Export CSV"),
    ),
    h(
      "div.grid.stats",
      { style: { marginBottom: "22px" } },
      stat(t.courses || 0, "Courses"),
      stat(t.enrollments || 0, "Learners enrolled"),
      stat(t.completed || 0, "Completions"),
      stat(`${rate}%`, "Completion rate"),
    ),
    h(
      "div.card.flat",
      { style: { marginBottom: "22px" } },
      h("h2", null, "By course"),
      h(
        "div.table-scroll",
        null,
        h(
          "table",
          null,
          h("tr", null, h("th", null, "Course"), h("th", null, "Status"), h("th", null, "Enrolled"), h("th", null, "Completed"), h("th", null, "Avg. score"), h("th", null, "Credit")),
          (rep.courses || []).map((/** @type {any} */ c) =>
            h(
              "tr",
              null,
              h("td", null, c.title),
              h("td", null, h("span.pill", { class: c.status === "published" ? "ok" : "warn" }, c.status)),
              h("td", null, String(c.enrolled)),
              h("td", null, String(c.completed)),
              h("td", null, c.completed ? `${c.average_score}%` : "—"),
              h("td", null, c.credit_hours ? `${c.credit_hours} ${c.credit_type || ""}` : "—"),
            ),
          ),
        ),
      ),
    ),
    h(
      "div.card.flat",
      null,
      h(
        "div.row.between",
        { style: { marginBottom: "12px" } },
        h("h2", { style: { margin: 0 } }, "Learners"),
        h(
          "div.row",
          null,
          h(
            "select",
            { class: "grow-field", onchange: (/** @type {any} */ e) => ((courseFilter = e.target.value), draw()) },
            h("option", { value: "" }, "All courses"),
            (rep.courses || []).map((/** @type {any} */ c) => h("option", { value: c.course_id }, c.title)),
          ),
          h("input", { placeholder: "Search name, email or ID", class: "grow-field", oninput: (/** @type {any} */ e) => ((filter = e.target.value), draw()) }),
        ),
      ),
      h(
        "div.table-scroll",
        null,
        h(
          "table",
          null,
          h("thead", null, h("tr", null, h("th", null, "Learner"), h("th", null, "Course"), h("th", null, "Progress"), h("th", null, "Score"), h("th", null, "Started"), h("th", null, "Completed"))),
          tbody,
        ),
      ),
    ),
  );
}

/** @param {any} n @param {string} label */
function stat(n, label) {
  return h("div.card.stat", null, h("div.num", null, String(n)), h("div.lbl", null, label));
}

/** @param {string} id */
async function showEnrollment(id) {
  const { enrollment: e, course: c } = await api(`/v1/enrollments/${encodeURIComponent(id)}`);
  const title = (/** @type {string} */ chId) => c.chapters.find((/** @type {any} */ x) => x.id === chId)?.title || chId;
  const attempts = Object.entries(e.progress || {}).flatMap(([chId, p]) =>
    (/** @type {any} */ (p).attempts || []).map((/** @type {any} */ a) => ({ chId, ...a })),
  );
  attempts.sort((a, b) => a.at.localeCompare(b.at));
  const close = modal(
    h(
      "div.row.between",
      null,
      h("div", null, h("h2", null, e.learner.name), h("div.muted.small", null, `${e.learner.email}${e.learner.employee_id ? ` · ID ${e.learner.employee_id}` : ""}`)),
      h("button.btn.ghost.sm", { onclick: () => close() }, "✕"),
    ),
    h("p", null, h("strong", null, e.course_title), ` · v${e.course_version} · `, e.status === "completed" ? `completed ${fmtDate(e.completed_at)} with ${e.score}%` : "in progress"),
    e.certificate_id ? h("p", null, h("a", { href: `#/learn/${e.id}/certificate`, onclick: () => close() }, `Certificate ${e.certificate_id}`)) : null,
    h("h3", null, "Graded attempts"),
    attempts.length
      ? h(
          "div.stack",
          null,
          attempts.map((a) =>
            h(
              "details.card.flat",
              null,
              h(
                "summary",
                { style: { cursor: "pointer" } },
                h("strong", null, title(a.chId)),
                " · ",
                h("span.pill", { class: a.passed ? "ok" : "warn" }, `${a.score}%`),
                ` · ${a.mode || "text"} · ${new Date(a.at).toLocaleString()}`,
              ),
              h("p", { style: { marginTop: "10px" } }, a.feedback),
              a.answer ? h("p.small", null, h("strong", null, "Answer: "), a.answer) : null,
              a.transcript?.length
                ? h(
                    "div.small",
                    null,
                    a.transcript.map((/** @type {any} */ t) => h("div", null, h("strong", null, t.role === "learner" ? "Learner: " : "AI: "), t.text)),
                  )
                : null,
              h("div.muted.small", null, `Graded by ${a.grader}`),
            ),
          ),
        )
      : h("p.muted", null, "No graded attempts yet."),
    h("h3", { style: { marginTop: "16px" } }, "Audit trail"),
    h(
      "div.table-scroll",
      null,
      h(
        "table",
        null,
        (e.events || []).map((/** @type {any} */ ev) =>
          h(
            "tr",
            null,
            h("td.small", { style: { whiteSpace: "nowrap" } }, new Date(ev.at).toLocaleString()),
            h("td.small", null, ev.type.replace(/_/g, " ")),
            h("td.small", null, ev.chapter_id ? `${title(ev.chapter_id)} ` : "", ev.detail || ""),
          ),
        ),
      ),
    ),
  );
}