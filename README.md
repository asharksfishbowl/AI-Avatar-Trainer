# AI Avatar Trainer

A white-label platform for **on-demand, self-paced training classes** taught by an AI instructor — built for law enforcement, law firms and corporate teams, and versatile enough for any organization to build its own courses.

A course is a sequence of chapters:

1. **Lessons** — narrated slides (or a pre-recorded video, e.g. a MetaHuman render) with captions and key points.
2. **Checkpoints** — a question answered by typing or speaking, graded against a rubric with specific feedback.
3. **Role-plays** — practice a hard conversation with an AI character, in text/voice or on live video.
4. **Certificate** — printable, with a unique ID and audit trail.

Learners can **ask the instructor** at any time (answers come only from the course material), or switch on a **live video instructor** that teaches and takes spoken questions.

## Status

Working end to end: sign-in and roles, multi-organization branding, course builder, learner player, grading, certificates, reports and CSV export. Compose and Azure store data in Postgres.

## Quick start (Docker)

```bash
cp .env.example .env
# Optional: NUANCE_API_KEY (live video avatar), ANTHROPIC_API_KEY (Claude grading)

docker compose up --build
# → http://127.0.0.1:8080
```

A **Demo Organization** with the *De-escalation and Difficult Conversations* course is created on first start. Compose also seeds these test accounts (`SEED_TEST_ACCOUNTS=true`):

| Role | Email | Password |
|------|--------|----------|
| Superadmin | `superadmin@demo.local` | `DemoSuperadmin1` |
| Admin | `admin@demo.local` | `DemoAdmin1234` |
| Manager | `manager@demo.local` | `DemoManager12` |
| Learner | `learner@demo.local` | `DemoLearner12` |

The sign-in page lists them when that flag is on. Turn it off for a real install.

Or: `make docker-up` / `make docker-down` / `make docker-logs`. Course data lives in the Postgres volume; `docker compose down -v` erases it.

## GitHub issues

When a collaborator opens an issue, [`.github/workflows/issue-agent.yml`](.github/workflows/issue-agent.yml) reads the issue and starts a Cursor cloud agent. The agent works on a branch and opens a pull request when the issue asks for a code change. Add the `no-agent` label to skip an issue. Issues from people outside the repository are left for a maintainer, who can start the same workflow by hand with the issue number.

The workflow needs a repository secret named `CURSOR_API_KEY`. Create the key in the Cursor dashboard under API Keys, and connect Cursor to this GitHub repository so the agent can clone it and open the pull request.

## Azure

`az login`, then `./scripts/azure-up.sh` (or `make azure-up`). That creates Container Apps + PostgreSQL Flexible Server. Later deploys: `./scripts/azure-deploy.sh`. GitHub Actions runs tests on pull requests and deploys `main`. See [docs/AZURE.md](docs/AZURE.md).

## Quick start (local Go)

```bash
cp .env.example .env
make run   # in-memory data unless DATA_DIR is set
```

## What you can do

| Area | Where |
|------|-------|
| Take a course | **Courses** → pick a course → choose your workplace track |
| Build or edit courses | **Course builder** (start from a template or blank) |
| Brand it | **Branding**: name, logo, theme, accent, page background, player frame background, light/dark |
| See results | **Reports**: completions, scores, CSV export, per-learner audit trail |

Tracks let one course serve several audiences; chapters can be limited to certain tracks (the starter course has different role-plays for police, law firms and corporate).

## AI engines

| Feature | Without keys | With keys |
|---------|--------------|-----------|
| Grading, Q&A, text role-play | Offline keyword rubric and scripted character | Claude (`ANTHROPIC_API_KEY`, default model `claude-haiku-5-5`) |
| Live video instructor / role-play | Not available | Nuance Live (`NUANCE_API_KEY`) |
| Narration and voice input | Browser speech (voice input needs Chrome or Edge) | same |

Rubric scores are always the weighted share of criteria met, so grades stay explainable. Keys stay on the server and are never sent to the browser.

Nuance limits to know about: one live conversation at a time until $10 has been spent, 60 minutes per conversation, $0.10 per minute, and a stock "mira" face only. Prompts are kept the same for every learner (learner details are sent at runtime) so Nuance's prompt review is not re-triggered.

## Configuration

See [.env.example](.env.example). Key settings: `UI_THEME` (default `blue`), `UI_MODE`, `DATA_DIR`, `DATABASE_URL`, `SEED_DEMO`, `SEED_TEST_ACCOUNTS`, `NUANCE_API_KEY`, `ANTHROPIC_API_KEY`, `LLM_MODEL`.

## API

```bash
curl -s localhost:8080/v1/config | jq .
curl -s localhost:8080/v1/orgs/demo/courses | jq '.courses[].title'
curl -s localhost:8080/v1/orgs/demo/report.csv
```

Main routes: `/v1/orgs`, `/v1/orgs/{org}/courses`, `/v1/courses/{id}`, `/v1/courses/{id}/enroll`, `/v1/enrollments/{id}` (plus chapter, ask, avatar and certificate actions), `/v1/orgs/{org}/report`. The original persona/session routes (`/v1/personas`, `/v1/sessions`, …) are still available for MetaHuman and custom integrations.

## MetaHuman

Pre-render lecture chapters with MetaHuman and paste the video URL into a lesson. Real-time MetaHuman (Pixel Streaming or Live Link) remains an optional later path via the `native` provider; see [docs/METAHUMAN.md](docs/METAHUMAN.md).

## More

- [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) — system design
- [docs/NUANCE_LABS.md](docs/NUANCE_LABS.md) — Nuance research and limits
- [docs/METAHUMAN.md](docs/METAHUMAN.md) — MetaHuman path
- [docs/AZURE.md](docs/AZURE.md) — Container Apps + Postgres deploy

## Layout

```
cmd/server/            HTTP server and wiring
internal/learning/     orgs, courses, enrollments, progress, reports, templates, JSON store
internal/brain/        Claude client + offline rubric (grading, Q&A, role-play)
internal/api/          HTTP handlers
internal/providers/    nuance | native | metahuman avatar backends
web/static/            UI (app.js, views/, lib/, styles.css)
```

## Tests

Go is not required on the host:

```bash
docker run --rm -v "$PWD":/src -w /src golang:1.22.12-alpine go test ./...
```

## License

TBD.
