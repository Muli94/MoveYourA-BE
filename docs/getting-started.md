# Getting started

How to get moveyoura-api running from a fresh clone, then check that it works. Part 1 is for people. Part 2 is for an
AI coding agent (Claude Code or another) working in this repository. The reference tables (endpoints, every variable,
every `make` target) are in the [README](../README.md).

Repository: `git@github.com:Muli94/MoveYourA-BE.git`. The app it serves is `git@github.com:Muli94/MoveYourA.git`.

---

## Part 1: for people

### 1. Install the prerequisites

| What   | Version                                  | Check            |
| ------ | ---------------------------------------- | ---------------- |
| Go     | 1.27 or newer                            | `go version`     |
| Docker | Docker Desktop, or colima on macOS       | `docker info`    |
| Git    | any recent version, with an SSH key on GitHub | `ssh -T git@github.com` |

Nothing else needs installing. Go downloads the exact toolchain pinned in `go.mod` (`toolchain go1.27.5`) by itself.
golangci-lint, govulncheck, sqlc and goose are pinned in `tools.mod` and `make` builds them the first time you use them.

### 2. Clone next to the app

Some docs refer to the app as `../MoveYourA`, so put both repositories in the same folder:

```sh
cd ~/Playground                      # or wherever MoveYourA lives
git clone git@github.com:Muli94/MoveYourA-BE.git moveyoura-api
cd moveyoura-api
```

### 3. Configure

```sh
cp .env.example .env
```

Open `.env` and set `ORS_API_KEY` to your openrouteservice key. The key is free from https://account.heigit.org.
`.env` is in `.gitignore`, so it is never committed. Without a key the server refuses to start and lists the problem
(unless `ORS_BASE_URL` points to a self-hosted openrouteservice).

If you want to try Profile and Ranking, also uncomment `AUTH_MODE=dev`. This setting is only for your own machine.

### 4. Start

Pick one of these two ways.

**A. Everything in Docker** (the simplest way):

```sh
make up        # PostgreSQL, the migrations and the server, detached, on :8080
make down      # stop it; the data stays in a Docker volume
```

**B. The server from source** (for working on the code: restart it with Ctrl+C, then `make run` again):

```sh
make db             # only PostgreSQL in Docker, on :5432
make migrate-up     # create or upgrade the schema
make run            # the server in the foreground, on :8080, reading .env
```

To start from an empty database: `docker compose -f deploy/docker-compose.yml down -v`. This deletes all local data.

### 5. Check that it works

```sh
curl -s localhost:8080/healthz          # 200: the process is up
curl -s localhost:8080/readyz           # 200: the database answers
curl -s -X POST localhost:8080/walks/loop -H 'Content-Type: application/json' -d @contract/loop-request.json
```

The last call should return a loop. A `{ code, message }` body means openrouteservice refused the request. Check the
key in `.env` and the server log.

To connect the app (simulator, emulator, phone): use the base URL table in the README.

### 6. Before you commit

```sh
make fmt                 # format
make check               # the gate: formatting, generated code, lint, unit tests with -race, govulncheck
make test-integration    # also needed when you touch adapter/postgres, platform/postgres or migrations/ (needs Docker)
```

Commit messages follow Conventional Commits (`feat:`, `fix:`, `refactor:`, `docs:`, `chore:`, `test:`).

### Troubleshooting

| Symptom                                                    | Cause and fix                                                          |
| ---------------------------------------------------------- | ---------------------------------------------------------------------- |
| `Cannot connect to the Docker daemon`                      | Docker is not running: start Docker Desktop, or `colima start`.        |
| Integration tests: `rootless Docker not found`             | testcontainers cannot find Docker. Start it. With colima also export `DOCKER_HOST=unix://$HOME/.colima/default/docker.sock` and `TESTCONTAINERS_DOCKER_SOCKET_OVERRIDE=/var/run/docker.sock`. |
| `port is already allocated` (5432 or 8080)                 | Another PostgreSQL or server is running. Stop it, or change `PORT` in `.env`. |
| The server exits at startup and lists variables            | A value in `.env` is missing or wrong. Fix what the message names.     |
| `POST /walks/loop` answers with an upstream error          | Wrong or spent openrouteservice key. The breaker then pauses calls for `BREAKER_COOLDOWN` (1h): restart the server after fixing the key. |
| `git push`: `Permission denied (publickey)`                | Your SSH key is not loaded: `ssh-add ~/.ssh/<your-github-key>`.        |
| `make check` fails on govulncheck in the standard library  | Bump the toolchain: `go get toolchain@go1.27.N`, and change `golang:` in `deploy/Dockerfile` to the same version. |

---

## Part 2: for an AI agent

Read [AGENTS.md](../AGENTS.md) (rules, layout, Definition of Done) and [CLAUDE.md](../CLAUDE.md) first. This part only
covers running and verifying the project.

### Ground rules

- **Secrets belong to the human.** Never ask for, read out, print, log or commit the contents of `.env`, an API key,
  a token or an SSH key. If `ORS_API_KEY` is missing, say so and stop: the human fills it in. Only ever create `.env` by
  copying `.env.example`, and never overwrite an existing `.env`.
- **Run everything through `make`.** Never install a tool by hand: use `go tool -modfile=tools.mod ...` via the
  Makefile targets.
- **Never call the real openrouteservice from a test.** Tests use a local `httptest.Server`. A manual `curl` against a
  server you started is fine, but it spends the human's daily quota, so make one call, not a loop.
- **Do not run `git push`, change remotes or touch the GitHub repository** without the human's explicit yes for that
  push.
- **Do not bypass the hooks** in `.claude/settings.json` (`--no-verify`, editing hook scripts, disabling them). If one
  refuses, report why and what the human has to do (usually: start Docker).

### Preflight (read-only; run these before anything else)

```sh
go version                 # Go is there; it fetches the toolchain from go.mod
docker info >/dev/null 2>&1 && echo docker-ok || echo docker-down
test -f .env && echo env-present || echo env-missing
git status --short && git log --oneline -5
```

- `docker-down`: unit work and `make check` still run. `make up`, `make db` and `make test-integration` do not, and
  neither does any commit that touches the database packages. Ask the human to start Docker. Do not try to start it
  yourself.
- `env-missing`: `cp .env.example .env` is allowed. Then tell the human that `ORS_API_KEY` needs filling in.

### Verify a change

| The change touches                                             | Run                                        |
| -------------------------------------------------------------- | ------------------------------------------ |
| anything                                                       | `make check`                               |
| `internal/adapter/postgres`, `internal/platform/postgres`, `migrations/` | `make check` and `make test-integration` |
| `sql/queries/` or a migration                                  | `make generate` first, never edit `sqlcgen/` by hand |
| a response field or an error code                              | `make contract`, plus every place AGENTS.md lists |

Report a failure with its output. Never call it "done" when a required step was skipped. Say which step was skipped
and why.

### Run the server and smoke-test it

Prefer the detached stack, because it does not block your shell:

```sh
make up                                            # returns once everything is healthy
curl -sf localhost:8080/healthz && curl -sf localhost:8080/readyz
curl -s -X POST localhost:8080/walks/loop -H 'Content-Type: application/json' -d @contract/loop-request.json
make down                                          # always stop what you started
```

`make run` stays in the foreground. If you need it, start it as a background task, stop it by its own task/process id
when you are done, and never stop processes you did not start. Never use `docker compose down -v` (it deletes the
human's local data) unless they ask for it.

### Hooks you will meet (Claude Code)

| When                        | What happens                                                                    |
| --------------------------- | ------------------------------------------------------------------------------- |
| editing `sqlcgen/`          | refused: run `make generate`                                                    |
| editing an existing migration | needs the human's yes: add a new migration instead                            |
| after editing a `.go` file  | the file is formatted automatically                                             |
| `git commit`                | `make check` (and integration tests for database packages) run first. The commit is refused if they fail, or if Docker is down when integration tests are needed. |
| end of turn                 | the same checks run if code changed. A failure sends you back to fix it, up to 3 times. |

### Finish

End each task with a short report: what changed, which decisions you made (and whether they need an ADR in
`docs/adr/`), what was verified and how, and what needs the human (Docker, a key, a push).
