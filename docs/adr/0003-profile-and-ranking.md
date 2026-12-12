# 0003. Profile and Ranking: walks, monthly totals and a sign-in port with a development mode

Status: accepted (2026-12-02, the owner chose the sign-in approach and the defaults for the open questions in the
conversation that built it)

## Context

The app has Profile and Ranking screens on a fixture (its `docs/product.md` §5, D13–D22). What the backend must provide
is in [`docs/profile-ranking.md`](../profile-ranking.md): counting rules that match the app's functions, time zones, a
data model, walk upload and three endpoints. Both screens need to know who the user is, but the sign-in provider (the
app's D1) is not chosen, and `AGENTS.md` said "not yet: authentication". The document leaves nine questions open (§9)
and Pro and the month (D22) undecided.

## Decision

**Sign-in behind a port.** The domain only ever sees an `account.User`; the HTTP adapter gets it from an
`Authenticator` (`Authenticate(ctx, token) (account.User, error)`). Two implementations, chosen by `AUTH_MODE`:

- `none` (default): nobody is signed in. `GET /me/profile` and `POST /walks` answer `401 unauthorized`, the ranking is
  anonymous.
- `dev` (`internal/adapter/devauth`): the bearer token `dev:<uuid>` signs in as that user, creating them on first use
  with the name `Walker <first 6 hex>`; `dev:<uuid>:pro` also gives them Pro for 30 days, and a token without `:pro`
  takes it away. It trusts the caller completely: the server logs a warning at startup, and it must never run where the
  internet can reach it.

The real provider replaces only the adapter (and maps its subject to a user id, likely with a new column). `401` is now
part of the contract, on the two authenticated routes only.

**Data** (`migrations/0002_profile_ranking.sql`): `users` (id, display name 2–30 characters, created at, weekly goal
15 000 m, `pro_until`), `walks` (as the document's §5, plus `flag_reason` and `ranked`), `monthly_totals` (one row per
user and month, updated in the same transaction as the walk; the ranking reads only it). No geometry anywhere.
Deleting a user cascades to their walks and totals. Not stored yet: `time_zone` and `locale` on the user, `avatar`.

**Defaults for the open questions** (§9 of the document), each a constant or a query that is easy to change:

1. Order within a tie: who reached the distance first (`monthly_totals.reached_at`), then user id. Places stay
   competition ranks (1, 2, 2, 4).
2. Plausibility (`internal/domain/walk/plausibility.go`): under 100 m is `under_minimum`; flagged when it starts or ends
   more than 5 minutes in the future, ends before it starts, lasts under a minute, averages under 1.5 or over 8 km/h,
   is longer than 1.5 × the loop or 110 km, or is the 11th counted walk of its local day. Flagged walks are stored with
   their reason and never count. The owner sees the status in the upload answer; the reason stays on the server.
3. Offline window: a counted walk changes its month's ranking only if it ended at most 7 days before the upload. Older
   walks still count for the Profile (all time, streaks, records), so a month is final 7 days after its last walk could
   have ended.
4. "Now" for Profile and the default ranking month: the `X-Time-Zone` request header (IANA name), UTC without it. Each
   walk's own date comes from its `timeZone`, fixed at upload.
5. Freshness: nothing is cached on the server. The anonymous ranking answer says `Cache-Control: public, max-age=60`;
   every signed-in answer is `private, no-store`, and the ranking varies on `Authorization` and `X-Time-Zone`.
6. Display name: 2–30 characters after collapsing whitespace, not unique. The profanity filter and renaming a reported
   user are not built (`PATCH /me` is "later" in the document).
7. Past months: `?month=YYYY-MM` reads any month; whether the app shows them is the app's call.
8. Public ranking: `RANKING_PER_MINUTE` (30) requests per client address per minute, every page alike. Hiding oneself
   is not built.
9. Pro and the month (D22): every counted walk of the month adds to the total, also from before buying Pro; the
   ranking shows the members whose Pro lasts past the moment of the request. A lapse mid-month hides the row until Pro
   is renewed, with the distance kept.

**Endpoints**: `POST /walks` (201 new, 200 repeat with the stored walk; 422 `invalid_walk` with `fields`; per-user limit
`WALKS_PER_MINUTE`, 10), `GET /me/profile`, `GET /rankings/monthly`. Shapes in `contract/` and `api/openapi.yaml`; the
answers are golden files the HTTP tests enforce. The average walk is rounded to whole metres (the app computes a
fraction). The ranking's cursor is opaque and is an offset today.

**Libraries**: `github.com/google/uuid` v1.6.0 becomes a direct dependency (it was already in the module graph through
pgx and testcontainers); sqlc maps `uuid` to it. `time/tzdata` is embedded in the binary, because the distroless image
has no zoneinfo and walks are cut on IANA zones.

## Consequences

Easier:

- The app can switch Profile and Ranking from the fixture to the API against a local server today, with `AUTH_MODE=dev`.
- Choosing the sign-in provider changes one adapter and the wiring, not the domain or the endpoints.
- The ranking is one indexed read per page; a user's place is one count.

Harder:

- `AUTH_MODE=dev` is an open door. Before the first deploy reachable from the internet (D12) a real provider replaces it.
- The Pro state is set only by dev tokens: syncing it from the stores (receipt validation or a service such as
  RevenueCat) needs its own ADR.
- Profile reads all of a user's counted walks per request; fine at this scale, a summary row if it gets slow.
- Account deletion, `PATCH /me`, `GET /me/walks` and moderation are not built.
- The binary is about 450 KiB larger (zoneinfo).

## Alternatives

- **Choose a provider now** (Supabase, Firebase, Clerk, own JWT): D1 is the owner's decision and not taken.
- **Build only the public ranking**: leaves Profile and uploads untestable end to end.
- **Compute the ranking from `walks` per request**: simpler schema, but a full scan per page of a public endpoint.
- **Keep the user's time zone on the user record**: one more write per request to keep it current; a header is
  stateless and the app always knows its zone.
- **Reject implausible walks with 422**: loses the evidence and makes later rule changes impossible to replay.
