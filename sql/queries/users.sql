-- name: ProvisionUser :one
-- Creates the user, or refreshes Pro of an existing one; the display name of an existing user is kept.
INSERT INTO users (id, display_name, created_at, weekly_goal_m, pro_until)
VALUES (@id, @display_name, @created_at, @weekly_goal_m, sqlc.narg(pro_until))
ON CONFLICT (id) DO UPDATE SET pro_until = EXCLUDED.pro_until
RETURNING *;
