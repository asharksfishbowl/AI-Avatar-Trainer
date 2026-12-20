// @ts-check
/** Form-based course editor: details, instructor knowledge, audience tracks, chapters and rubrics. */
import { api, bind, errMsg, field, h, KIND_LABEL, modal, mount, toast } from "../lib/dom.js";
import { app } from "../lib/state.js";
import { savedLearner } from "./catalog.js";
import { noAuthNotice } from "./admin.js";

/** @param {HTMLElement} view @param {string} courseId */
export async function renderBuilder(view, courseId) {
  /** @type {any} */
  const c = await api(`/v1/courses/${encodeURIComponent(courseId)}`);
  c.instructor ||= {};
  c.tracks ||= [];
  c.chapters ||= [];
  c.knowledge ||= [];
  const orgId = app.org.id;
  const openIds = new Set();
  let dirty = false;

  const dirtyPill = h("span.pill.warn.hidden", null, "Unsaved changes");
  const markDirty = () => {
    dirty = true;
    dirtyPill.classList.remove("hidden");
  };
  const saveBtn = h("button.btn.primary", { onclick: () => save() }, "Save");
  const statusPill = h("span.pill");
  const drawStatus = () => {
    statusPill.className = `pill ${c.status === "published" ? "ok" : "warn"}`;
    statusPill.textContent = c.status === "published" ? "Published" : "Draft";
  };
  drawStatus();

  async function save(quiet = false) {
    saveBtn.disabled = true;
    try {
      const saved = await api(`/v1/courses/${c.id}`, { method: "PUT", body: c });
      // Copy server-assigned ids into the working copy; inputs stay bound to its objects.
      Object.assign(c, { version: saved.version, status: saved.status, updated_at: saved.updated_at });
      for (const t of c.tracks) t.id = (saved.tracks || []).find((/** @type {any} */ s) => s.label === t.label.trim())?.id || t.id;
      c.chapters.forEach((/** @type {any} */ ch, /** @type {number} */ i) => {
        const s = saved.chapters[i];
        if (!s) return;
        if (openIds.has(ch)) openIds.add(s.id);
        ch.id = s.id;
        ch.tracks = s.tracks || [];
        (ch.rubric || []).forEach((/** @type {any} */ r, /** @type {number} */ j) => (r.id = s.rubric?.[j]?.id || r.id));
      });
      dirty = false;
      dirtyPill.classList.add("hidden");
      drawStatus();
      drawChapters();
      if (!quiet) toast(`Saved · version ${saved.version}`);
      return true;
    } catch (err) {
      toast(errMsg(err), "bad");
      return false;
    } finally {
      saveBtn.disabled = false;
    }
  }

  async function preview() {
    if (dirty && !(await save(true))) return;
    const who = savedLearner() || { name: "Course Preview", email: "preview@example.com" };
    try {
      const enr = await api(`/v1/courses/${c.id}/enroll`, { method: "POST", body: { learner: who, track: c.tracks[0]?.id || "", preview: true } });
      app.go(`#/learn/${enr.id}`);
    } catch (err) {
      toast(errMsg(err), "bad");
    }
  }

  async function togglePublish() {
    c.status = c.status === "published" ? "draft" : "published";
    if (await save(true)) toast(c.status === "published" ? "Published — learners can now take this course" : "Moved back to draft");
    else c.status = c.status === "published" ? "draft" : "published";
    publishBtn.textContent = c.status === "published" ? "Unpublish" : "Publish";
  }
  const publishBtn = h("button.btn", { onclick: () => togglePublish() }, c.status === "published" ? "Unpublish" : "Publish");

  async function duplicate() {
    try {
      const copy = await api(`/v1/courses/${c.id}/duplicate`, { method: "POST" });
      toast("Copied as a new draft");
      app.go(`#/o/${orgId}/admin/c/${copy.id}`);
    } catch (err) {
      toast(errMsg(err), "bad");
    }
  }

  function confirmDelete() {
    const close = modal(
      h("h2", null, "Delete this course?"),
      h("p", null, `“${c.title}” will be removed from the catalog. Existing learner records stay in reports.`),
      h(
        "div.row.end",
        null,
        h("button.btn", { onclick: () => close() }, "Cancel"),
        h(
          "button.btn.primary",
          {
            style: { background: "var(--bad)", borderColor: "var(--bad)" },
            onclick: async () => {
              try {
                await api(`/v1/courses/${c.id}`, { method: "DELETE" });
                close();
                toast("Course deleted");
                app.go(`#/o/${orgId}/admin`);
              } catch (err) {
                toast(errMsg(err), "bad");
              }
            },
          },
          "Delete",
        ),
      ),
    );
  }

  // ---- Details ----
  const details = h(
    "div.card.stack",
    null,
    h("h2", null, "Course details"),
    field("Title", bind(c, "title", { onchange: markDirty })),
    field("Subtitle", bind(c, "subtitle", { onchange: markDirty })),
    field("Description", bind(c, "description", { type: "textarea", rows: 3, onchange: markDirty })),
    h(
      "div.grid",
      { style: { gridTemplateColumns: "repeat(auto-fit, minmax(150px, 1fr))" } },
      field("Category", bind(c, "category", { onchange: markDirty, placeholder: "Communication" })),
      field("Minutes", bind(c, "estimated_minutes", { type: "number", onchange: markDirty })),
      field("Credit hours", bind(c, "credit_hours", { type: "number", onchange: markDirty })),
      field("Credit type", bind(c, "credit_type", { onchange: markDirty, placeholder: "POST, CLE, CPE…" })),
      field("Pass mark %", bind(c, "passing_score", { type: "number", onchange: markDirty })),
    ),
  );

  // ---- Instructor ----
  const instructor = h(
    "div.card.stack",
    null,
    h("h2", null, "AI instructor"),
    h("p.muted.small", null, "The instructor narrates lessons, answers questions and can teach live on video. It only answers from the knowledge below."),
    h(
      "div.grid.two",
      null,
      field("Name", bind(c.instructor, "name", { onchange: markDirty })),
      field("Title", bind(c.instructor, "title", { onchange: markDirty })),
    ),
    field("Speaking style", bind(c.instructor, "style", { onchange: markDirty, placeholder: "Warm, practical, short sentences." })),
    field(
      "Course knowledge",
      bind(c, "knowledge", { type: "lines", rows: 8, onchange: markDirty }),
      "One fact per line. This is the only material the instructor may use to answer learner questions.",
    ),
  );

  // ---- Tracks ----
  const tracksBox = h("div.stack");
  function drawTracks() {
    mount(
      tracksBox,
      c.tracks.map((/** @type {any} */ t, /** @type {number} */ i) =>
        h(
          "div.row",
          { style: { alignItems: "flex-start" } },
          h("div", { style: { flex: "1" } }, bind(t, "label", { placeholder: "e.g. Law enforcement", onchange: markDirty })),
          h("div", { style: { flex: "2" } }, bind(t, "description", { placeholder: "What's different for this audience", onchange: markDirty })),
          h(
            "button.btn.ghost.danger",
            {
              title: "Remove track",
              onclick: () => {
                c.tracks.splice(i, 1);
                markDirty();
                drawTracks();
                drawChapters();
              },
            },
            "✕",
          ),
        ),
      ),
      h(
        "button.btn.sm",
        {
          onclick: () => {
            c.tracks.push({ id: "", label: "", description: "" });
            markDirty();
            drawTracks();
          },
        },
        "+ Add track",
      ),
    );
  }
  drawTracks();
  const tracks = h(
    "div.card.stack",
    null,
    h("h2", null, "Audience tracks"),
    h("p.muted.small", null, "Optional. Tracks let one course serve different workplaces — learners pick one, and chapters can be limited to specific tracks (for example a different role-play for police and for law firms). Save to use new tracks on chapters."),
    tracksBox,
  );

  // ---- Chapters ----
  const chaptersBox = h("div.stack");
  /** @param {string} kind */
  function newChapter(kind) {
    /** @type {any} */
    const ch = { id: "", title: `New ${KIND_LABEL[kind].toLowerCase()}`, kind };
    if (kind === "lesson") Object.assign(ch, { narration: "", key_points: [] });
    if (kind === "checkpoint") Object.assign(ch, { question: "", ideal_answer: "", rubric: [{ id: "", label: "", keywords: [], weight: 1 }] });
    if (kind === "roleplay")
      Object.assign(ch, {
        scenario: "",
        learner_role: "",
        objectives: [],
        character: { name: "", role: "", persona: "", opening: "", lines: [], nuance_persona_id: "mira" },
        rubric: [{ id: "", label: "", keywords: [], weight: 1 }],
      });
    return ch;
  }

  function drawChapters() {
    mount(
      chaptersBox,
      c.chapters.map((/** @type {any} */ ch, /** @type {number} */ i) => chapterEditor(ch, i)),
      h(
        "div.row",
        null,
        h("span.muted.small", null, "Add:"),
        ["lesson", "checkpoint", "roleplay"].map((k) =>
          h(
            "button.btn.sm",
            {
              onclick: () => {
                const ch = newChapter(k);
                c.chapters.push(ch);
                openIds.add(ch);
                markDirty();
                drawChapters();
              },
            },
            `+ ${KIND_LABEL[k]}`,
          ),
        ),
      ),
    );
  }

  /** @param {any} ch @param {number} i */
  function chapterEditor(ch, i) {
    const key = ch.id || ch;
    const titleEl = h("strong", null, ch.title || "Untitled");
    const move = (/** @type {number} */ d) => {
      const j = i + d;
      if (j < 0 || j >= c.chapters.length) return;
      [c.chapters[i], c.chapters[j]] = [c.chapters[j], c.chapters[i]];
      markDirty();
      drawChapters();
    };
    const el = h(
      "details.chapter-editor",
      { open: openIds.has(key), ontoggle: () => (el.open ? openIds.add(key) : openIds.delete(key)) },
      h(
        "summary",
        null,
        h("span.pill.accent", null, `${i + 1}. ${KIND_LABEL[ch.kind]}`),
        titleEl,
        ch.tracks?.length ? h("span.pill", null, ch.tracks.map((/** @type {string} */ t) => c.tracks.find((/** @type {any} */ x) => x.id === t)?.label || t).join(", ")) : null,
        h("span", { style: { flex: "1" } }),
        h("button.btn.ghost.sm", { title: "Move up", onclick: (/** @type {Event} */ e) => (e.preventDefault(), move(-1)) }, "↑"),
        h("button.btn.ghost.sm", { title: "Move down", onclick: (/** @type {Event} */ e) => (e.preventDefault(), move(1)) }, "↓"),
        h(
          "button.btn.ghost.sm.danger",
          {
            title: "Delete chapter",
            onclick: (/** @type {Event} */ e) => {
              e.preventDefault();
              c.chapters.splice(i, 1);
              markDirty();
              drawChapters();
            },
          },
          "✕",
        ),
      ),
      h("div.body", null, chapterFields(ch, () => (titleEl.textContent = ch.title || "Untitled"))),
    );
    return el;
  }

  /** @param {any} ch @param {() => void} onTitle */
  function chapterFields(ch, onTitle) {
    const common = [
      field("Title", bind(ch, "title", { onchange: () => (markDirty(), onTitle()) })),
      c.tracks.some((/** @type {any} */ t) => t.id)
        ? h(
            "div",
            null,
            h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "5px" } }, "Show to"),
            h(
              "div.row",
              null,
              c.tracks
                .filter((/** @type {any} */ t) => t.id)
                .map((/** @type {any} */ t) =>
                  h(
                    "label.row.small",
                    { style: { gap: "6px" } },
                    h("input", {
                      type: "checkbox",
                      checked: !ch.tracks?.length || ch.tracks.includes(t.id),
                      onchange: (/** @type {any} */ e) => {
                        const all = c.tracks.filter((/** @type {any} */ x) => x.id).map((/** @type {any} */ x) => x.id);
                        let sel = ch.tracks?.length ? ch.tracks.slice() : all.slice();
                        sel = e.target.checked ? [...new Set([...sel, t.id])] : sel.filter((/** @type {string} */ x) => x !== t.id);
                        ch.tracks = sel.length === all.length ? [] : sel;
                        markDirty();
                      },
                    }),
                    t.label,
                  ),
                ),
            ),
          )
        : null,
    ];
    if (ch.kind === "lesson")
      return [
        ...common,
        field(
          "Video URL (optional)",
          bind(ch, "video_url", { onchange: markDirty, placeholder: "https://…/chapter-1.mp4" }),
          "A recorded lecture, for example a MetaHuman render. Leave empty to have the AI instructor narrate the script.",
        ),
        field("Narration script", bind(ch, "narration", { type: "textarea", rows: 7, onchange: markDirty }), "What the instructor says. Also used as the transcript and captions."),
        field("Key points", bind(ch, "key_points", { type: "lines", rows: 4, onchange: markDirty }), "One per line — shown on the slide as the instructor speaks."),
      ];
    if (ch.kind === "checkpoint")
      return [
        ...common,
        field("Question", bind(ch, "question", { type: "textarea", rows: 2, onchange: markDirty })),
        field("Model answer", bind(ch, "ideal_answer", { type: "textarea", rows: 3, onchange: markDirty }), "Helps the AI grader. Learners never see it."),
        rubricEditor(ch),
        field("Pass mark % (optional)", bind(ch, "passing_score", { type: "number", onchange: markDirty }), "Leave 0 to use the course pass mark."),
      ];
    ch.character ||= {};
    return [
      ...common,
      field("Scenario", bind(ch, "scenario", { type: "textarea", rows: 4, onchange: markDirty }), "What's going on. Shown to the learner and the AI character."),
      field("Learner's role", bind(ch, "learner_role", { onchange: markDirty, placeholder: "e.g. Responding officer" })),
      field("Learner goals", bind(ch, "objectives", { type: "lines", rows: 3, onchange: markDirty }), "One per line."),
      h("h3", { style: { marginTop: "8px" } }, "AI character"),
      h(
        "div.grid.two",
        null,
        field("Name", bind(ch.character, "name", { onchange: markDirty })),
        field("Role", bind(ch.character, "role", { onchange: markDirty })),
      ),
      field("Personality and motivation", bind(ch.character, "persona", { type: "textarea", rows: 3, onchange: markDirty }), "How they feel, what they want, and what calms them down."),
      field("Opening line", bind(ch.character, "opening", { onchange: markDirty })),
      field(
        "Scripted lines (offline mode)",
        bind(ch.character, "lines", { type: "lines", rows: 5, onchange: markDirty }),
        "Used when no AI model key is configured: from most upset to resolved. The character moves forward when the learner uses good technique.",
      ),
      rubricEditor(ch),
      field("Pass mark % (optional)", bind(ch, "passing_score", { type: "number", onchange: markDirty })),
    ];
  }

  /** @param {any} ch */
  function rubricEditor(ch) {
    ch.rubric ||= [];
    const box = h("div.stack");
    const draw = () =>
      mount(
        box,
        h(
          "div.rubric-row.muted.small",
          null,
          h("span", null, "Criterion"),
          h("span", null, "Guidance for the AI grader"),
          h("span", null, "Keywords (offline grading)"),
          h("span", null, "Weight"),
          h("span", null, "Avoid?"),
          h("span"),
        ),
        ch.rubric.map((/** @type {any} */ r, /** @type {number} */ i) => {
          const kw = /** @type {HTMLInputElement} */ (h("input", { value: (r.keywords || []).join(", "), placeholder: "sounds like, i hear" }));
          kw.addEventListener("input", () => {
            r.keywords = kw.value.split(",").map((s) => s.trim()).filter(Boolean);
            markDirty();
          });
          return h(
            "div.rubric-row",
            null,
            bind(r, "label", { onchange: markDirty, placeholder: "Acknowledges the emotion" }),
            bind(r, "description", { onchange: markDirty }),
            kw,
            bind(r, "weight", { type: "number", onchange: markDirty }),
            h("label.row", { title: "Learner must NOT do this" }, bind(r, "avoid", { type: "checkbox", onchange: markDirty })),
            h("button.btn.ghost.sm.danger", { onclick: () => (ch.rubric.splice(i, 1), markDirty(), draw()) }, "✕"),
          );
        }),
        h("button.btn.sm", { onclick: () => (ch.rubric.push({ id: "", label: "", keywords: [], weight: 1 }), markDirty(), draw()) }, "+ Criterion"),
      );
    draw();
    return h(
      "div",
      null,
      h("div", { style: { fontWeight: 600, fontSize: "0.88rem", marginBottom: "5px" } }, "Scoring rubric"),
      h("p.muted.small", null, "Score = weighted share of criteria met. “Avoid” criteria count as met when the learner doesn't do them."),
      box,
    );
  }

  drawChapters();
  const chaptersCard = h(
    "div.card.stack",
    null,
    h("h2", null, "Chapters"),
    h("p.muted.small", null, "Learners go through chapters in order. Lessons teach, checkpoints test understanding, role-plays practice with an AI character."),
    chaptersBox,
  );

  mount(
    view,
    h("a.btn.ghost.sm", { href: `#/o/${orgId}/admin` }, "← All courses"),
    h(
      "div.page-head",
      { style: { marginTop: "12px" } },
      h("div", null, h("div.row", null, statusPill, h("span.muted.small", null, `v${c.version}`), dirtyPill), h("h1", { style: { marginTop: "6px" } }, c.title)),
      h(
        "div.row",
        null,
        h("button.btn.ghost", { onclick: () => duplicate() }, "Duplicate"),
        h("button.btn.ghost.danger", { onclick: () => confirmDelete() }, "Delete"),
        h("button.btn", { onclick: () => preview() }, "▶ Preview"),
        publishBtn,
        saveBtn,
      ),
    ),
    noAuthNotice(),
    h("div.stack", null, details, instructor, tracks, chaptersCard),
    h("div.row.end", { style: { marginTop: "18px" } }, h("button.btn.primary", { onclick: () => save() }, "Save changes")),
  );

  const beforeUnload = (/** @type {BeforeUnloadEvent} */ e) => {
    if (dirty) e.preventDefault();
  };
  window.addEventListener("beforeunload", beforeUnload);
  return () => window.removeEventListener("beforeunload", beforeUnload);
}
