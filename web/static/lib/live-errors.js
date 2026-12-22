// @ts-check
/** Classifies Nuance Live errors into messages a learner can act on. No DOM access, so Node can test it. */

export const REGION_UNAVAILABLE =
  "Live video isn't available in your region. Practice mode and Ask the instructor work everywhere — use those instead.";

export const LIVE_UNREACHABLE =
  "Live video couldn't connect from this network. Practice mode still works — use voice or text instead.";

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
