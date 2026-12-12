# 0001. Architecture, stack and tooling

Status: accepted (2026-12-01)

## Context

The server started on 2026-11-30 as a stateless routing proxy on the standard library only, in four flat packages
(the app repo's `adr/2026-11-30_routing-backend-in-go.md`, which still records why the backend is Go in its own repository).
On 2026-12-01 the owner adopted `AGENTS.md` as the way this backend is built and run, and decided:

- the full persistence stack from `AGENTS.md` now (PostgreSQL, pgx, sqlc, goose, testcontainers), with an example feature
  that is not users;
- OpenTelemetry later, when hosting (D12) is decided and there is somewhere to send traces;
- decisions about this backend are recorded here, in `docs/adr/`, from now on.

## Decision

- **Layout** as in `AGENTS.md` section 3: `cmd/api` (wiring only), `internal/app` (composition root, lifecycle),
  `internal/domain/<feature>` (no infrastructure imports), `internal/adapter/{http,ors,quota,postgres}`,
  `internal/platform/{logger,httpserver,postgres,ratelimit,requestid}`, `migrations/`, `sql/queries/`, `api/`, `deploy/`.
- **Domain** `loop`: validation rules, the `RouteProvider` and `AttemptRecorder` ports, the errors every adapter maps to.
  Domain `usage`: the routing-attempt ledger (0002).
- **Adapters**: `ors` is the anti-corruption layer for openrouteservice and maps its answers to `loop` errors;
  `quota` is a decorator around any `RouteProvider` that holds the upstream budget and the breaker;
  `http` holds DTOs, middleware (request ID, access log, recovery, request deadline, per-client limit) and the only mapping
  of domain errors to status codes; `postgres` implements repositories with sqlc.
- **Libraries**, exact versions: `github.com/jackc/pgx/v5` v5.13.0, `github.com/pressly/goose/v3` v3.30.2 (also used as a
  library by the integration tests), `github.com/testcontainers/testcontainers-go/modules/postgres` v0.45.0 (tests only).
  Configuration stays hand-written on `os.Getenv`; it is small and needs no library.
- **Tools** are pinned in a separate `tools.mod` and run with `go tool -modfile=tools.mod`: golangci-lint v2.15.0 (linters
  and the gofumpt and goimports formatters), govulncheck v1.10.0, sqlc v1.31.1, goose v3.30.2. A separate file keeps their
  hundreds of modules out of `go.mod` and out of `govulncheck`'s view of the server.
- **Go** 1.27 with `toolchain go1.27.4`. **PostgreSQL** 18.7. Runtime image `gcr.io/distroless/static-debian13:nonroot`.
- **Health**: `/healthz` is liveness and never touches the database; `/readyz` pings the database.
- **Not now**: OpenTelemetry (when D12 is decided), `chi` (the standard mux covers the routes), DI frameworks,
  an outbox (no broker).

## Consequences

Easier:

- Business rules are tested without network or database; the HTTP tests run the real services with an in-memory repository.
- A second routing provider, a cache or a retry is a new adapter or decorator; the domain does not change.
- Every tool version is the same on every machine and in CI without installing anything but Go and Docker.

Harder:

- The server needs PostgreSQL to start (`make db`, or `make up` for everything). `DATABASE_URL` is required.
- Integration tests need Docker.
- `go.sum` now carries the testcontainers tree (test-only; it is not linked into the binary).
- The app repo's ADR says "standard library only"; that point no longer holds and its status says so.

## Alternatives

- **Keep the flat stdlib-only layout and add PostgreSQL later, with accounts**: the owner chose the full scaffold now.
- **Tools in `go.mod` through `tool` directives**: simpler, but pulls the linters' dependency graph into the server's module.
- **Tools installed by hand or with Homebrew**: versions drift between machines and CI.
- **`caarlos0/env` for configuration**: one dependency to replace forty lines that already validate everything.
- **`http.TimeoutHandler`**: answers with its own body, which breaks the `{code, message}` envelope; a context deadline is used.
