#!/usr/bin/env bash
# Offline checks for scripts/launch-issue-agent.sh. gh and curl are stubbed.
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
STUB="$(mktemp -d)"
trap 'rm -rf "$STUB"' EXIT

cat >"$STUB/gh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
if [[ "${1:-}" == "api" && "${2:-}" == "--paginate" ]]; then
  printf '[%s]\n' "${STUB_COMMENTS:-[]}"
  exit 0
fi
if [[ "${1:-}" == "api" && "${2:-}" == repos/*/issues/*/comments ]]; then
  printf '%s\n' "$*" >>"${STUB_COMMENTS_LOG}"
  printf '{}\n'
  exit 0
fi
if [[ "${1:-}" == "api" && "${2:-}" == repos/*/issues/* ]]; then
  printf '%s\n' "$STUB_ISSUE"
  exit 0
fi
echo "unexpected gh invocation: $*" >&2
exit 1
EOF

cat >"$STUB/curl" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail
out=""
while [[ $# -gt 0 ]]; do
  case "$1" in
    -o) out="$2"; shift 2 ;;
    -w|-u|-H|--data) shift 2 ;;
    -sS) shift ;;
    *) shift ;;
  esac
done
printf '%s' '{"agent":{"id":"bc-test","url":"https://cursor.com/agents/bc-test"}}' >"$out"
printf '201'
EOF
chmod +x "$STUB/gh" "$STUB/curl"

export PATH="$STUB:$PATH"
export GITHUB_REPOSITORY="asharksfishbowl/AI-Avatar-Trainer"
export ISSUE_NUMBER=12
export STUB_COMMENTS_LOG="$STUB/comments.log"
export STUB_COMMENTS='[]'

issue() {
  STUB_ISSUE="$(jq -nc \
    --arg title "$1" \
    --arg body "$2" \
    --arg association "$3" \
    --arg labels "$4" \
    '{
      title: $title,
      body: $body,
      html_url: "https://github.com/asharksfishbowl/AI-Avatar-Trainer/issues/12",
      author_association: $association,
      labels: (if $labels == "" then [] else [{name: $labels}] end)
    }')"
  export STUB_ISSUE
}

fail() { echo "FAIL: $*" >&2; exit 1; }

issue "Add a dark logo" "Please add a dark-mode logo." OWNER ""
payload="$(DRY_RUN=1 "$ROOT/scripts/launch-issue-agent.sh")"
jq -e '.autoCreatePR == true and .repos[0].startingRef == "main"' >/dev/null <<<"$payload" || fail "payload missing launch fields"
jq -e '.prompt.text | contains("Fixes #12") and contains("dark-mode logo")' >/dev/null <<<"$payload" || fail "prompt missing issue text"

issue "External request" "Change the homepage." NONE ""
out="$(DRY_RUN=1 "$ROOT/scripts/launch-issue-agent.sh")"
[[ "$out" == *"not a repository collaborator"* ]] || fail "expected collaborator skip, got: $out"

issue "Skip me" "Do not run." OWNER "no-agent"
out="$(DRY_RUN=1 "$ROOT/scripts/launch-issue-agent.sh")"
[[ "$out" == *"labeled no-agent"* ]] || fail "expected no-agent skip, got: $out"

issue "Manual outside issue" "Please fix the header." NONE ""
payload="$(REQUIRE_TRUSTED_AUTHOR=0 DRY_RUN=1 "$ROOT/scripts/launch-issue-agent.sh")"
jq -e '.prompt.text | contains("Please fix the header.")' >/dev/null <<<"$payload" || fail "manual run should accept an outside issue"

issue "Already started" "Again." OWNER ""
STUB_COMMENTS='[{"body":"Started <!-- cursor-issue-agent -->"}]'
out="$(DRY_RUN=1 "$ROOT/scripts/launch-issue-agent.sh")"
[[ "$out" == *"already started"* ]] || fail "expected idempotent skip, got: $out"
STUB_COMMENTS='[]'

issue "Launch" "Implement the change." COLLABORATOR ""
CURSOR_API_KEY=test-key "$ROOT/scripts/launch-issue-agent.sh" >/dev/null
grep -q 'cursor-issue-agent' "$STUB_COMMENTS_LOG" || fail "launch did not comment on the issue"

if CURSOR_API_KEY= "$ROOT/scripts/launch-issue-agent.sh" >/dev/null 2>"$STUB/missing.err"; then
  fail "missing API key should fail"
fi
grep -q 'CURSOR_API_KEY is not set' "$STUB/missing.err" || fail "missing key error was unclear"

echo "launch-issue-agent checks passed"
