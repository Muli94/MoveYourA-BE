# moveyoura-api

The backend of MoveYourA (Rusz Dupę). The app sends its position and a distance; the server asks
[openrouteservice](https://openrouteservice.org) for a walking round trip and returns the loop. It keeps the
openrouteservice key out of the app, protects the shared quota, and records how every attempt ended
(no locations). How it is built and the rules for changing it: [AGENTS.md](AGENTS.md). Decisions: [docs/adr/](docs/adr/).

## Run locally

Step by step, with troubleshooting and the rules for AI agents: [docs/getting-started.md](docs/getting-started.md).

Needs Go and Docker. Put your openrouteservice key in `.env` first (`cp .env.example .env`, then fill in `ORS_API_KEY`).

```sh
make up                     # PostgreSQL, migrations and the server in Docker, on :8080
curl -s localhost:8080/healthz
curl -s -X POST localhost:8080/walks/loop -H 'Content-Type: application/json' -d @contract/loop-request.json
```

To run the server from source instead: `make db migrate-up run`.

Reaching it from the app:

| Where the app runs              | Base URL                                                               |
| ------------------------------- | ---------------------------------------------------------------------- |
| iOS simulator                   | `http://localhost:8080`                                                |
| Android emulator                | `http://10.0.2.2:8080`                                                 |
| A phone, anywhere (field tests) | an HTTPS tunnel, e.g. `cloudflared tunnel --url http://localhost:8080` |

Behind a tunnel every request comes from the tunnel's address, so `CLIENT_PER_MINUTE` becomes one shared limit.

## Endpoints

| Route               | What                                                                            |
| ------------------- | ------------------------------------------------------------------------------- |
| `POST /walks/loop`  | one loop; the app's contract: [contract/README.md](contract/README.md)          |
| `POST /walks`       | record a finished walk (signed in)                                              |
| `GET /me/profile`   | the Profile screen (signed in)                                                  |
| `GET /rankings/monthly` | the public monthly ranking of Pro members                                   |
| `GET /usage/daily`  | routing attempts of one UTC day by outcome (`?date=YYYY-MM-DD`), no auth        |
| `GET /healthz`      | liveness                                                                        |
| `GET /readyz`       | readiness: the database answers                                                 |

Schema of all of them: [api/openapi.yaml](api/openapi.yaml).

## Commands

| Command                 | Does                                                                     |
| ----------------------- | ------------------------------------------------------------------------ |
| `make check`            | the gate: formatting, generated code, lint, unit tests (`-race`), govulncheck |
| `make test`             | unit tests                                                               |
| `make test-integration` | everything, plus PostgreSQL tests in Docker (testcontainers)             |
| `make fmt`              | gofumpt + goimports                                                      |
| `make generate`         | sqlc code from `sql/queries/` and `migrations/`                          |
| `make migrate-up` / `migrate-down` / `migrate-status` | goose against `DATABASE_URL` from `.env` |
| `make db` / `up` / `down` | PostgreSQL only / the whole stack / stop it                            |
| `make run` / `build` / `image` | from source / `bin/api` / the Docker image                        |
| `make contract`         | rewrites `contract/*-response.json` after an intended change             |

Tools (golangci-lint, govulncheck, sqlc, goose) are pinned in `tools.mod`; `make` builds them on first use.

## Configuration

Environment variables only, validated at startup: a bad value stops the server with every problem listed.

| Variable              | Default                                  | Meaning                                              |
| --------------------- | ---------------------------------------- | ---------------------------------------------------- |
| `DATABASE_URL`        | required                                 | PostgreSQL connection string                         |
| `ORS_API_KEY`         | required for the hosted API              | openrouteservice key (account.heigit.org)            |
| `ORS_BASE_URL`        | `https://api.heigit.org/openrouteservice` | another value for a self-hosted instance (key optional) |
| `PORT`                | `8080`                                   |                                                      |
| `LOG_FORMAT`          | `json`                                   | `json` or `text`                                     |
| `LOG_LEVEL`           | `info`                                   | `debug`, `info`, `warn`, `error`                     |
| `SHUTDOWN_TIMEOUT`    | `15s`                                    | how long a stop waits for requests in flight         |
| `DATABASE_MAX_CONNS`  | `10`                                     | pool size                                            |
| `ORS_TIMEOUT`         | `12s`                                    | one routing call                                     |
| `ROUND_TRIP_POINTS`   | `3`                                      | points openrouteservice spreads a loop over          |
| `MIN_DISTANCE_METERS` | `1000`                                   |                                                      |
| `MAX_DISTANCE_METERS` | `100000`                                 | the hosted API caps round trips at 100 km            |
| `UPSTREAM_PER_MINUTE` | `30`                                     | routing calls per sliding minute                     |
| `UPSTREAM_PER_DAY`    | `900`                                    | routing calls per rolling 24 h                       |
| `BREAKER_COOLDOWN`    | `1h`                                     | pause after openrouteservice answers `403`           |
| `CLIENT_PER_MINUTE`   | `20`                                     | loop requests per client address per minute          |
| `AUTH_MODE`           | `none`                                   | `none` (nobody signs in) or `dev` (trusts `dev:<uuid>[:pro]` tokens; never on the internet) |
| `WALKS_PER_MINUTE`    | `10`                                     | walk uploads per walker per minute                   |
| `RANKING_PER_MINUTE`  | `30`                                     | ranking reads per client address per minute         |

## How it protects the quota

- Per client (TCP peer address): `CLIENT_PER_MINUTE` requests per sliding minute.
- Upstream: `UPSTREAM_PER_MINUTE` and `UPSTREAM_PER_DAY`, half of the hosted Standard plan as documented in 2026-09
  (40/min, 2000/day), so a restart that loses the counters still cannot exceed it. HeiGIT has since changed its quota
  structure: check your plan at account.heigit.org and adjust.
- When openrouteservice answers `403`, every call stops for `BREAKER_COOLDOWN`. A spent quota and an invalid key both
  answer `403`; the error log line carries the upstream message.

Counters live in memory: run exactly one instance. Coordinates are never logged or stored; a loop starts at someone's home.

## Layout

```
cmd/api/                    main: config → app.New → app.Run
internal/app/               composition root, graceful shutdown
internal/config/            environment variables and their validation
internal/domain/loop/       loop rules, ports, domain errors
internal/domain/usage/      routing-attempt ledger
internal/domain/account/    walker: display name, weekly goal, Pro
internal/domain/walk/       walk upload, plausibility, counting rules (dates, weeks, streaks)
internal/domain/ranking/    monthly ranking of Pro members
internal/domain/profile/    the Profile screen
internal/adapter/devauth/   development sign-in until the provider is chosen
internal/adapter/http/      routes, DTOs, middleware, error → status mapping
internal/adapter/ors/       openrouteservice client (anti-corruption layer)
internal/adapter/quota/     upstream budget and breaker around any route provider
internal/adapter/postgres/  repositories on sqlc (sqlcgen/ is generated)
internal/platform/          logger, httpserver, postgres pool + TxManager, ratelimit, requestid
migrations/  sql/queries/   goose migrations, sqlc queries
api/  contract/             OpenAPI; the app's contract and golden response
deploy/                     Dockerfile, docker-compose.yml
```

## Trying Profile and Ranking locally

With `AUTH_MODE=dev` in `.env` (`make run`, or `make up`):

```sh
curl -s -X POST localhost:8080/walks -H 'Authorization: Bearer dev:6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c:pro' \
  -H 'Content-Type: application/json' -d @contract/walk-request.json
curl -s localhost:8080/me/profile -H 'Authorization: Bearer dev:6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c:pro' -H 'X-Time-Zone: Europe/Warsaw'
curl -s 'localhost:8080/rankings/monthly?month=2026-12'
```

The example walk is from 1 December 2026: uploaded more than 7 days later it counts for the Profile but not the ranking.

## Claude Code hooks

`.claude/settings.json` holds the rules of CLAUDE.md as hooks (scripts in `.claude/hooks/`, state in `.claude/state/`):

| When                          | What                                                                                       |
| ----------------------------- | ------------------------------------------------------------------------------------------ |
| before an edit                | refuses edits to `sqlcgen/` (use `make generate`); an existing migration needs your yes    |
| after editing a `.go` file    | gofumpt + goimports on that file                                                           |
| at the end of a turn          | if code changed since the last pass: `make check`, plus `make test-integration` for the database packages; blocks up to 3 times |
| before `git commit`           | the same checks; the commit runs only when they pass                                       |

Without Docker the integration tests cannot run: the turn then ends with a warning, and a commit touching the database
packages is refused.

## Not decided yet

- Hosting (D12 in the app's `docs/product.md`): local only for now.
- OpenTelemetry: with hosting.
- Authentication for `/usage/daily`, and a client key or app attestation against abuse.
- The sign-in provider (the app's D1): `AUTH_MODE=dev` stands in for it, see `docs/adr/0003-profile-and-ranking.md`.
- Syncing Pro from the App Store and Google Play; account deletion, `PATCH /me`, `GET /me/walks`, display-name moderation.
