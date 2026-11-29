package service

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
)

// fakeJudge is an in-memory judge.Judge for service tests.
type fakeJudge struct {
	name    string
	ojs     []string
	items   []domain.ProblemSummary
	err     error
	delay   time.Duration
	problem domain.Problem

	mu         sync.Mutex
	submitted  []domain.SubmitRequest
	submitErr  error
	verdicts   []domain.Verdict // returned in order; the last one repeats
	verdictErr error
}

func (f *fakeJudge) Name() string                          { return f.name }
func (f *fakeJudge) OJs(context.Context) ([]string, error) { return f.ojs, nil }
func (f *fakeJudge) Verdict(context.Context, string) (domain.Verdict, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.verdictErr != nil {
		return domain.Verdict{}, f.verdictErr
	}
	if len(f.verdicts) == 0 {
		return domain.Verdict{Status: domain.StatusQueued}, nil
	}
	v := f.verdicts[0]
	if len(f.verdicts) > 1 {
		f.verdicts = f.verdicts[1:]
	}
	return v, nil
}
func (f *fakeJudge) Submit(_ context.Context, r domain.SubmitRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.submitErr != nil {
		return "", f.submitErr
	}
	f.submitted = append(f.submitted, r)
	return "run-1", nil
}
func (f *fakeJudge) Languages(context.Context, domain.ProblemRef) ([]domain.Language, error) {
	return []domain.Language{{ID: "1", Name: "C++"}}, nil
}
func (f *fakeJudge) Problem(_ context.Context, ref domain.ProblemRef) (domain.Problem, error) {
	return f.problem, nil
}
func (f *fakeJudge) Search(ctx context.Context, _ domain.SearchQuery) ([]domain.ProblemSummary, error) {
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	return f.items, f.err
}

func newSvc(judges ...judge.Judge) *ProblemService {
	return NewProblemService(judge.NewRegistry(judges...), nil, 50*time.Millisecond, slog.New(slog.NewTextHandler(io.Discard, nil)))
}

func ps(oj, id string) domain.ProblemSummary {
	return domain.ProblemSummary{Ref: domain.ProblemRef{OJ: oj, ID: id}, Title: id}
}

func TestSearchMergesAndReportsUnavailable(t *testing.T) {
	toph := &fakeJudge{name: "Toph", ojs: []string{"Toph"}, items: []domain.ProblemSummary{ps("Toph", "add")}}
	vj := &fakeJudge{name: "VJudge", ojs: []string{"HDU", "Toph"}, items: []domain.ProblemSummary{ps("HDU", "1000"), ps("Toph", "dup")}}
	slow := &fakeJudge{name: "Slow", ojs: []string{"Slow"}, delay: time.Second}
	broken := &fakeJudge{name: "Broken", ojs: []string{"Broken"}, err: domain.ErrJudgeUnavailable}

	res, err := newSvc(toph, vj, slow, broken).Search(context.Background(), domain.SearchQuery{Text: "a"})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, it := range res.Items {
		got[it.Ref.String()] = true
	}
	if !got["Toph-add"] || !got["HDU-1000"] || got["Toph-dup"] {
		t.Errorf("items = %v (VJudge's copy of a Toph problem must be dropped)", got)
	}
	if len(res.Unavailable) != 2 || res.Unavailable[0] != "Broken" || res.Unavailable[1] != "Slow" {
		t.Errorf("unavailable = %v", res.Unavailable)
	}
}

func TestSearchSingleJudgeAndValidation(t *testing.T) {
	vj := &fakeJudge{name: "VJudge", ojs: []string{"HDU"}, items: []domain.ProblemSummary{ps("HDU", "1000")}}
	svc := newSvc(vj)
	ctx := context.Background()

	if _, err := svc.Search(ctx, domain.SearchQuery{Text: "  "}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("empty query: err = %v", err)
	}
	if _, err := svc.Search(ctx, domain.SearchQuery{OJ: "Nope", Text: "x"}); !errors.Is(err, domain.ErrUnsupportedJudge) {
		t.Errorf("unknown OJ: err = %v", err)
	}
	res, err := svc.Search(ctx, domain.SearchQuery{OJ: "HDU", Text: "1000"})
	if err != nil || len(res.Items) != 1 {
		t.Errorf("res=%+v err=%v", res, err)
	}
}

func TestProblemRoutesToOwner(t *testing.T) {
	vj := &fakeJudge{name: "VJudge", ojs: []string{"HDU"}, problem: domain.Problem{Title: "A + B"}}
	svc := newSvc(vj)
	p, err := svc.Problem(context.Background(), domain.ProblemRef{OJ: "HDU", ID: "1000"})
	if err != nil || p.Title != "A + B" {
		t.Fatalf("p=%+v err=%v", p, err)
	}
	if _, err := svc.Problem(context.Background(), domain.ProblemRef{OJ: "HDU"}); !errors.Is(err, domain.ErrInvalidInput) {
		t.Fatalf("missing id: err = %v", err)
	}
}
