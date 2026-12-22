// @ts-check
/** Live video avatar (Nuance Live) for the instructor and role-play characters. */
import { api } from "./dom.js";
import { friendlyLiveError, isRegionBlocked, regionUnavailableMessage } from "./live-errors.js";

const REGION_KEY = "live-region-blocked";

/** @type {any} */
let createConversation = null;
/** @type {LiveSession | null} */
let active = null;

async function sdk() {
  if (!createConversation) {
    const mod = await import("@nuancelabs/js-sdk");
    createConversation = mod.createNuanceConversation;
  }
  return createConversation;
}

/** False once Nuance has refused this browser's region; it stays off for the rest of the tab's visit. */
export function liveAvailable() {
  try {
    return sessionStorage.getItem(REGION_KEY) !== "1";
  } catch {
    return true;
  }
}

/** @param {unknown} err */
async function failed(err) {
  if (isRegionBlocked(err)) {
    try {
      sessionStorage.setItem(REGION_KEY, "1");
    } catch {
      /* storage disabled */
    }
    try {
      return regionUnavailableMessage(await api("/v1/live-connection"));
    } catch {
      return regionUnavailableMessage(null);
    }
  }
  return friendlyLiveError(err);
}

/** Ends whatever live session is running (only one is allowed at a time). */
export async function endActive() {
  if (active) await active.end();
}

/**
 * @typedef {{
 *   enrollmentId: string,
 *   mode: "instructor" | "roleplay",
 *   chapterId?: string,
 *   video: HTMLVideoElement,
 *   audio: HTMLAudioElement,
 *   firstInstructions?: string,
 *   onStatus?: (label: string, state: "connecting"|"live"|"ended"|"error") => void,
 *   onTurn?: (turns: {role: string, text: string}[]) => void,
 *   onTool?: (name: string, args: Record<string, unknown>) => Promise<any>,
 *   onEnded?: (reason: string) => void,
 * }} LiveOptions
 */

export class LiveSession {
  /** @param {LiveOptions} o */
  constructor(o) {
    this.o = o;
    /** @type {any} */
    this.conv = null;
    /** @type {{role: string, text: string, id?: string}[]} */
    this.turns = [];
    this.speaking = "";
    this.ended = false;
    this.presented = false;
  }

  get transcript() {
    const t = this.turns.slice();
    if (this.speaking.trim()) t.push({ role: this.aiRole, text: this.speaking.trim() });
    return t.map(({ role, text }) => ({ role, text }));
  }

  get aiRole() {
    return this.o.mode === "roleplay" ? "character" : "instructor";
  }

  async start() {
    await endActive();
    active = this;
    const o = this.o;
    o.onStatus?.("Starting…", "connecting");
    let first = true;
    /** @type {{ opening: string }} */
    let opened = { opening: "" };
    const mint = async () => {
      const res = await api(`/v1/enrollments/${encodeURIComponent(o.enrollmentId)}/avatar`, {
        method: "POST",
        body: { mode: o.mode, chapter_id: o.chapterId },
      });
      opened = res;
      return res.ticket.token;
    };
    // Mint before loading the SDK so configuration errors surface immediately.
    /** @type {string} */
    let firstToken;
    /** @type {any} */
    let create;
    try {
      firstToken = await mint();
      create = await sdk();
    } catch (err) {
      const msg = await failed(err);
      this.finish(msg);
      throw new Error(msg);
    }
    this.conv = create({
      mediaDevices: { cameraEnabled: false },
      token: async () => {
        if (first) {
          first = false;
          return firstToken;
        }
        return mint();
      },
    });

    this.conv.onToolCall(async (/** @type {any} */ call) => {
      try {
        const result = (await o.onTool?.(call.name, call.arguments || {})) ?? { ok: true };
        await this.conv?.sendToolResult(call.callId, result, { reply: false });
      } catch (err) {
        await this.conv?.sendToolResult(call.callId, { error: { message: String(err) } }).catch(() => {});
      }
    });

    this.conv.onChange((/** @type {any} */ e) => {
      if (e.type === "avatar-preparing") o.onStatus?.("Preparing the avatar…", "connecting");
      if (e.type === "join-slow") o.onStatus?.("Still connecting… (a VPN or privacy extension can block video calls)", "connecting");
      if (e.type === "tracks-changed") {
        try {
          this.conv.avatar.videoTrack?.attach(o.video);
          this.conv.avatar.audioTrack?.attach(o.audio);
        } catch {
          /* not connected yet */
        }
      }
      if (e.type === "avatar-presented" && !this.presented) {
        this.presented = true;
        o.onStatus?.("Live", "live");
        const instructions = [opened.opening, o.firstInstructions].filter(Boolean).join("\n\n");
        void this.conv.sendInterfaceEvent({ type: "response.create", response: { instructions } });
      }
      if (e.type === "media-failed") o.onStatus?.("Microphone blocked — allow microphone access to talk.", "error");
      if (e.type === "session-ended") this.finish(e.message || e.reason || "ended");
      if (e.type === "state-changed" && (e.state === "failed" || e.state === "disconnected")) this.finish(e.state);
    });

    this.conv.onInterfaceEvent((/** @type {any} */ e) => {
      const text = String(e.transcript ?? e.text ?? "").trim();
      switch (e.type) {
        case "session.input_transcript.done": {
          this.flushSpeaking();
          if (!text) return;
          const id = e.event_id || e.id;
          const replaces = e.replaces_event_id;
          const idx = replaces ? this.turns.findIndex((t) => t.id === replaces) : -1;
          if (idx >= 0) this.turns[idx] = { role: "learner", text, id };
          else this.turns.push({ role: "learner", text, id });
          break;
        }
        case "session.output_transcript.delta":
          this.speaking += String(e.delta ?? "");
          break;
        case "session.output_transcript.done":
          if (text) this.speaking = text;
          this.flushSpeaking();
          break;
        case "session.output_audio.done":
        case "response.done":
          this.flushSpeaking();
          break;
        default:
          return;
      }
      o.onTurn?.(this.transcript);
    });

    try {
      await this.conv.connect();
    } catch (err) {
      const msg = await failed(err);
      this.finish(msg);
      throw new Error(msg);
    }
  }

  flushSpeaking() {
    const text = this.speaking.trim();
    this.speaking = "";
    if (text) this.turns.push({ role: this.aiRole, text });
  }

  /** Quiet context (≤2,000 chars) the avatar can use without speaking. @param {string} text */
  async note(text) {
    if (this.ended || !this.conv) return;
    await this.conv.append("thinking", text.slice(0, 2000)).catch(() => {});
  }

  /** Ask the avatar to speak now with these instructions. @param {string} instructions */
  async prompt(instructions) {
    if (this.ended || !this.conv || !this.presented) return;
    await this.conv
      .sendInterfaceEvent({ type: "response.create", response: { instructions: instructions.slice(0, 2000) } })
      .catch(() => {});
  }

  /** @param {string} reason */
  finish(reason) {
    if (this.ended) return;
    this.ended = true;
    this.flushSpeaking();
    if (active === this) active = null;
    this.o.onStatus?.("Ended", "ended");
    this.o.onEnded?.(reason);
  }

  async end() {
    const conv = this.conv;
    this.finish("ended by learner");
    try {
      await conv?.disconnect();
    } catch {
      /* already gone */
    }
  }
}
