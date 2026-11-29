-- name: GetCachedProblem :one
SELECT data, fetched_at FROM problems WHERE oj = $1 AND problem_id = $2;

-- name: UpsertCachedProblem :exec
INSERT INTO problems (oj, problem_id, title, data, fetched_at)
VALUES ($1, $2, $3, $4, now())
ON CONFLICT (oj, problem_id) DO UPDATE
SET title = EXCLUDED.title, data = EXCLUDED.data, fetched_at = now();
