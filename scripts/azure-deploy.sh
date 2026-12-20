#!/usr/bin/env bash
# Rebuild and roll out the existing Azure Container App.
# Does not create Postgres or rewrite stored secrets (database, Nuance, Anthropic).
#
# Usage:
#   ./scripts/azure-deploy.sh
#   AZURE_TAG=$(git rev-parse --short HEAD) ./scripts/azure-deploy.sh
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
cd "$ROOT"

RG="${AZURE_RG:-avatar-trainer}"
APP="${AZURE_APP:-avatar-trainer}"
IMAGE_NAME="${AZURE_IMAGE:-avatar-trainer}"
IMAGE_TAG="${AZURE_TAG:-$(git rev-parse --short HEAD)}"

need() { command -v "$1" >/dev/null || { echo "missing: $1" >&2; exit 1; }; }
need az
need docker

if docker info >/dev/null 2>&1; then
  docker_cmd() { docker "$@"; }
elif sudo docker info >/dev/null 2>&1; then
  docker_cmd() { sudo docker "$@"; }
else
  echo "Docker is not running or not reachable." >&2
  exit 1
fi

if ! az account show >/dev/null 2>&1; then
  echo "Not signed in to Azure." >&2
  exit 1
fi

if ! az containerapp show --name "$APP" --resource-group "$RG" >/dev/null 2>&1; then
  echo "Container App $APP was not found in $RG. Run ./scripts/azure-up.sh first." >&2
  exit 1
fi

SUB="$(az account show --query id -o tsv)"
ACR="${AZURE_ACR:-}"
if [[ -z "$ACR" ]]; then
  suffix="$(echo -n "$SUB$RG" | sha256sum | awk '{print substr($1,1,8)}')"
  ACR="avatart${suffix}"
fi

LOGIN_SERVER="$(az acr show --name "$ACR" --resource-group "$RG" --query loginServer -o tsv)"
IMAGE="${LOGIN_SERVER}/${IMAGE_NAME}:${IMAGE_TAG}"

echo "building $IMAGE"
az acr login --name "$ACR"
docker_cmd build -t "$IMAGE" -t "${LOGIN_SERVER}/${IMAGE_NAME}:latest" .
docker_cmd push "$IMAGE"
docker_cmd push "${LOGIN_SERVER}/${IMAGE_NAME}:latest"

# Image-only update keeps existing secrets and env vars, including NUANCE_API_KEY.
az containerapp update \
  --name "$APP" \
  --resource-group "$RG" \
  --image "$IMAGE" \
  --set-env-vars "SEED_TEST_ACCOUNTS=${SEED_TEST_ACCOUNTS:-true}" \
  --output none

FQDN="$(az containerapp show --name "$APP" --resource-group "$RG" --query properties.configuration.ingress.fqdn -o tsv)"
echo "deployed: https://${FQDN}"
echo "health:   https://${FQDN}/healthz"
