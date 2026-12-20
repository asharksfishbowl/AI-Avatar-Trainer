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

Redeploy after a code change by running the same script again. Set `POSTGRES_PASSWORD` on later runs so the existing database password is reused.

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
