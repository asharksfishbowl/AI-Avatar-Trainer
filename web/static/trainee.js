// @ts-check
/** Trainee lesson runner: avatar interacts + delivers the lesson. */

/**
 * @param {{
 *   api: (path: string, options?: any) => Promise<any>,
 *   getPersonas: () => { id: string, display_name: string }[],
 *   getProviderInfo: () => { available?: string[], provider?: string } | null,
 *   loadNuanceSDK: () => Promise<(opts: any) => any>,
 * }} deps
 */
export function initTrainee(deps) {
  const els = {
    persona: /** @type {HTMLSelectElement} */ (document.querySelector("#trainee-persona")),
    lesson: /** @type {HTMLSelectElement} */ (document.querySelector("#trainee-lesson")),
    runtimeNuance: /** @type {HTMLButtonElement} */ (document.querySelector("#trainee-runtime-nuance")),
    runtimeNative: /** @type {HTMLButtonElement} */ (document.querySelector("#trainee-runtime-native")),
    btnStart: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-trainee-start")),
    btnHang: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-trainee-hang")),
    btnAdvance: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-trainee-advance")),
    status: /** @type {HTMLElement} */ (document.querySelector("#trainee-status")),
    stage: /** @type {HTMLElement} */ (document.querySelector("#trainee-stage")),
    callPill: /** @type {HTMLElement} */ (document.querySelector("#trainee-call-pill")),
    lessonPill: /** @type {HTMLElement} */ (document.querySelector("#trainee-lesson-pill")),
    video: /** @type {HTMLVideoElement} */ (document.querySelector("#trainee-video")),
    audio: /** @type {HTMLAudioElement} */ (document.querySelector("#trainee-audio")),
    transcript: /** @type {HTMLElement} */ (document.querySelector("#trainee-transcript")),
    progress: /** @type {HTMLElement} */ (document.querySelector("#lesson-progress")),
    progressTitle: /** @type {HTMLElement} */ (document.querySelector("#lesson-progress-title")),
    progressCount: /** @type {HTMLElement} */ (document.querySelector("#lesson-progress-count")),
    lessonSteps: /** @type {HTMLOListElement} */ (document.querySelector("#lesson-steps")),
    coachScript: /** @type {HTMLElement} */ (document.querySelector("#current-coach-script")),
    askTrainee: /** @type {HTMLElement} */ (document.querySelector("#current-ask-trainee")),
    nativeCard: /** @type {HTMLElement} */ (document.querySelector("#trainee-native-card")),
    nativeTicket: /** @type {HTMLElement} */ (document.querySelector("#trainee-native-ticket")),
  };

  /** @type {"nuance" | "native"} */
  let provider = "native";
  /** @type {any} */
  let traineeSession = null;
  /** @type {any} */
  let conversation = null;
  let busy = false;

  function setStatus(message, tone = "") {
    els.status.textContent = message;
    if (tone) els.status.dataset.tone = tone;
    else delete els.status.dataset.tone;
  }

  function setCallState(label, state = "idle") {
    els.callPill.textContent = label;
    els.stage.dataset.state = state;
    if (state === "live") {
      els.stage.classList.add("is-live");
      els.video.classList.add("is-live");
    } else if (state === "idle" || state === "ended") {
      els.stage.classList.remove("is-live");
      els.video.classList.remove("is-live");
    }
  }

  function available(name) {
    return new Set(deps.getProviderInfo()?.available || []).has(name);
  }

  function updateRuntimeUI() {
    const nuanceOk = available("nuance");
    const nativeOk = available("native");
    els.runtimeNuance.disabled = !nuanceOk;
    els.runtimeNative.disabled = !nativeOk;
    if (provider === "nuance" && !nuanceOk && nativeOk) provider = "native";
    if (provider === "native" && !nativeOk && nuanceOk) provider = "nuance";
    els.runtimeNuance.classList.toggle("is-active", provider === "nuance");
    els.runtimeNative.classList.toggle("is-active", provider === "native");
  }

  function syncPersonas() {
    const current = els.persona.value;
    els.persona.innerHTML = "";
    for (const p of deps.getPersonas()) {
      const opt = document.createElement("option");
      opt.value = p.id;
      opt.textContent = p.display_name || p.id;
      els.persona.appendChild(opt);
    }
    if (current && [...els.persona.options].some((o) => o.value === current)) {
      els.persona.value = current;
    }
    void loadLessons();
  }

  async function loadLessons() {
    const personaId = els.persona.value;
    if (!personaId) return;
    const data = await deps.api(`/v1/personas/${encodeURIComponent(personaId)}/lessons`);
    const lessons = data.lessons || [];
    els.lesson.innerHTML = "";
    for (const lesson of lessons) {
      const opt = document.createElement("option");
      opt.value = lesson.id;
      opt.textContent = lesson.title || lesson.id;
      els.lesson.appendChild(opt);
    }
    if (!lessons.length) {
      setStatus("No lessons on this persona yet. Add them in Author.", "error");
    }
  }

  function renderProgress(sess) {
    traineeSession = sess;
    els.progress.hidden = false;
    els.progressTitle.textContent = sess.lesson_title || sess.lesson?.title || "Lesson";
    els.progressCount.textContent = `${Math.min(sess.step_index + 1, sess.step_count)} / ${sess.step_count}`;
    els.lessonPill.textContent =
      sess.status === "completed"
        ? "Completed"
        : `Step ${sess.step_index + 1}/${sess.step_count}`;

    els.lessonSteps.innerHTML = "";
    for (let i = 0; i < (sess.lesson?.steps || []).length; i++) {
      const step = sess.lesson.steps[i];
      const li = document.createElement("li");
      li.textContent = step.title;
      if (i < sess.step_index) li.classList.add("is-done");
      if (i === sess.step_index && sess.status === "active") li.classList.add("is-current");
      if (sess.status === "completed") li.classList.add("is-done");
      els.lessonSteps.appendChild(li);
    }

    const current = sess.current_step || sess.lesson?.steps?.[sess.step_index];
    els.coachScript.textContent = current?.coach_script || "—";
    els.askTrainee.textContent = current?.ask_trainee || "—";
    els.btnAdvance.disabled = sess.status !== "active";
    if (sess.status === "completed") {
      setStatus("Lesson complete. Nice work.", "ok");
      setCallState("Completed", "ended");
    }
  }

  async function handleAvatarTool(name, args = {}) {
    if (!traineeSession?.id) throw new Error("No trainee session");
    const res = await deps.api(`/v1/trainee/sessions/${encodeURIComponent(traineeSession.id)}/tools`, {
      method: "POST",
      body: JSON.stringify({ name, arguments: args }),
    });
    if (res.session) renderProgress(res.session);
    return res.result;
  }

  function teardownConversation() {
    if (conversation) {
      try {
        void conversation.disconnect();
      } catch {
        /* ignore */
      }
    }
    conversation = null;
    els.btnHang.disabled = true;
    els.btnStart.disabled = false;
  }

  async function connectNuance(ticket, traineeId) {
    const create = await deps.loadNuanceSDK();
    conversation = create({
      mediaDevices: { cameraEnabled: false },
      token: async () => ticket.token,
    });

    conversation.onToolCall = async (call) => {
      try {
        const result = await handleAvatarTool(call.name, call.arguments || {});
        conversation.sendToolResult(call.callId, result);
        if (result?.message) {
          els.transcript.textContent += `\n[lesson] ${result.message}\n`;
        }
      } catch (err) {
        conversation.sendToolResult(call.callId, {
          error: err instanceof Error ? err.message : String(err),
        });
      }
    };

    conversation.onChange((event) => {
      if (event.type === "state-changed") {
        const state = conversation?.state;
        if (state === "connecting" || state === "queued") setCallState("Connecting", "preparing");
        if (state === "connected") setCallState("Connected", "preparing");
        if (state === "failed") {
          setCallState("Failed", "ended");
          setStatus("Avatar session failed.", "error");
          teardownConversation();
        }
        if (state === "disconnected") {
          setCallState("Ended", "ended");
          els.btnHang.disabled = true;
          els.btnStart.disabled = false;
        }
      }
      if (event.type === "avatar-preparing") {
        setCallState("Preparing…", "preparing");
        setStatus("Avatar is preparing the lesson…", "");
      }
      if (event.type === "tracks-changed") {
        conversation?.avatar.videoTrack?.attach(els.video);
        conversation?.avatar.audioTrack?.attach(els.audio);
      }
      if (event.type === "avatar-presented") {
        setCallState("Live lesson", "live");
        setStatus("Avatar is live — lesson in progress. Speak naturally.", "ok");
        const step = traineeSession?.current_step;
        const opener = step
          ? `Start the lesson now. Teach step "${step.title}" using your coach script, then ask the trainee the step question.`
          : "Greet the trainee and begin the first lesson step.";
        void conversation?.sendInterfaceEvent({
          type: "response.create",
          response: { instructions: opener },
        });
      }
      if (event.type === "session-ended") {
        els.transcript.textContent += `\n(Session ended: ${event.reason || "ended"})\n`;
        teardownConversation();
      }
    });

    conversation.onInterfaceEvent((event) => {
      if (event.type === "session.output_transcript.delta") {
        els.transcript.textContent += String(event.delta ?? "");
      }
    });

    els.btnHang.disabled = false;
    await conversation.connect();
  }

  async function startLesson() {
    if (busy) return;
    busy = true;
    els.btnStart.disabled = true;
    els.nativeCard.classList.remove("is-visible");
    els.transcript.textContent = "";
    try {
      updateRuntimeUI();
      setCallState("Starting…", "preparing");
      setStatus("Starting trainee lesson…", "");
      const sess = await deps.api("/v1/trainee/sessions", {
        method: "POST",
        body: JSON.stringify({
          persona_id: els.persona.value,
          lesson_id: els.lesson.value,
          provider,
          end_user_id: "trainee-ui",
        }),
      });
      renderProgress(sess);
      const ticket = sess.avatar_ticket;
      if (!ticket) throw new Error("No avatar ticket on trainee session");

      if (provider === "native" || ticket.provider === "native") {
        els.nativeTicket.textContent = JSON.stringify(ticket, null, 2);
        els.nativeCard.classList.add("is-visible");
        setCallState("Lesson active", "idle");
        setStatus(
          "Lesson running. Chat conceptually here; wire native/MetaHuman with the ticket. Use Next step when ready.",
          "ok",
        );
        els.transcript.textContent =
          "(Native) Avatar face is ticketed separately. The lesson coach script is active — advance steps as you rehearse.\n";
        els.btnHang.disabled = false;
        els.btnStart.disabled = false;
        return;
      }

      await connectNuance(ticket, sess.id);
    } catch (err) {
      teardownConversation();
      setCallState("Idle", "idle");
      setStatus(err instanceof Error ? err.message : String(err), "error");
      els.btnStart.disabled = false;
    } finally {
      busy = false;
    }
  }

  async function advanceManual() {
    if (!traineeSession?.id) return;
    try {
      const result = await handleAvatarTool("advance_lesson", {
        reason: "Trainee confirmed understanding from the UI",
      });
      els.transcript.textContent += `\n[you] Marked step complete.\n`;
      if (result?.message) els.transcript.textContent += `[lesson] ${result.message}\n`;
      // Ask Nuance avatar to continue if connected.
      if (conversation && result?.current_step) {
        void conversation.sendInterfaceEvent({
          type: "response.create",
          response: {
            instructions: `The trainee is ready for the next step. Teach "${result.current_step.title}" now. ${result.coach_script || ""} ${result.ask_trainee ? "Then ask: " + result.ask_trainee : ""}`,
          },
        });
      }
    } catch (err) {
      setStatus(err instanceof Error ? err.message : String(err), "error");
    }
  }

  function endLesson() {
    teardownConversation();
    setCallState("Ended", "ended");
    setStatus("Lesson session ended.", "");
  }

  function onShow() {
    updateRuntimeUI();
    syncPersonas();
  }

  els.runtimeNuance.addEventListener("click", () => {
    if (!available("nuance")) {
      setStatus("Nuance needs NUANCE_API_KEY on the server.", "error");
      return;
    }
    provider = "nuance";
    updateRuntimeUI();
  });
  els.runtimeNative.addEventListener("click", () => {
    provider = "native";
    updateRuntimeUI();
  });
  els.persona.addEventListener("change", () => {
    void loadLessons().catch((err) =>
      setStatus(err instanceof Error ? err.message : String(err), "error"),
    );
  });
  els.btnStart.addEventListener("click", () => void startLesson());
  els.btnHang.addEventListener("click", endLesson);
  els.btnAdvance.addEventListener("click", () => void advanceManual());

  return { onShow, syncPersonas, updateRuntimeUI };
}
