-- One row per loop request that passed validation: when, how long, how it ended.
-- No coordinates and no client address, ever: a loop starts at the user's home.

-- +goose Up
CREATE TABLE routing_attempts (
    id              bigint GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    occurred_at     timestamptz NOT NULL,
    distance_meters integer     NOT NULL CHECK (distance_meters > 0),
    outcome         text        NOT NULL CHECK (outcome IN (
        'served', 'no_route', 'distance_too_large', 'rate_limited',
        'quota_exhausted', 'upstream_timeout', 'upstream_unavailable', 'canceled'
    )),
    duration_ms     integer     NOT NULL CHECK (duration_ms >= 0)
);

CREATE INDEX routing_attempts_occurred_at_idx ON routing_attempts (occurred_at);

-- +goose Down
DROP TABLE routing_attempts;
