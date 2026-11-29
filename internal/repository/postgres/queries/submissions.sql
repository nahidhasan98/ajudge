-- name: CreateSubmission :one
INSERT INTO submissions (user_id, oj, problem_id, problem_title, language_id, language_name,
                         source, judge, remote_run_id, status, verdict_text, next_check_at,
                         contest_id, contest_label, hidden_until)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)
RETURNING id;

-- name: GetSubmission :one
SELECT s.id, s.user_id, u.username, s.oj, s.problem_id, s.problem_title, s.language_id, s.language_name,
       s.source, s.judge, s.remote_run_id, s.status, s.verdict_text, s.progress_done, s.progress_total,
       s.time_ms, s.memory_kb, s.created_at, s.contest_id, s.contest_label, s.hidden_until
FROM submissions s JOIN users u ON u.id = s.user_id
WHERE s.id = $1;

-- name: ListSubmissions :many
-- Newest first, without source code. Every filter is optional.
SELECT s.id, s.user_id, u.username, s.oj, s.problem_id, s.problem_title, s.language_id, s.language_name,
       s.judge, s.remote_run_id, s.status, s.verdict_text, s.progress_done, s.progress_total,
       s.time_ms, s.memory_kb, s.created_at, s.contest_id, s.contest_label, s.hidden_until
FROM submissions s JOIN users u ON u.id = s.user_id
WHERE (sqlc.narg('user_id')::bigint IS NULL OR s.user_id = sqlc.narg('user_id'))
  AND (sqlc.narg('username')::text IS NULL OR u.username = sqlc.narg('username')::text::citext)
  AND (sqlc.narg('oj')::text IS NULL OR s.oj = sqlc.narg('oj'))
  AND (sqlc.narg('problem_id')::text IS NULL OR s.problem_id = sqlc.narg('problem_id'))
  AND (sqlc.narg('status')::text IS NULL OR s.status = sqlc.narg('status'))
  AND (sqlc.narg('contest_id')::bigint IS NULL OR s.contest_id = sqlc.narg('contest_id'))
  AND (sqlc.narg('contest_label')::text IS NULL OR s.contest_label = sqlc.narg('contest_label'))
  AND (sqlc.narg('before_id')::bigint IS NULL OR s.id < sqlc.narg('before_id'))
ORDER BY s.id DESC
LIMIT sqlc.arg('lim');

-- name: ClaimDueSubmissions :many
-- Takes a lease on submissions whose verdict should be checked now.
-- SKIP LOCKED lets several workers (or server instances) share the work;
-- the lease means a crashed worker's rows are picked up again later.
UPDATE submissions
SET next_check_at = now() + make_interval(secs => sqlc.arg('lease_secs')::float8)
WHERE id IN (
    SELECT id FROM submissions
    WHERE next_check_at <= now()
    ORDER BY next_check_at
    LIMIT sqlc.arg('lim')
    FOR UPDATE SKIP LOCKED
)
RETURNING id, oj, remote_run_id, attempts, created_at;

-- name: UpdateSubmissionVerdict :exec
UPDATE submissions
SET status = $2, verdict_text = $3, progress_done = $4, progress_total = $5,
    time_ms = $6, memory_kb = $7, attempts = attempts + 1, next_check_at = $8, updated_at = now()
WHERE id = $1;

-- name: PostponeSubmissionCheck :exec
UPDATE submissions SET attempts = attempts + 1, next_check_at = $2, updated_at = now() WHERE id = $1;

-- name: ListContestEntries :many
-- Every submission of a contest made while it ran, oldest first, for standings.
SELECT s.id, s.user_id, u.username, s.contest_label, s.status, s.created_at, s.hidden_until
FROM submissions s
JOIN users u ON u.id = s.user_id
JOIN contests c ON c.id = s.contest_id
WHERE s.contest_id = $1 AND s.created_at >= c.starts_at AND s.created_at < c.ends_at
ORDER BY s.id;
