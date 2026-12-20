// @ts-check
/** Browser speech: narration (speechSynthesis) and dictation (SpeechRecognition). */

export const canSpeak = "speechSynthesis" in window;
const Recognition = /** @type {any} */ (window).SpeechRecognition || /** @type {any} */ (window).webkitSpeechRecognition;
export const canDictate = !!Recognition;

/** @param {string} text */
export function splitSentences(text) {
  return (text || "")
    .replace(/\s+/g, " ")
    .split(/(?<=[.!?])\s+(?=[A-Z0-9"“'])/)
    .map((s) => s.trim())
    .filter(Boolean);
}

/** @type {SpeechSynthesisVoice[]} */
let voices = [];
if (canSpeak) {
  const load = () => (voices = speechSynthesis.getVoices().filter((v) => v.lang.startsWith("en")));
  load();
  speechSynthesis.addEventListener?.("voiceschanged", load);
}

/** Picks a stable voice; variant lets role-play characters sound different from the instructor. */
function pickVoice(variant = 0) {
  if (!voices.length) return null;
  const preferred = voices.filter((v) => /natural|premium|enhanced|google|samantha|daniel|aria|jenny|guy/i.test(v.name));
  const pool = preferred.length > 1 ? preferred : voices;
  return pool[variant % pool.length];
}

/**
 * Narrates sentences one at a time so captions and slides can follow along.
 * @param {string[]} sentences
 * @param {{ onSentence?: (i: number, text: string) => void, onEnd?: () => void, rate?: number, variant?: number }} o
 */
export function narrate(sentences, o = {}) {
  let i = 0;
  let stopped = false;
  let paused = false;
  const fallbackMs = (/** @type {string} */ s) => Math.max(1800, s.split(" ").length * 380);
  /** @type {number} */
  let timer = 0;

  function next() {
    if (stopped || paused) return;
    if (i >= sentences.length) {
      o.onEnd?.();
      return;
    }
    const text = sentences[i];
    o.onSentence?.(i, text);
    const advance = () => {
      if (stopped || paused) return;
      i++;
      next();
    };
    if (!canSpeak) {
      timer = window.setTimeout(advance, fallbackMs(text));
      return;
    }
    const u = new SpeechSynthesisUtterance(text);
    const v = pickVoice(o.variant || 0);
    if (v) u.voice = v;
    u.rate = o.rate || 1;
    u.onend = advance;
    u.onerror = (e) => {
      if (e.error === "interrupted" || e.error === "canceled") return;
      timer = window.setTimeout(advance, fallbackMs(text));
    };
    speechSynthesis.speak(u);
  }

  if (canSpeak) speechSynthesis.cancel();
  next();
  return {
    get index() {
      return i;
    },
    pause() {
      paused = true;
      clearTimeout(timer);
      if (canSpeak) speechSynthesis.cancel();
    },
    resume() {
      if (!paused) return;
      paused = false;
      next();
    },
    stop() {
      stopped = true;
      clearTimeout(timer);
      if (canSpeak) speechSynthesis.cancel();
    },
  };
}

/** Speaks one line (role-play characters, instructor answers). @param {string} text @param {number} [variant] */
export function say(text, variant = 0) {
  if (!canSpeak || !text) return Promise.resolve();
  return new Promise((resolve) => {
    const u = new SpeechSynthesisUtterance(text);
    const v = pickVoice(variant);
    if (v) u.voice = v;
    u.onend = () => resolve(undefined);
    u.onerror = () => resolve(undefined);
    speechSynthesis.speak(u);
  });
}

export function hush() {
  if (canSpeak) speechSynthesis.cancel();
}

/**
 * Toggles dictation into a textarea. Returns a controller.
 * @param {HTMLTextAreaElement | HTMLInputElement} target
 * @param {HTMLButtonElement} button
 * @param {{ onFinal?: (text: string) => void }} [o]
 */
export function dictation(target, button, o = {}) {
  if (!canDictate) {
    button.disabled = true;
    button.title = "Voice input isn't supported in this browser (try Chrome or Edge).";
    return { stop() {} };
  }
  /** @type {any} */
  let rec = null;
  let base = "";
  const label = button.textContent;
  const stop = () => {
    rec?.stop();
  };
  button.addEventListener("click", () => {
    if (rec) return stop();
    hush();
    rec = new Recognition();
    rec.lang = "en-US";
    rec.continuous = true;
    rec.interimResults = true;
    base = target.value ? target.value.trimEnd() + " " : "";
    rec.onresult = (/** @type {any} */ e) => {
      let finalText = "";
      let interim = "";
      for (let k = 0; k < e.results.length; k++) {
        const r = e.results[k];
        if (r.isFinal) finalText += r[0].transcript;
        else interim += r[0].transcript;
      }
      target.value = (base + finalText + interim).replace(/\s+/g, " ").trimStart();
      target.dispatchEvent(new Event("input"));
    };
    rec.onend = () => {
      rec = null;
      button.classList.remove("is-recording");
      button.textContent = label;
      o.onFinal?.(target.value);
    };
    rec.onerror = () => {};
    rec.start();
    button.classList.add("is-recording");
    button.textContent = "■ Stop";
  });
  return { stop };
}
