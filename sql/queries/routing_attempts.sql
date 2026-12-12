-- name: InsertRoutingAttempt :exec
INSERT INTO routing_attempts (occurred_at, distance_meters, outcome, duration_ms)
VALUES (@occurred_at, @distance_meters, @outcome, @duration_ms);

-- name: CountRoutingAttemptsByOutcome :many
SELECT outcome, count(*) AS attempts
FROM routing_attempts
WHERE occurred_at >= @from_time AND occurred_at < @to_time
GROUP BY outcome
ORDER BY outcome;
