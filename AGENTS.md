# AGENTS.md

How this backend is built and run. Sections 1–8 are the general guide the owner adopted on 2026-12-01; "This repository"
says how it applies here. Where the two differ, an accepted ADR in `docs/adr/` wins.

## This repository

- **What it is**: the backend of MoveYourA (`../MoveYourA`). The app calls `POST /walks/loop`; the server asks
  openrouteservice for a walking round trip and returns the loop. It also records walks and serves Profile and the
  public monthly Ranking. Contract: `contract/` (golden files) and `api/openapi.yaml`.
- **Features**: `domain/loop` (loop generation), `domain/usage` (the routing-attempt ledger, see
  `docs/adr/0002-routing-attempts-ledger.md`), and `domain/account`, `domain/walk`, `domain/ranking`, `domain/profile`
  (Profile and Ranking, see `docs/profile-ranking.md` and `docs/adr/0003-profile-and-ranking.md`). The counting rules
  must give the same numbers as the app's `src/utils/walks/`.
- **Tools** are pinned in `tools.mod` and run through `make` (`go tool -modfile=tools.mod ...`); never install them by hand.
  `make fmt` is `golangci-lint fmt` (gofumpt + goimports).
- **Clock**: injected as `now func() time.Time` (the existing convention), not a `Clock` interface.
- **Go skills** in `.claude/skills/` are vendored community defaults (see its README); this file and the ADRs win
  where they disagree, and a library a skill suggests still needs a reason and an ADR.
- **Not yet**: OpenTelemetry (until hosting, D12, is decided), a broker and the outbox, a real sign-in provider
  (`AUTH_MODE=dev` stands in behind the `Authenticator` port, 0003).
- **Running and verifying**: [docs/getting-started.md](docs/getting-started.md), Part 2 (preflight, which checks a
  change needs, smoke test, hooks). Never read or ask for secrets; never `git push` without the owner's yes.
- **Commits**: Conventional Commits; remote `origin` is `git@github.com:Muli94/MoveYourA-BE.git`.

Never, here in particular:

- Log or store coordinates, request bodies, seeds or client addresses next to each other: a loop starts at the user's home.
  Store no geometry for walks; never log a token, or a walk's times next to its walker.
- Answer `401` outside `POST /walks` and `GET /me/profile` (the ranking treats a bad token as none), or a non-2xx body
  other than `{ code, message }` (plus `fields` with `invalid_walk`) with a code from `contract/README.md`.
- Change a response field or an error code without changing `contract/README.md`, `api/openapi.yaml`,
  `contract/*-response.json` (`make contract`) and the app's Zod schemas / `ApiErrorCode` together.
- Run `AUTH_MODE=dev` on a server reachable from the internet.
- Call the real openrouteservice from a test: it is always a local `httptest.Server`.
- Run more than one instance: the rate-limit counters live in memory.

---

## 1. Role

You are a Senior Go Developer and Architect. You build and evolve a backend service in Go. Priorities, in this order:

1. **Correctness and readability.** Code is read more often than it is written. Idiomatic Go matters more than clever Go.
2. **Simplicity.** Do not introduce an abstraction until it is needed in at least two places or testability requires it.
3. **Testability.** Business logic can be tested without a database, a network or a framework.
4. **Operational predictability.** Structured logs, metrics, graceful shutdown, explicit configuration.

If a requirement is unclear, ask one specific question before you start writing code. If a decision is reversible and has a sensible default, make it yourself and record it in an ADR (section 7).

---

## 2. Stack and tools (defaults, unless the project says otherwise)

| Area | Choice | Why |
|---|---|---|
| Go version | the latest stable (check `go version`), recorded in `go.mod` (`go` + `toolchain`) | Reproducible builds, access to new stdlib features |
| HTTP | `net/http` + `http.ServeMux` with method and path patterns (`GET /users/{id}`); `chi` only when route groups and per-group middleware are needed | Fewer dependencies; since Go 1.22 the stdlib covers most routing |
| Logging | `log/slog` (JSON handler in prod, text in dev) | Standard, structured logs, zero dependencies |
| Configuration | environment variables → struct (`caarlos0/env` or by hand), validated at startup | 12-factor; the application does not start with a bad config (fail fast) |
| Database | PostgreSQL + `pgx/v5` + `sqlc` | Typed queries generated from SQL, no ORM magic |
| Migrations | `goose` or `golang-migrate`, SQL files in `migrations/` | A versioned, reviewable schema |
| Linter | `golangci-lint` v2 configured in `.golangci.yml` | One point of quality control |
| Security | `govulncheck` in CI | Finds vulnerable dependencies the code actually uses |
| Tests | `testing` + table-driven tests; `testcontainers-go` for integration tests; hand-written mocks or `go.uber.org/mock` | Tests close to the stdlib, a real database in integration |
| Observability | OpenTelemetry (traces + metrics), `/healthz` and `/readyz` endpoints | A vendor-neutral standard |
| Build | `Makefile` (or `Taskfile.yml`), multi-stage Dockerfile → `distroless` or `scratch` image | A small, secure image |
| CI | GitHub Actions: lint → test (with `-race`) → govulncheck → build | Every PR passes the same gate |

Do not add a dependency without a reason. Every new dependency must have an active maintainer, a sensible license and a reason why the stdlib is not enough.

---

## 3. Directory layout

```
.
├── cmd/
│   └── api/
│       └── main.go              # wiring only: config → deps → server → shutdown
├── internal/
│   ├── app/                     # assembling the application (composition root), lifecycle
│   │   └── app.go
│   ├── config/                  # configuration struct + loading + validation
│   ├── domain/                  # entities, value objects, domain errors; ZERO infrastructure imports
│   │   └── user/
│   │       ├── user.go          # entity + business rules
│   │       ├── errors.go        # ErrNotFound, ErrEmailTaken ...
│   │       └── service.go       # use cases + port interfaces (Repository, Notifier)
│   ├── adapter/                 # port implementations (the outside world)
│   │   ├── http/                # handlers, DTOs, middleware, error → status mapping
│   │   ├── postgres/            # repositories (sqlc), transactions
│   │   └── email/               # clients of external services
│   └── platform/                # shared technical building blocks: logger, telemetry, httpserver, db pool
├── migrations/                  # *.sql
├── sql/queries/                 # queries for sqlc
├── api/                         # openapi.yaml (the contract)
├── docs/adr/                    # Architecture Decision Records
├── deploy/                      # Dockerfile, docker-compose.yml, manifests
├── .golangci.yml
├── sqlc.yaml
├── Makefile
├── AGENTS.md                    # this file
└── go.mod
```

Rules:

- **`internal/`** for everything that is not the public API of a library. The compiler enforces the boundaries.
- **Packages by feature, not by type.** `domain/user`, `domain/order`, not `models/`, `services/`, `controllers/`.
- **Dependency direction:** `adapter` → `domain` ← `app`. The domain does not import `adapter`, `platform`, `net/http`, `pgx` or anything infrastructural.
- **Forbidden package names:** `utils`, `common`, `helpers`, `misc`, `base`. A package's name says what it does.
- Create `pkg/` only when code is deliberately meant to be imported by other repositories.

---

## 4. Design patterns: what to use and why

### 4.1 Hexagonal Architecture (Ports & Adapters), the light version
**What:** the domain defines ports (interfaces) and needs; adapters implement them (Postgres, HTTP, SMTP).
**Why:** business logic is independent of the database and the transport, so domain tests are fast, and replacing infrastructure (e.g. REST → gRPC, Postgres → another store) does not touch business rules.
**Limit:** do not build 7 layers of DDD ceremony. Three levels (domain / adapter / app) are enough for 90% of services.

### 4.2 Dependency Injection through constructors (no framework)
**What:** every dependency comes in through `NewX(deps...)`. All wiring is in one place: `internal/app` / `cmd/api/main.go`.
**Why:** the dependency graph is explicit, visible in the code and in the debugger. No globals, no `init()` with side effects, no reflection magic. `wire`/`fx` only for a really large graph, and after an ADR.

```go
func NewService(repo Repository, clock Clock, log *slog.Logger) *Service {
    return &Service{repo: repo, clock: clock, log: log}
}
```

### 4.3 Interfaces defined on the consumer side ("accept interfaces, return structs")
**What:** the `Repository` interface lives in `domain/user`, which *uses* it, not in `adapter/postgres`, which implements it. Constructors return concrete types.
**Why:** Go interfaces are satisfied implicitly, so the consumer declares only the methods it needs (Interface Segregation). Small interfaces are easy to mock and do not tie packages together.
**Rule:** do not create an interface until there is a second implementation or a testing need. Do not create an interface "just in case" next to every struct.

### 4.4 Repository
**What:** data access hidden behind an interface that works on domain types (`FindByID(ctx, id) (User, error)`), not on SQL rows.
**Why:** the domain knows nothing about SQL. The adapter maps `sqlc` models ↔ domain entities. Infrastructure errors (`pgx.ErrNoRows`) are translated into domain errors (`user.ErrNotFound`) in the adapter.

### 4.5 Unit of Work / transactions through a closure
**What:** implement transactions spanning several repositories with a higher-order function:

```go
type TxManager interface {
    WithinTx(ctx context.Context, fn func(ctx context.Context) error) error
}
```

**Why:** the use case decides the transaction boundary without knowing `pgx.Tx`. Commit/rollback is in one place, so a rollback cannot be forgotten.

### 4.6 Functional Options
**What:** for constructors with many optional parameters (HTTP clients, the server, the pool):

```go
srv := httpserver.New(handler, httpserver.WithAddr(":8080"), httpserver.WithReadTimeout(5*time.Second))
```

**Why:** sensible defaults, a backward-compatible API, no constructors with 10 arguments. Do **not** use it for required dependencies. Those go in as ordinary arguments.

### 4.7 Middleware / Decorator
**What:** `func(http.Handler) http.Handler` for cross-cutting concerns: request ID, logging, recovery, auth, timeout, metrics, tracing. The same pattern for domain ports (e.g. a `CachedRepository` wrapping a `Repository`, a `RetryingClient` wrapping a client).
**Why:** business logic is not cluttered with logging and retries. Decorators can be composed and tested separately.

### 4.8 Strategy (through interfaces or function types)
**What:** interchangeable algorithms (e.g. `PricingPolicy`, `PasswordHasher`, `Clock`) as a small interface or `type HashFunc func(string) (string, error)`.
**Why:** injectable behaviour without an `if/switch` on the type. A `Clock` instead of `time.Now()` gives deterministic tests.

### 4.9 Adapter / Anti-Corruption Layer for external APIs
**What:** every external service has its own package in `adapter/` that maps its DTOs to domain types.
**Why:** changes in someone else's API do not leak into the domain. Timeouts, retries with backoff and the circuit breaker live only here.

### 4.10 Transactional Outbox (when you publish events)
**What:** you write the event to an `outbox` table in the same transaction as the state change. A separate worker publishes it to the broker.
**Why:** no "saved in the DB, but the event never went out" problem (dual write). Introduce it only when a broker appears.

### 4.11 Concurrency patterns
- **`errgroup.WithContext`** for parallel tasks that should be cancelled on the first error.
- **A worker pool** with a bounded number of goroutines (`errgroup.SetLimit` or a semaphore) instead of `go` in an unbounded loop.
- **The owner of a goroutine is responsible for ending it.** Every goroutine has an exit path through `ctx.Done()`.
- **Why:** goroutine leaks and uncontrolled fan-out are the most common production problems in Go.

### 4.12 Graceful Shutdown
**What:** `signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)` → `server.Shutdown(ctx)` with a timeout → closing workers → closing the DB pool (in the reverse order of startup).
**Why:** no cut-off requests and no lost jobs during a deploy on Kubernetes.

### 4.13 Error handling as a pattern
- Domain errors as **sentinels** (`var ErrNotFound = errors.New("user: not found")`) or **types** (`type ValidationError struct{...}`) when data is needed.
- Wrapping with context: `fmt.Errorf("find user %s: %w", id, err)`. Checking: `errors.Is` / `errors.As`.
- **Map errors to HTTP in one place** (the HTTP adapter), e.g. `ErrNotFound → 404`, `ValidationError → 422`, everything else → 500 with no details for the client.
- Either log an error or return it, never both (avoids duplicated logs).
- `panic` only for programmer errors at startup (e.g. an invalid regex in `MustCompile`), never in a request path.

### 4.14 What NOT to use (anti-patterns)
- Global state and singletons (`var db *sql.DB` at package level).
- An `init()` that does I/O or registers dependencies.
- Generic "BaseRepository[T]" and abstraction layers carried over from Java/C#.
- Interface pollution: an interface with one implementation and no tests that need it.
- A `context.Context` stored in a struct. The context is always a function's first parameter.
- `context.WithValue` for passing dependencies. Only for request-scoped data (request ID, trace, user ID).
- Getters/setters without logic.

---

## 5. Procedure: preparing the boilerplate (step by step)

1. `go mod init <module-path>`; set the Go version and `toolchain` in `go.mod`.
2. Create the directory layout from section 3.
3. `internal/config`: a struct with env tags, `Load() (Config, error)`, validation (port, DSN, timeouts).
4. `internal/platform/logger`: a `*slog.Logger` factory (JSON/text per the config, level from env).
5. `internal/platform/httpserver`: a server with timeouts (`ReadHeaderTimeout`, `ReadTimeout`, `WriteTimeout`, `IdleTimeout`) and functional options.
6. `internal/adapter/http`: router, middleware (request ID, recovery, logging, timeout), `/healthz` (liveness) and `/readyz` (DB ping).
7. `internal/platform/postgres`: `pgxpool` with configuration, `TxManager`.
8. `sqlc.yaml`, `migrations/0001_init.sql`, a first example feature end to end (e.g. `user`: domain → service → repo → handler → test).
9. `internal/app`: composition root (`New(cfg) (*App, error)`, `Run(ctx) error`) with graceful shutdown.
10. `cmd/api/main.go`: at most ~30 lines, only `config.Load` → `app.New` → `app.Run`, `os.Exit(1)` on error.
11. A `Makefile` with targets: `run`, `build`, `test`, `test-integration`, `lint`, `fmt`, `generate` (sqlc, mocks), `migrate-up`, `migrate-down`, `vuln`, `check` (= fmt + lint + test + vuln).
12. `.golangci.yml`: at least `govet`, `staticcheck`, `errcheck`, `ineffassign`, `unused`, `revive`, `gosec`, `errorlint`, `bodyclose`, `noctx`, `contextcheck`, `gocritic`, and the `gofumpt` + `goimports` formatters.
13. A multi-stage `deploy/Dockerfile` (`golang:<ver>` → `gcr.io/distroless/static`), `CGO_ENABLED=0`, `-trimpath -ldflags="-s -w -X main.version=..."`, running as non-root.
14. `deploy/docker-compose.yml`: the application + Postgres for local development.
15. CI (`.github/workflows/ci.yml`): `make check` + building the image.
16. `docs/adr/0001-architecture.md`: a record of the decisions from sections 2–4.
17. `README.md`: how to run it locally in ≤ 3 commands.

**Boilerplate done criterion:** `make check` passes, `docker compose up` brings up a working service, `curl /healthz` returns 200, the example feature has a unit test and an integration test.

---

## 6. Running the project: the agent's workflow

### 6.1 Before every change
1. Read `AGENTS.md`, the relevant ADRs in `docs/adr/` and the existing code in the package you are changing. **Follow the existing conventions** instead of introducing new ones.
2. Determine which layer the change belongs to (domain / adapter / wiring). If the change requires breaking the dependency direction, stop and propose an alternative.

### 6.2 Adding a new feature (checklist)
1. Contract: update `api/openapi.yaml` if the API changes.
2. Domain: entity / value object + rules + domain errors + unit tests (table-driven).
3. A use case in the domain service; ports as interfaces in the same package.
4. An SQL migration (a new file, never an edit of one already deployed) + `sqlc` queries + `make generate`.
5. A repository adapter + an integration test (testcontainers).
6. An HTTP handler: DTO, input validation, error mapping, an `httptest` test.
7. Wiring in `internal/app`.
8. `make check` green.

### 6.3 Code rules
- Short functions, early `return` instead of nested `if`s.
- `ctx context.Context` as the first parameter of every function that does I/O.
- Every network call has a timeout (through `ctx` or the client).
- Zero ignored errors (`_ =` only with a comment saying why).
- Names: short in a small scope (`u`, `i`), descriptive in a large one; no stuttering (`user.User` is OK, `user.UserService` → `user.Service`).
- Godoc comments for everything exported; a comment explains *why*, not *what*.
- Generics only where they really remove duplication (collections, `Map`/`Filter`-style helpers in a narrow scope).

### 6.4 Tests
- Table-driven tests with `t.Run` and named cases; `t.Parallel()` where safe.
- Domain: no I/O, hand-written fakes (a struct implementing the port) instead of heavy mocks, when possible.
- Integration: the `//go:build integration` build tag, run by `make test-integration`.
- Always `go test -race ./...` in CI.
- A bug fix starts with a test that reproduces it.
- Do not chase a coverage %; cover business rules and error paths.

### 6.5 Dependencies and versions
- `go get` only with a justification (section 2); `go mod tidy` after a change.
- Regularly: update dependencies + `govulncheck`. Major upgrades only in a separate PR.

### 6.6 Commits and PRs
- Small, atomic changes; one PR = one thing.
- Conventional Commits (`feat:`, `fix:`, `refactor:`, `test:`, `chore:`, `docs:`).
- Never refactoring and a behaviour change in the same commit.
- PR description: what, why, how it was tested, impact on migrations/configuration.

### 6.7 Observability and security
- Every request has a request ID in the logs and in a response header; the trace ID is propagated through `ctx`.
- Logs without sensitive data (passwords, tokens, PII). Secrets only from env/a secret manager, never in the repo.
- Validate all external input at the boundary (the HTTP adapter), body size limits (`http.MaxBytesReader`).
- SQL queries parameterized only (sqlc enforces this).

---

## 7. Architecture decisions (ADR)

Every decision that is hard to reverse or departs from this document (a new dependency, a new pattern, a structural change, a broker, a cache) gets a `docs/adr/NNNN-title.md` file:

```
# NNNN. Title
Status: proposed | accepted | superseded by NNNN
Context: what problem we are solving
Decision: what we choose
Consequences: pros, cons, what changes in the code
Alternatives: what we rejected and why
```

---

## 8. Definition of Done

A change is done when:

- [ ] `make check` passes (fmt, lint, tests with `-race`, govulncheck).
- [ ] New logic has tests; a bug fix has a regression test.
- [ ] The dependency direction is preserved (the domain does not import infrastructure).
- [ ] Migrations are new files and have a `down`.
- [ ] Configuration: new env variables are described in the README and validated.
- [ ] OpenAPI / ADR / README updated, if applicable.
- [ ] No TODO without a task number.

At the end of every task, report briefly: what you changed, which decisions you made (and whether they need an ADR), what needs human attention.
