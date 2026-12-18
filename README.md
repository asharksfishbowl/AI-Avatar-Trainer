# AI Avatar Trainer

Go control plane for training and running conversational AI avatars — with a first-class option to **integrate [Nuance Labs](https://docs.nuancelabs.ai/) Nuance Live**, or run an **own-stack pipeline** that can drive **Unreal MetaHumans**.

## Status

Architecture + scaffold. Nuance session minting is implemented against the public preview API. Native STT/LLM/TTS and real Live Link encoding are stubs ready to wire.

## Quick start (Docker)

```bash
cp .env.example .env
# Optional for live faces: set NUANCE_API_KEY=nk_… in .env

docker compose up --build
# → http://127.0.0.1:8080  (trainer UI)
# → http://127.0.0.1:8080/healthz
```

Or: `make docker-up` / `make docker-down` / `make docker-logs`.

## Quick start (local Go)

```bash
cp .env.example .env
# Optional for live faces: NUANCE_API_KEY=nk_…
# AVATAR_PROVIDER=both registers native always and Nuance when keyed

make run
# → http://localhost:8080  (trainer UI)
# → http://localhost:8080/healthz
```

Open the UI:

- **Studio** — freeform avatar sessions (Nuance Live or Native / MetaHuman)
- **Author** — curriculum (facts / style / scenarios / lessons), prompt preview, eval drills
- **Trainee** — pick a lesson; the avatar both chats **and** delivers the lesson step-by-step (with `advance_lesson` tools)

Curricula fold into every session prompt. Trainee sessions also inject the active lesson step and lesson tools.

```bash
# List starter persona
curl -s localhost:8080/v1/personas | jq .

# Mint Nuance (requires NUANCE_API_KEY)
curl -s -X POST localhost:8080/v1/sessions \
  -H 'content-type: application/json' \
  -d '{"end_user_id":"dev","provider":"nuance","persona":{"id":"coach-mira"}}' | jq .

# Mint native / MetaHuman ticket
curl -s -X POST localhost:8080/v1/sessions \
  -H 'content-type: application/json' \
  -d '{"end_user_id":"dev","provider":"native","render_target":"metahuman","persona":{"id":"coach-mira"}}' | jq .
```

## Providers

| `AVATAR_PROVIDER` | Behavior | MetaHuman |
|-------------------|----------|-----------|
| `both` (default) | Native always; Nuance if `NUANCE_API_KEY` set | Yes (native) |
| `nuance` | Default mint = Nuance (key required); native still registered | Yes (native) |
| `native` | Default mint = native; Nuance registered if key present | Yes |

See:

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — system design  
- [docs/NUANCE_LABS.md](docs/NUANCE_LABS.md) — Nuance research & limits  
- [docs/METAHUMAN.md](docs/METAHUMAN.md) — MetaHuman path  

## Layout

```
cmd/server/                 Go HTTP server
internal/providers/         nuance | native | metahuman
internal/persona/           persona registry
internal/training/          curriculum → prompts
docs/                       architecture + research
web/static/                 placeholder playground
```

## License

TBD.
