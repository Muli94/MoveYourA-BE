# 0002. Routing-attempt ledger as the first PostgreSQL feature

Status: accepted (2026-12-01, the owner left the choice to Claude)

## Context

The owner asked for the persistence stack end to end with an example feature that is not users (0001). The MVP has no
accounts (the app's `docs/product.md` D2), and the server must never store where a loop starts. Two real gaps exist that
a database can close without either: the routing quota counters are lost on every restart, and nobody can see how often
loop generation fails, which `docs/product.md` §6 and §11 need measured.

## Decision

- Domain `usage`: an `Attempt` (time, requested distance, outcome, duration) for every loop request that passed
  validation, whatever the result. Outcomes are a closed list (`served`, `no_route`, `distance_too_large`,
  `rate_limited`, `quota_exhausted`, `upstream_timeout`, `upstream_unavailable`, `canceled`), checked by the domain and
  by a `CHECK` constraint in `routing_attempts`.
- `loop.Service` records the attempt through its `AttemptRecorder` port after the provider answers. Recording never
  fails the request: an error is logged and the loop is still served. It uses its own 2 s deadline, so a client that
  hangs up still leaves a row (`canceled`).
- `GET /usage/daily?date=YYYY-MM-DD` returns the counts of one UTC day, every outcome present. It has no authentication:
  it exposes aggregate counts only. It stays open while the server runs on a laptop; before the first deploy reachable
  from the internet (D12) it gets protected or removed, which needs its own ADR.
- Stored: no coordinates, no seed, no client address, no request ID.

## Consequences

Easier:

- Failure rates by distance can be read from SQL during the proof of concept.
- A later change can seed the daily budget from the ledger, so a restart no longer resets it (not done here).

Harder:

- One `INSERT` per loop request on the request path.
- Anyone who can reach the server can read the daily counts until there is an admin authentication.
- A new outcome needs a migration as well as code.

## Alternatives

- **`route_feedback`** from the app's data model: needs walks and accounts that do not exist yet.
- **A generic `items` CRUD example**: exercises the stack but would be dead code the app never calls.
- **Metrics instead of a table**: the right tool once OpenTelemetry arrives, but counters in memory die with the process,
  which is the problem this solves.
