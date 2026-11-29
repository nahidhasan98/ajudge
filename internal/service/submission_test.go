package service

import (
	"context"
	"errors"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
)

// memSubs is an in-memory SubmissionRepository.
type memSubs struct {
	mu   sync.Mutex
	rows map[int64]*memSub
	now  func() time.Time
}

type memSub struct {
	s        domain.Submission
	next     *time.Time
	attempts int
}

func newMemSubs() *memSubs { return &memSubs{rows: map[int64]*memSub{}, now: time.Now} }

func (m *memSubs) Create(_ context.Context, s domain.Submission, next time.Time) (domain.Submission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s.ID = int64(len(m.rows) + 1)
	s.CreatedAt = m.now()
	m.rows[s.ID] = &memSub{s: s, next: &next}
	return s, nil
}
func (m *memSubs) ByID(_ context.Context, id int64) (domain.Submission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	r, ok := m.rows[id]
	if !ok {
		return domain.Submission{}, domain.ErrNotFound
	}
	return r.s, nil
}
func (m *memSubs) List(_ context.Context, f domain.SubmissionFilter) ([]domain.Submission, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.Submission
	for _, r := range m.rows {
		if (f.UserID != 0 && r.s.UserID != f.UserID) || (f.Contest != 0 && r.s.ContestID != f.Contest) {
			continue
		}
		s := r.s
		s.Source = ""
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID > out[j].ID })
	if len(out) > f.Limit {
		out = out[:f.Limit]
	}
	return out, nil
}
func (m *memSubs) ClaimDue(_ context.Context, limit int, lease time.Duration) ([]domain.DueCheck, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.DueCheck
	for _, r := range m.rows {
		if r.next != nil && !r.next.After(time.Now()) && len(out) < limit {
			t := time.Now().Add(lease)
			r.next = &t
			out = append(out, domain.DueCheck{ID: r.s.ID, OJ: r.s.Problem.OJ, RemoteID: r.s.RemoteID, Attempts: r.attempts, CreatedAt: r.s.CreatedAt})
		}
	}
	return out, nil
}
func (m *memSubs) UpdateVerdict(_ context.Context, id int64, v domain.Verdict, next *time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	r := m.rows[id]
	r.s.Verdict, r.next = v, next
	r.attempts++
	return nil
}
func (m *memSubs) Postpone(_ context.Context, id int64, next time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.rows[id].next = &next
	m.rows[id].attempts++
	return nil
}

func (m *memSubs) ContestEntries(_ context.Context, contestID int64) ([]domain.StandingsEntry, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	var out []domain.StandingsEntry
	for _, r := range m.rows {
		if r.s.ContestID == contestID {
			out = append(out, domain.StandingsEntry{SubmissionID: r.s.ID, UserID: r.s.UserID, Username: r.s.Username,
				Label: r.s.ContestLabel, Status: r.s.Verdict.Status, CreatedAt: r.s.CreatedAt, HiddenUntil: r.s.HiddenUntil})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].SubmissionID < out[j].SubmissionID })
	return out, nil
}

// dueNow makes every pending submission due immediately.
func (m *memSubs) dueNow() {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().Add(-time.Millisecond)
	for _, r := range m.rows {
		if r.next != nil {
			r.next = &now
		}
	}
}

type recEvents struct {
	mu  sync.Mutex
	got []domain.Submission
}

func (r *recEvents) Publish(s domain.Submission, topics ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(topics) == 0 || topics[0] != UserTopic(s.UserID) {
		panic("event not addressed to the owner")
	}
	r.got = append(r.got, s)
}

type submitFixture struct {
	svc      *SubmissionService
	worker   *VerdictWorker
	subs     *memSubs
	judge    *fakeJudge
	events   *recEvents
	users    *memUsers
	problems *ProblemService
}

func newSubmitFixture(t *testing.T) *submitFixture {
	t.Helper()
	fj := &fakeJudge{name: "VJudge", ojs: []string{"HDU"}, problem: domain.Problem{Title: "A + B", SubmitAllowed: true}}
	reg := judge.NewRegistry(fj)
	users := newMemUsers()
	ctx := context.Background()
	u, _ := users.Create(ctx, domain.User{Username: "verified", Email: "v@example.com"})
	_ = users.MarkEmailVerified(ctx, u.ID)
	_, _ = users.Create(ctx, domain.User{Username: "unverified", Email: "u@example.com"})

	subs, events := newMemSubs(), &recEvents{}
	log := newSvc().log
	problems := NewProblemService(reg, nil, time.Second, log)
	worker := NewVerdictWorker(subs, reg, events, log)
	svc := NewSubmissionService(subs, users, problems, reg, events, worker.Kick, log)
	return &submitFixture{svc: svc, worker: worker, subs: subs, judge: fj, events: events, users: users, problems: problems}
}

var hdu1000 = domain.ProblemRef{OJ: "HDU", ID: "1000"}

func TestSubmitThenWorkerFollowsVerdict(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	f.judge.verdicts = []domain.Verdict{
		{Status: domain.StatusRunning, Text: "Running (1/3)", Progress: &domain.Progress{Done: 1, Total: 3}},
		{Status: domain.StatusAccepted, Text: "Accepted"},
	}

	sub, err := f.svc.Submit(ctx, 1, domain.SubmitInput{Problem: hdu1000, LanguageID: "1", Source: "int main(){}"})
	if err != nil {
		t.Fatal(err)
	}
	if sub.Verdict.Status != domain.StatusQueued || sub.RemoteID != "run-1" || sub.LanguageName != "C++" || sub.ProblemTitle != "A + B" {
		t.Fatalf("created = %+v", sub)
	}

	f.subs.dueNow()
	f.worker.runOnce(ctx)
	got, _ := f.subs.ByID(ctx, sub.ID)
	if got.Verdict.Status != domain.StatusRunning {
		t.Fatalf("after first check: %+v", got.Verdict)
	}

	f.subs.dueNow()
	f.worker.runOnce(ctx)
	got, _ = f.subs.ByID(ctx, sub.ID)
	if got.Verdict.Status != domain.StatusAccepted {
		t.Fatalf("after second check: %+v", got.Verdict)
	}

	f.subs.dueNow()
	if n := f.worker.runOnce(ctx); n != 0 {
		t.Fatalf("final verdict was checked again (%d)", n)
	}

	if len(f.events.got) != 3 { // queued, running, accepted
		t.Fatalf("events = %d", len(f.events.got))
	}
	for _, e := range f.events.got {
		if e.Source != "" {
			t.Fatal("source code leaked into a live event")
		}
	}
}

func TestSubmitRules(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	ok := domain.SubmitInput{Problem: hdu1000, LanguageID: "1", Source: "x"}

	if _, err := f.svc.Submit(ctx, 2, ok); !errors.Is(err, domain.ErrForbidden) {
		t.Errorf("unverified email: %v", err)
	}
	bad := ok
	bad.LanguageID = "999"
	if _, err := f.svc.Submit(ctx, 1, bad); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("unknown language: %v", err)
	}
	f.judge.problem.SubmitAllowed = false
	if _, err := f.svc.Submit(ctx, 1, ok); !errors.Is(err, domain.ErrSubmitNotAllowed) {
		t.Errorf("blocked problem: %v", err)
	}
	f.judge.problem.SubmitAllowed = true
	f.judge.submitErr = &domain.SubmitRejectedError{Reason: "too frequent"}
	if _, err := f.svc.Submit(ctx, 1, ok); !errors.Is(err, domain.ErrSubmitRejected) {
		t.Errorf("judge rejection: %v", err)
	}
	if subs, _ := f.svc.List(ctx, 1, domain.SubmissionFilter{}, false); len(subs) != 0 {
		t.Errorf("rejected submissions must not be stored: %d", len(subs))
	}
}

func TestSubmitRateLimitPerUser(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	in := domain.SubmitInput{Problem: hdu1000, LanguageID: "1", Source: "x"}
	var err error
	for i := 0; i < 4 && err == nil; i++ {
		_, err = f.svc.Submit(ctx, 1, in)
	}
	if !errors.Is(err, domain.ErrRateLimited) {
		t.Fatalf("4th quick submit: %v", err)
	}
}

func TestSourceVisibleOnlyToAuthor(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	sub, _ := f.svc.Submit(ctx, 1, domain.SubmitInput{Problem: hdu1000, LanguageID: "1", Source: "secret"})
	if s, _ := f.svc.Get(ctx, 1, sub.ID); s.Source != "secret" {
		t.Error("author cannot see own source")
	}
	if s, _ := f.svc.Get(ctx, 2, sub.ID); s.Source != "" {
		t.Error("other user can see source")
	}
}

func TestWorkerGivesUpAndRetriesOnErrors(t *testing.T) {
	f := newSubmitFixture(t)
	ctx := context.Background()
	sub, _ := f.svc.Submit(ctx, 1, domain.SubmitInput{Problem: hdu1000, LanguageID: "1", Source: "x"})

	f.judge.verdictErr = domain.ErrJudgeUnavailable
	f.subs.dueNow()
	f.worker.runOnce(ctx)
	if got, _ := f.subs.ByID(ctx, sub.ID); got.Verdict.Status != domain.StatusQueued {
		t.Fatalf("judge error must keep the verdict: %+v", got.Verdict)
	}

	f.worker.giveUpAfter = 0
	f.subs.dueNow()
	f.worker.runOnce(ctx)
	if got, _ := f.subs.ByID(ctx, sub.ID); got.Verdict.Status != domain.StatusJudgeError {
		t.Fatalf("expected give-up verdict, got %+v", got.Verdict)
	}
}
