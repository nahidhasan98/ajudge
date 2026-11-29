package postgres

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres/sqlcdb"
)

// ContestRepo stores contests and their problem lists.
type ContestRepo struct {
	pool *pgxpool.Pool
	q    *sqlcdb.Queries
}

func NewContestRepo(pool *pgxpool.Pool) *ContestRepo {
	return &ContestRepo{pool: pool, q: sqlcdb.New(pool)}
}

// Create stores a contest with its problems in one transaction.
func (r *ContestRepo) Create(ctx context.Context, c domain.Contest) (domain.Contest, error) {
	var id int64
	err := r.inTx(ctx, func(q *sqlcdb.Queries) error {
		var err error
		id, err = q.CreateContest(ctx, sqlcdb.CreateContestParams{
			OwnerID: c.OwnerID, Title: c.Title, Description: c.Description,
			StartsAt: c.StartsAt, EndsAt: c.EndsAt, FreezeAt: c.FreezeAt,
		})
		if err != nil {
			return err
		}
		return addProblems(ctx, q, id, c.Problems)
	})
	if err != nil {
		return domain.Contest{}, err
	}
	return r.ByID(ctx, id)
}

// Update replaces a contest's settings and problems.
func (r *ContestRepo) Update(ctx context.Context, c domain.Contest) (domain.Contest, error) {
	err := r.inTx(ctx, func(q *sqlcdb.Queries) error {
		n, err := q.UpdateContest(ctx, sqlcdb.UpdateContestParams{
			ID: c.ID, Title: c.Title, Description: c.Description,
			StartsAt: c.StartsAt, EndsAt: c.EndsAt, FreezeAt: c.FreezeAt,
		})
		if err != nil {
			return err
		}
		if n == 0 {
			return domain.ErrNotFound
		}
		if err := q.DeleteContestProblems(ctx, c.ID); err != nil {
			return err
		}
		return addProblems(ctx, q, c.ID, c.Problems)
	})
	if err != nil {
		return domain.Contest{}, err
	}
	return r.ByID(ctx, c.ID)
}

// Delete removes a contest; its submissions stay as practice submissions.
func (r *ContestRepo) Delete(ctx context.Context, id int64) error {
	n, err := r.q.DeleteContest(ctx, id)
	if err != nil {
		return mapErr(err)
	}
	if n == 0 {
		return domain.ErrNotFound
	}
	return nil
}

// ByID returns a contest with its problems.
func (r *ContestRepo) ByID(ctx context.Context, id int64) (domain.Contest, error) {
	row, err := r.q.GetContest(ctx, id)
	if err != nil {
		return domain.Contest{}, mapErr(err)
	}
	c := toContest(row)
	probs, err := r.q.ListContestProblems(ctx, id)
	if err != nil {
		return domain.Contest{}, mapErr(err)
	}
	for _, p := range probs {
		c.Problems = append(c.Problems, domain.ContestProblem{
			Label: p.Label, Problem: domain.ProblemRef{OJ: p.Oj, ID: p.ProblemID}, Title: p.Title,
		})
	}
	return c, nil
}

// List returns contests of one phase, without their problems.
func (r *ContestRepo) List(ctx context.Context, f domain.ContestFilter) ([]domain.Contest, error) {
	lim, off := int32(f.Limit), int32(f.Offset)
	var rows []sqlcdb.GetContestRow
	switch f.Phase {
	case domain.PhaseUpcoming:
		res, err := r.q.ListUpcomingContests(ctx, sqlcdb.ListUpcomingContestsParams{Lim: lim, Off: off})
		if err != nil {
			return nil, mapErr(err)
		}
		for _, x := range res {
			rows = append(rows, sqlcdb.GetContestRow(x))
		}
	case domain.PhaseRunning:
		res, err := r.q.ListRunningContests(ctx, sqlcdb.ListRunningContestsParams{Lim: lim, Off: off})
		if err != nil {
			return nil, mapErr(err)
		}
		for _, x := range res {
			rows = append(rows, sqlcdb.GetContestRow(x))
		}
	case domain.PhaseEnded:
		res, err := r.q.ListPastContests(ctx, sqlcdb.ListPastContestsParams{Lim: lim, Off: off})
		if err != nil {
			return nil, mapErr(err)
		}
		for _, x := range res {
			rows = append(rows, sqlcdb.GetContestRow(x))
		}
	default:
		return nil, fmt.Errorf("%w: unknown contest phase %q", domain.ErrInvalidInput, f.Phase)
	}
	out := make([]domain.Contest, 0, len(rows))
	for _, row := range rows {
		out = append(out, toContest(row))
	}
	return out, nil
}

func (r *ContestRepo) inTx(ctx context.Context, fn func(q *sqlcdb.Queries) error) error {
	return mapErr(pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error { return fn(r.q.WithTx(tx)) }))
}

func addProblems(ctx context.Context, q *sqlcdb.Queries, id int64, probs []domain.ContestProblem) error {
	for _, p := range probs {
		if err := q.AddContestProblem(ctx, sqlcdb.AddContestProblemParams{
			ContestID: id, Label: p.Label, Oj: p.Problem.OJ, ProblemID: p.Problem.ID, Title: p.Title,
		}); err != nil {
			return err
		}
	}
	return nil
}

func toContest(row sqlcdb.GetContestRow) domain.Contest {
	return domain.Contest{
		ID: row.ID, OwnerID: row.OwnerID, OwnerName: row.OwnerName, Title: row.Title, Description: row.Description,
		StartsAt: row.StartsAt, EndsAt: row.EndsAt, FreezeAt: row.FreezeAt, CreatedAt: row.CreatedAt,
	}
}
