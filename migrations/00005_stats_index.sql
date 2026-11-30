-- +goose Up
-- Profiles and the leaderboard count distinct accepted problems per user.
CREATE INDEX submissions_ac_idx ON submissions (user_id, oj, problem_id, created_at) WHERE status = 'AC';

-- +goose Down
DROP INDEX submissions_ac_idx;
