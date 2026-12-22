// @ts-check
/** Interactive course player: narrated lessons, graded checkpoints, role-plays, ask-the-instructor. */
import { api, errMsg, h, initials, KIND_LABEL, mount, toast, visibleChapters } from "../lib/dom.js";
import { app } from "../lib/state.js";
import { canDictate, canSpeak, dictation, hush, narrate, say, splitSentences } from "../lib/speech.js";
import { LiveSession, endActive, liveAvailable } from "../lib/live.js";

const done = (/** @type {any} */ p) => p && (p.status === "completed" || p.status === "passed");

/** @param {HTMLElement} view @param {{ enrollment: any, course: any }} data */
export async function renderPlayer(view, data) {
  let enr = data.enrollment;
  const course = data.course;
  const chapters = visibleChapters(course, enr.track);
  const ins = course.instructor || {};
  const hasLive = () => !!app.config.avatar?.nuance && liveAvailable();
  let currentId = enr.status === "completed" ? "__complete" : enr.current_chapter_id || chapters[0]?.id;

  /** Teardown hooks for the current chapter (narration, practice speech, role-play live session). */
  /** @type {(() => void)[]} */
  let chapterCleanup = [];
  /** @type {LiveSession | null} */
  let instructorLive = null;
  let instructorMode = false;

  // Persistent media for the live instructor so it survives chapter changes.
  const liveVideo = /** @type {HTMLVideoElement} */ (h("video", { autoplay: true, playsInline: true }));
  const liveAudio = /** @type {HTMLAudioElement} */ (h("audio", { autoplay: true }));
  const liveStatus = h("span.pill.live-badge", null, "Live");
  const liveScreen = h("div.screen", null, liveVideo, liveStatus);

  const timeline = h("aside.timeline");
  const stage = h("section.stage");
  const drawer = askDrawer();
  mount(view, h("div.player", null, timeline, stage), drawer.el, liveAudio);

  const idx = (/** @type {string} */ id) => chapters.findIndex((/** @type {any} */ c) => c.id === id);
  const unlocked = (/** @type {number} */ i) =>
    enr.status === "completed" || chapters.slice(0, i).every((/** @type {any} */ c) => done(enr.progress?.[c.id]));

  function drawTimeline() {
    const total = chapters.length || 1;
    const n = chapters.filter((/** @type {any} */ c) => done(enr.progress?.[c.id])).length;
    mount(
      timeline,
      h("a.btn.ghost.sm", { href: `#/o/${enr.org_id}` }, "← Exit"),
      h("h3", { style: { marginTop: "12px" } }, course.title),
      h("div.progress", { style: { margin: "0 8px" } }, h("div", { style: { width: `${Math.round((n / total) * 100)}%` } })),
      h("div.muted.small", { style: { padding: "6px 8px 0" } }, `${n} of ${total} complete`),
      h(
        "ol",
        null,
        chapters.map((/** @type {any} */ ch, /** @type {number} */ i) => {
          const p = enr.progress?.[ch.id];
          const cls = [ch.id === currentId ? "is-current" : "", done(p) ? "done" : p?.status === "needs_retry" ? "retry" : ""].join(" ");
          return h(
            "li",
            { class: cls },
            h(
              "button",
              { disabled: !unlocked(i), onclick: () => openChapter(ch.id), title: unlocked(i) ? "" : "Finish the earlier chapters first" },
              h("span.dot", null, done(p) ? "✓" : p?.status === "needs_retry" ? "!" : String(i + 1)),
              h("span", null, h("span.kind", null, KIND_LABEL[ch.kind]), ch.title, p?.best_score ? h("span.muted.small", null, ` · ${p.best_score}%`) : null),
            ),
          );
        }),
      ),
      enr.status === "completed"
        ? h("div", { style: { padding: "14px 8px" } }, h("a.btn.primary", { href: `#/learn/${enr.id}/certificate` }, "🎓 View certificate"))
        : null,
    );
  }

  function stopChapter() {
    for (const fn of chapterCleanup) {
      try {
        fn();
      } catch {
        /* ignore */
      }
    }
    chapterCleanup = [];
    hush();
  }

  /** @param {string} id */
  async function openChapter(id) {
    stopChapter();
    currentId = id;
    drawer.setChapter(id);
    if (id !== "__complete" && enr.status !== "completed") {
      try {
        enr = (await api(`/v1/enrollments/${enr.id}/open`, { method: "POST", body: { chapter_id: id } })).enrollment;
      } catch (err) {
        toast(errMsg(err), "bad");
      }
    }
    drawTimeline();
    drawStage();
    window.scrollTo({ top: 0, behavior: "smooth" });
  }

  function goNext() {
    if (enr.status === "completed") return openChapter("__complete");
    const next = chapters.find((/** @type {any} */ c) => !done(enr.progress?.[c.id]));
    return openChapter(next ? next.id : "__complete");
  }

  /** @param {any} updated */
  function setEnrollment(updated) {
    const wasComplete = enr.status === "completed";
    enr = updated;
    drawTimeline();
    if (!wasComplete && enr.status === "completed") toast("Course complete! Your certificate is ready.");
  }

  function stageHead(/** @type {any} */ ch) {
    return h(
      "div.stage-head",
      null,
      h(
        "div",
        null,
        h("span.pill.accent", null, `${KIND_LABEL[ch.kind]} · ${idx(ch.id) + 1} of ${chapters.length}`),
        h("h2", { style: { marginTop: "8px" } }, ch.title),
      ),
      h(
        "div.row",
        null,
        hasLive() ? instructorToggle() : null,
        h("button.btn", { onclick: () => drawer.open() }, "💬 Ask the instructor"),
      ),
    );
  }

  function instructorToggle() {
    return h(
      "button.btn",
      {
        class: instructorMode ? "primary" : "",
        title: "Have the AI instructor teach live on video. You can interrupt and ask questions out loud.",
        onclick: () => void toggleInstructor(),
      },
      instructorMode ? "■ End live instructor" : "🎥 Live instructor",
    );
  }

  async function toggleInstructor() {
    if (instructorMode) {
      instructorMode = false;
      await instructorLive?.end();
      instructorLive = null;
      drawStage();
      return;
    }
    stopChapter();
    instructorMode = true;
    drawStage();
    const ch = chapters[idx(currentId)];
    instructorLive = new LiveSession({
      enrollmentId: enr.id,
      mode: "instructor",
      video: liveVideo,
      audio: liveAudio,
      firstInstructions: ch ? chapterBrief(ch) : "",
      onStatus: (label, state) => {
        liveStatus.textContent = label;
        liveStatus.className = `pill live-badge ${state === "live" ? "ok" : state === "error" ? "bad" : ""}`;
      },
      onTool: async (name) => {
        if (name !== "lesson_finished") return { ok: false };
        const cur = chapters[idx(currentId)];
        if (cur?.kind !== "lesson") return { ok: true, note: "The learner is not on a lesson right now." };
        await completeLesson(cur.id);
        return { ok: true };
      },
      onEnded: (reason) => {
        if (instructorMode) {
          instructorMode = false;
          instructorLive = null;
          if (reason && reason !== "ended by learner") toast(`Live instructor ended: ${reason}`);
          drawStage();
        }
      },
    });
    try {
      await instructorLive.start();
    } catch (err) {
      instructorMode = false;
      instructorLive = null;
      toast(errMsg(err), "bad");
      drawStage();
    }
  }

  /** Per-chapter instructions for the live instructor (sent at runtime, not in the reviewed prompt). @param {any} ch */
  function chapterBrief(ch) {
    if (ch.kind === "lesson") {
      return [
        `Teach the chapter "${ch.title}" now, in your own words.`,
        ch.key_points?.length ? `Key points to cover: ${ch.key_points.join("; ")}.` : "",
        ch.narration ? `Script to base it on: ${ch.narration}` : "",
      ]
        .filter(Boolean)
        .join("\n")
        .slice(0, 1900);
    }
    if (ch.kind === "checkpoint")
      return `The learner is now answering a checkpoint question on screen: "${ch.question}". Briefly tell them to take their time, then stay quiet. Never give them the answer.`;
    return `The learner is about to start a role-play exercise. Briefly wish them luck.`;
  }

  /** @param {string} id */
  async function completeLesson(id) {
    try {
      const res = await api(`/v1/enrollments/${enr.id}/chapters/${id}/complete`, { method: "POST" });
      setEnrollment(res.enrollment);
      await goNext();
    } catch (err) {
      toast(errMsg(err), "bad");
    }
  }

  function drawStage() {
    if (currentId === "__complete") return mount(stage, completeView());
    const ch = chapters[idx(currentId)];
    if (!ch) return mount(stage, h("div.card.empty", null, "This chapter is no longer part of the course."));
    if (instructorMode) {
      if (instructorLive?.presented) void instructorLive.prompt(chapterBrief(ch));
      if (ch.kind === "lesson") return mount(stage, stageHead(ch), liveLessonView(ch));
    }
    if (ch.kind === "lesson") mount(stage, stageHead(ch), lessonView(ch));
    else if (ch.kind === "checkpoint") mount(stage, stageHead(ch), checkpointView(ch));
    else mount(stage, stageHead(ch), roleplayView(ch));
  }

  // ---------- Lessons ----------

  /** @param {any} ch */
  function liveLessonView(ch) {
    const already = done(enr.progress?.[ch.id]);
    void liveVideo.play().catch(() => {});
    return h(
      "div",
      null,
      liveScreen,
      h(
        "div.controls",
        null,
        h("span.muted.small", null, `${ins.name || "Your instructor"} is teaching live. Speak any time to ask a question.`),
        h("div.spacer"),
        h("button.btn.primary", { onclick: () => completeLesson(ch.id) }, already ? "Next chapter →" : "I'm done with this chapter →"),
      ),
      keyPointsCard(ch),
    );
  }

  /** @param {any} ch */
  function keyPointsCard(ch) {
    if (!ch.key_points?.length) return null;
    return h(
      "div.card.flat",
      { style: { marginTop: "16px" } },
      h("h3", null, "Key points"),
      h("ul", null, ch.key_points.map((/** @type {string} */ k) => h("li", null, k))),
    );
  }

  /** @param {any} ch */
  function lessonView(ch) {
    const already = done(enr.progress?.[ch.id]);
    const cont = h("button.btn.primary", { disabled: !already, onclick: () => completeLesson(ch.id) }, already ? "Next chapter →" : "Continue →");
    const unlock = () => {
      cont.disabled = false;
      cont.textContent = "Continue →";
    };

    if (ch.video_url) {
      const video = h("video", { src: ch.video_url, controls: true, playsInline: true, onended: unlock });
      return h(
        "div",
        null,
        h("div.screen", null, video),
        h("div.controls", null, h("span.muted.small", null, "Watch to the end to continue."), h("div.spacer"), cont),
        keyPointsCard(ch),
        transcriptCard(ch, unlock),
      );
    }

    const sentences = splitSentences(ch.narration || "");
    const points = (ch.key_points || []).map((/** @type {string} */ k) => h("li", null, k));
    const face = h("div.face", null, initials(ins.name));
    const caption = h("div.caption");
    let captionsOn = true;
    /** @type {any} */
    let player = null;
    let rate = 1;
    const playBtn = h("button.btn.primary", null, "▶ Play lesson");
    const overlay = h(
      "div.overlay-msg",
      null,
      h(
        "div.stack",
        null,
        h("div", { style: { fontSize: "1.3rem", fontWeight: 700 } }, ch.title),
        h("button.btn.primary.big", { onclick: () => start() }, "▶ Start lesson"),
        canSpeak ? null : h("div.small", null, "Audio narration isn't available in this browser; captions will play instead."),
      ),
    );

    const showPoint = (/** @type {number} */ i) => {
      const upto = Math.ceil(((i + 1) / sentences.length) * points.length);
      points.forEach((/** @type {HTMLElement} */ li, /** @type {number} */ k) => li.classList.toggle("shown", k < upto));
    };

    function start(from = 0) {
      overlay.remove();
      player?.stop();
      face.classList.add("speaking");
      playBtn.textContent = "❚❚ Pause";
      player = narrate(sentences.slice(from), {
        rate,
        onSentence: (i, text) => {
          caption.textContent = captionsOn ? text : "";
          showPoint(from + i);
        },
        onEnd: () => {
          face.classList.remove("speaking");
          caption.textContent = "";
          playBtn.textContent = "↺ Replay";
          points.forEach((/** @type {HTMLElement} */ li) => li.classList.add("shown"));
          player = null;
          unlock();
        },
      });
    }
    let paused = false;
    playBtn.addEventListener("click", () => {
      if (!player) return start();
      if (paused) {
        paused = false;
        player.resume();
        face.classList.add("speaking");
        playBtn.textContent = "❚❚ Pause";
      } else {
        paused = true;
        player.pause();
        face.classList.remove("speaking");
        playBtn.textContent = "▶ Resume";
      }
    });
    chapterCleanup.push(() => player?.stop());

    const speed = h(
      "select",
      { style: { width: "auto" }, title: "Narration speed", onchange: (/** @type {any} */ e) => (rate = Number(e.target.value)) },
      [0.85, 1, 1.15, 1.3].map((r) => h("option", { value: String(r), selected: r === 1 }, `${r}×`)),
    );

    return h(
      "div",
      null,
      h(
        "div.screen",
        null,
        h(
          "div.slide",
          null,
          h("div.presenter", null, face, h("div.name", null, ins.name || "Instructor"), h("div.title", null, ins.title || "")),
          h("ul.points", null, points.length ? points : h("li.shown", null, ch.title)),
        ),
        caption,
        overlay,
      ),
      h(
        "div.controls",
        null,
        playBtn,
        h("button.btn", { onclick: () => start() }, "⟲ Restart"),
        h(
          "label.row.small",
          { style: { gap: "6px" } },
          h("input", { type: "checkbox", checked: true, onchange: (/** @type {any} */ e) => (captionsOn = e.target.checked) }),
          "Captions",
        ),
        speed,
        h("div.spacer"),
        cont,
      ),
      transcriptCard(ch, unlock),
    );
  }

  /** @param {any} ch @param {() => void} unlock */
  function transcriptCard(ch, unlock) {
    if (!ch.narration) return null;
    return h(
      "details.card.flat",
      { style: { marginTop: "16px" } },
      h("summary", { style: { cursor: "pointer", fontWeight: 600 } }, "Read the transcript instead"),
      h("p", { style: { marginTop: "12px" } }, ch.narration),
      h("button.btn.sm", { onclick: unlock }, "I've read it"),
    );
  }

  // ---------- Checkpoints ----------

  /** @param {any} ch */
  function checkpointView(ch) {
    const p = enr.progress?.[ch.id];
    const answer = /** @type {HTMLTextAreaElement} */ (h("textarea", { rows: 6, placeholder: "Type your answer, or use the microphone to say it." }));
    const mic = /** @type {HTMLButtonElement} */ (h("button.btn", { type: "button" }, "🎤 Speak answer"));
    const dict = dictation(answer, mic);
    chapterCleanup.push(() => dict.stop());
    const submit = h("button.btn.primary", { type: "submit" }, "Submit answer");
    const result = h("div");
    const form = h(
      "form.card.stack",
      {
        onsubmit: async (/** @type {Event} */ e) => {
          e.preventDefault();
          dict.stop();
          submit.disabled = true;
          submit.textContent = "Grading…";
          try {
            const res = await api(`/v1/enrollments/${enr.id}/chapters/${ch.id}/answer`, {
              method: "POST",
              body: { answer: answer.value, mode: answer.dataset.voice ? "voice" : "text" },
            });
            setEnrollment(res.enrollment);
            mount(result, resultCard(res.attempt, res.pass_mark, ch, () => openChapter(ch.id)));
            form.classList.add("hidden");
            if (instructorMode)
              void instructorLive?.prompt(
                `The learner scored ${res.attempt.score}% on the checkpoint (${res.attempt.passed ? "passed" : "not passed yet"}). Feedback they see: ${res.attempt.feedback} Respond with one or two encouraging sentences.`,
              );
          } catch (err) {
            toast(errMsg(err), "bad");
          } finally {
            submit.disabled = false;
            submit.textContent = "Submit answer";
          }
        },
      },
      h("div.muted.small", null, "Question"),
      h("p", { style: { fontSize: "1.1rem", fontWeight: 600 } }, ch.question),
      answer,
      h("div.row.between", null, h("div.row", null, mic, canDictate ? null : h("span.muted.small", null, "Voice input needs Chrome or Edge.")), submit),
      ch.rubric?.length
        ? h(
            "details",
            null,
            h("summary.muted.small", { style: { cursor: "pointer" } }, "What a strong answer includes"),
            h("ul.small", null, ch.rubric.map((/** @type {any} */ r) => h("li", null, r.label))),
          )
        : null,
    );
    answer.addEventListener("input", () => mic.classList.contains("is-recording") && (answer.dataset.voice = "1"));
    return h(
      "div.stack",
      null,
      done(p)
        ? h("div.notice", null, `You've passed this checkpoint (best score ${p.best_score}%). You can try again or `, h("a", { href: "#", onclick: (/** @type {Event} */ e) => (e.preventDefault(), goNext()) }, "continue"), ".")
        : null,
      form,
      result,
    );
  }

  /** @param {any} attempt @param {number} passMark @param {any} ch @param {() => void} retry */
  function resultCard(attempt, passMark, ch, retry) {
    const pass = attempt.passed;
    return h(
      "div.card.stack",
      null,
      h(
        "div.result",
        null,
        h("div.ring", { class: pass ? "pass" : "fail", style: { "--p": attempt.score } }, h("div", null, `${attempt.score}`)),
        h(
          "div",
          null,
          h("span.pill", { class: pass ? "ok" : "warn" }, pass ? "Passed" : `Not yet — ${passMark}% needed`),
          h("p", { style: { marginTop: "8px" } }, attempt.feedback),
          h("div.muted.small", null, `Graded by ${attempt.grader}`),
        ),
      ),
      attempt.criteria?.length
        ? h(
            "ul.criteria",
            null,
            attempt.criteria.map((/** @type {any} */ c) =>
              h(
                "li",
                { class: c.met ? "met" : "miss" },
                h("span.mark", null, c.met ? "✓" : "–"),
                h("div", null, c.label, c.evidence ? h("div.muted.small", null, c.evidence) : null),
              ),
            ),
          )
        : null,
      h(
        "div.row.end",
        null,
        canSpeak ? h("button.btn.ghost", { onclick: () => say(attempt.feedback) }, "🔊 Hear feedback") : null,
        h("button.btn", { onclick: retry }, "Try again"),
        pass || done(enr.progress?.[ch.id]) ? h("button.btn.primary", { onclick: () => goNext() }, enr.status === "completed" ? "Finish →" : "Continue →") : null,
      ),
    );
  }

  // ---------- Role-play ----------

  /** @param {any} ch */
  function roleplayView(ch) {
    const c = ch.character || {};
    const body = h("div.stack");
    const info = () => [
      h("div.muted.small", null, "Scenario"),
      h("p", null, ch.scenario),
      h(
        "div.grid.two",
        null,
        h("div", null, h("div.muted.small", null, "You are"), h("strong", null, ch.learner_role || "Yourself")),
        h("div", null, h("div.muted.small", null, "You're talking with"), h("strong", null, c.name || "Character"), c.role ? h("div.small.muted", null, c.role) : null),
      ),
      ch.objectives?.length
        ? h("div", null, h("div.muted.small", null, "Your goals"), h("ul", null, ch.objectives.map((/** @type {string} */ o) => h("li", null, o))))
        : null,
    ];
    const brief = h(
      "div.card.stack",
      null,
      info(),
      h(
        "div.row",
        null,
        h("button.btn.primary.big", { onclick: () => startPractice() }, "💬 Start practice (voice or text)"),
        hasLive() ? h("button.btn.big", { onclick: () => void startLive() }, "🎥 Live video role-play") : null,
      ),
      h(
        "div.muted.small",
        null,
        hasLive()
          ? "Live video uses a talking avatar and your microphone. Practice mode works everywhere; your instructor plays the character in text and voice."
          : "The character responds in text and voice. You can type or use your microphone.",
      ),
    );
    mount(body, brief);

    /** @param {{role: string, text: string}[]} transcript @param {string} mode */
    async function submit(transcript, mode) {
      try {
        const res = await api(`/v1/enrollments/${enr.id}/chapters/${ch.id}/roleplay/submit`, {
          method: "POST",
          body: { transcript, mode },
        });
        setEnrollment(res.enrollment);
        mount(
          body,
          resultCard(res.attempt, res.pass_mark, ch, () => openChapter(ch.id)),
          h(
            "details.card.flat",
            null,
            h("summary", { style: { cursor: "pointer", fontWeight: 600 } }, "Review the conversation"),
            h("div.chat", { style: { marginTop: "12px" } }, transcript.map((t) => bubble(t, c.name))),
          ),
        );
      } catch (err) {
        toast(errMsg(err), "bad");
      }
    }

    function startPractice() {
      /** @type {{role: string, text: string}[]} */
      const transcript = [];
      let voiceOn = canSpeak;
      const chat = h("div.chat");
      const input = /** @type {HTMLTextAreaElement} */ (h("textarea", { placeholder: `Respond to ${c.name || "them"}…`, rows: 2 }));
      const mic = /** @type {HTMLButtonElement} */ (h("button.btn", { type: "button", title: "Speak your reply" }, "🎤"));
      let usedVoice = false;
      const dict = dictation(input, mic, {
        onFinal: (text) => {
          if (text.trim()) {
            usedVoice = true;
            void send();
          }
        },
      });
      chapterCleanup.push(() => dict.stop());
      const sendBtn = h("button.btn.primary", { type: "submit" }, "Send");
      const status = h("div.muted.small");
      const finish = h("button.btn.primary", { onclick: () => (dict.stop(), hush(), submit(transcript, usedVoice ? "voice" : "text")) }, "Finish & get feedback");

      const push = (/** @type {{role: string, text: string}} */ t) => {
        transcript.push(t);
        chat.append(bubble(t, c.name));
        chat.scrollTop = chat.scrollHeight;
      };
      async function send() {
        const text = input.value.trim();
        if (!text) return;
        input.value = "";
        hush();
        push({ role: "learner", text });
        sendBtn.disabled = true;
        status.textContent = `${c.name || "They"} is responding…`;
        try {
          const res = await api(`/v1/enrollments/${enr.id}/chapters/${ch.id}/roleplay/reply`, { method: "POST", body: { transcript } });
          push({ role: "character", text: res.reply });
          status.textContent = res.done ? `${c.name || "They"} seems ready to wrap up. Finish when you're ready.` : "";
          if (voiceOn) void say(res.reply, 1);
        } catch (err) {
          status.textContent = errMsg(err);
        } finally {
          sendBtn.disabled = false;
          input.focus();
        }
      }
      input.addEventListener("keydown", (e) => {
        if (e.key === "Enter" && !e.shiftKey) {
          e.preventDefault();
          void send();
        }
      });
      mount(
        body,
        h(
          "div.card",
          null,
          h(
            "div.row.between",
            { style: { marginBottom: "10px" } },
            h("div.row", null, h("div.brand-mark", { style: { borderRadius: "50%" } }, initials(c.name)), h("div", null, h("strong", null, c.name), h("div.muted.small", null, c.role))),
            canSpeak
              ? h("label.row.small", null, h("input", { type: "checkbox", checked: true, onchange: (/** @type {any} */ e) => ((voiceOn = e.target.checked), voiceOn || hush()) }), "Voice")
              : null,
          ),
          chat,
          h("form.composer", { onsubmit: (/** @type {Event} */ e) => (e.preventDefault(), void send()) }, input, mic, sendBtn),
          h("div.row.between", { style: { marginTop: "10px" } }, status, finish),
        ),
        h("details.card.flat", null, h("summary", { style: { cursor: "pointer", fontWeight: 600 } }, "Scenario and goals"), h("div.stack", { style: { marginTop: "12px" } }, info())),
      );
      if (c.opening) {
        push({ role: "character", text: c.opening });
        if (voiceOn) void say(c.opening, 1);
      }
      input.focus();
    }

    async function startLive() {
      if (instructorMode) {
        instructorMode = false;
        await instructorLive?.end();
        instructorLive = null;
      }
      const video = /** @type {HTMLVideoElement} */ (h("video", { autoplay: true, playsInline: true }));
      const audio = /** @type {HTMLAudioElement} */ (h("audio", { autoplay: true }));
      const badge = h("span.pill.live-badge", null, "Starting…");
      const chat = h("div.chat");
      const endBtn = h("button.btn.primary", null, "End & get feedback");
      let submitted = false;
      const session = new LiveSession({
        enrollmentId: enr.id,
        mode: "roleplay",
        chapterId: ch.id,
        video,
        audio,
        onStatus: (label, state) => {
          badge.textContent = label;
          badge.className = `pill live-badge ${state === "live" ? "ok" : state === "error" ? "bad" : ""}`;
        },
        onTurn: (turns) => mount(chat, turns.map((t) => bubble(t, c.name))),
        onEnded: (reason) => {
          if (!submitted && reason !== "ended by learner") {
            toast(`The live session ended (${reason}). Submit what you have, or try again.`);
          }
        },
      });
      chapterCleanup.push(() => void session.end());
      endBtn.addEventListener("click", async () => {
        submitted = true;
        endBtn.disabled = true;
        await session.end();
        const t = session.transcript;
        if (!t.some((x) => x.role === "learner")) {
          toast("Nothing you said was captured. Check your microphone and try again.", "bad");
          return openChapter(ch.id);
        }
        await submit(t, "live_avatar");
      });
      mount(
        body,
        h("div.screen", null, video, audio, badge),
        h("div.controls", null, h("span.muted.small", null, `Speak naturally — you're the ${ch.learner_role || "trainee"}. ${c.name} will respond.`), h("div.spacer"), endBtn),
        h("div.card.flat", null, h("h3", null, "Live transcript"), chat),
      );
      try {
        await session.start();
      } catch (err) {
        toast(errMsg(err), "bad");
        if (hasLive()) mount(body, brief);
        else void openChapter(ch.id);
      }
    }

    return body;
  }

  /** @param {{role: string, text: string}} t @param {string} name */
  function bubble(t, name) {
    const me = t.role === "learner";
    return h("div.bubble", { class: me ? "me" : "them" }, h("span.who", null, me ? "You" : t.role === "instructor" ? ins.name : name), t.text);
  }

  // ---------- Completion ----------

  function completeView() {
    return h(
      "div.card.stack",
      { style: { textAlign: "center", padding: "40px" } },
      h("div", { style: { fontSize: "3rem" } }, "🎓"),
      h("h1", null, "Course complete"),
      h("p.muted", null, `Well done, ${enr.learner.name.split(" ")[0]}. Final score: `, h("strong", null, `${enr.score}%`)),
      h(
        "div.row",
        { style: { justifyContent: "center" } },
        h("a.btn.primary.big", { href: `#/learn/${enr.id}/certificate` }, "View certificate"),
        h("a.btn.big", { href: `#/o/${enr.org_id}` }, "More courses"),
      ),
      h("p.muted.small", null, "You can revisit any chapter from the list on the left."),
    );
  }

  // ---------- Ask the instructor ----------

  function askDrawer() {
    /** @type {{role: string, text: string}[]} */
    const history = [];
    let chapterId = currentId;
    let speakAnswers = false;
    const chat = h("div.chat");
    const input = /** @type {HTMLTextAreaElement} */ (h("textarea", { rows: 2, placeholder: "Ask about anything in this course…" }));
    const mic = /** @type {HTMLButtonElement} */ (h("button.btn", { type: "button" }, "🎤"));
    dictation(input, mic, { onFinal: (t) => t.trim() && void ask() });
    const sendBtn = h("button.btn.primary", { type: "submit" }, "Ask");
    const add = (/** @type {{role: string, text: string}} */ t) => {
      history.push(t);
      chat.append(h("div.bubble", { class: t.role === "learner" ? "me" : "them" }, h("span.who", null, t.role === "learner" ? "You" : ins.name), t.text));
      chat.scrollTop = chat.scrollHeight;
    };
    async function ask() {
      const q = input.value.trim();
      if (!q) return;
      input.value = "";
      add({ role: "learner", text: q });
      sendBtn.disabled = true;
      try {
        const res = await api(`/v1/enrollments/${enr.id}/ask`, {
          method: "POST",
          body: { chapter_id: chapterId === "__complete" ? "" : chapterId, question: q, history: history.slice(-8, -1) },
        });
        add({ role: "instructor", text: res.answer });
        if (speakAnswers) void say(res.answer);
      } catch (err) {
        add({ role: "instructor", text: `Sorry — ${errMsg(err)}` });
      } finally {
        sendBtn.disabled = false;
      }
    }
    input.addEventListener("keydown", (e) => {
      if (e.key === "Enter" && !e.shiftKey) {
        e.preventDefault();
        void ask();
      }
    });
    const el = h(
      "aside.drawer",
      { "aria-label": "Ask the instructor" },
      h(
        "header",
        null,
        h("div.row", null, h("div.brand-mark", { style: { borderRadius: "50%" } }, initials(ins.name)), h("div", null, h("strong", null, `Ask ${ins.name || "the instructor"}`), h("div.muted.small", null, "Answers come from this course's material"))),
        h("button.btn.ghost.sm", { onclick: () => el.classList.remove("open"), "aria-label": "Close" }, "✕"),
      ),
      chat,
      h(
        "footer",
        null,
        h("form.composer", { style: { marginTop: 0 }, onsubmit: (/** @type {Event} */ e) => (e.preventDefault(), void ask()) }, input, mic, sendBtn),
        canSpeak
          ? h("label.row.small.muted", { style: { marginTop: "8px" } }, h("input", { type: "checkbox", onchange: (/** @type {any} */ e) => (speakAnswers = e.target.checked) }), "Read answers aloud")
          : null,
      ),
    );
    chat.append(h("div.bubble.them", null, h("span.who", null, ins.name), "Hi! Ask me anything about this course — I'll answer from the course material."));
    return {
      el,
      open: () => (el.classList.add("open"), input.focus()),
      setChapter: (/** @type {string} */ id) => (chapterId = id),
    };
  }

  drawTimeline();
  drawStage();
  drawer.setChapter(currentId);

  return () => {
    stopChapter();
    void endActive();
    drawer.el.remove();
  };
}
