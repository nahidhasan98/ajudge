-- name: CreateContest :one
INSERT INTO contests (owner_id, title, description, starts_at, ends_at, freeze_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id;

-- name: UpdateContest :execrows
UPDATE contests
SET title = $2, description = $3, starts_at = $4, ends_at = $5, freeze_at = $6, updated_at = now()
WHERE id = $1;

-- name: DeleteContest :execrows
DELETE FROM contests WHERE id = $1;

-- name: GetContest :one
SELECT c.id, c.owner_id, u.username AS owner_name, c.title, c.description,
       c.starts_at, c.ends_at, c.freeze_at, c.created_at
FROM contests c JOIN users u ON u.id = c.owner_id
WHERE c.id = $1;

-- name: ListUpcomingContests :many
SELECT c.id, c.owner_id, u.username AS owner_name, c.title, c.description,
       c.starts_at, c.ends_at, c.freeze_at, c.created_at
FROM contests c JOIN users u ON u.id = c.owner_id
WHERE c.starts_at > now()
ORDER BY c.starts_at, c.id
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: ListRunningContests :many
SELECT c.id, c.owner_id, u.username AS owner_name, c.title, c.description,
       c.starts_at, c.ends_at, c.freeze_at, c.created_at
FROM contests c JOIN users u ON u.id = c.owner_id
WHERE c.starts_at <= now() AND c.ends_at > now()
ORDER BY c.ends_at, c.id
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: ListPastContests :many
SELECT c.id, c.owner_id, u.username AS owner_name, c.title, c.description,
       c.starts_at, c.ends_at, c.freeze_at, c.created_at
FROM contests c JOIN users u ON u.id = c.owner_id
WHERE c.ends_at <= now()
ORDER BY c.starts_at DESC, c.id DESC
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: ListContestProblems :many
SELECT label, oj, problem_id, title FROM contest_problems WHERE contest_id = $1 ORDER BY label;

-- name: DeleteContestProblems :exec
DELETE FROM contest_problems WHERE contest_id = $1;

-- name: AddContestProblem :exec
INSERT INTO contest_problems (contest_id, label, oj, problem_id, title) VALUES ($1, $2, $3, $4, $5);
