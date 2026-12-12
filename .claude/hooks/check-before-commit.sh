#!/usr/bin/env bash
# PreToolUse (Bash): a `git commit` runs only after `make check` passes, plus `make test-integration` when the commit
# can touch the database packages (CLAUDE.md). Any other command passes through untouched.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

cmd=$(jq -r '.tool_input.command // empty')
grep -Eq '(^|[;&|(]|[[:space:]])git([[:space:]]+-[Cc][[:space:]]+[^[:space:]]+)*[[:space:]]+commit([[:space:]]|$)' <<<"$cmd" || exit 0

deny() {
	jq -n --arg r "$(printf '%s\n%s' "$1" "$(tail -n 60 <<<"${2:-}")")" \
		'{hookSpecificOutput: {hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: $r}}'
	exit 0
}

cd "$ROOT"
out=$(make check 2>&1) || deny "Commit refused: make check fails. Last lines:" "$out"

# Staged and unstaged tracked changes both count, since `git commit -a` takes the latter too.
touched=$( (git diff --cached --name-only; git diff --name-only) 2>/dev/null || true)
if grep -Eq "$INTEGRATION_RE" <<<"$touched"; then
	docker_up || deny "Commit refused: it touches the database packages and make test-integration needs Docker, which is not running."
	out=$(make test-integration 2>&1) || deny "Commit refused: make test-integration fails. Last lines:" "$out"
fi
exit 0
