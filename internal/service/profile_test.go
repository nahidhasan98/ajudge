package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

type fakeStats struct {
	solved   int
	gotSince time.Time
	gotLoc   *time.Location
	gotRank  int
	lbFilter domain.LeaderboardFilter
}

func (f *fakeStats) Totals(context.Context, int64) (int, int, int, int, error) {
	return f.solved, 9, 20, 12, nil
}
func (f *fakeStats) Verdicts(context.Context, int64) (map[domain.VerdictStatus]int, error) {
	return map[domain.VerdictStatus]int{domain.StatusAccepted: 12}, nil
}
func (f *fakeStats) SolvedByJudge(context.Context, int64) ([]domain.JudgeSolved, error) {
	return []domain.JudgeSolved{{OJ: "Toph", Solved: f.solved}}, nil
}
func (f *fakeStats) Activity(_ context.Context, _ int64, since time.Time, loc *time.Location) ([]domain.DayCount, error) {
	f.gotSince, f.gotLoc = since, loc
	return []domain.DayCount{{Day: "2026-11-30", Count: 3}}, nil
}
func (f *fakeStats) Rank(_ context.Context, solved int) (int, error) {
	f.gotRank = solved
	return 4, nil
}
func (f *fakeStats) Leaderboard(_ context.Context, lf domain.LeaderboardFilter) (domain.Leaderboard, error) {
	f.lbFilter = lf
	return domain.Leaderboard{}, nil
}
func (f *fakeStats) JudgeTotals(context.Context) ([]domain.JudgeTotal, error) { return nil, nil }

type nameLookup map[string]domain.User

func (m nameLookup) ByUsername(_ context.Context, name string) (domain.User, error) {
	if u, ok := m[name]; ok {
		return u, nil
	}
	return domain.User{}, domain.ErrNotFound
}

func TestProfile(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	users := nameLookup{"noman": {ID: 3, Username: "Noman", FullName: "Noman A", CreatedAt: now.AddDate(-5, 0, 0)}}
	stats := &fakeStats{solved: 7}
	svc := NewProfileService(users, stats)
	svc.now = func() time.Time { return now }
	dhaka := time.FixedZone("Asia/Dhaka", 6*3600)

	p, err := svc.Profile(context.Background(), "noman", dhaka)
	if err != nil {
		t.Fatal(err)
	}
	if p.Username != "Noman" || p.Solved != 7 || p.Tried != 9 || p.Submissions != 20 || p.Accepted != 12 || p.Rank != 4 {
		t.Errorf("profile = %+v", p)
	}
	if stats.gotRank != 7 || stats.gotLoc != dhaka || !stats.gotSince.Equal(now.AddDate(0, 0, -domain.ActivityDays)) {
		t.Errorf("rank arg %d, loc %v, since %v", stats.gotRank, stats.gotLoc, stats.gotSince)
	}
	if len(p.Judges) != 1 || len(p.Activity) != 1 || p.Verdicts[domain.StatusAccepted] != 12 {
		t.Errorf("parts = %+v %+v %+v", p.Judges, p.Activity, p.Verdicts)
	}

	// Nothing solved: no rank.
	stats.solved, stats.gotRank = 0, -1
	if p, _ := svc.Profile(context.Background(), "noman", nil); p.Rank != 0 || stats.gotRank != -1 {
		t.Errorf("unsolved profile rank = %d (rank asked: %d)", p.Rank, stats.gotRank)
	}

	if _, err := svc.Profile(context.Background(), "ghost", nil); !errors.Is(err, domain.ErrNotFound) {
		t.Errorf("missing user: %v", err)
	}
}

func TestLeaderboardLimits(t *testing.T) {
	stats := &fakeStats{}
	svc := NewProfileService(nameLookup{}, stats)
	for _, tt := range []struct{ in, want domain.LeaderboardFilter }{
		{domain.LeaderboardFilter{}, domain.LeaderboardFilter{Limit: 50}},
		{domain.LeaderboardFilter{Limit: 500, Offset: -3}, domain.LeaderboardFilter{Limit: 100}},
		{domain.LeaderboardFilter{OJ: "Toph", Limit: 10, Offset: 20}, domain.LeaderboardFilter{OJ: "Toph", Limit: 10, Offset: 20}},
	} {
		_, _ = svc.Leaderboard(context.Background(), tt.in)
		if stats.lbFilter != tt.want {
			t.Errorf("Leaderboard(%+v) asked %+v, want %+v", tt.in, stats.lbFilter, tt.want)
		}
	}
}
