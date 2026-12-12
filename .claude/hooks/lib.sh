# Shared by the Claude Code hooks in this directory (sourced, not run). Works with macOS /bin/bash 3.2.

ROOT="${CLAUDE_PROJECT_DIR:-$(pwd)}"
STATE="$ROOT/.claude/state"

# Changes here also need `make test-integration` (CLAUDE.md); sql/queries feeds the postgres adapter through sqlc.
INTEGRATION_RE='^(internal/adapter/postgres|internal/platform/postgres|migrations|sql/queries)/'

# relpath prints a path relative to the project root, or the path unchanged when it lies outside it.
relpath() {
	case "$1" in
	"$ROOT"/*) printf '%s\n' "${1#"$ROOT"/}" ;;
	*) printf '%s\n' "$1" ;;
	esac
}

# changed_since prints the files `make check` cares about that are newer than $1; all of them when $1 is missing.
# Directories count too: their mtime moves when a file in them is created or deleted, which a deleted file cannot show.
changed_since() {
	local newer=()
	[ -e "$1" ] && newer=(-newer "$1")
	(cd "$ROOT" && find . \( -path ./.git -o -path ./.claude -o -path ./bin -o -name node_modules \) -prune -o \
		\( -type d -o -type f \( -name '*.go' -o -name '*.sql' -o -name 'go.mod' -o -name 'go.sum' -o -name 'tools.mod' \
		-o -name 'tools.sum' -o -name '*.yaml' -o -name '*.yml' -o -name '*.json' -o -name 'Makefile' \) \) \
		${newer[@]+"${newer[@]}"} -print | sed 's|^\./||')
}

docker_up() { docker info >/dev/null 2>&1; }
