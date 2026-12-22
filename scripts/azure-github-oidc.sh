#!/usr/bin/env bash
# Create or refresh the Entra app GitHub Actions uses to deploy this repo.
# Prints the three IDs to store as GitHub repository variables:
#   AZURE_CLIENT_ID, AZURE_TENANT_ID, AZURE_SUBSCRIPTION_ID
#
# This repository was created after GitHub started issuing immutable OIDC
# subjects, so the federated credentials include the owner and repository IDs:
#   repo:OWNER@OWNER_ID/REPO@REPO_ID:ref:refs/heads/main
set -euo pipefail

APP_NAME="${AZURE_OIDC_APP:-avatar-trainer-github-ci}"
RG="${AZURE_RG:-avatar-trainer}"
REPO="${GITHUB_REPO:-asharksfishbowl/AI-Avatar-Trainer}"
ENVIRONMENT="${GITHUB_ENVIRONMENT:-production}"

need() { command -v "$1" >/dev/null || { echo "missing: $1" >&2; exit 1; }; }
need az
need curl
need python3

if ! az account show >/dev/null 2>&1; then
  echo "Not signed in to Azure. Run: az login" >&2
  exit 1
fi

REPO_JSON="$(curl -fsS "https://api.github.com/repos/${REPO}")"
OWNER_ID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["owner"]["id"])' <<<"$REPO_JSON")"
REPO_ID="$(python3 -c 'import json,sys; print(json.load(sys.stdin)["id"])' <<<"$REPO_JSON")"
OWNER="${REPO%%/*}"
REPO_NAME="${REPO##*/}"
SUBJECT_PREFIX="repo:${OWNER}@${OWNER_ID}/${REPO_NAME}@${REPO_ID}"

APP_ID="$(az ad app list --display-name "$APP_NAME" --query '[0].appId' -o tsv)"
if [[ -z "$APP_ID" ]]; then
  echo "creating app $APP_NAME"
  APP_ID="$(az ad app create --display-name "$APP_NAME" --sign-in-audience AzureADMyOrg --query appId -o tsv)"
fi

if ! az ad sp show --id "$APP_ID" >/dev/null 2>&1; then
  az ad sp create --id "$APP_ID" --output none
fi

ensure_federated() {
  local name="$1" subject="$2"
  local current
  current="$(az ad app federated-credential list --id "$APP_ID" --query "[?name=='$name'].subject | [0]" -o tsv)"
  if [[ "$current" == "$subject" ]]; then
    return
  fi
  if [[ -n "$current" ]]; then
    az ad app federated-credential delete --id "$APP_ID" --federated-credential-id "$name" --output none
    sleep 5
  fi
  az ad app federated-credential create --id "$APP_ID" --parameters "{
    \"name\": \"$name\",
    \"issuer\": \"https://token.actions.githubusercontent.com\",
    \"subject\": \"$subject\",
    \"audiences\": [\"api://AzureADTokenExchange\"]
  }" --output none
}

ensure_federated "github-main" "${SUBJECT_PREFIX}:ref:refs/heads/main"
ensure_federated "github-production" "${SUBJECT_PREFIX}:environment:${ENVIRONMENT}"

SUB="$(az account show --query id -o tsv)"
TENANT="$(az account show --query tenantId -o tsv)"
SCOPE="/subscriptions/${SUB}/resourceGroups/${RG}"

if ! az role assignment list --assignee "$APP_ID" --scope "$SCOPE" --query "[?roleDefinitionName=='Contributor'].id" -o tsv | grep -q .; then
  az role assignment create --assignee "$APP_ID" --role Contributor --scope "$SCOPE" --output none
fi

echo "AZURE_CLIENT_ID=$APP_ID"
echo "AZURE_TENANT_ID=$TENANT"
echo "AZURE_SUBSCRIPTION_ID=$SUB"
echo "Add those as GitHub Actions repository variables, then push to main or run the Deploy workflow."
