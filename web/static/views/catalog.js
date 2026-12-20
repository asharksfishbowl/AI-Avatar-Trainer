// @ts-check
/** Learner catalog and course overview / enrollment. */
import { api, errMsg, fmtDate, h, initials, KIND_LABEL, mount, toast, visibleChapters } from "../lib/dom.js";
import { app } from "../lib/state.js";

export function savedLearner() {
  try {
    return JSON.parse(localStorage.getItem("learner") || "null");
  } catch {
    return null;
  }
}

export function idLabel() {
  const ind = app.org?.industry;
  if (ind === "law_enforcement") return "Badge number";
  if (ind === "legal") return "Bar or employee number";
  return "Employee ID";
}

/** @param {HTMLElement} view */
export async function renderCatalog(view) {
  const org = app.org;
  const learner = savedLearner();
  const [{ courses }, mine] = await Promise.all([
    api(`/v1/orgs/${org.id}/courses`),
    learner?.email
      ? api(`/v1/orgs/${org.id}/enrollments?email=${encodeURIComponent(learner.email)}`).catch(() => ({ enrollments: [] }))
      : Promise.resolve({ enrollments: [] }),
  ]);

  const active = (mine.enrollments || []).filter((/** @type {any} */ e) => e.status === "in_progress");
  const done = (mine.enrollments || []).filter((/** @type {any} */ e) => e.status === "completed");

  mount(
    view,
    h(
      "div.page-head",
      null,
      h(
        "div",
        null,
        h("h1", null, org.branding?.product_name || org.name),
        h("p.muted", null, "Self-paced training with an AI instructor. Learn, check your understanding, then practice."),
      ),
      learner
        ? h(
            "div.row",
            null,
            h("span.muted.small", null, `Signed in as ${learner.name}`),
            h("button.btn.sm.ghost", { onclick: () => (localStorage.removeItem("learner"), app.go(location.hash)) }, "Not you?"),
          )
        : null,
    ),
    active.length
      ? h(
          "section.stack",
          { style: { marginBottom: "28px" } },
          h("h2", null, "Continue learning"),
          h("div.grid.cards", null, active.map(enrollmentCard)),
        )
      : null,
    h("h2", null, "Courses"),
    courses.length
      ? h("div.grid.cards", null, courses.map(courseCard))
      : h(
          "div.card.empty",
          null,
          h("h3", null, "No published courses yet"),
          h("p", null, "Create one from a template in the course builder."),
          h("a.btn.primary", { href: `#/o/${org.id}/admin` }, "Open course builder"),
        ),
    done.length
      ? h(
          "section.stack",
          { style: { marginTop: "28px" } },
          h("h2", null, "Completed"),
          h(
            "div.card.flat",
            null,
            h(
              "table",
              null,
              h("tr", null, h("th", null, "Course"), h("th", null, "Completed"), h("th", null, "Score"), h("th", null, "")),
              done.map((/** @type {any} */ e) =>
                h(
                  "tr",
                  null,
                  h("td", null, e.course_title),
                  h("td", null, fmtDate(e.completed_at)),
                  h("td", null, `${e.score}%`),
                  h("td", null, h("a", { href: `#/learn/${e.id}/certificate` }, "Certificate")),
                ),
              ),
            ),
          ),
        )
      : null,
  );
}

/** @param {any} c */
function courseCard(c) {
  return h(
    "a.card.course-card",
    { href: `#/o/${c.org_id}/c/${c.id}` },
    h("div.cover", null, c.category || "Training"),
    h("h3", null, c.title),
    c.subtitle ? h("p.muted.small", null, c.subtitle) : null,
    h(
      "div.meta",
      null,
      c.estimated_minutes ? h("span", null, `⏱ ${c.estimated_minutes} min`) : null,
      h("span", null, `${(c.chapters || []).length} chapters`),
      c.credit_hours ? h("span", null, `🎓 ${c.credit_hours} ${c.credit_type || "credit"} hrs`) : null,
    ),
  );
}

/** @param {any} e */
function enrollmentCard(e) {
  const total = Object.keys(e.progress || {}).length || 1;
  const done = Object.values(e.progress || {}).filter((/** @type {any} */ p) => p.status === "completed" || p.status === "passed").length;
  const pct = Math.round((done / total) * 100);
  return h(
    "a.card.course-card",
    { href: `#/learn/${e.id}` },
    h("h3", null, e.course_title),
    h("div.progress", null, h("div", { style: { width: `${pct}%` } })),
    h("div.row.between", null, h("span.muted.small", null, `${done} of ${total} chapters`), h("span.btn.sm.primary", null, "Resume")),
  );
}

/** @param {HTMLElement} view @param {string} courseId */
export async function renderCourse(view, courseId) {
  const course = await api(`/v1/courses/${encodeURIComponent(courseId)}`);
  const learner = savedLearner() || {};
  const tracks = course.tracks || [];
  let track = tracks[0]?.id || "";
  const preview = course.status !== "published";

  const chapterList = h("ol.stack", { style: { paddingLeft: "20px" } });
  const drawChapters = () =>
    mount(
      chapterList,
      visibleChapters(course, track).map((/** @type {any} */ ch) =>
        h("li", null, h("strong", null, ch.title), " ", h("span.pill", null, KIND_LABEL[ch.kind] || ch.kind)),
      ),
    );
  drawChapters();

  const name = h("input", { value: learner.name || "", autocomplete: "name", required: true });
  const email = h("input", { type: "email", value: learner.email || "", autocomplete: "email", required: true });
  const empId = h("input", { value: learner.employee_id || "" });
  const submit = h("button.btn.primary.big", { type: "submit" }, preview ? "Preview course" : "Start course");

  const trackPicker = tracks.length
    ? h(
        "fieldset",
        { style: { border: "none", padding: 0, margin: 0 } },
        h("legend", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "6px" } }, "Your workplace"),
        h(
          "div.stack",
          null,
          tracks.map((/** @type {any} */ t, /** @type {number} */ i) =>
            h(
              "label.card.flat",
              { style: { display: "flex", gap: "10px", padding: "12px", cursor: "pointer" } },
              h("input", {
                type: "radio",
                name: "track",
                value: t.id,
                checked: i === 0,
                onchange: () => {
                  track = t.id;
                  drawChapters();
                },
              }),
              h("div", null, h("strong", null, t.label), t.description ? h("div.muted.small", null, t.description) : null),
            ),
          ),
        ),
      )
    : null;

  const form = h(
    "form.card.stack",
    {
      onsubmit: async (/** @type {Event} */ e) => {
        e.preventDefault();
        submit.disabled = true;
        const who = {
          name: /** @type {HTMLInputElement} */ (name).value.trim(),
          email: /** @type {HTMLInputElement} */ (email).value.trim(),
          employee_id: /** @type {HTMLInputElement} */ (empId).value.trim(),
        };
        try {
          const enr = await api(`/v1/courses/${course.id}/enroll`, {
            method: "POST",
            body: { learner: who, track, preview },
          });
          localStorage.setItem("learner", JSON.stringify(who));
          app.go(`#/learn/${enr.id}`);
        } catch (err) {
          toast(errMsg(err), "bad");
          submit.disabled = false;
        }
      },
    },
    h("h3", null, preview ? "Preview this draft" : "Start this course"),
    preview ? h("div.notice.warn", null, "This course is a draft. Learners can't see it until it's published.") : null,
    h("label.field", null, h("span", null, "Full name"), name),
    h("label.field", null, h("span", null, "Work email"), email),
    h("label.field", null, h("span", null, `${idLabel()} (optional)`), empId),
    trackPicker,
    submit,
    h("p.muted.small", null, "Your progress is saved automatically. Use the same email to pick up where you left off."),
  );

  const ins = course.instructor || {};
  mount(
    view,
    h("a.btn.ghost.sm", { href: `#/o/${course.org_id}` }, "← All courses"),
    h(
      "div.grid.two",
      { style: { marginTop: "14px", gridTemplateColumns: "1.4fr 1fr", alignItems: "start" } },
      h(
        "div.stack",
        null,
        h("div", null, h("span.pill.accent", null, course.category || "Training"), " ", preview ? h("span.pill.warn", null, "Draft") : null),
        h("h1", null, course.title),
        course.subtitle ? h("p.muted", { style: { fontSize: "1.05rem" } }, course.subtitle) : null,
        h(
          "div.meta",
          null,
          course.estimated_minutes ? h("span", null, `⏱ About ${course.estimated_minutes} minutes`) : null,
          course.credit_hours ? h("span", null, `🎓 ${course.credit_hours} ${course.credit_type || "credit"} hours`) : null,
          h("span", null, `✔ Pass mark ${course.passing_score || 70}%`),
        ),
        course.description ? h("p", null, course.description) : null,
        h(
          "div.card.flat.row",
          null,
          h("div.brand-mark", { style: { width: "52px", height: "52px", borderRadius: "50%", fontSize: "1.2rem" } }, initials(ins.name)),
          h("div", null, h("strong", null, ins.name || "Instructor"), h("div.muted.small", null, ins.title || "")),
        ),
        h("h3", null, "What you'll do"),
        chapterList,
        h(
          "div.notice",
          null,
          "Lessons are narrated by your instructor. You can ask questions at any time, and practice sessions are scored with specific feedback. ",
          app.config.avatar?.nuance ? "A live video avatar is available for role-plays." : "",
        ),
      ),
      form,
    ),
  );
}
