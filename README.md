# AI Avatar Trainer

Go control plane for training and running conversational AI avatars — with a first-class option to **integrate [Nuance Labs](https://docs.nuancelabs.ai/) Nuance Live**, or run an **own-stack pipeline** that can drive **Unreal MetaHumans**.

## Status

Architecture + scaffold. Nuance session minting is implemented against the public preview API. Native STT/LLM/TTS and real Live Link encoding are stubs ready to wire.

## Quick start

```bash
cp .env.example .env
# For Nuance: set NUANCE_API_KEY=nk_…
# For local dry-run without Nuance:
#   AVATAR_PROVIDER=native

make run
# → http://localhost:8080/healthz
```

```bash
# List starter persona
curl -s localhost:8080/v1/personas | jq .

# Mint a session (requires NUANCE_API_KEY when provider=nuance)
curl -s -X POST localhost:8080/v1/sessions \
  -H 'content-type: application/json' \
  -d '{"end_user_id":"dev","persona":{"id":"coach-mira"}}' | jq .
```

## Providers

| `AVATAR_PROVIDER` | Use when | MetaHuman |
|-------------------|----------|-----------|
| `nuance` (default) | Fastest natural talking face via Nuance Live | No |
| `native` | Custom face/voice, on-prem, Unreal | Yes (Live Link) |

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
