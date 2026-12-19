-- name: RiverQueueDepth :many
SELECT
    queue,
    state::text AS state,
    count(*) AS jobs
FROM river_job
WHERE state IN ('available', 'pending', 'retryable', 'running', 'scheduled')
GROUP BY queue, state;
