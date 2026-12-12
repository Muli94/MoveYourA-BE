-- A month's ranking holds Pro members (pro_until after @pro_at) with a distance above 0.

-- name: CountRanked :one
SELECT count(*)::integer FROM monthly_totals t
JOIN users u ON u.id = t.user_id
WHERE t.month = @month::date AND t.distance_m > 0 AND u.pro_until > @pro_at::timestamptz;

-- name: ListRankingPage :many
-- Places are competition ranks (1, 2, 2, 4), computed before the page is cut.
SELECT t.user_id, u.display_name, t.distance_m, (rank() OVER (ORDER BY t.distance_m DESC))::integer AS place
FROM monthly_totals t
JOIN users u ON u.id = t.user_id
WHERE t.month = @month::date AND t.distance_m > 0 AND u.pro_until > @pro_at::timestamptz
ORDER BY t.distance_m DESC, t.reached_at, t.user_id
LIMIT @row_limit::integer OFFSET @row_offset::integer;

-- name: GetRankingPosition :one
SELECT t.user_id, u.display_name, t.distance_m, (
    SELECT count(*) + 1 FROM monthly_totals o
    JOIN users ou ON ou.id = o.user_id
    WHERE o.month = t.month AND o.distance_m > t.distance_m AND ou.pro_until > @pro_at::timestamptz
)::integer AS place
FROM monthly_totals t
JOIN users u ON u.id = t.user_id
WHERE t.month = @month::date AND t.user_id = @user_id AND t.distance_m > 0 AND u.pro_until > @pro_at::timestamptz;
