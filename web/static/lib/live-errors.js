// @ts-check
/** Classifies Nuance Live errors into messages a learner can act on. No DOM access, so Node can test it. */

export const REGION_UNAVAILABLE =
  "Nuance refused live video for this connection's region. Nuance checks the internet address, which can differ from where you are on mobile data. If a VPN is on, turn it off and try again. Practice mode and Ask the instructor still work.";

export const LIVE_UNREACHABLE =
  "Live video couldn't connect from this network. Practice mode still works — use voice or text instead.";

/** US states and the Canadian province where Nuance Live is not offered. */
const NUANCE_BLOCKED = new Set(["US-IL", "US-CO", "US-CT", "US-TX", "CA-QC"]);

/**
 * Nuance refuses conversations from browsers in regions it isn't offered in:
 * 403 with code "legal_blocked" and reason "region". Its developer terms forbid
 * offering live video there, and retrying fails the same way.
 * @param {unknown} err
 */
export function isRegionBlocked(err) {
  const e = /** @type {any} */ (err);
  if (e?.status === 403 && (e.code === "legal_blocked" || e.body?.reason === "region")) return true;
  return /\blegal_blocked\b|blocked:\s*region/i.test(String(e?.message ?? err));
}

/**
 * Names the region this connection appears to be in. Nuance decides from the
 * internet address, which mobile data and a VPN can place somewhere else.
 * @param {{region?: string, region_code?: string, country_code?: string, vpn?: boolean, mobile?: boolean} | null | undefined} info
 */
export function regionUnavailableMessage(info) {
  const region = String(info?.region || "").trim();
  if (!region) return REGION_UNAVAILABLE;
  const code = String(info?.region_code || "").trim().toUpperCase();
  const country = String(info?.country_code || "").trim().toUpperCase();
  const place = country && code ? `${country}-${code}` : "";
  const parts = [`This connection appears to be in ${region}.`];
  if (info?.mobile) parts.push("Mobile networks can appear in a different region than where you are.");
  else parts.push("Nuance checks the internet address, which can differ from where you are.");
  if (NUANCE_BLOCKED.has(place)) parts.push(`Live video isn't offered in ${region}.`);
  else parts.push("Nuance still refused live video for this connection.");
  if (info?.vpn) parts.push("A VPN or proxy appears to be on. Turn it off and try again.");
  else parts.push("If a VPN is on, turn it off and try again.");
  parts.push("Practice mode and Ask the instructor still work.");
  return parts.join(" ");
}

/** @param {unknown} err */
export function friendlyLiveError(err) {
  if (isRegionBlocked(err)) return REGION_UNAVAILABLE;
  const msg = String(/** @type {any} */ (err)?.message || err);
  if (/** @type {any} */ (err)?.status === 409 || /409|concurren|busy|limit/i.test(msg))
    return "The live avatar is busy with another learner right now. Use voice/text practice instead, or try again in a minute.";
  if (/permission|NotAllowed|microphone/i.test(msg)) return "Microphone access is needed to talk with the avatar.";
  // Chrome reports a dropped or blocked request as "Failed to fetch". Safari says "Load failed".
  if (/failed to fetch|load failed|networkerror|network error/i.test(msg)) return LIVE_UNREACHABLE;
  return msg;
}
