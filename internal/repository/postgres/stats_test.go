package postgres

import (
	"context"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestStatsRepo(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users, stats := NewUserRepo(pool), NewStatsRepo(pool)
	mkUser := func(name string) int64 {
		t.Helper()
		u, err := users.Create(ctx, domain.User{Username: name, Email: name + "@example.com", PasswordHash: "h"})
		if err != nil {
			t.Fatal(err)
		}
		return u.ID
	}
	ann, bob, cat := mkUser("ann"), mkUser("bob"), mkUser("cat")

	day := time.Date(2026, 11, 30, 20, 0, 0, 0, time.UTC) // 02:00 on Dec 1 in Dhaka
	future := time.Now().Add(time.Hour)
	sub := func(uid int64, oj, pid, status string, at time.Time, hidden *time.Time) {
		t.Helper()
		_, err := pool.Exec(ctx, `INSERT INTO submissions (user_id, oj, problem_id, language_id, source, judge, remote_run_id, status, created_at, hidden_until)
			VALUES ($1, $2, $3, '1', 'x', 'test', '1', $4, $5, $6)`, uid, oj, pid, status, at, hidden)
		if err != nil {
			t.Fatal(err)
		}
	}
	// ann: 2 solved (one twice), 1 wrong elsewhere
	sub(ann, "HDU", "1000", "WA", day, nil)
	sub(ann, "HDU", "1000", "AC", day.Add(time.Minute), nil)
	sub(ann, "HDU", "1000", "AC", day.Add(2*time.Minute), nil)
	sub(ann, "Toph", "add", "AC", day.Add(-48*time.Hour), nil)
	sub(ann, "Toph", "hard", "TLE", day.Add(-48*time.Hour), nil)
	// bob: 2 solved, reached the count later than ann; a frozen AC must not count
	sub(bob, "HDU", "1000", "AC", day.Add(-time.Hour), nil)
	sub(bob, "Toph", "add", "AC", day.Add(time.Hour), nil)
	sub(bob, "Toph", "hard", "AC", time.Now(), &future)
	// cat: nothing accepted
	sub(cat, "HDU", "1000", "CE", day, nil)

	solved, tried, n, acc, err := stats.Totals(ctx, ann)
	if err != nil || solved != 2 || tried != 3 || n != 5 || acc != 3 {
		t.Fatalf("ann totals = %d %d %d %d %v", solved, tried, n, acc, err)
	}
	if solved, _, _, acc, _ := stats.Totals(ctx, bob); solved != 2 || acc != 2 {
		t.Errorf("bob totals count the frozen AC: solved %d accepted %d", solved, acc)
	}
	v, _ := stats.Verdicts(ctx, bob)
	if v[domain.StatusAccepted] != 2 || len(v) != 1 {
		t.Errorf("bob verdicts = %v", v)
	}
	judges, _ := stats.SolvedByJudge(ctx, ann)
	if len(judges) != 2 || judges[0].Solved != 1 {
		t.Errorf("ann judges = %+v", judges)
	}

	dhaka, _ := time.LoadLocation("Asia/Dhaka")
	act, err := stats.Activity(ctx, ann, day.Add(-7*24*time.Hour), dhaka)
	if err != nil || len(act) != 2 || act[1] != (domain.DayCount{Day: "2026-12-01", Count: 3}) || act[0].Day != "2026-11-29" {
		t.Errorf("ann activity = %+v %v", act, err)
	}

	if r, _ := stats.Rank(ctx, 2); r != 1 {
		t.Errorf("rank for 2 solved = %d", r)
	}
	if r, _ := stats.Rank(ctx, 1); r != 3 {
		t.Errorf("rank for 1 solved = %d, want 3", r)
	}

	lb, err := stats.Leaderboard(ctx, domain.LeaderboardFilter{Limit: 10})
	if err != nil || lb.Total != 2 || len(lb.Items) != 2 {
		t.Fatalf("leaderboard = %+v %v", lb, err)
	}
	// same count, ann reached 2 first (Dec 1 02:01 Dhaka vs bob's 03:00)
	if lb.Items[0].Username != "ann" || lb.Items[0].Rank != 1 || lb.Items[1].Rank != 1 {
		t.Errorf("leaderboard order = %+v", lb.Items)
	}
	lb, _ = stats.Leaderboard(ctx, domain.LeaderboardFilter{OJ: "Toph", Limit: 10})
	if lb.Total != 2 || lb.Items[0].Username != "ann" {
		t.Errorf("Toph leaderboard = %+v", lb)
	}
	lb, _ = stats.Leaderboard(ctx, domain.LeaderboardFilter{Limit: 1, Offset: 1})
	if len(lb.Items) != 1 || lb.Items[0].Username != "bob" {
		t.Errorf("page 2 = %+v", lb.Items)
	}

	tot, _ := stats.JudgeTotals(ctx)
	if len(tot) != 2 || tot[0].Problems != 1 || tot[0].Users != 2 {
		t.Errorf("judge totals = %+v", tot)
	}
}
