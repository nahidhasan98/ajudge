package postgres

import (
	"context"
	"encoding/json"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres/sqlcdb"
)

// SubmissionRepo stores submissions and their verdicts.
type SubmissionRepo struct {
	q *sqlcdb.Queries
}

func NewSubmissionRepo(pool *pgxpool.Pool) *SubmissionRepo {
	return &SubmissionRepo{q: sqlcdb.New(pool)}
}

// Create stores a submission that the judge accepted and returns it with its id.
func (r *SubmissionRepo) Create(ctx context.Context, s domain.Submission, nextCheck time.Time) (domain.Submission, error) {
	id, err := r.q.CreateSubmission(ctx, sqlcdb.CreateSubmissionParams{
		UserID: s.UserID, Oj: s.Problem.OJ, ProblemID: s.Problem.ID, ProblemTitle: s.ProblemTitle,
		LanguageID: s.LanguageID, LanguageName: s.LanguageName, Source: s.Source,
		Judge: s.Judge, RemoteRunID: s.RemoteID, Status: string(s.Verdict.Status), VerdictText: s.Verdict.Text,
		NextCheckAt: &nextCheck,
		ContestID:   nonZero(s.ContestID), ContestLabel: nonEmpty(s.ContestLabel), HiddenUntil: s.HiddenUntil,
	})
	if err != nil {
		return domain.Submission{}, mapErr(err)
	}
	return r.ByID(ctx, id)
}

// ByID returns a submission including its source code.
func (r *SubmissionRepo) ByID(ctx context.Context, id int64) (domain.Submission, error) {
	row, err := r.q.GetSubmission(ctx, id)
	if err != nil {
		return domain.Submission{}, mapErr(err)
	}
	return domain.Submission{
		ID: row.ID, UserID: row.UserID, Username: row.Username,
		Problem: domain.ProblemRef{OJ: row.Oj, ID: row.ProblemID}, ProblemTitle: row.ProblemTitle,
		LanguageID: row.LanguageID, LanguageName: row.LanguageName, Source: row.Source,
		Judge: row.Judge, RemoteID: row.RemoteRunID, CreatedAt: row.CreatedAt,
		Verdict:   toVerdict(row.Status, row.VerdictText, row.ProgressDone, row.ProgressTotal, row.TimeMs, row.MemoryKb),
		ContestID: deref(row.ContestID), ContestLabel: deref(row.ContestLabel), HiddenUntil: row.HiddenUntil,
	}, nil
}

// List returns submissions without source code, newest first.
func (r *SubmissionRepo) List(ctx context.Context, f domain.SubmissionFilter) ([]domain.Submission, error) {
	rows, err := r.q.ListSubmissions(ctx, sqlcdb.ListSubmissionsParams{
		UserID:       nonZero(f.UserID),
		Username:     nonEmpty(f.Username),
		Oj:           nonEmpty(f.Problem.OJ),
		ProblemID:    nonEmpty(f.Problem.ID),
		Status:       nonEmpty(string(f.Status)),
		ContestID:    nonZero(f.Contest),
		ContestLabel: nonEmpty(f.Label),
		BeforeID:     nonZero(f.BeforeID),
		Lim:          int32(f.Limit),
	})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.Submission, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.Submission{
			ID: row.ID, UserID: row.UserID, Username: row.Username,
			Problem: domain.ProblemRef{OJ: row.Oj, ID: row.ProblemID}, ProblemTitle: row.ProblemTitle,
			LanguageID: row.LanguageID, LanguageName: row.LanguageName,
			Judge: row.Judge, RemoteID: row.RemoteRunID, CreatedAt: row.CreatedAt,
			Verdict:   toVerdict(row.Status, row.VerdictText, row.ProgressDone, row.ProgressTotal, row.TimeMs, row.MemoryKb),
			ContestID: deref(row.ContestID), ContestLabel: deref(row.ContestLabel), HiddenUntil: row.HiddenUntil,
		})
	}
	return out, nil
}

// ContestEntries returns the contest's in-time submissions, oldest first.
func (r *SubmissionRepo) ContestEntries(ctx context.Context, contestID int64) ([]domain.StandingsEntry, error) {
	rows, err := r.q.ListContestEntries(ctx, &contestID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.StandingsEntry, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.StandingsEntry{
			SubmissionID: row.ID, UserID: row.UserID, Username: row.Username, Label: deref(row.ContestLabel),
			Status: domain.VerdictStatus(row.Status), CreatedAt: row.CreatedAt, HiddenUntil: row.HiddenUntil,
		})
	}
	return out, nil
}

// ClaimDue leases up to limit submissions that need a verdict check.
func (r *SubmissionRepo) ClaimDue(ctx context.Context, limit int, lease time.Duration) ([]domain.DueCheck, error) {
	rows, err := r.q.ClaimDueSubmissions(ctx, sqlcdb.ClaimDueSubmissionsParams{LeaseSecs: lease.Seconds(), Lim: int32(limit)})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.DueCheck, 0, len(rows))
	for _, row := range rows {
		out = append(out, domain.DueCheck{ID: row.ID, OJ: row.Oj, RemoteID: row.RemoteRunID, Attempts: int(row.Attempts), CreatedAt: row.CreatedAt})
	}
	return out, nil
}

// UpdateVerdict stores a verdict; nextCheck is nil once it is final.
func (r *SubmissionRepo) UpdateVerdict(ctx context.Context, id int64, v domain.Verdict, nextCheck *time.Time) error {
	p := sqlcdb.UpdateSubmissionVerdictParams{
		ID: id, Status: string(v.Status), VerdictText: v.Text,
		TimeMs: toInt32(v.TimeMS), MemoryKb: toInt32(v.MemoryKB), NextCheckAt: nextCheck,
	}
	if v.Progress != nil {
		done, total := int32(v.Progress.Done), int32(v.Progress.Total)
		p.ProgressDone, p.ProgressTotal = &done, &total
	}
	return mapErr(r.q.UpdateSubmissionVerdict(ctx, p))
}

// Postpone schedules the next check without changing the verdict
// (used when the judge could not be reached).
func (r *SubmissionRepo) Postpone(ctx context.Context, id int64, next time.Time) error {
	return mapErr(r.q.PostponeSubmissionCheck(ctx, sqlcdb.PostponeSubmissionCheckParams{ID: id, NextCheckAt: &next}))
}

func toVerdict(status, text string, done, total, timeMS, memKB *int32) domain.Verdict {
	v := domain.Verdict{Status: domain.VerdictStatus(status), Text: text, TimeMS: toInt(timeMS), MemoryKB: toInt(memKB)}
	if done != nil && total != nil {
		v.Progress = &domain.Progress{Done: int(*done), Total: int(*total)}
	}
	return v
}

func toInt(p *int32) *int {
	if p == nil {
		return nil
	}
	v := int(*p)
	return &v
}

func toInt32(p *int) *int32 {
	if p == nil {
		return nil
	}
	v := int32(*p)
	return &v
}

func deref[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

func nonZero(v int64) *int64 {
	if v == 0 {
		return nil
	}
	return &v
}

func nonEmpty(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// ProblemCache stores scraped statements.
type ProblemCache struct {
	q *sqlcdb.Queries
}

func NewProblemCache(pool *pgxpool.Pool) *ProblemCache { return &ProblemCache{q: sqlcdb.New(pool)} }

// Get returns the cached statement and when it was fetched.
func (c *ProblemCache) Get(ctx context.Context, ref domain.ProblemRef) (domain.Problem, time.Time, error) {
	row, err := c.q.GetCachedProblem(ctx, sqlcdb.GetCachedProblemParams{Oj: ref.OJ, ProblemID: ref.ID})
	if err != nil {
		return domain.Problem{}, time.Time{}, mapErr(err)
	}
	var p domain.Problem
	if err := json.Unmarshal(row.Data, &p); err != nil {
		return domain.Problem{}, time.Time{}, err
	}
	return p, row.FetchedAt, nil
}

// Put stores or replaces a statement.
func (c *ProblemCache) Put(ctx context.Context, p domain.Problem) error {
	data, err := json.Marshal(p)
	if err != nil {
		return err
	}
	return mapErr(c.q.UpsertCachedProblem(ctx, sqlcdb.UpsertCachedProblemParams{
		Oj: p.Ref.OJ, ProblemID: p.Ref.ID, Title: p.Title, Data: data,
	}))
}
