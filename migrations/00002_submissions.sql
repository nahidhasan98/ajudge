-- +goose Up

-- Cache of scraped problem statements, so a statement is fetched from the
-- judge once rather than on every view.
CREATE TABLE problems (
    oj         TEXT        NOT NULL,
    problem_id TEXT        NOT NULL,
    title      TEXT        NOT NULL,
    data       JSONB       NOT NULL,
    fetched_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    PRIMARY KEY (oj, problem_id)
);

CREATE TABLE submissions (
    id             BIGINT GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    user_id        BIGINT      NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    oj             TEXT        NOT NULL,
    problem_id     TEXT        NOT NULL,
    problem_title  TEXT        NOT NULL DEFAULT '',
    language_id    TEXT        NOT NULL,
    language_name  TEXT        NOT NULL DEFAULT '',
    source         TEXT        NOT NULL,
    judge          TEXT        NOT NULL, -- adapter that submitted it (VJudge, Toph)
    remote_run_id  TEXT        NOT NULL,
    status         TEXT        NOT NULL, -- domain.VerdictStatus
    verdict_text   TEXT        NOT NULL DEFAULT '',
    progress_done  INT,
    progress_total INT,
    time_ms        INT,
    memory_kb      INT,
    attempts       INT         NOT NULL DEFAULT 0, -- verdict checks so far
    next_check_at  TIMESTAMPTZ, -- NULL once the verdict is final
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX submissions_user_idx    ON submissions (user_id, id DESC);
CREATE INDEX submissions_problem_idx ON submissions (oj, problem_id, id DESC);
CREATE INDEX submissions_due_idx     ON submissions (next_check_at) WHERE next_check_at IS NOT NULL;

-- +goose Down
DROP TABLE submissions;
DROP TABLE problems;
