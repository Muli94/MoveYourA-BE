-- Accounts, walks and the monthly totals the ranking reads (docs/adr/0003-profile-and-ranking.md).
-- No route, start point or position is stored: Profile and Ranking need no geometry.

-- +goose Up
CREATE TABLE users (
    id            uuid        PRIMARY KEY,
    display_name  text        NOT NULL CHECK (char_length(display_name) BETWEEN 2 AND 30),
    created_at    timestamptz NOT NULL,
    weekly_goal_m integer     NOT NULL DEFAULT 15000 CHECK (weekly_goal_m > 0),
    -- Pro is active while this is in the future; NULL means never had it.
    pro_until     timestamptz
);

CREATE TABLE walks (
    id                   uuid        PRIMARY KEY DEFAULT gen_random_uuid(),
    user_id              uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    client_walk_id       uuid        NOT NULL,
    started_at           timestamptz NOT NULL,
    ended_at             timestamptz NOT NULL,
    time_zone            text        NOT NULL,
    local_start_date     date        NOT NULL,
    distance_m           integer     NOT NULL CHECK (distance_m >= 0),
    duration_s           integer     NOT NULL CHECK (duration_s >= 0),
    outcome              text        NOT NULL CHECK (outcome IN ('completed', 'ended_early')),
    requested_distance_m integer     NOT NULL CHECK (requested_distance_m > 0),
    route_distance_m     integer     NOT NULL CHECK (route_distance_m > 0),
    status               text        NOT NULL CHECK (status IN ('counted', 'under_minimum', 'flagged')),
    flag_reason          text        CHECK ((status = 'flagged') = (flag_reason IS NOT NULL)),
    -- Whether the walk added its distance to monthly_totals; only counted walks inside the sync window do.
    ranked               boolean     NOT NULL CHECK (NOT ranked OR status = 'counted'),
    recorded_at          timestamptz NOT NULL,
    UNIQUE (user_id, client_walk_id)
);

CREATE INDEX walks_user_local_start_date_idx ON walks (user_id, local_start_date);

CREATE TABLE monthly_totals (
    user_id    uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    month      date        NOT NULL CHECK (extract(day FROM month) = 1),
    distance_m integer     NOT NULL CHECK (distance_m >= 0),
    walk_count integer     NOT NULL CHECK (walk_count >= 0),
    -- When the row last gained distance: who reached a distance first comes first within a tie.
    reached_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, month)
);

CREATE INDEX monthly_totals_ranking_idx ON monthly_totals (month, distance_m DESC, reached_at, user_id);

-- +goose Down
DROP TABLE monthly_totals;
DROP TABLE walks;
DROP TABLE users;
