#!/usr/bin/env bash
# PostToolUse (Edit|Write|MultiEdit): gofumpt + goimports on the Go file just edited, the same as `make fmt`.
set -euo pipefail
source "$(dirname "$0")/lib.sh"

file=$(jq -r '.tool_input.file_path // empty')
case "$file" in *.go) ;; *) exit 0 ;; esac
[ -f "$file" ] || exit 0
rel=$(relpath "$file")
case "$rel" in /* | internal/adapter/postgres/sqlcgen/*) exit 0 ;; esac

cd "$ROOT"
if ! out=$(go tool -modfile=tools.mod golangci-lint fmt "$rel" 2>&1); then
	# Exit 2 after a tool ran shows stderr to Claude; the edit itself stays.
	printf 'golangci-lint fmt failed on %s:\n%s\n' "$rel" "$out" >&2
	exit 2
fi
