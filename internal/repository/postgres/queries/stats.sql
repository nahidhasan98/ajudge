-- Profile and leaderboard statistics. Verdicts still hidden by a contest
-- freeze (hidden_until in the future) are left out, so stats never reveal
-- them before the contest ends.

-- name: UserTotals :one
SELECT count(*)::int AS submissions,
       count(*) FILTER (WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now()))::int AS accepted,
       count(DISTINCT oj || '/' || problem_id)
           FILTER (WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now()))::int AS solved,
       count(DISTINCT oj || '/' || problem_id)::int AS tried
FROM submissions
WHERE user_id = $1;

-- name: UserVerdictCounts :many
SELECT status, count(*)::int AS n
FROM submissions
WHERE user_id = $1 AND (hidden_until IS NULL OR hidden_until <= now())
GROUP BY status;

-- name: UserSolvedByJudge :many
SELECT oj, count(DISTINCT problem_id)::int AS solved
FROM submissions
WHERE user_id = $1 AND status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now())
GROUP BY oj
ORDER BY solved DESC, oj;

-- name: UserActivity :many
-- Submissions per calendar day in the given time zone, from since.
SELECT (created_at AT TIME ZONE sqlc.arg('tz')::text)::date AS day, count(*)::int AS n
FROM submissions
WHERE user_id = sqlc.arg('user_id') AND created_at >= sqlc.arg('since')
GROUP BY day
ORDER BY day;

-- name: UserRank :one
-- 1 + the number of users who solved more problems.
SELECT (count(*) + 1)::int AS rank
FROM (
    SELECT user_id
    FROM submissions
    WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now())
    GROUP BY user_id
    HAVING count(DISTINCT oj || '/' || problem_id) > sqlc.arg('solved')::int
) better;

-- name: Leaderboard :many
-- Most problems solved first; a tie goes to whoever reached that count
-- earlier. rank() gives equal counts the same rank.
WITH firsts AS (
    SELECT user_id, oj, problem_id, min(created_at) AS first_ac
    FROM submissions
    WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now())
      AND (sqlc.narg('oj')::text IS NULL OR oj = sqlc.narg('oj'))
    GROUP BY user_id, oj, problem_id
), per_user AS (
    SELECT user_id, count(*)::int AS solved, max(first_ac) AS reached_at
    FROM firsts
    GROUP BY user_id
)
SELECT (rank() OVER (ORDER BY p.solved DESC))::int AS rank, u.username, u.full_name, p.solved
FROM per_user p JOIN users u ON u.id = p.user_id
ORDER BY p.solved DESC, p.reached_at, u.username
LIMIT sqlc.arg('lim') OFFSET sqlc.arg('off');

-- name: CountLeaderboard :one
SELECT count(DISTINCT user_id)::int
FROM submissions
WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now())
  AND (sqlc.narg('oj')::text IS NULL OR oj = sqlc.narg('oj'));

-- name: JudgeTotals :many
-- Problems solved on each judge by anyone, and by how many people.
SELECT oj, count(DISTINCT problem_id)::int AS problems, count(DISTINCT user_id)::int AS users
FROM submissions
WHERE status = 'AC' AND (hidden_until IS NULL OR hidden_until <= now())
GROUP BY oj
ORDER BY problems DESC, oj;
