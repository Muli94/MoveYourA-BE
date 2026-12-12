# API contract

The contract between this server and the MoveYourA app. The files here are the source of truth for both sides:

- `loop-request.json`: an example `POST /walks/loop` body.
- `loop-response.json`: the exact response the server gives for that request against `internal/adapter/ors/testdata/round-trip.geojson`.
- `walk-request.json`: an example `POST /walks` body; `walk-response.json` is the answer to it.
- `profile-response.json`, `ranking-response.json`: the answers for a walker with that walk and three other ranked walkers (`internal/adapter/http/profile_ranking_test.go`).

`make contract` rewrites every `*-response.json`; `make test` fails when the server drifts from one.

The formal schema of every endpoint is [`api/openapi.yaml`](../api/openapi.yaml); this file is what the app relies on.

The app's tests should parse each `*-response.json` with its Zod schema (`LoopRouteRaw` and the ones for walks, profile and ranking), so a change on either side breaks a test.

## `POST /walks/loop`

Request (JSON, at most 4 KiB):

| Field            | Type             | Rule                                                      |
| ---------------- | ---------------- | --------------------------------------------------------- |
| `lat`            | number           | required, [-90, 90]                                       |
| `lon`            | number           | required, [-180, 180]                                     |
| `distanceMeters` | integer          | required, `MIN_DISTANCE_METERS`..`MAX_DISTANCE_METERS`    |
| `seed`           | integer          | optional, [0, 2147483647]; another seed gives another loop |
| `language`       | `"pl"` \| `"en"` | optional, default `"pl"`; language of `instructions`      |

Response `200`:

| Field             | Type                       | Meaning                                                         |
| ----------------- | -------------------------- | --------------------------------------------------------------- |
| `polyline`        | `[lon, lat][]`, 6 decimals | the loop, at least 2 points, first point = last point           |
| `distanceMeters`  | number                     | real length of the loop                                         |
| `durationSeconds` | number                     | estimated walking time                                          |
| `instructions`    | array                      | turn-by-turn steps, see below; provisional until the walk screen |
| `bbox`            | `[minLon, minLat, maxLon, maxLat]` | computed from `polyline`                                |

An instruction: `text` (in `language`), `type` (openrouteservice step type), `name` (street, `""` when unnamed), `distanceMeters`, `durationSeconds`, `wayPoints` (`[from, to]` indexes into `polyline`).

## Signing in

`GET /me/profile` and `POST /walks` need `Authorization: Bearer <token>`; `GET /rankings/monthly` reads it when present.
The sign-in provider is not chosen yet. With `AUTH_MODE=dev` the token is `dev:<uuid>` (a walker without Pro) or
`dev:<uuid>:pro` (with Pro for 30 days); the first use creates the walker. With the default `AUTH_MODE=none` nobody is
signed in. See `docs/adr/0003-profile-and-ranking.md`.

`X-Time-Zone: Europe/Warsaw` (the device's IANA zone) tells the server where "this week" and "this month" are cut;
without it, UTC.

## `POST /walks`

Records one finished walk (completed or ended early). Request (JSON, at most 4 KiB):

| Field                     | Type                              | Rule                                                  |
| ------------------------- | --------------------------------- | ----------------------------------------------------- |
| `clientWalkId`            | UUID string                       | required; made by the app, unique per walker          |
| `startedAt`, `endedAt`    | ISO 8601 with a zone              | required                                              |
| `timeZone`                | IANA name                         | required; the walk's date is cut in it, once          |
| `distanceMeters`          | integer                           | required, ≥ 0; distance actually walked               |
| `durationSeconds`         | integer                           | required, ≥ 0; time actually walked                   |
| `outcome`                 | `"completed"` \| `"ended_early"`  | required                                              |
| `requestedDistanceMeters` | integer                           | required, > 0; the distance picked on the wheel       |
| `routeDistanceMeters`     | integer                           | required, > 0; the generated loop's length            |

Response `201` (new) or `200` (this `clientWalkId` was uploaded before: the stored walk, nothing changes): the walk
with `id`, `localStartDate`, `status` and `month` (`YYYY-MM`), and `monthDistanceAddedMeters`, what it added to that
month's ranking. `status` is `counted`, `under_minimum` (under 100 m) or `flagged` (implausible: speed, length, time
or too many walks that day). Only `counted` walks count anywhere; the app must not show distance the server did not count.
A counted walk that ended more than 7 days before the upload counts for the Profile but adds nothing to the ranking.

## `GET /me/profile`

Everything the Profile screen shows; see `profile-response.json`. `ranking` is `null` when the walker is not ranked
this month (no Pro, or no counted distance). Every `records` field is `null` before the first counted walk.
`averageWalkMeters` is rounded to whole metres.

## `GET /rankings/monthly?month=YYYY-MM&limit=50&cursor=…`

Public. `month` defaults to the current month in `X-Time-Zone`; `limit` is 1–100, default 50; `cursor` is the previous
page's `nextCursor` (`null` on the last page). Only Pro members with a distance above 0 are ranked. Places are
competition ranks (1, 2, 2, 4); within a tie, whoever reached the distance first comes first.

`viewer` is `anonymous` (no valid token: an invalid one is not a `401` here), `free` (signed in, no Pro) or `pro`.
`currentWalkerEntry` is the caller's row for a ranked Pro caller, also when it is outside the page, and `null` otherwise.
The anonymous answer may be cached for 60 s (`Cache-Control: public`); signed-in answers are `private, no-store`.

## Errors

Every non-2xx body is `{ "code": string, "message": string }`, plus `fields` with `invalid_walk`. The app keys on `code`; `message` is for developers, never shown to users. Only `POST /walks` and `GET /me/profile` answer `401`.

| Status | `code`                 | When                                                                                  |
| ------ | ---------------------- | ------------------------------------------------------------------------------------- |
| 400    | `bad_request`          | invalid body, query or `X-Time-Zone`                                                  |
| 401    | `unauthorized`         | `POST /walks`, `GET /me/profile` without a valid token                                |
| 422    | `invalid_walk`         | `POST /walks` with invalid fields; `fields` maps each one to why                      |
| 400    | `distance_too_large`   | above `MAX_DISTANCE_METERS` (no routing call), or openrouteservice refuses the length |
| 422    | `no_route`             | no loop from this point (route or routable point not found); another seed may work    |
| 429    | `rate_limited`         | this client or walker, or the per-minute routing budget; `Retry-After` in seconds     |
| 503    | `quota_exhausted`      | the daily routing budget, or openrouteservice reported its quota spent; `Retry-After` |
| 502    | `upstream_unavailable` | routing failed or answered something unusable                                         |
| 504    | `upstream_unavailable` | routing timed out (`ORS_TIMEOUT`)                                                     |
| 500    | `internal`             | a bug in this server                                                                  |
| 404    | `not_found`            | no such route (not used by the app)                                                   |
| 503    | `not_ready`            | `GET /readyz` only: the database is unreachable                                       |

## `GET /healthz`, `GET /readyz`

`200 {"status":"ok"}` while the process runs; `/readyz` answers `200 {"status":"ready"}` when the database answers, `503 not_ready` otherwise.

Every response carries `X-Request-ID`, the ID in the server's log lines for that request.
