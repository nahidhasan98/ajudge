package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres/sqlcdb"
)

// StatsRepo reads profile and leaderboard numbers from submissions.
type StatsRepo struct {
	q *sqlcdb.Queries
}

func NewStatsRepo(pool *pgxpool.Pool) *StatsRepo { return &StatsRepo{q: sqlcdb.New(pool)} }

// Totals counts a user's solved and tried problems and submissions.
func (r *StatsRepo) Totals(ctx context.Context, userID int64) (solved, tried, submissions, accepted int, err error) {
	row, err := r.q.UserTotals(ctx, userID)
	if err != nil {
		return 0, 0, 0, 0, mapErr(err)
	}
	return int(row.Solved), int(row.Tried), int(row.Submissions), int(row.Accepted), nil
}

func (r *StatsRepo) Verdicts(ctx context.Context, userID int64) (map[domain.VerdictStatus]int, error) {
	rows, err := r.q.UserVerdictCounts(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make(map[domain.VerdictStatus]int, len(rows))
	for _, x := range rows {
		out[domain.VerdictStatus(x.Status)] = int(x.N)
	}
	return out, nil
}

func (r *StatsRepo) SolvedByJudge(ctx context.Context, userID int64) ([]domain.JudgeSolved, error) {
	rows, err := r.q.UserSolvedByJudge(ctx, userID)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.JudgeSolved, len(rows))
	for i, x := range rows {
		out[i] = domain.JudgeSolved{OJ: x.Oj, Solved: int(x.Solved)}
	}
	return out, nil
}

func (r *StatsRepo) Activity(ctx context.Context, userID int64, since time.Time, loc *time.Location) ([]domain.DayCount, error) {
	rows, err := r.q.UserActivity(ctx, sqlcdb.UserActivityParams{UserID: userID, Since: since, Tz: loc.String()})
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.DayCount, len(rows))
	for i, x := range rows {
		out[i] = domain.DayCount{Day: x.Day.Time.Format(time.DateOnly), Count: int(x.N)}
	}
	return out, nil
}

func (r *StatsRepo) Rank(ctx context.Context, solved int) (int, error) {
	n, err := r.q.UserRank(ctx, int32(solved))
	return int(n), mapErr(err)
}

func (r *StatsRepo) Leaderboard(ctx context.Context, f domain.LeaderboardFilter) (domain.Leaderboard, error) {
	var oj *string
	if f.OJ != "" {
		oj = &f.OJ
	}
	total, err := r.q.CountLeaderboard(ctx, oj)
	if err != nil {
		return domain.Leaderboard{}, mapErr(err)
	}
	rows, err := r.q.Leaderboard(ctx, sqlcdb.LeaderboardParams{Oj: oj, Lim: int32(f.Limit), Off: int32(f.Offset)})
	if err != nil {
		return domain.Leaderboard{}, mapErr(err)
	}
	lb := domain.Leaderboard{Total: int(total), Items: make([]domain.LeaderboardEntry, len(rows))}
	for i, x := range rows {
		lb.Items[i] = domain.LeaderboardEntry{Rank: int(x.Rank), Username: x.Username, FullName: x.FullName, Solved: int(x.Solved)}
	}
	return lb, nil
}

func (r *StatsRepo) JudgeTotals(ctx context.Context) ([]domain.JudgeTotal, error) {
	rows, err := r.q.JudgeTotals(ctx)
	if err != nil {
		return nil, mapErr(err)
	}
	out := make([]domain.JudgeTotal, len(rows))
	for i, x := range rows {
		out[i] = domain.JudgeTotal{OJ: x.Oj, Problems: int(x.Problems), Users: int(x.Users)}
	}
	return out, nil
}
