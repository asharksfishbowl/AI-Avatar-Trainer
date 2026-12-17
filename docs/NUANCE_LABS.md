# Nuance Labs research notes

Sources: [docs.nuancelabs.ai](https://docs.nuancelabs.ai/) (Dec 2026 preview), platform quickstart, configure/tools pages.

> Spelling: the company/product is **Nuance Labs** / **Nuance Live** / **Nuplex** — not “Nurace”. Domains: `nuancelabs.ai`, `api.nuancelabs.ai`, `platform.nuancelabs.ai`.

## What they sell

**Nuance Live** embeds a live, face-to-face AI **persona** in a web page or native app. Under the hood is **Nuplex**, a full-duplex audiovisual model that listens and speaks in the same loop (audio + video in, audio + video out), rather than a bolted STT → LLM → TTS → lipsync chain.

You pick a **stock character** for look/voice and write a **prompt** for name, role, and facts. You can attach **tools** (your functions) the persona may call mid-call.

## Integration shape (maps cleanly to Go)

```
Browser/app  --session request-->  Your Go server  --nk_ key-->  api.nuancelabs.ai
Browser/app  <-- st_ token ------  Your Go server  <-- token --
Browser/app  -------- WebRTC + events (JS SDK) ------------->  Nuance
```

1. Keep `NUANCE_API_KEY` (`nk_…`) on the server only.
2. `POST https://api.nuancelabs.ai/session-tokens` with personality, tools, `end_user_id`, expressiveness.
3. Return `token` (`st_…`) + `expires_at` to the client.
4. Client uses `@nuancelabs/js-sdk` `createNuanceConversation({ token })` → connect → attach video/audio tracks.

This repo’s `internal/providers/nuance` implements step 2–3.

### Important configure fields

| Field | Role |
|-------|------|
| `personality.persona_id` | Visual/voice character (today: **Mira**; Sam/Sonia retired) |
| `personality.system_prompt` | Who it is / how it behaves |
| `interface_setup.delegation` | Your tools (`type: "responses"`) |
| `interface_setup.runtime_tools` | Built-ins: `stay_quiet`, `end_call`, `call_time` |
| `expressiveness` | Face/head motion 0–2 |
| `end_user_id` | Per-user policy isolation (send this) |

## Hard limits for our product

From Nuance’s own FAQ / docs:

| Capability | Status |
|------------|--------|
| Bring your own LLM | **As a tool only** — Nuance’s model still drives live conversation |
| Bring your own voice | **Not currently** |
| Bring your own avatar / MetaHuman | **Not currently** — face+voice+motion generated together |
| Custom faces | Only **by arrangement** (licensed talent), not self-serve upload |
| Languages | **English only** |
| Turn-taking | Fixed by Nuance (not configurable) |
| Pricing (reported) | ~**$0.10 / minute** credits; watermark until spend threshold |
| Preview | API/SDK may change; capacity limited |

## Why still integrate?

- Fastest path to a **natural** live talking face without building audiovisual ML.
- Fits our **trainer** concept: we own persona prompts, tools, curriculum, and eval; Nuance owns the AV runtime.
- Go is a good fit for the **token mint + auth + tool backends** Nuance expects on the server.

## When to leave Nuance for native

Choose `AVATAR_PROVIDER=native` when you need any of:

- Custom / branded likeness (with rights) or **MetaHuman**
- Custom voice / multilingual
- On-prem / no Nuance training-on-content terms
- Full control of turn-taking and latency budget

## References

- Overview: https://docs.nuancelabs.ai/
- Quickstart: https://docs.nuancelabs.ai/quickstart
- Conversation flow: https://docs.nuancelabs.ai/how-a-conversation-works
- Configure: https://docs.nuancelabs.ai/configure
- Tools: https://docs.nuancelabs.ai/tools
- Session tokens API: https://docs.nuancelabs.ai/reference/api/server/create-a-session-token
- JS SDK: `@nuancelabs/js-sdk`
