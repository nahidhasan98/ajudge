package service

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

type memContests struct {
	mu   sync.Mutex
	rows map[int64]domain.Contest
}

func (m *memContests) Create(_ context.Context, c domain.Contest) (domain.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c.ID = int64(len(m.rows) + 1)
	m.rows[c.ID] = c
	return c, nil
}
func (m *memContests) Update(_ context.Context, c domain.Contest) (domain.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[c.ID] = c
	return c, nil
}
func (m *memContests) Delete(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.rows, id)
	return nil
}
func (m *memContests) ByID(_ context.Context, id int64) (domain.Contest, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c, ok := m.rows[id]
	if !ok {
		return domain.Contest{}, domain.ErrNotFound
	}
	return c, nil
}
func (m *memContests) List(context.Context, domain.ContestFilter) ([]domain.Contest, error) {
	return nil, nil
}

func TestContestLifecycle(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	carol, _ := f.users.Create(ctx, domain.User{Username: "carol", Email: "c@example.com"})
	_ = f.users.MarkEmailVerified(ctx, carol.ID)

	clock := time.Now()
	now := func() time.Time { return clock }
	f.subs.now, f.svc.now = now, now
	cs := NewContestService(&memContests{rows: map[int64]domain.Contest{}}, f.subs, f.svc, f.users, f.problems, f.svc.log)
	cs.now = now

	in := domain.ContestInput{Title: "Round 1", StartsAt: clock.Add(time.Hour), Duration: 2 * time.Hour, Freeze: 30 * time.Minute,
		Problems: []domain.ProblemRef{hdu1000, {OJ: "HDU", ID: "1001"}}}

	if _, err := cs.Create(ctx, 2, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("unverified owner: %v", err)
	}
	past := in
	past.StartsAt = clock.Add(-time.Hour)
	if _, err := cs.Create(ctx, 1, past); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("past start: %v", err)
	}
	f.judge.problem.SubmitAllowed = false
	if _, err := cs.Create(ctx, 1, in); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("problem without bot submit: %v", err)
	}
	f.judge.problem.SubmitAllowed = true

	c, err := cs.Create(ctx, 1, in)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Problems) != 2 || c.Problems[1].Label != "B" || c.Problems[0].Title != "A + B" || c.FreezeAt == nil ||
		!c.FreezeAt.Equal(c.EndsAt.Add(-30*time.Minute)) {
		t.Fatalf("created = %+v", c)
	}

	// before the start: problems are secret, nobody can submit, the owner can edit
	if got, _ := cs.Get(ctx, carol.ID, c.ID); got.Problems != nil {
		t.Fatal("problems visible before the start")
	}
	if got, _ := cs.Get(ctx, 1, c.ID); len(got.Problems) != 2 {
		t.Fatal("owner cannot see problems")
	}
	sub := ContestSubmitInput{Label: "a", LanguageID: "1", Source: "x"}
	if _, err := cs.Submit(ctx, carol.ID, c.ID, sub); !errors.Is(err, domain.ErrContestClosed) {
		t.Fatalf("submit before start: %v", err)
	}
	if _, err := cs.Update(ctx, carol.ID, c.ID, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("update by non-owner: %v", err)
	}
	in.Title = "Round 1 (Div. 2)"
	if got, err := cs.Update(ctx, 1, c.ID, in); err != nil || got.Title != in.Title {
		t.Fatalf("owner update: %v", err)
	}

	// running
	clock = c.StartsAt.Add(10 * time.Minute)
	if _, err := cs.Update(ctx, 1, c.ID, in); !errors.Is(err, domain.ErrForbidden) {
		t.Fatalf("update after start: %v", err)
	}
	if _, err := cs.Submit(ctx, carol.ID, c.ID, ContestSubmitInput{Label: "Z", LanguageID: "1", Source: "x"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("unknown label: %v", err)
	}
	s1, err := cs.Submit(ctx, carol.ID, c.ID, sub)
	if err != nil || s1.ContestID != c.ID || s1.ContestLabel != "A" || s1.HiddenUntil != nil {
		t.Fatalf("contest submit: %+v %v", s1, err)
	}

	// frozen: user 1 is the owner, so a third viewer (id 99) is the public
	clock = c.EndsAt.Add(-10 * time.Minute)
	s2, err := cs.Submit(ctx, 1, c.ID, ContestSubmitInput{Label: "B", LanguageID: "1", Source: "y"})
	if err != nil || s2.HiddenUntil == nil {
		t.Fatalf("frozen submit: %+v %v", s2, err)
	}
	f.judge.verdicts = []domain.Verdict{{Status: domain.StatusAccepted, Text: "Accepted"}, {Status: domain.StatusAccepted, Text: "Accepted"}}
	f.subs.dueNow()
	f.worker.runOnce(ctx)

	_, st, err := cs.Standings(ctx, 99, c.ID)
	if err != nil || !st.Frozen || len(st.Rows) != 2 {
		t.Fatalf("public standings: %+v %v", st, err)
	}
	for _, r := range st.Rows {
		if r.UserID == 1 && (r.Solved != 0 || r.Cells[1].Pending != 1) {
			t.Fatalf("frozen AC leaked: %+v", r)
		}
		if r.UserID == carol.ID && (r.Solved != 1 || r.Penalty != 10) {
			t.Fatalf("carol = %+v", r)
		}
	}
	if _, st, _ = cs.Standings(ctx, 1, c.ID); st.Frozen || st.Rows[0].Solved != 1 {
		t.Fatalf("owner standings: %+v", st)
	}

	list, _ := cs.Submissions(ctx, 99, c.ID, domain.SubmissionFilter{})
	for _, s := range list {
		if s.ID == s2.ID && s.Verdict.Status != domain.StatusFrozen {
			t.Fatalf("frozen verdict leaked in list: %+v", s.Verdict)
		}
	}
	if got, _ := f.svc.Get(ctx, 99, s2.ID); got.Verdict.Status != domain.StatusFrozen {
		t.Fatalf("frozen verdict leaked in Get: %+v", got.Verdict)
	}
	if got, _ := f.svc.Get(ctx, 1, s2.ID); got.Verdict.Status != domain.StatusAccepted {
		t.Fatalf("author cannot see own verdict: %+v", got.Verdict)
	}

	// ended: everything is public again
	clock = c.EndsAt.Add(time.Minute)
	if _, err := cs.Submit(ctx, carol.ID, c.ID, sub); !errors.Is(err, domain.ErrContestClosed) {
		t.Fatalf("submit after end: %v", err)
	}
	if _, st, _ = cs.Standings(ctx, 99, c.ID); st.Frozen {
		t.Fatal("still frozen after the end")
	}
}
