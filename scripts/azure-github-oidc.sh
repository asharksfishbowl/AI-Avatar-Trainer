#!/usr/bin/env bash
# Create or refresh the Entra app GitHub Actions uses to deploy this repo.
# Prints the three IDs to store as GitHub repository variables:
#   AZURE_CLIENT_ID, AZURE_TENANT_ID, AZURE_SUBSCRIPTION_ID
set -euo pipefail

APP_NAME="${AZURE_OIDC_APP:-avatar-trainer-github-ci}"
RG="${AZURE_RG:-avatar-trainer}"
REPO="${GITHUB_REPO:-asharksfishbowl/AI-Avatar-Trainer}"
ENVIRONMENT="${GITHUB_ENVIRONMENT:-production}"

need() { command -v "$1" >/dev/null || { echo "missing: $1" >&2; exit 1; }; }
need az

if ! az account show >/dev/null 2>&1; then
  echo "Not signed in to Azure. Run: az login" >&2
  exit 1
fi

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
  if az ad app federated-credential list --id "$APP_ID" --query "[?name=='$name'].name" -o tsv | grep -qx "$name"; then
    return
  fi
  az ad app federated-credential create --id "$APP_ID" --parameters "{
    \"name\": \"$name\",
    \"issuer\": \"https://token.actions.githubusercontent.com\",
    \"subject\": \"$subject\",
    \"audiences\": [\"api://AzureADTokenExchange\"]
  }" --output none
}

ensure_federated "github-main" "repo:${REPO}:ref:refs/heads/main"
ensure_federated "github-production" "repo:${REPO}:environment:${ENVIRONMENT}"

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
