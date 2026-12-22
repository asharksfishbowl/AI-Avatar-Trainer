# Azure

Run the course platform on **Azure Container Apps** with **PostgreSQL Flexible Server**. HTTPS is terminated by Container Apps, so session cookies are marked `Secure` via `X-Forwarded-Proto`.

## What gets created

| Resource | Role |
|----------|------|
| Resource group `avatar-trainer` | Holds the stack (region default `centralus`) |
| Azure Container Registry | Stores the app image built from the repo `Dockerfile` |
| PostgreSQL Flexible Server (`Standard_B1ms`) | Users, orgs, courses, enrollments, sessions |
| Container Apps environment + app | Public HTTPS on port 8080, `/healthz` probes |

Postgres is reachable from Azure services (`0.0.0.0` firewall rule). The connection string uses `sslmode=require`.

## Deploy

```bash
az login
# Optional keys stay in the shell, not in git:
#   export NUANCE_API_KEY=nk_…
#   export ANTHROPIC_API_KEY=…
#   export BOOTSTRAP_ADMIN_EMAIL=you@example.com
#   export BOOTSTRAP_ADMIN_PASSWORD='at least 10 characters'

./scripts/azure-up.sh
```

The script prints the `https://….azurecontainerapps.io` URL. If you did not set `BOOTSTRAP_ADMIN_*`, the first visitor creates the platform administrator.

By default `SEED_TEST_ACCOUNTS=true`, so these logins are created if they do not already exist:

| Role | Email | Password |
|------|--------|----------|
| Superadmin | `superadmin@demo.local` | `DemoSuperadmin1` |
| Admin | `admin@demo.local` | `DemoAdmin1234` |
| Manager | `manager@demo.local` | `DemoManager12` |
| Learner | `learner@demo.local` | `DemoLearner12` |

Set `SEED_TEST_ACCOUNTS=false` on a real production install. Existing accounts are not deleted when the flag is turned off.

Redeploy after a code change with `./scripts/azure-deploy.sh`. That rebuilds the image and updates the Container App without recreating Postgres or rotating secrets. `./scripts/azure-up.sh` still works for a full stand-up; set `POSTGRES_PASSWORD` on later runs so the existing database password is reused.

## GitHub Actions

`.github/workflows/ci.yml` runs `go test ./...` (including Postgres), checks the issue-agent launcher, and builds the Docker image on every pull request and on `main`.

`.github/workflows/issue-agent.yml` starts a Cursor cloud agent when a collaborator opens an issue. It needs the `CURSOR_API_KEY` repository secret.

`.github/workflows/deploy.yml` deploys `main` (and manual runs) to the existing Container App with Azure OIDC. The workflow uses the Entra app `avatar-trainer-github-ci`. GitHub issues an immutable subject for this repository, so the federated credential includes the owner and repository IDs. Override the IDs with repository variables `AZURE_CLIENT_ID`, `AZURE_TENANT_ID`, and `AZURE_SUBSCRIPTION_ID` if you recreate that app. Refresh the identity with `./scripts/azure-github-oidc.sh`.

## Tear down

```bash
az group delete --name avatar-trainer --yes --no-wait
```

## Local vs Azure

| | Local Compose | Azure |
|--|---------------|--------|
| App | `ai-avatar-trainer:local` | Image in ACR |
| Database | `postgres:16-alpine` on the Compose network | Flexible Server |
| URL | http://127.0.0.1:8080 | https://\<app\>.\<region\>.azurecontainerapps.io |
