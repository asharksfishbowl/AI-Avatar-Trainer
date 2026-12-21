#!/usr/bin/env bash
# Stand up AI Avatar Trainer on Azure Container Apps + PostgreSQL Flexible Server.
#
# Prerequisites:
#   az login
#   Docker running locally (builds and pushes the image)
#
# Usage:
#   ./scripts/azure-up.sh
#   AZURE_LOCATION=eastus AZURE_RG=avatar-trainer ./scripts/azure-up.sh
#
# Optional env (never committed):
#   NUANCE_API_KEY, ANTHROPIC_API_KEY
#   BOOTSTRAP_ADMIN_EMAIL, BOOTSTRAP_ADMIN_PASSWORD
#   POSTGRES_PASSWORD   (generated if unset)
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

LOCATION="${AZURE_LOCATION:-centralus}"
RG="${AZURE_RG:-avatar-trainer}"
APP="${AZURE_APP:-avatar-trainer}"
ENV_NAME="${AZURE_ENV:-avatar-trainer-env}"
PG_SERVER="${AZURE_PG:-avatar-trainer-pg}"
PG_DB="${AZURE_PG_DB:-trainer}"
PG_USER="${AZURE_PG_USER:-trainer}"
IMAGE_NAME="${AZURE_IMAGE:-avatar-trainer}"
IMAGE_TAG="${AZURE_TAG:-$(git rev-parse --short HEAD)}"

need() { command -v "$1" >/dev/null || { echo "missing: $1" >&2; exit 1; }; }
need az
need docker
need openssl
need python3

# Current shells may not have picked up docker-group membership yet.
if docker info >/dev/null 2>&1; then
  docker_cmd() { docker "$@"; }
elif sudo docker info >/dev/null 2>&1; then
  docker_cmd() { sudo docker "$@"; }
else
  echo "Docker is not running or not reachable." >&2
  exit 1
fi

if ! az account show >/dev/null 2>&1; then
  echo "Not signed in to Azure. Run: az login" >&2
  exit 1
fi

SUB="$(az account show --query id -o tsv)"
echo "subscription: $SUB"
echo "region:       $LOCATION"
echo "resource grp: $RG"

az group create --name "$RG" --location "$LOCATION" --output none
az provider register --namespace Microsoft.App --output none
az provider register --namespace Microsoft.ContainerRegistry --output none
az provider register --namespace Microsoft.DBforPostgreSQL --output none
az provider register --namespace Microsoft.OperationalInsights --output none

# ACR names are global, 5-50 alphanumeric.
ACR="${AZURE_ACR:-}"
if [[ -z "$ACR" ]]; then
  suffix="$(echo -n "$SUB$RG" | sha256sum | awk '{print substr($1,1,8)}')"
  ACR="avatart${suffix}"
fi

if ! az acr show --name "$ACR" --resource-group "$RG" >/dev/null 2>&1; then
  echo "creating ACR $ACR"
  az acr create --name "$ACR" --resource-group "$RG" --sku Basic --admin-enabled true --output none
fi

LOGIN_SERVER="$(az acr show --name "$ACR" --resource-group "$RG" --query loginServer -o tsv)"
IMAGE="${LOGIN_SERVER}/${IMAGE_NAME}:${IMAGE_TAG}"

echo "building $IMAGE"
az acr login --name "$ACR"
docker_cmd build -t "$IMAGE" -t "${LOGIN_SERVER}/${IMAGE_NAME}:latest" .
docker_cmd push "$IMAGE"
docker_cmd push "${LOGIN_SERVER}/${IMAGE_NAME}:latest"

PG_PASS="${POSTGRES_PASSWORD:-}"
if [[ -z "$PG_PASS" ]]; then
  if az postgres flexible-server show --resource-group "$RG" --name "$PG_SERVER" >/dev/null 2>&1; then
    echo "Postgres $PG_SERVER exists; set POSTGRES_PASSWORD to reuse it." >&2
    exit 1
  fi
  PG_PASS="$(openssl rand -base64 24 | tr -d '/+=' | head -c 24)"
  echo "generated POSTGRES_PASSWORD (save this): $PG_PASS"
fi

if ! az postgres flexible-server show --resource-group "$RG" --name "$PG_SERVER" >/dev/null 2>&1; then
  echo "creating Postgres $PG_SERVER (this takes several minutes)"
  az postgres flexible-server create \
    --resource-group "$RG" \
    --name "$PG_SERVER" \
    --location "$LOCATION" \
    --admin-user "$PG_USER" \
    --admin-password "$PG_PASS" \
    --sku-name Standard_B1ms \
    --tier Burstable \
    --storage-size 32 \
    --version 16 \
    --public-access 0.0.0.0 \
    --yes \
    --output none
fi

if ! az postgres flexible-server db show \
  --resource-group "$RG" \
  --server-name "$PG_SERVER" \
  --name "$PG_DB" >/dev/null 2>&1; then
  echo "creating database $PG_DB"
  az postgres flexible-server db create \
    --resource-group "$RG" \
    --server-name "$PG_SERVER" \
    --name "$PG_DB" \
    --output none
fi

PG_FQDN="$(az postgres flexible-server show --resource-group "$RG" --name "$PG_SERVER" --query fullyQualifiedDomainName -o tsv)"
# URL-encode the password for DATABASE_URL.
PG_PASS_ENC="$(python3 -c 'import urllib.parse,sys; print(urllib.parse.quote(sys.argv[1], safe=""))' "$PG_PASS")"
DATABASE_URL="postgres://${PG_USER}:${PG_PASS_ENC}@${PG_FQDN}:5432/${PG_DB}?sslmode=require"

if ! az containerapp env show --name "$ENV_NAME" --resource-group "$RG" >/dev/null 2>&1; then
  echo "creating Container Apps environment $ENV_NAME"
  az containerapp env create \
    --name "$ENV_NAME" \
    --resource-group "$RG" \
    --location "$LOCATION" \
    --output none
fi

ACR_USER="$(az acr credential show --name "$ACR" --query username -o tsv)"
ACR_PASS="$(az acr credential show --name "$ACR" --query 'passwords[0].value' -o tsv)"

SECRET_ARGS=(
  "database-url=${DATABASE_URL}"
  "acr-password=${ACR_PASS}"
)
ENV_ARGS=(
  "HTTP_ADDR=:8080"
  "AVATAR_PROVIDER=both"
  "DATABASE_URL=secretref:database-url"
  "DATA_DIR=/data"
  "SEED_DEMO=${SEED_DEMO:-true}"
  "SEED_TEST_ACCOUNTS=${SEED_TEST_ACCOUNTS:-true}"
  "UI_THEME=${UI_THEME:-blue}"
  "UI_MODE=${UI_MODE:-light}"
  "LLM_MODEL=${LLM_MODEL:-claude-haiku-5-5}"
)

existing_secret() {
  az containerapp secret list --name "$APP" --resource-group "$RG" --query "[?name=='$1'].name" -o tsv 2>/dev/null || true
}

if [[ -n "${NUANCE_API_KEY:-}" ]]; then
  SECRET_ARGS+=("nuance-api-key=${NUANCE_API_KEY}")
  ENV_ARGS+=("NUANCE_API_KEY=secretref:nuance-api-key")
elif [[ -n "$(existing_secret nuance-api-key)" ]]; then
  ENV_ARGS+=("NUANCE_API_KEY=secretref:nuance-api-key")
fi
if [[ -n "${ANTHROPIC_API_KEY:-}" ]]; then
  SECRET_ARGS+=("anthropic-api-key=${ANTHROPIC_API_KEY}")
  ENV_ARGS+=("ANTHROPIC_API_KEY=secretref:anthropic-api-key")
elif [[ -n "$(existing_secret anthropic-api-key)" ]]; then
  ENV_ARGS+=("ANTHROPIC_API_KEY=secretref:anthropic-api-key")
fi
if [[ -n "${BOOTSTRAP_ADMIN_EMAIL:-}" && -n "${BOOTSTRAP_ADMIN_PASSWORD:-}" ]]; then
  SECRET_ARGS+=("bootstrap-admin-password=${BOOTSTRAP_ADMIN_PASSWORD}")
  ENV_ARGS+=("BOOTSTRAP_ADMIN_EMAIL=${BOOTSTRAP_ADMIN_EMAIL}")
  ENV_ARGS+=("BOOTSTRAP_ADMIN_PASSWORD=secretref:bootstrap-admin-password")
fi

if az containerapp show --name "$APP" --resource-group "$RG" >/dev/null 2>&1; then
  echo "updating Container App $APP"
  az containerapp registry set \
    --name "$APP" \
    --resource-group "$RG" \
    --server "$LOGIN_SERVER" \
    --username "$ACR_USER" \
    --password "$ACR_PASS" \
    --output none
  az containerapp secret set \
    --name "$APP" \
    --resource-group "$RG" \
    --secrets "${SECRET_ARGS[@]}" \
    --output none
  az containerapp update \
    --name "$APP" \
    --resource-group "$RG" \
    --image "$IMAGE" \
    --set-env-vars "${ENV_ARGS[@]}" \
    --output none
else
  echo "creating Container App $APP"
  az containerapp create \
    --name "$APP" \
    --resource-group "$RG" \
    --environment "$ENV_NAME" \
    --image "$IMAGE" \
    --target-port 8080 \
    --ingress external \
    --min-replicas 1 \
    --max-replicas 2 \
    --cpu 0.5 \
    --memory 1.0Gi \
    --registry-server "$LOGIN_SERVER" \
    --registry-username "$ACR_USER" \
    --registry-password "$ACR_PASS" \
    --secrets "${SECRET_ARGS[@]}" \
    --env-vars "${ENV_ARGS[@]}" \
    --output none
fi

# Liveness/readiness on the existing /healthz route.
az containerapp update \
  --name "$APP" \
  --resource-group "$RG" \
  --set \
    "properties.template.containers[0].probes=[{type:Liveness,httpGet:{path:'/healthz',port:8080},periodSeconds:15},{type:Readiness,httpGet:{path:'/healthz',port:8080},periodSeconds:10}]" \
  --output none 2>/dev/null || true

FQDN="$(az containerapp show --name "$APP" --resource-group "$RG" --query properties.configuration.ingress.fqdn -o tsv)"
echo
echo "deployed: https://${FQDN}"
echo "health:   https://${FQDN}/healthz"
echo "Open the URL to create the first administrator if BOOTSTRAP_ADMIN_* was not set."
