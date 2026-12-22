import assert from "node:assert/strict";
import { test } from "node:test";
import { LIVE_UNREACHABLE, REGION_UNAVAILABLE, friendlyLiveError, isRegionBlocked, regionUnavailableMessage } from "../static/lib/live-errors.js";

/** Shaped like @nuancelabs/js-sdk's ApiError. */
function apiError(status, detail, body) {
  return Object.assign(new Error(detail), { name: "ApiError", status, body, code: body?.code ?? null });
}

test("Nuance region refusal is recognized from the SDK's ApiError", () => {
  assert.ok(isRegionBlocked(apiError(403, "blocked: region", { code: "legal_blocked", reason: "region" })));
  assert.ok(isRegionBlocked(apiError(403, "Forbidden", { reason: "region" })));
});

test("region refusal is recognized from the message alone", () => {
  assert.ok(isRegionBlocked(new Error("blocked: region")));
  assert.ok(isRegionBlocked("nuance: session-tokens 403: {\"code\":\"legal_blocked\"}"));
});

test("other 403s are not treated as a region block", () => {
  assert.ok(!isRegionBlocked(apiError(403, "accept the terms", { code: "legal_required" })));
  assert.ok(!isRegionBlocked(apiError(403, "paused", { code: "organization_paused" })));
  assert.ok(!isRegionBlocked(new Error("Microphone blocked")));
  assert.ok(!isRegionBlocked(null));
});

test("friendly messages replace raw Nuance errors", () => {
  assert.equal(friendlyLiveError(new Error("blocked: region")), REGION_UNAVAILABLE);
  assert.match(friendlyLiveError(apiError(409, "conflict")), /busy/);
  assert.match(friendlyLiveError(new Error("NotAllowedError")), /Microphone access/);
  assert.equal(friendlyLiveError(new Error("Failed to fetch")), LIVE_UNREACHABLE);
  assert.equal(friendlyLiveError(new TypeError("Failed to fetch")), LIVE_UNREACHABLE);
  assert.equal(friendlyLiveError(new Error("Load failed")), LIVE_UNREACHABLE);
  assert.equal(
    friendlyLiveError(new Error("Failed to fetch dynamically imported module: https://esm.sh/@nuancelabs/js-sdk@0.44.0")),
    LIVE_UNREACHABLE,
  );
  assert.equal(friendlyLiveError(new Error("something else")), "something else");
});

test("region refusal names the connection's region and a detected VPN", () => {
  const blocked = regionUnavailableMessage({
    region: "Illinois",
    region_code: "IL",
    country_code: "US",
    mobile: true,
    vpn: true,
  });
  assert.match(blocked, /appears to be in Illinois/);
  assert.match(blocked, /Mobile networks/);
  assert.match(blocked, /isn't offered in Illinois/);
  assert.match(blocked, /VPN or proxy appears to be on/);
  assert.match(blocked, /Turn it off/);
  assert.doesNotMatch(blocked, /change region/i);

  const allowedLookup = regionUnavailableMessage({
    region: "Nebraska",
    region_code: "NE",
    country_code: "US",
    mobile: true,
    vpn: false,
  });
  assert.match(allowedLookup, /appears to be in Nebraska/);
  assert.match(allowedLookup, /still refused/);
  assert.match(allowedLookup, /If a VPN is on, turn it off/);

  assert.equal(regionUnavailableMessage(null), REGION_UNAVAILABLE);
});
