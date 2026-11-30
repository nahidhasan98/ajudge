package service

import (
	"context"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"golang.org/x/sync/errgroup"
)

const (
	defaultLeaderboardPage = 50
	maxLeaderboardPage     = 100
)

// StatsRepository reads profile and leaderboard numbers.
type StatsRepository interface {
	Totals(ctx context.Context, userID int64) (solved, tried, submissions, accepted int, err error)
	Verdicts(ctx context.Context, userID int64) (map[domain.VerdictStatus]int, error)
	SolvedByJudge(ctx context.Context, userID int64) ([]domain.JudgeSolved, error)
	Activity(ctx context.Context, userID int64, since time.Time, loc *time.Location) ([]domain.DayCount, error)
	Rank(ctx context.Context, solved int) (int, error)
	Leaderboard(ctx context.Context, f domain.LeaderboardFilter) (domain.Leaderboard, error)
	JudgeTotals(ctx context.Context) ([]domain.JudgeTotal, error)
}

// UsernameLookup finds a user by name.
type UsernameLookup interface {
	ByUsername(ctx context.Context, username string) (domain.User, error)
}

// ProfileService builds public profiles and the leaderboard.
type ProfileService struct {
	users UsernameLookup
	stats StatsRepository
	now   func() time.Time
}

func NewProfileService(users UsernameLookup, stats StatsRepository) *ProfileService {
	return &ProfileService{users: users, stats: stats, now: time.Now}
}

// Profile returns a user's public profile. Activity days are counted in loc.
func (s *ProfileService) Profile(ctx context.Context, username string, loc *time.Location) (domain.Profile, error) {
	if loc == nil {
		loc = time.UTC
	}
	u, err := s.users.ByUsername(ctx, username)
	if err != nil {
		return domain.Profile{}, err
	}
	p := domain.Profile{Username: u.Username, FullName: u.FullName, JoinedAt: u.CreatedAt}

	// The parts are independent queries; run them together.
	since := s.now().In(loc).AddDate(0, 0, -domain.ActivityDays)
	g, gctx := errgroup.WithContext(ctx)
	g.Go(func() (err error) {
		p.Solved, p.Tried, p.Submissions, p.Accepted, err = s.stats.Totals(gctx, u.ID)
		if err != nil || p.Solved == 0 {
			return err
		}
		p.Rank, err = s.stats.Rank(gctx, p.Solved)
		return err
	})
	g.Go(func() (err error) {
		p.Verdicts, err = s.stats.Verdicts(gctx, u.ID)
		return err
	})
	g.Go(func() (err error) {
		p.Judges, err = s.stats.SolvedByJudge(gctx, u.ID)
		return err
	})
	g.Go(func() (err error) {
		p.Activity, err = s.stats.Activity(gctx, u.ID, since, loc)
		return err
	})
	if err := g.Wait(); err != nil {
		return domain.Profile{}, err
	}
	return p, nil
}

// Leaderboard ranks users by problems solved, optionally on one judge.
func (s *ProfileService) Leaderboard(ctx context.Context, f domain.LeaderboardFilter) (domain.Leaderboard, error) {
	switch {
	case f.Limit <= 0:
		f.Limit = defaultLeaderboardPage
	case f.Limit > maxLeaderboardPage:
		f.Limit = maxLeaderboardPage
	}
	f.Offset = max(f.Offset, 0)
	return s.stats.Leaderboard(ctx, f)
}

// JudgeTotals says how much of each judge AJudge users have solved.
func (s *ProfileService) JudgeTotals(ctx context.Context) ([]domain.JudgeTotal, error) {
	return s.stats.JudgeTotals(ctx)
}
