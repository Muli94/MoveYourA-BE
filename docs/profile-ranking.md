# Profile and Ranking: what the backend needs

**Status:** built in this repository, 2026-12-02, with a development sign-in in place of the provider. The answers to the open questions (§9) and what is still missing are in [ADR 0003](adr/0003-profile-and-ranking.md); the exact shapes are in [`contract/`](../contract/README.md). This document stays as the original requirements.
**Audience:** whoever builds the backend in its own repository. This document is the contract the app expects; the backend's stack, hosting and auth provider are decided there (product.md D1, D8). Paths under `src/` and `.claude/` are in the app repository, `../MoveYourA`.
**Product spec:** [product.md](../../MoveYourA/docs/product.md) (app repository) §5 "Profile and Ranking" and decisions D13–D22 (§14). Where this document and product.md disagree on behaviour, product.md wins; on fields and endpoints, this document is the proposal to agree on.

## 1. Where the app is today

The app has Profile and Ranking screens running on a **fixture**: a list of invented walks for the current user and a monthly distance for about 55 other walkers (`src/utils/walks/fakeWalkData.ts`). Pure functions in `src/utils/walks/` turn that into everything on screen. Their tests are the executable version of the counting rules in §3; the backend must produce the same numbers.

When the backend exists, the app replaces the fixture with API calls and keeps the screens. That switch needs, on the app side: an API client, TanStack Query hooks and Zod schemas (`.claude/rules/data-layer.md`), loading and error states, and an ADR. The fake data never ships in a published build (D15).

## 2. Prerequisites

Profile and Ranking need to know who the user is, so they arrive with **accounts** (product.md §9, D2):

- Sign-in (D1). Profile is behind the login wall: signed-out users see its button disabled, and its endpoints require an authenticated user. **Ranking is public** (D19): `GET /rankings/monthly` also answers without a token, and the app shows a sign-in invitation in place of the user's own row.
- Store requirements that come with accounts: Sign in with Apple whenever Google is offered, account deletion from inside the app (Google Play also needs a web link).
- A display name per user. The app shows it in Ranking to everyone, so it needs a length limit and moderation (§7).

## 3. Counting rules

These must match the app exactly. Each rule names the app function that implements it.

| Rule                 | Definition                                                                                                                                                                                                                 | App reference                              |
| -------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------ |
| Counted walk         | Every walk the user started, completed or ended early, with the distance actually walked. Walks under **100 m** are ignored everywhere                                                                                     | `isCountedWalk`, `MIN_COUNTED_WALK_METERS` |
| Local date of a walk | The calendar date of the walk's start **in the user's time zone at that moment**. Weeks and months are cut on it (§4)                                                                                                      | `startOfWeek`, `startOfMonth`              |
| Week                 | Monday to Sunday                                                                                                                                                                                                           | `startOfWeek`                              |
| Month                | Calendar month                                                                                                                                                                                                             | `startOfMonth`                             |
| Ranked               | A user is in a month's ranking only while they have **Pro** (D19) and with a counted distance above 0 in that month. Whether walks from before buying Pro count, and what a lapse mid-month does, is open (product.md D22) |
| Place                | Standard competition ranking: equal distances (in metres) share a place and the next place skips (1, 2, 2, 4). In SQL, `RANK() OVER (ORDER BY distance_m DESC)`                                                            | `buildMonthlyRanking`                      |
| Order within a tie   | Not defined by the app (it uses the user id). Proposal: who reached the distance first comes first                                                                                                                         | open, §9                                   |
| Weekly goal          | **15 km**, the same for everyone for now (D16). Returned by the API so it can become a per-user setting later without an app change                                                                                        | `WEEKLY_GOAL_METERS`                       |
| Weekly streak        | Consecutive weeks with at least one counted walk. The current week joins the streak with its first walk; until then the streak still counts the weeks before it, and it breaks only when a whole week ends without a walk  | `weeklyStreak`                             |
| Longest streak       | The longest run of consecutive weeks with a counted walk, ever                                                                                                                                                             | `longestWeeklyStreak`                      |
| All-time totals      | Sum of distance, number of walks and sum of duration over all counted walks                                                                                                                                                | `buildProfileSummary`                      |
| Longest walk         | The greatest distance of a single counted walk                                                                                                                                                                             | `buildProfileSummary`                      |
| Average walk         | All-time distance divided by the number of counted walks                                                                                                                                                                   | `buildProfileSummary`                      |
| Walking since        | The month of the first counted walk; with no walks, the month the account was created                                                                                                                                      | `buildProfileSummary`                      |

## 4. Time zones

A global monthly ranking still needs every walk to land in one week and one month. Proposal:

- The app sends, with every walk, its start as a UTC timestamp **and** the device's IANA time zone (for example `Europe/Warsaw`). The backend stores the walk's **local start date** computed from both, once, at write time.
- Weeks, months, monthly distances and streaks are computed from that local date. A walk at 23:30 on 31 December in Warsaw counts for December, wherever the server runs.
- "Now" for the Profile (this week, this month) is taken in the user's current time zone, sent by the app with each request (a header such as `X-Time-Zone`) or kept on the user record and updated by the app.
- A month's ranking stays open for late walks until every time zone has left that month, and for the offline sync window (§6). After that it is final.

## 5. Data model

The table and field names are proposals; product.md §9 has the earlier sketch. Nothing here stores a route or a position: **Profile and Ranking need no geometry** (§7).

**`users`**

| Field           | Type      | Notes                                                                                                                                                                                                           |
| --------------- | --------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `id`            | uuid      |                                                                                                                                                                                                                 |
| `display_name`  | text      | Shown in Ranking. Length limit and moderation (§7)                                                                                                                                                              |
| `created_at`    | timestamp | Source of "walking since" before the first walk                                                                                                                                                                 |
| `time_zone`     | text      | IANA name, last reported by the app                                                                                                                                                                             |
| `locale`        | text      | `pl` or `en`                                                                                                                                                                                                    |
| `weekly_goal_m` | integer   | 15000 for everyone now (D16); a column so it can become a user setting                                                                                                                                          |
| `pro_until`     | timestamp | When the Pro subscription ends; Pro is active while it is in the future. Kept in sync from the store purchase (receipt validation or a service such as RevenueCat, product.md §13). Decides who is ranked (D19) |
| `avatar`        | nullable  | Not used yet: the app draws initials (D17)                                                                                                                                                                      |

**`walks`**

| Field                  | Type      | Notes                                                                               |
| ---------------------- | --------- | ----------------------------------------------------------------------------------- |
| `id`                   | uuid      |                                                                                     |
| `user_id`              | uuid      |                                                                                     |
| `client_walk_id`       | uuid      | Generated by the app; unique per user, makes the upload idempotent (§6)             |
| `started_at`           | timestamp | UTC                                                                                 |
| `ended_at`             | timestamp | UTC                                                                                 |
| `time_zone`            | text      | IANA name on the device at the start                                                |
| `local_start_date`     | date      | Derived on write from the two above; everything in §3 is cut on it                  |
| `distance_m`           | integer   | Distance actually walked                                                            |
| `duration_s`           | integer   | Time actually walked                                                                |
| `outcome`              | enum      | `completed` or `ended_early` (product.md §8). Both count                            |
| `requested_distance_m` | integer   | The distance picked on the wheel; for analytics and plausibility, not for ranking   |
| `route_distance_m`     | integer   | The generated loop's length; same use                                               |
| `status`               | enum      | `counted`, `under_minimum` (< 100 m), `flagged` (§6). Only `counted` walks enter §3 |

**`monthly_totals`** (one row per user and month, kept up to date on every walk write; the ranking reads only this)

| Field        | Type      | Notes                                                     |
| ------------ | --------- | --------------------------------------------------------- |
| `user_id`    | uuid      |                                                           |
| `month`      | date      | First day of the month, from `local_start_date`           |
| `distance_m` | integer   | Sum of counted walks                                      |
| `walk_count` | integer   |                                                           |
| `reached_at` | timestamp | When the row last gained distance; the proposed tie order |

Index `monthly_totals (month, distance_m desc)`. The user's place is `1 + count of rows in that month with a greater distance`, which needs no full scan of the list.

Weekly figures, streaks and records can be computed from `walks` per request at this scale (one user's walks), or kept in a per-user summary row if it gets slow.

## 6. Recording a walk

The app uploads a walk when it ends (completed or End walk). The phone may be offline in a park, so:

- **Idempotent upload:** `client_walk_id` is unique per user; a repeated upload returns the stored walk, never a second one.
- **Offline queue:** the app retries later. Proposal: accept walks up to **7 days** old; older ones are stored but do not change a month that is already final (§4).
- **Plausibility,** because monthly distances are public and competitive. The app reports distance and duration only, so the checks are on those. Proposed thresholds, to be tuned on real walks:
  - `started_at` not in the future and before `ended_at`; duration at least 1 minute;
  - average speed between about 1.5 and 8 km/h (above that is running or a vehicle, which the product does not count, product.md principle 3);
  - distance at most 1.5 × `route_distance_m` and at most 110 km;
  - at most a reasonable number of walks per day per user.

  A walk outside these is stored as `flagged` and does not count, rather than being rejected: it keeps the evidence and lets the rule change later. The response tells the app, so it never shows distance the server did not count.

- Rate limiting per user. The public ranking read has its own limit per IP or device (§8).

## 7. Privacy and moderation

product.md §9: a route or a start point is effectively a home address.

- No geometry, start point or place is stored for Profile and Ranking, and none is ever returned to another user. Ranking shows display name, initials and distance only.
- Account deletion removes the user's walks and every ranking row, including past months.
- The ranking is public (D19): anyone with the app, signed in or not, sees every ranked Pro member's display name, initials and monthly distance. The sign-up flow says so. The display name therefore needs a length limit (proposal 2–30 characters), a profanity filter for Polish and English, and a way to rename a user who is reported. Proposal for later: an option to hide oneself from the ranking.
- Logs never carry tokens or walk timestamps tied to a user beyond what debugging needs.

## 8. API

REST with JSON, proposal. Every endpoint needs an authenticated user except `GET /rankings/monthly`, which is public (D19). Distances in metres and durations in seconds as integers, timestamps ISO 8601 in UTC, months as `YYYY-MM`. The app validates every response with Zod and reads only the fields listed, so adding fields never breaks it.

### `POST /walks`

Records one walk (§6).

```json
{
  "clientWalkId": "6f1c0b8e-2f0a-4c2e-9a51-6f0e3d7b1a2c",
  "startedAt": "2026-12-02T15:04:00Z",
  "endedAt": "2026-12-02T15:55:00Z",
  "timeZone": "Europe/Warsaw",
  "distanceMeters": 4080,
  "durationSeconds": 3060,
  "outcome": "completed",
  "requestedDistanceMeters": 4000,
  "routeDistanceMeters": 4120
}
```

Response `201` (or `200` for a repeated `clientWalkId`): the stored walk with its `status` (`counted`, `under_minimum`, `flagged`) and the distance it added to this month.

### `GET /me/profile`

Everything the Profile screen shows, in one call. Shape matches `ProfileSummary` in `src/models/types/walks/ProfileSummary.ts`:

```json
{
  "displayName": "Wędrowny Wiesiek",
  "walkingSince": "2026-03",
  "week": { "distanceMeters": 10300, "goalMeters": 15000, "walkCount": 2, "streakWeeks": 15 },
  "ranking": { "month": "2026-12", "place": 27, "rankedCount": 56, "distanceMeters": 4200 },
  "allTime": { "distanceMeters": 219700, "walkCount": 39, "durationSeconds": 158160 },
  "records": { "longestWalkMeters": 12000, "longestStreakWeeks": 15, "averageWalkMeters": 5633 }
}
```

- `ranking` is `null` when the user has no counted distance this month.
- Every `records` field is `null` before the first counted walk.

### `GET /rankings/monthly?month=2026-12&limit=50&cursor=…`

The Ranking screen. `month` defaults to the current month in the user's time zone. Entries match `RankingEntry`:

```json
{
  "month": "2026-12",
  "rankedCount": 56,
  "entries": [
    {
      "walkerId": "…",
      "displayName": "Marta Wiśniewska",
      "place": 1,
      "distanceMeters": 11720,
      "isCurrentWalker": false
    }
  ],
  "currentWalkerEntry": {
    "walkerId": "…",
    "displayName": "Wędrowny Wiesiek",
    "place": 27,
    "distanceMeters": 4200,
    "isCurrentWalker": true
  },
  "nextCursor": "…",
  "viewer": "pro"
}
```

- **Public:** works without a token. A valid token adds the caller's state; an invalid or expired token is treated as no token here, never as `401`, so the list still shows.
- `entries` and `rankedCount` hold **Pro members only** (D19).
- `viewer` tells the app which of the three bottom-bar states to show (product.md §5):
  - `"anonymous"`: no valid token; the app shows "Zaloguj się i dołącz do Pro". `currentWalkerEntry` is `null`.
  - `"free"`: signed in without Pro; the app shows "Dołącz do Pro". `currentWalkerEntry` is `null`.
  - `"pro"`: signed in with Pro; `currentWalkerEntry` is the caller's row, also when it is outside the page, so the app can pin it; `null` when the member is not ranked this month.
- The first page is the top 50 (`RANKING_LIST_LENGTH` in the app); more pages later.
- Freshness: the user's own row reflects their walk right after `POST /walks`; the rest of the list may be cached for a few minutes. The anonymous response is the same for everyone in a month, so it can be cached at the edge.
- Anonymous calls are rate limited per IP or device, and pages beyond the first need the same limit, so the public list cannot be scraped quickly.

### Later

- `GET /me/walks?cursor=…` for Walk history, which the app shows as "Coming soon" today.
- `PATCH /me` for the display name and, later, the weekly goal and avatar (D17).
- `DELETE /me` for account deletion (§2).

### Errors

`401` signed out or expired, `422` with field errors for an invalid walk, `429` rate limited, `5xx` retried by the app. One error body shape for all of them, with a stable `code`.

## 9. Open questions for the backend

1. Order within a tie: who reached the distance first (proposed), or alphabetical?
2. Plausibility thresholds in §6, and whether a flagged walk is shown to its owner.
3. The offline window: 7 days?
4. Time zone source for "now": a request header or the user record?
5. Ranking cache freshness for other users' rows.
6. Display name rules: uniqueness (not needed for ranking), length, moderation flow.
7. Whether past months stay browsable in the app (not in product.md yet).
8. The public ranking (D19): the anonymous rate limit, and whether a Pro member can hide from it, which matters more now that anyone can see the list.
9. Pro and the month (product.md D22): count walks from before buying Pro, and what a lapse mid-month does to the member's row.
