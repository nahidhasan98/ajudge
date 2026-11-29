-- +goose Up

CREATE TABLE contests (
    id          BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    owner_id    BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    title       TEXT        NOT NULL CHECK (length(title) BETWEEN 1 AND 120),
    description TEXT        NOT NULL DEFAULT '',
    starts_at   TIMESTAMPTZ NOT NULL,
    ends_at     TIMESTAMPTZ NOT NULL,
    -- From freeze_at until ends_at, verdicts are hidden from everyone but the
    -- author and the contest owner. NULL means no freeze.
    freeze_at   TIMESTAMPTZ,
    created_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at  TIMESTAMPTZ NOT NULL DEFAULT now(),
    CONSTRAINT contests_time_order CHECK (ends_at > starts_at),
    CONSTRAINT contests_freeze_window CHECK (freeze_at IS NULL OR (freeze_at >= starts_at AND freeze_at <= ends_at))
);
CREATE INDEX contests_starts_idx ON contests (starts_at DESC, id DESC);
CREATE INDEX contests_ends_idx   ON contests (ends_at);

CREATE TABLE contest_problems (
    contest_id BIGINT NOT NULL REFERENCES contests (id) ON DELETE CASCADE,
    label      TEXT   NOT NULL, -- A, B, C ...
    oj         TEXT   NOT NULL,
    problem_id TEXT   NOT NULL,
    title      TEXT   NOT NULL DEFAULT '',
    PRIMARY KEY (contest_id, label),
    UNIQUE (contest_id, oj, problem_id)
);

ALTER TABLE submissions
    ADD COLUMN contest_id    BIGINT REFERENCES contests (id) ON DELETE SET NULL,
    ADD COLUMN contest_label TEXT,
    -- Set for submissions made during a freeze: until then, only the author
    -- and the contest owner may see the verdict.
    ADD COLUMN hidden_until  TIMESTAMPTZ;
CREATE INDEX submissions_contest_idx ON submissions (contest_id, id) WHERE contest_id IS NOT NULL;

-- +goose Down
DROP INDEX submissions_contest_idx;
ALTER TABLE submissions DROP COLUMN hidden_until, DROP COLUMN contest_label, DROP COLUMN contest_id;
DROP TABLE contest_problems;
DROP TABLE contests;
