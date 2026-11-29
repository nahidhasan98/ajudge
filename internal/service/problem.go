// Package service holds the business rules. It depends on domain types and
// on the judge.Registry, never on HTTP or a database driver.
package service

import (
	"context"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/judge"
	"golang.org/x/sync/errgroup"
)

const (
	maxQueryLen       = 100
	maxSearchParallel = 8
)

// ProblemService searches and reads problems across all judges.
type ProblemService struct {
	judges        *judge.Registry
	searchTimeout time.Duration
	log           *slog.Logger
}

// NewProblemService wires the service.
func NewProblemService(judges *judge.Registry, searchTimeout time.Duration, log *slog.Logger) *ProblemService {
	return &ProblemService{judges: judges, searchTimeout: searchTimeout, log: log}
}

// OJs lists every origin judge users can pick from.
func (s *ProblemService) OJs(ctx context.Context) []string { return s.judges.OJs(ctx) }

// Search asks every adapter in parallel (or only the one serving q.OJ).
// A judge that fails or times out is reported in Unavailable instead of
// failing the whole search.
func (s *ProblemService) Search(ctx context.Context, q domain.SearchQuery) (domain.SearchResult, error) {
	q.Text = strings.TrimSpace(q.Text)
	q.OJ = strings.TrimSpace(q.OJ)
	if q.Text == "" {
		return domain.SearchResult{}, fmt.Errorf("%w: search text is required", domain.ErrInvalidInput)
	}
	if len(q.Text) > maxQueryLen {
		return domain.SearchResult{}, fmt.Errorf("%w: search text is too long", domain.ErrInvalidInput)
	}

	owner := s.judges.Owner(ctx)
	var targets []judge.Judge
	if q.OJ != "" {
		j, ok := owner[q.OJ]
		if !ok {
			return domain.SearchResult{}, fmt.Errorf("%w: %q", domain.ErrUnsupportedJudge, q.OJ)
		}
		targets = []judge.Judge{j}
	} else {
		targets = s.judges.Judges()
	}

	var (
		mu  sync.Mutex
		res domain.SearchResult
	)
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(maxSearchParallel)
	for _, j := range targets {
		g.Go(func() error {
			jctx, cancel := context.WithTimeout(gctx, s.searchTimeout)
			defer cancel()

			items, err := j.Search(jctx, q)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				s.log.WarnContext(ctx, "search failed", "judge", j.Name(), "err", err)
				res.Unavailable = append(res.Unavailable, j.Name())
				return nil // one judge failing must not cancel the others
			}
			for _, it := range items {
				// A proxy (VJudge) may also list problems of a judge we
				// serve directly (Toph); keep only the owner's copy.
				if owner[it.Ref.OJ] == j {
					res.Items = append(res.Items, it)
				}
			}
			return nil
		})
	}
	_ = g.Wait() // goroutines never return errors

	sort.Strings(res.Unavailable)
	return res, nil
}

// Problem returns a full statement.
func (s *ProblemService) Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error) {
	j, err := s.forRef(ctx, ref)
	if err != nil {
		return domain.Problem{}, err
	}
	return j.Problem(ctx, ref)
}

// Languages lists the languages a problem accepts.
func (s *ProblemService) Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error) {
	j, err := s.forRef(ctx, ref)
	if err != nil {
		return nil, err
	}
	return j.Languages(ctx, ref)
}

func (s *ProblemService) forRef(ctx context.Context, ref domain.ProblemRef) (judge.Judge, error) {
	if err := ref.Validate(); err != nil {
		return nil, err
	}
	return s.judges.ForOJ(ctx, ref.OJ)
}
