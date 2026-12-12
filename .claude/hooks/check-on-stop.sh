#!/usr/bin/env bash
# Stop: when code changed since the last passing check, the turn ends only after `make check` passes, plus
# `make test-integration` when the database packages changed (CLAUDE.md, Definition of Done). Turns without code changes
# cost nothing. Blocks at most 3 times in a row, then lets the turn end and tells the user.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

session=$(jq -r '.session_id // "default"')
mkdir -p "$STATE"
stamp="$STATE/last-check"
istamp="$STATE/last-integration"
blocks="$STATE/blocks-$session"

[ -n "$(changed_since "$stamp")" ] || {
	rm -f "$blocks"
	exit 0
}
need_integration=$(changed_since "$istamp" | grep -E "$INTEGRATION_RE" || true)

# Taken before the checks, so a file edited while they run counts as changed next time.
start="$STATE/start-$session"
touch "$start"

block() {
	rm -f "$start"
	local n
	n=$(($(cat "$blocks" 2>/dev/null || echo 0) + 1))
	if [ "$n" -gt 3 ]; then
		rm -f "$blocks"
		jq -n --arg m "$1 still fails after 3 attempts; the turn ended anyway." '{systemMessage: $m}'
		exit 0
	fi
	echo "$n" >"$blocks"
	jq -n --arg r "$(printf '%s fails (Definition of Done in AGENTS.md). Fix it before finishing. Last lines:\n%s' "$1" "$(tail -n 60 <<<"$2")")" \
		'{decision: "block", reason: $r}'
	exit 0
}

out=$(cd "$ROOT" && make check 2>&1) || block "make check" "$out"

if [ -n "$need_integration" ]; then
	if docker_up; then
		out=$(cd "$ROOT" && make test-integration 2>&1) || block "make test-integration" "$out"
		cp "$start" "$istamp"
	else
		jq -n '{systemMessage: "make check passed, but the database packages changed and Docker is not running: make test-integration did not run."}'
	fi
fi

mv "$start" "$stamp"
rm -f "$blocks"
exit 0
