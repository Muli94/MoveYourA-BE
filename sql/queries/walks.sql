-- name: InsertWalk :one
-- Returns no row when the user already uploaded this client_walk_id.
INSERT INTO walks (
    user_id, client_walk_id, started_at, ended_at, time_zone, local_start_date, distance_m, duration_s, outcome,
    requested_distance_m, route_distance_m, status, flag_reason, ranked, recorded_at
) VALUES (
    @user_id, @client_walk_id, @started_at, @ended_at, @time_zone, @local_start_date, @distance_m, @duration_s, @outcome,
    @requested_distance_m, @route_distance_m, @status, sqlc.narg(flag_reason), @ranked, @recorded_at
)
ON CONFLICT (user_id, client_walk_id) DO NOTHING
RETURNING *;

-- name: GetWalkByClientID :one
SELECT * FROM walks WHERE user_id = @user_id AND client_walk_id = @client_walk_id;

-- name: CountCountedWalksOnDate :one
SELECT count(*)::integer FROM walks
WHERE user_id = @user_id AND local_start_date = @local_start_date AND status = 'counted';

-- name: ListCountedWalks :many
SELECT local_start_date, distance_m, duration_s FROM walks
WHERE user_id = @user_id AND status = 'counted'
ORDER BY local_start_date, started_at;

-- name: AddToMonthlyTotal :exec
INSERT INTO monthly_totals (user_id, month, distance_m, walk_count, reached_at)
VALUES (@user_id, @month, @distance_m, 1, @reached_at)
ON CONFLICT (user_id, month) DO UPDATE SET
    distance_m = monthly_totals.distance_m + EXCLUDED.distance_m,
    walk_count = monthly_totals.walk_count + 1,
    reached_at = EXCLUDED.reached_at;
