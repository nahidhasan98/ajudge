package postgres

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestSubmissionRepo(t *testing.T) {
	ctx := context.Background()
	pool := testPool(t)
	users, repo := NewUserRepo(pool), NewSubmissionRepo(pool)
	alice, err := users.Create(ctx, domain.User{Username: "alice", Email: "a@example.com", PasswordHash: "h"})
	if err != nil {
		t.Fatal(err)
	}
	bob, _ := users.Create(ctx, domain.User{Username: "bob", Email: "b@example.com", PasswordHash: "h"})

	mk := func(u domain.User, oj, id string, next time.Time) domain.Submission {
		t.Helper()
		s, err := repo.Create(ctx, domain.Submission{
			UserID: u.ID, Problem: domain.ProblemRef{OJ: oj, ID: id}, ProblemTitle: "T",
			LanguageID: "1", LanguageName: "C++", Source: "src", Judge: "VJudge", RemoteID: "r" + id,
			Verdict: domain.Verdict{Status: domain.StatusQueued, Text: "Queued"},
		}, next)
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	past, future := time.Now().Add(-time.Second), time.Now().Add(time.Hour)
	s1 := mk(alice, "HDU", "1000", past)
	s2 := mk(bob, "HDU", "1001", past)
	s3 := mk(alice, "Toph", "add", future)

	if s1.Username != "alice" || s1.Source != "src" || s1.RemoteID != "r1000" {
		t.Fatalf("created = %+v", s1)
	}
	if _, err := repo.ByID(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing: %v", err)
	}

	// filters and keyset paging
	all, _ := repo.List(ctx, domain.SubmissionFilter{Limit: 10})
	if len(all) != 3 || all[0].ID != s3.ID || all[0].Source != "" {
		t.Fatalf("list all = %+v", all)
	}
	if got, _ := repo.List(ctx, domain.SubmissionFilter{Username: "ALICE", Limit: 10}); len(got) != 2 {
		t.Fatalf("by username: %d", len(got))
	}
	if got, _ := repo.List(ctx, domain.SubmissionFilter{UserID: bob.ID, Limit: 10}); len(got) != 1 || got[0].ID != s2.ID {
		t.Fatalf("by user id: %+v", got)
	}
	if got, _ := repo.List(ctx, domain.SubmissionFilter{Problem: domain.ProblemRef{OJ: "HDU"}, Limit: 10}); len(got) != 2 {
		t.Fatalf("by oj: %d", len(got))
	}
	if got, _ := repo.List(ctx, domain.SubmissionFilter{BeforeID: s3.ID, Limit: 1}); len(got) != 1 || got[0].ID != s2.ID {
		t.Fatalf("paging: %+v", got)
	}

	// only due rows are claimed, and a claim leases them
	due, err := repo.ClaimDue(ctx, 10, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if len(due) != 2 {
		t.Fatalf("due = %+v", due)
	}
	if again, _ := repo.ClaimDue(ctx, 10, time.Minute); len(again) != 0 {
		t.Fatalf("leased rows claimed again: %+v", again)
	}

	tm, mem := 15, 1024
	if err := repo.UpdateVerdict(ctx, s1.ID, domain.Verdict{Status: domain.StatusAccepted, Text: "Accepted", TimeMS: &tm, MemoryKB: &mem}, nil); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.ByID(ctx, s1.ID)
	if got.Verdict.Status != domain.StatusAccepted || *got.Verdict.TimeMS != 15 || *got.Verdict.MemoryKB != 1024 {
		t.Fatalf("verdict = %+v", got.Verdict)
	}
	if got, _ := repo.List(ctx, domain.SubmissionFilter{Status: domain.StatusAccepted, Limit: 10}); len(got) != 1 {
		t.Fatalf("by status: %d", len(got))
	}

	if err := repo.UpdateVerdict(ctx, s2.ID, domain.Verdict{Status: domain.StatusRunning, Text: "Running (2/5)", Progress: &domain.Progress{Done: 2, Total: 5}}, &past); err != nil {
		t.Fatal(err)
	}
	if got, _ := repo.ByID(ctx, s2.ID); got.Verdict.Progress == nil || got.Verdict.Progress.Done != 2 {
		t.Fatalf("progress = %+v", got.Verdict)
	}
	due, _ = repo.ClaimDue(ctx, 10, time.Minute)
	if len(due) != 1 || due[0].ID != s2.ID || due[0].Attempts != 1 {
		t.Fatalf("after update, due = %+v", due)
	}
	if err := repo.Postpone(ctx, s2.ID, past); err != nil {
		t.Fatal(err)
	}
	if due, _ = repo.ClaimDue(ctx, 10, time.Minute); len(due) != 1 || due[0].Attempts != 2 {
		t.Fatalf("after postpone, due = %+v", due)
	}
}

func TestProblemCache(t *testing.T) {
	ctx := context.Background()
	c := NewProblemCache(testPool(t))
	ref := domain.ProblemRef{OJ: "HDU", ID: "1000"}
	if _, _, err := c.Get(ctx, ref); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("empty cache: %v", err)
	}
	p := domain.Problem{Ref: ref, Title: "A + B", SubmitAllowed: true}
	if err := c.Put(ctx, p); err != nil {
		t.Fatal(err)
	}
	got, at, err := c.Get(ctx, ref)
	if err != nil || got.Title != "A + B" || !got.SubmitAllowed || time.Since(at) > time.Minute {
		t.Fatalf("cached = %+v %v %v", got, at, err)
	}
}
