// @ts-check
// Nuance SDK is loaded lazily so the Native / MetaHuman path works offline
// from that dependency (and headless screenshots don't hang on esm.sh).
import { initTraining } from "./train.js";
import { initTrainee } from "./trainee.js";

const els = {
  providerChip: /** @type {HTMLElement} */ (document.querySelector("#provider-chip")),
  providerLabel: /** @type {HTMLElement} */ (document.querySelector("#provider-label")),
  personaSelect: /** @type {HTMLSelectElement} */ (document.querySelector("#persona-select")),
  personaName: /** @type {HTMLInputElement} */ (document.querySelector("#persona-name")),
  systemPrompt: /** @type {HTMLTextAreaElement} */ (document.querySelector("#system-prompt")),
  personaHud: /** @type {HTMLElement} */ (document.querySelector("#persona-hud")),
  stage: /** @type {HTMLElement} */ (document.querySelector("#stage")),
  stageKicker: /** @type {HTMLElement} */ (document.querySelector("#stage-kicker")),
  stageTitle: /** @type {HTMLElement} */ (document.querySelector("#stage-title")),
  stageCopy: /** @type {HTMLElement} */ (document.querySelector("#stage-copy")),
  video: /** @type {HTMLVideoElement} */ (document.querySelector("#avatar-video")),
  audio: /** @type {HTMLAudioElement} */ (document.querySelector("#avatar-audio")),
  transcript: /** @type {HTMLElement} */ (document.querySelector("#transcript")),
  status: /** @type {HTMLElement} */ (document.querySelector("#status")),
  btnStart: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-start")),
  btnHang: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-hang")),
  btnSave: /** @type {HTMLButtonElement} */ (document.querySelector("#btn-save")),
  nativeCard: /** @type {HTMLElement} */ (document.querySelector("#native-card")),
  nativeTicket: /** @type {HTMLElement} */ (document.querySelector("#native-ticket")),
  ticketMeta: /** @type {HTMLElement} */ (document.querySelector("#ticket-meta")),
  livelinkSubject: /** @type {HTMLElement} */ (document.querySelector("#livelink-subject")),
  runtimeHint: /** @type {HTMLElement} */ (document.querySelector("#runtime-hint")),
  runtimeNuance: /** @type {HTMLButtonElement} */ (document.querySelector("#runtime-nuance")),
  runtimeNative: /** @type {HTMLButtonElement} */ (document.querySelector("#runtime-native")),
  callPill: /** @type {HTMLElement} */ (document.querySelector('.hud-pill[data-role="call"]')),
};

/** @type {{ id: string, display_name: string, system_prompt: string, nuance_persona_id?: string }[]} */
let personas = [];

/** @type {{
 *  provider: string,
 *  available?: string[],
 *  capabilities?: Record<string, boolean>,
 *  providers?: Record<string, { available: boolean, label: string, blurb: string }>
 * } | null} */
let providerInfo = null;

/** @type {"nuance" | "native"} */
let selectedProvider = "nuance";

/** @type {any} */
let conversation = null;
let busy = false;

/** @type {null | ((opts: any) => any)} */
let createNuanceConversation = null;

const STAGE_COPY = {
  nuance: {
    kicker: "Nuance Live",
    title: "Train faces that talk back",
    copy: "Mint a Nuance session from your Go API, then rehearse prompts on a live talking face.",
  },
  native: {
    kicker: "Native / MetaHuman",
    title: "Drive Unreal from this desk",
    copy: "Mint a native ticket with ARKit-52 Live Link hints for your MetaHuman Face_AnimBP.",
  },
};

async function loadNuanceSDK() {
  if (createNuanceConversation) return createNuanceConversation;
  const mod = await import("@nuancelabs/js-sdk");
  createNuanceConversation = mod.createNuanceConversation;
  return createNuanceConversation;
}

function setStatus(message, tone = "") {
  els.status.textContent = message;
  if (tone) els.status.dataset.tone = tone;
  else delete els.status.dataset.tone;
}

function setCallState(label, stageState = "idle") {
  els.callPill.textContent = label;
  els.stage.dataset.state = stageState;
  if (stageState === "live") {
    els.callPill.dataset.tone = "live";
    els.stage.classList.add("is-live");
    els.video.classList.add("is-live");
  } else {
    delete els.callPill.dataset.tone;
    if (stageState === "idle" || stageState === "ended") {
      els.stage.classList.remove("is-live");
      els.video.classList.remove("is-live");
    }
  }
}

function availableProviders() {
  return new Set(providerInfo?.available || []);
}

function providerAvailable(name) {
  return availableProviders().has(name);
}

function applyStageCopy() {
  const copy = STAGE_COPY[selectedProvider];
  els.stage.dataset.mode = selectedProvider;
  els.stageKicker.textContent = copy.kicker;
  els.stageTitle.textContent = copy.title;
  els.stageCopy.textContent = copy.copy;
}

function updateRuntimeUI() {
  const nuanceOk = providerAvailable("nuance");
  const nativeOk = providerAvailable("native");

  els.runtimeNuance.disabled = !nuanceOk;
  els.runtimeNative.disabled = !nativeOk;

  if (selectedProvider === "nuance" && !nuanceOk && nativeOk) {
    selectedProvider = "native";
  } else if (selectedProvider === "native" && !nativeOk && nuanceOk) {
    selectedProvider = "nuance";
  }

  els.runtimeNuance.classList.toggle("is-active", selectedProvider === "nuance");
  els.runtimeNative.classList.toggle("is-active", selectedProvider === "native");

  const meta = providerInfo?.providers?.[selectedProvider];
  if (!nuanceOk && !nativeOk) {
    els.runtimeHint.textContent = "No avatar backends registered on the server.";
  } else if (!nuanceOk) {
    els.runtimeHint.textContent =
      "Nuance Live needs NUANCE_API_KEY on the server. Native / MetaHuman is available now.";
  } else if (meta?.blurb) {
    els.runtimeHint.textContent = meta.blurb;
  } else {
    els.runtimeHint.textContent = "";
  }

  els.btnStart.textContent =
    selectedProvider === "nuance" ? "Start Nuance session" : "Mint native ticket";
  els.btnHang.hidden = selectedProvider !== "nuance";
  applyStageCopy();
}

function selectProvider(/** @type {"nuance" | "native"} */ name) {
  if (!providerAvailable(name)) {
    setStatus(
      name === "nuance"
        ? "Nuance is not configured. Set NUANCE_API_KEY and restart the server."
        : "Native provider is unavailable.",
      "error",
    );
    return;
  }
  selectedProvider = name;
  els.nativeCard.classList.remove("is-visible");
  updateRuntimeUI();
  setStatus(
    name === "nuance"
      ? "Nuance Live selected — Start opens a WebRTC face session."
      : "Native selected — Start mints a MetaHuman / Live Link ticket.",
    "ok",
  );
}

function selectedPersona() {
  const id = els.personaSelect.value;
  return personas.find((p) => p.id === id) || null;
}

function fillFormFromSelection() {
  const p = selectedPersona();
  if (!p) return;
  els.personaName.value = p.display_name || p.id;
  els.systemPrompt.value = p.system_prompt || "";
  els.personaHud.textContent = p.display_name || p.id;
}

function renderPersonaOptions() {
  els.personaSelect.innerHTML = "";
  for (const p of personas) {
    const opt = document.createElement("option");
    opt.value = p.id;
    opt.textContent = p.display_name || p.id;
    els.personaSelect.appendChild(opt);
  }
  if (personas.length) fillFormFromSelection();
  training?.syncPersonaOptions();
  trainee?.syncPersonas();
}

async function api(path, options = {}) {
  const res = await fetch(path, {
    headers: { "Content-Type": "application/json", ...(options.headers || {}) },
    ...options,
  });
  const text = await res.text();
  let data = null;
  try {
    data = text ? JSON.parse(text) : null;
  } catch {
    data = { error: text };
  }
  if (!res.ok) {
    throw new Error((data && data.error) || text || res.statusText);
  }
  return data;
}

/** @type {ReturnType<typeof initTraining> | null} */
let training = null;
/** @type {ReturnType<typeof initTrainee> | null} */
let trainee = null;

async function loadProvider() {
  try {
    const health = await api("/healthz");
    providerInfo = await api("/v1/provider");
    els.providerChip.dataset.ok = "true";
    const available = (providerInfo.available || []).join(", ") || health.provider;
    els.providerLabel.textContent = `default ${providerInfo.provider} · ${available}`;
    selectedProvider = /** @type {"nuance" | "native"} */ (
      providerAvailable(providerInfo.provider) ? providerInfo.provider : "native"
    );
    updateRuntimeUI();
    setStatus(`Runtime ready. Available: ${available}.`, "ok");
  } catch (err) {
    els.providerChip.dataset.ok = "false";
    els.providerLabel.textContent = "Runtime unreachable";
    setStatus(err instanceof Error ? err.message : String(err), "error");
  }
}

async function loadPersonas() {
  const data = await api("/v1/personas");
  personas = data.personas || [];
  renderPersonaOptions();
}

function personaPayload() {
  const current = selectedPersona();
  if (!current) throw new Error("Pick a persona first.");
  const persona = {
    id: current.id,
    display_name: els.personaName.value.trim() || current.display_name,
    system_prompt: els.systemPrompt.value.trim() || current.system_prompt,
    nuance_persona_id: current.nuance_persona_id || "mira",
  };
  if (!persona.system_prompt) throw new Error("System prompt is required.");
  return persona;
}

async function savePersona() {
  const persona = personaPayload();
  const saved = await api("/v1/personas", {
    method: "POST",
    body: JSON.stringify(persona),
  });
  const idx = personas.findIndex((p) => p.id === saved.id);
  if (idx >= 0) personas[idx] = saved;
  else personas.push(saved);
  renderPersonaOptions();
  els.personaSelect.value = saved.id;
  fillFormFromSelection();
  setStatus(`Saved “${saved.display_name}”.`, "ok");
  return saved;
}

async function mintSession() {
  const persona = personaPayload();
  return api("/v1/sessions", {
    method: "POST",
    body: JSON.stringify({
      end_user_id: "trainer-ui",
      provider: selectedProvider,
      persona,
      render_target: selectedProvider === "native" ? "metahuman" : "web_video",
    }),
  });
}

function showNativeTicket(ticket) {
  els.livelinkSubject.textContent = ticket.session_id || "session_id";
  els.ticketMeta.innerHTML = "";
  const rows = [
    ["Provider", ticket.provider],
    ["Session", ticket.session_id],
    ["Expires", ticket.expires_at || "—"],
    ["Live Link host", ticket.client_hints?.livelink_host || "—"],
    ["Live Link port", ticket.client_hints?.livelink_port || "—"],
    ["Blendshapes", ticket.client_hints?.blendshape_set || "—"],
  ];
  for (const [k, v] of rows) {
    const dt = document.createElement("dt");
    dt.textContent = k;
    const dd = document.createElement("dd");
    dd.textContent = String(v);
    els.ticketMeta.append(dt, dd);
  }
  els.nativeTicket.textContent = JSON.stringify(ticket, null, 2);
  els.nativeCard.classList.add("is-visible");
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

async function wireNuanceConversation() {
  const create = await loadNuanceSDK();
  conversation = create({
    mediaDevices: { cameraEnabled: false },
    token: async () => {
      const ticket = await mintSession();
      if (ticket.provider !== "nuance") {
        throw new Error(`Expected Nuance ticket, got “${ticket.provider}”.`);
      }
      if (!ticket.token) throw new Error("Session response missing token.");
      return ticket.token;
    },
  });

  conversation.onChange((event) => {
    if (event.type === "state-changed") {
      const state = conversation?.state || "idle";
      if (state === "connecting" || state === "queued") {
        setCallState(state === "queued" ? "Queued" : "Connecting", "preparing");
      } else if (state === "connected") {
        setCallState("Connected", "preparing");
      } else if (state === "failed") {
        setCallState("Failed", "ended");
        setStatus("Session failed. Check the API key and network.", "error");
        els.btnHang.disabled = true;
        els.btnStart.disabled = false;
      } else if (state === "disconnected") {
        setCallState("Ended", "ended");
        els.btnHang.disabled = true;
        els.btnStart.disabled = false;
      }
    }
    if (event.type === "avatar-preparing") {
      setCallState("Preparing avatar…", "preparing");
      setStatus("Nuance is warming up the persona (can take ~30s).", "");
    }
    if (event.type === "tracks-changed") {
      conversation?.avatar.videoTrack?.attach(els.video);
      conversation?.avatar.audioTrack?.attach(els.audio);
    }
    if (event.type === "avatar-presented") {
      setCallState("Live", "live");
      setStatus("Avatar is live. Speak when ready.", "ok");
      void conversation?.sendInterfaceEvent({
        type: "response.create",
        response: {
          instructions: "Greet the user briefly and ask how you can help train today.",
        },
      });
    }
    if (event.type === "session-ended") {
      setCallState("Ended", "ended");
      els.transcript.textContent += `\n(Conversation over: ${event.reason || "ended"})\n`;
      els.btnHang.disabled = true;
      els.btnStart.disabled = false;
    }
  });

  conversation.onInterfaceEvent((event) => {
    if (event.type === "session.output_transcript.delta") {
      els.transcript.textContent += String(event.delta ?? "");
    }
  });
}

async function startSession() {
  if (busy) return;
  busy = true;
  els.btnStart.disabled = true;
  els.nativeCard.classList.remove("is-visible");
  try {
    await savePersona().catch(() => {});

    if (selectedProvider === "native") {
      setCallState("Minting…", "preparing");
      setStatus("Minting native / MetaHuman ticket…", "");
      const ticket = await mintSession();
      showNativeTicket(ticket);
      setCallState("Ticket ready", "idle");
      setStatus("Native ticket ready for Live Link / MetaHuman.", "ok");
      els.transcript.textContent =
        "(Native path) No Nuance transcript — wire STT/LLM/TTS next, then stream ARKit-52 to Unreal.\n";
      els.btnStart.disabled = false;
      return;
    }

    if (!providerAvailable("nuance")) {
      throw new Error("Nuance Live is not configured. Set NUANCE_API_KEY on the server.");
    }

    els.transcript.textContent = "";
    setCallState("Connecting", "preparing");
    setStatus("Loading Nuance SDK + requesting session…", "");
    await wireNuanceConversation();
    els.btnHang.disabled = false;
    await conversation?.connect();
  } catch (err) {
    teardownConversation();
    setCallState("Idle", "idle");
    setStatus(err instanceof Error ? err.message : String(err), "error");
    els.btnStart.disabled = false;
  } finally {
    busy = false;
  }
}

async function hangUp() {
  setStatus("Hanging up…", "");
  teardownConversation();
  setCallState("Ended", "ended");
  setStatus("Session ended.", "");
}

els.personaSelect.addEventListener("change", fillFormFromSelection);
els.runtimeNuance.addEventListener("click", () => selectProvider("nuance"));
els.runtimeNative.addEventListener("click", () => selectProvider("native"));
els.btnSave.addEventListener("click", () => {
  void savePersona().catch((err) =>
    setStatus(err instanceof Error ? err.message : String(err), "error"),
  );
});
els.btnStart.addEventListener("click", () => void startSession());
els.btnHang.addEventListener("click", () => void hangUp());

training = initTraining({
  api,
  getPersonas: () => personas,
  getSelectedPersonaId: () => els.personaSelect.value,
  onPersonaSynced: (id) => {
    if ([...els.personaSelect.options].some((o) => o.value === id)) {
      els.personaSelect.value = id;
      fillFormFromSelection();
    }
  },
  onShowTrainee: () => trainee?.onShow(),
});

trainee = initTrainee({
  api,
  getPersonas: () => personas,
  getProviderInfo: () => providerInfo,
  loadNuanceSDK,
});

await loadProvider();
await loadPersonas().catch((err) =>
  setStatus(err instanceof Error ? err.message : String(err), "error"),
);
trainee?.updateRuntimeUI();

const params = new URLSearchParams(location.search);
const autostart = params.get("autostart");
if (autostart === "native" || autostart === "nuance") {
  selectProvider(autostart);
  await startSession();
}
