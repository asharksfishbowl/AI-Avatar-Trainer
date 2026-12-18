// @ts-check
/** Training studio: curriculum, scenarios, evals. */

/**
 * @param {{
 *   api: (path: string, options?: any) => Promise<any>,
 *   getPersonas: () => { id: string, display_name: string }[],
 *   getSelectedPersonaId: () => string,
 *   onPersonaSynced?: (id: string) => void,
 *   onShowTrainee?: () => void,
 * }} deps
 */
export function initTraining(deps) {
  const els = {
    tabStudio: /** @type {HTMLButtonElement} */ (document.querySelector("#tab-studio")),
    tabTrain: /** @type {HTMLButtonElement} */ (document.querySelector("#tab-train")),
    tabTrainee: /** @type {HTMLButtonElement} */ (document.querySelector("#tab-trainee")),
    viewStudio: /** @type {HTMLElement} */ (document.querySelector("#view-studio")),
    viewTrain: /** @type {HTMLElement} */ (document.querySelector("#view-train")),
    viewTrainee: /** @type {HTMLElement} */ (document.querySelector("#view-trainee")),
    trainPersona: /** @type {HTMLSelectElement} */ (document.querySelector("#train-persona")),
    factsInput: /** @type {HTMLTextAreaElement} */ (document.querySelector("#facts-input")),
    styleInput: /** @type {HTMLTextAreaElement} */ (document.querySelector("#style-input")),
    scenariosJson: /** @type {HTMLTextAreaElement} */ (document.querySelector("#scenarios-json")),
    lessonsJson: /** @type {HTMLTextAreaElement} */ (document.querySelector("#lessons-json")),
    scenarioSelect: /** @type {HTMLSelectElement} */ (document.querySelector("#scenario-select")),
    scenarioTitle: /** @type {HTMLElement} */ (document.querySelector("#scenario-title")),
    scenarioNotes: /** @type {HTMLElement} */ (document.querySelector("#scenario-notes")),
    scenarioLines: /** @type {HTMLElement} */ (document.querySelector("#scenario-lines")),
    scenarioMention: /** @type {HTMLElement} */ (document.querySelector("#scenario-mention")),
    scenarioAvoid: /** @type {HTMLElement} */ (document.querySelector("#scenario-avoid")),
    assistantReply: /** @type {HTMLTextAreaElement} */ (document.querySelector("#assistant-reply")),
    curriculumMeta: /** @type {HTMLElement} */ (document.querySelector("#curriculum-meta")),
    trainStatus: /** @type {HTMLElement} */ (document.querySelector("#train-status")),
    evalResult: /** @type {HTMLElement} */ (document.querySelector("#eval-result")),
    evalSummary: /** @type {HTMLElement} */ (document.querySelector("#eval-summary")),
    evalChecks: /** @type {HTMLElement} */ (document.querySelector("#eval-checks")),
    promptPreview: /** @type {HTMLElement} */ (document.querySelector("#prompt-preview")),
    promptPreviewBody: /** @type {HTMLElement} */ (document.querySelector("#prompt-preview-body")),
    btnSaveCurriculum: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-save-curriculum")),
    btnPreviewPrompt: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-preview-prompt")),
    btnRunEval: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-run-eval")),
    btnFillPass: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-fill-pass")),
    btnApplyScenarios: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-apply-scenarios")),
  };

  /** @type {any} */
  let curriculum = null;

  function setTrainStatus(message, tone = "") {
    els.trainStatus.textContent = message;
    if (tone) els.trainStatus.dataset.tone = tone;
    else delete els.trainStatus.dataset.tone;
  }

  function showView(/** @type {"studio" | "train" | "trainee"} */ name) {
    els.viewStudio.hidden = name !== "studio";
    els.viewTrain.hidden = name !== "train";
    if (els.viewTrainee) els.viewTrainee.hidden = name !== "trainee";
    els.tabStudio.classList.toggle("is-active", name === "studio");
    els.tabTrain.classList.toggle("is-active", name === "train");
    els.tabTrainee?.classList.toggle("is-active", name === "trainee");
    if (name === "train") {
      syncPersonaOptions();
      const id = deps.getSelectedPersonaId() || els.trainPersona.value;
      if (id) {
        els.trainPersona.value = id;
        void loadCurriculum(id);
      }
    }
    if (name === "trainee") {
      deps.onShowTrainee?.();
    }
  }

  function syncPersonaOptions() {
    const current = els.trainPersona.value;
    els.trainPersona.innerHTML = "";
    for (const p of deps.getPersonas()) {
      const opt = document.createElement("option");
      opt.value = p.id;
      opt.textContent = p.display_name || p.id;
      els.trainPersona.appendChild(opt);
    }
    if (current && [...els.trainPersona.options].some((o) => o.value === current)) {
      els.trainPersona.value = current;
    }
  }

  function linesToText(lines) {
    return (lines || []).join("\n");
  }

  function textToLines(text) {
    return String(text || "")
      .split("\n")
      .map((l) => l.trim())
      .filter(Boolean);
  }

  function fillCurriculumForm(c) {
    curriculum = c;
    els.factsInput.value = linesToText(c.facts);
    els.styleInput.value = linesToText(c.style_rules);
    els.scenariosJson.value = JSON.stringify(c.scenarios || [], null, 2);
    if (els.lessonsJson) {
      els.lessonsJson.value = JSON.stringify(c.lessons || [], null, 2);
    }
    els.curriculumMeta.textContent = `Version ${c.version} · updated ${formatTime(c.updated_at)}`;
    renderScenarioSelect();
  }

  function formatTime(iso) {
    if (!iso) return "—";
    try {
      return new Date(iso).toLocaleString();
    } catch {
      return String(iso);
    }
  }

  function renderScenarioSelect() {
    const scenarios = curriculum?.scenarios || [];
    els.scenarioSelect.innerHTML = "";
    for (const s of scenarios) {
      const opt = document.createElement("option");
      opt.value = s.id;
      opt.textContent = s.title || s.id;
      els.scenarioSelect.appendChild(opt);
    }
    if (scenarios.length) showScenario(scenarios[0].id);
    else clearScenario();
  }

  function clearScenario() {
    els.scenarioTitle.textContent = "No scenarios";
    els.scenarioNotes.textContent = "Add scenarios in the JSON editor below.";
    els.scenarioLines.innerHTML = "";
    els.scenarioMention.textContent = "—";
    els.scenarioAvoid.textContent = "—";
  }

  function showScenario(id) {
    const s = (curriculum?.scenarios || []).find((x) => x.id === id);
    if (!s) {
      clearScenario();
      return;
    }
    els.scenarioSelect.value = id;
    els.scenarioTitle.textContent = s.title || s.id;
    els.scenarioNotes.textContent = s.notes || "Score a rehearsal reply against the rules below.";
    els.scenarioLines.innerHTML = "";
    for (const line of s.user_lines || []) {
      const li = document.createElement("li");
      li.textContent = line;
      els.scenarioLines.appendChild(li);
    }
    els.scenarioMention.textContent = (s.must_mention || []).join(" · ") || "—";
    els.scenarioAvoid.textContent = (s.must_avoid || []).join(" · ") || "—";
  }

  async function loadCurriculum(personaId) {
    setTrainStatus("Loading curriculum…");
    try {
      const c = await deps.api(`/v1/personas/${encodeURIComponent(personaId)}/curriculum`);
      fillCurriculumForm(c);
      setTrainStatus(`Loaded curriculum v${c.version}.`, "ok");
    } catch (err) {
      setTrainStatus(err instanceof Error ? err.message : String(err), "error");
    }
  }

  function readCurriculumFromForm() {
    let scenarios = curriculum?.scenarios || [];
    let lessons = curriculum?.lessons || [];
    try {
      scenarios = JSON.parse(els.scenariosJson.value || "[]");
      if (!Array.isArray(scenarios)) throw new Error("scenarios must be an array");
    } catch (err) {
      throw new Error(`Scenarios JSON: ${err instanceof Error ? err.message : String(err)}`);
    }
    try {
      lessons = JSON.parse(els.lessonsJson?.value || "[]");
      if (!Array.isArray(lessons)) throw new Error("lessons must be an array");
    } catch (err) {
      throw new Error(`Lessons JSON: ${err instanceof Error ? err.message : String(err)}`);
    }
    return {
      persona_id: els.trainPersona.value,
      facts: textToLines(els.factsInput.value),
      style_rules: textToLines(els.styleInput.value),
      scenarios,
      lessons,
    };
  }

  async function saveCurriculum() {
    const body = readCurriculumFromForm();
    const saved = await deps.api(`/v1/personas/${encodeURIComponent(body.persona_id)}/curriculum`, {
      method: "PUT",
      body: JSON.stringify(body),
    });
    fillCurriculumForm(saved);
    setTrainStatus(`Saved curriculum v${saved.version}. Sessions will use the new prompt fold-in.`, "ok");
  }

  async function previewPrompt() {
    // Save first so preview matches what sessions will get.
    await saveCurriculum().catch(() => {});
    const id = els.trainPersona.value;
    const data = await deps.api(`/v1/personas/${encodeURIComponent(id)}/prompt-preview`);
    els.promptPreview.hidden = false;
    els.promptPreviewBody.textContent = data.rendered_prompt || "";
    setTrainStatus("Prompt preview updated.", "ok");
  }

  async function runEval() {
    const id = els.trainPersona.value;
    const scenarioId = els.scenarioSelect.value;
    if (!scenarioId) {
      setTrainStatus("Add a scenario first.", "error");
      return;
    }
    const result = await deps.api("/v1/evals", {
      method: "POST",
      body: JSON.stringify({
        persona_id: id,
        scenario_id: scenarioId,
        assistant_reply: els.assistantReply.value,
      }),
    });
    els.evalResult.hidden = false;
    els.evalResult.dataset.passed = String(!!result.passed);
    els.evalSummary.textContent = result.summary;
    els.evalChecks.innerHTML = "";
    for (const check of result.checks || []) {
      const li = document.createElement("li");
      li.textContent = `${check.passed ? "✓" : "✗"} [${check.kind}] “${check.term}” — ${check.detail}`;
      els.evalChecks.appendChild(li);
    }
    setTrainStatus(result.passed ? "Eval passed." : "Eval needs work.", result.passed ? "ok" : "error");
  }

  function fillSamplePass() {
    const s = (curriculum?.scenarios || []).find((x) => x.id === els.scenarioSelect.value);
    if (!s) return;
    const mentions = (s.must_mention || []).join(", ");
    els.assistantReply.value =
      `Got it — this week was uneven. Next, protect sleep and hit protein on day one. ` +
      `(covers: ${mentions || "the brief"})`;
  }

  function applyScenariosJSON() {
    try {
      const scenarios = JSON.parse(els.scenariosJson.value || "[]");
      if (!Array.isArray(scenarios)) throw new Error("must be an array");
      if (!curriculum) curriculum = { scenarios: [] };
      curriculum.scenarios = scenarios;
      renderScenarioSelect();
      setTrainStatus("Scenarios applied in the editor. Click Save curriculum to persist.", "ok");
    } catch (err) {
      setTrainStatus(err instanceof Error ? err.message : String(err), "error");
    }
  }

  els.tabStudio.addEventListener("click", () => showView("studio"));
  els.tabTrain.addEventListener("click", () => showView("train"));
  els.tabTrainee?.addEventListener("click", () => showView("trainee"));
  els.trainPersona.addEventListener("change", () => {
    deps.onPersonaSynced?.(els.trainPersona.value);
    void loadCurriculum(els.trainPersona.value);
  });
  els.scenarioSelect.addEventListener("change", () => showScenario(els.scenarioSelect.value));
  els.btnSaveCurriculum.addEventListener("click", () => {
    void saveCurriculum().catch((err) =>
      setTrainStatus(err instanceof Error ? err.message : String(err), "error"),
    );
  });
  els.btnPreviewPrompt.addEventListener("click", () => {
    void previewPrompt().catch((err) =>
      setTrainStatus(err instanceof Error ? err.message : String(err), "error"),
    );
  });
  els.btnRunEval.addEventListener("click", () => {
    void runEval().catch((err) =>
      setTrainStatus(err instanceof Error ? err.message : String(err), "error"),
    );
  });
  els.btnFillPass.addEventListener("click", fillSamplePass);
  els.btnApplyScenarios.addEventListener("click", applyScenariosJSON);

  // Deep-link: /?view=train|trainee
  const view = new URLSearchParams(location.search).get("view");
  if (view === "train" || view === "trainee") showView(view);

  return {
    syncPersonaOptions,
    showView,
    reloadCurrent: () => {
      if (els.trainPersona.value) return loadCurriculum(els.trainPersona.value);
    },
  };
}
