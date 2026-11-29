package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestContestRepo(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users, contests, subs := NewUserRepo(pool), NewContestRepo(pool), NewSubmissionRepo(pool)
	owner, _ := users.Create(ctx, domain.User{Username: "owner", Email: "o@example.com", PasswordHash: "h"})
	alice, _ := users.Create(ctx, domain.User{Username: "alice", Email: "a@example.com", PasswordHash: "h"})

	now := time.Now().UTC().Truncate(time.Microsecond)
	freeze := now.Add(30 * time.Minute)
	mk := func(start time.Time, title string) domain.Contest {
		t.Helper()
		c, err := contests.Create(ctx, domain.Contest{
			OwnerID: owner.ID, Title: title, StartsAt: start, EndsAt: start.Add(time.Hour),
			Problems: []domain.ContestProblem{
				{Label: "A", Problem: domain.ProblemRef{OJ: "HDU", ID: "1000"}, Title: "A + B"},
				{Label: "B", Problem: domain.ProblemRef{OJ: "Toph", ID: "add"}, Title: "Add"},
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	running := mk(now.Add(-10*time.Minute), "Running")
	upcoming := mk(now.Add(time.Hour), "Upcoming")
	ended := mk(now.Add(-3*time.Hour), "Ended")

	if running.OwnerName != "owner" || len(running.Problems) != 2 || running.Problems[1].Problem.OJ != "Toph" || !running.StartsAt.Equal(now.Add(-10*time.Minute)) {
		t.Fatalf("created = %+v", running)
	}
	for phase, want := range map[domain.ContestPhase]int64{domain.PhaseRunning: running.ID, domain.PhaseUpcoming: upcoming.ID, domain.PhaseEnded: ended.ID} {
		got, err := contests.List(ctx, domain.ContestFilter{Phase: phase, Limit: 10})
		if err != nil || len(got) != 1 || got[0].ID != want {
			t.Fatalf("%s: %+v %v", phase, got, err)
		}
	}

	// update replaces settings and problems
	upcoming.Title, upcoming.FreezeAt = "Upcoming v2", &freeze
	upcoming.StartsAt, upcoming.EndsAt = now.Add(10*time.Minute), now.Add(70*time.Minute)
	upcoming.Problems = upcoming.Problems[:1]
	got, err := contests.Update(ctx, upcoming)
	if err != nil || got.Title != "Upcoming v2" || len(got.Problems) != 1 || got.FreezeAt == nil {
		t.Fatalf("update: %+v %v", got, err)
	}
	bad := upcoming
	bad.EndsAt = bad.StartsAt
	if _, err := contests.Update(ctx, bad); err == nil {
		t.Fatal("ends before start was accepted")
	}

	// only in-time contest submissions feed the standings
	in := func(label string, contestID int64) {
		t.Helper()
		if _, err := subs.Create(ctx, domain.Submission{UserID: alice.ID, Problem: domain.ProblemRef{OJ: "HDU", ID: "1000"},
			LanguageID: "1", Source: "x", Judge: "VJudge", RemoteID: "r", ContestID: contestID, ContestLabel: label,
			Verdict: domain.Verdict{Status: domain.StatusQueued}}, now); err != nil {
			t.Fatal(err)
		}
	}
	in("A", running.ID)
	in("B", running.ID)
	in("A", ended.ID) // made after that contest ended
	in("", 0)         // practice
	entries, err := subs.ContestEntries(ctx, running.ID)
	if err != nil || len(entries) != 2 || entries[0].Label != "A" || entries[0].Username != "alice" {
		t.Fatalf("entries = %+v %v", entries, err)
	}
	if e, _ := subs.ContestEntries(ctx, ended.ID); len(e) != 0 {
		t.Fatalf("late submission counted: %+v", e)
	}
	if l, _ := subs.List(ctx, domain.SubmissionFilter{Contest: running.ID, Label: "B", Limit: 10}); len(l) != 1 || l[0].ContestLabel != "B" {
		t.Fatalf("contest filter: %+v", l)
	}

	// deleting a contest keeps its submissions as practice
	if err := contests.Delete(ctx, running.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := contests.ByID(ctx, running.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("deleted contest: %v", err)
	}
	if l, _ := subs.List(ctx, domain.SubmissionFilter{UserID: alice.ID, Limit: 10}); len(l) != 4 {
		t.Fatalf("submissions after delete: %d", len(l))
	}
	if err := contests.Delete(ctx, running.ID); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("second delete: %v", err)
	}
}
