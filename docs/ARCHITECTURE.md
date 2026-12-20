# AI Avatar Trainer — Architecture

Go control plane for building, configuring, and running conversational AI avatars.
Two runtimes share one trainer API:

| Provider | What it is | Face / voice | MetaHuman |
|----------|------------|--------------|-----------|
| **`nuance`** | Integrate [Nuance Labs](https://docs.nuancelabs.ai/) Nuance Live (Nuplex) | Nuance stock personas (e.g. Mira); custom face/voice **not** self-serve | **No** — Nuance streams finished video |
| **`native`** | Own composed pipeline (STT → LLM → TTS → ARKit) | Your assets / models | **Yes** — Live Link into Unreal MetaHuman |

```
                    ┌─────────────────────────────────────┐
                    │         AI Avatar Trainer (Go)       │
                    │  personas · curriculum · sessions    │
                    └───────────────┬─────────────────────┘
                                    │ AvatarProvider
                 ┌──────────────────┴──────────────────┐
                 ▼                                     ▼
        ┌─────────────────┐                 ┌─────────────────────┐
        │ nuance provider │                 │   native provider   │
        │ POST /session-  │                 │ STT / LLM / TTS     │
        │ tokens (nk_…)   │                 │ + FaceDriver        │
        └────────┬────────┘                 └──────────┬──────────┘
                 │ st_… token                          │ ARKit-52
                 ▼                                     ▼
        ┌─────────────────┐                 ┌─────────────────────┐
        │ Browser JS SDK  │                 │ Web video worker OR │
        │ @nuancelabs/    │                 │ Unreal MetaHuman    │
        │ js-sdk + WebRTC │                 │ (Live Link)         │
        └─────────────────┘                 └─────────────────────┘
```

## Design goals

1. **Provider switch, not rewrite** — the server registry can expose **both** backends; `POST /v1/sessions` takes `provider: nuance|native`. `AVATAR_PROVIDER=both|nuance|native` sets the default. Persona + curriculum schemas stay shared.
2. **Secrets stay server-side** — Nuance `nk_…` keys never reach browsers; clients only get short-lived `st_…` tickets.
3. **Training ≠ model weights (for Nuance)** — You cannot fine-tune Nuplex. “Training” here means curated prompts, facts, tools, and eval scenarios. Native path can later add LoRA / preference data on the same curriculum schema.
4. **MetaHuman is a sink, not a Nuance feature** — Drive MetaHumans only on the native path via ARKit-52 → Live Link.

## Package map

```
cmd/server              HTTP entrypoint
internal/api            REST control plane
internal/config         Env config
internal/persona        In-memory persona registry (swap for DB later)
internal/training       Curriculum → system prompt rendering
internal/providers      AvatarProvider + FaceDriver interfaces
internal/providers/nuance     Nuance Live session minting
internal/providers/native     Own-stack session scaffolding
internal/providers/metahuman  Live Link FaceDriver stub + ARKit-52 names
web/static              Minimal playground shell
docs/                   Research + decisions
```

## HTTP surface (v1)

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/healthz` | Liveness + provider |
| `GET` | `/v1/provider` | Capabilities (custom face, MetaHuman, …) |
| `GET/POST` | `/v1/personas` | List / upsert persona specs |
| `GET/PUT` | `/v1/personas/{id}/curriculum` | Training pack (facts, style, scenarios) |
| `GET` | `/v1/personas/{id}/prompt-preview` | Base + curriculum → rendered system prompt |
| `POST` | `/v1/evals` | Score an assistant reply against a scenario |
| `GET` | `/v1/personas/{id}/lessons` | Lessons the avatar can deliver to trainees |
| `POST` | `/v1/trainee/sessions` | Start a trainee lesson (mints avatar ticket + lesson state) |
| `GET` | `/v1/trainee/sessions/{id}` | Lesson progress |
| `POST` | `/v1/trainee/sessions/{id}/advance` | Manual step advance |
| `POST` | `/v1/trainee/sessions/{id}/tools` | Avatar tool calls (`advance_lesson`, `lesson_status`) |
| `POST` | `/v1/sessions` | Mint a client session ticket (`provider`: `nuance` \| `native`); folds curriculum (+ optional lesson) into the prompt |

Example mint (Nuance):

```bash
curl -s -X POST localhost:8080/v1/sessions \
  -H 'content-type: application/json' \
  -d '{"end_user_id":"user_123","persona":{"id":"coach-mira"}}'
```

## Recommended build sequence

1. **Phase A — Nuance integration (fastest demo)**  
   API key → Go mint endpoint → thin web page with `@nuancelabs/js-sdk`. Prove persona prompts + tools.
2. **Phase B — Trainer UX**  
   Persist personas/curricula, scenario runner, transcript review.
3. **Phase C — Native pipeline**  
   Wire STT/LLM/TTS; emit ARKit-52; optional LiveKit room for web video.
4. **Phase D — MetaHuman**  
   Unreal 5.6+ project, Live Link subject = session id, pixel streaming or local PIE for QA.
5. **Phase E — Dual-mode product**  
   Same trainer UI; deploy with Nuance for web-only, native+MetaHuman for Unreal / branded likeness (with rights).

## Non-goals (now)

- Cloning arbitrary real people (blocked by Nuance policy; ethically/legal landmine on native too).
- Retraining Nuance’s audiovisual model.
- Shipping a full Unreal plugin in this repo’s first PR (interface + docs only).

## Course platform layer

On top of the avatar providers sits a multi-tenant course platform:

- `internal/learning` — organizations (with branding), courses (lesson / checkpoint / role-play chapters, audience tracks, instructor knowledge), enrollments with in-order gating, certificates, reports. Stored as `learning.json` in `DATA_DIR` (a Docker volume); the store sits behind a small `DB` type so it can move to Postgres.
- `internal/brain` — grading, instructor Q&A and role-play replies. Uses Claude when `ANTHROPIC_API_KEY` is set, and falls back to a deterministic keyword rubric otherwise (also used if the model call fails). Scores are always the weighted share of rubric criteria met.
- `internal/api/learning.go` — HTTP surface. `POST /v1/enrollments/{id}/avatar` mints a Nuance session for the instructor or a role-play character using a prompt that is identical for every learner; per-learner and per-chapter context is sent at runtime so Nuance's prompt review does not re-run.
- `web/static` — hash-routed UI. Lecture chapters are narrated slides or a pre-recorded video URL; the live avatar is used only for interactive parts.

Not yet built: authentication and roles, Postgres, real-time MetaHuman streaming.
