// Package judge defines the contract every remote-judge adapter implements,
// and a Registry that picks the adapter for a given origin judge.
package judge

import (
	"context"
	"fmt"
	"sort"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

// Judge talks to one remote site. One adapter may serve many origin judges
// (VJudge proxies HDU, AtCoder, UVA, ...).
type Judge interface {
	// Name of the adapter, e.g. "VJudge".
	Name() string
	// OJs lists the origin judges this adapter currently serves.
	OJs(ctx context.Context) ([]string, error)
	Search(ctx context.Context, q domain.SearchQuery) ([]domain.ProblemSummary, error)
	Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error)
	Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error)
	// Submit sends a solution and returns the judge's run id.
	Submit(ctx context.Context, req domain.SubmitRequest) (string, error)
	// Verdict reads the current verdict of a run id returned by Submit.
	Verdict(ctx context.Context, runID string) (domain.Verdict, error)
}

// Credentials is the bot account an adapter logs in with.
type Credentials struct {
	Username string
	Password string
}

// Configured reports whether both fields are set.
func (c Credentials) Configured() bool { return c.Username != "" && c.Password != "" }

// Registry resolves origin judges to adapters. Adapters registered first win,
// so a direct adapter (Toph) is preferred over a proxy that also lists it.
type Registry struct {
	judges []Judge
}

// NewRegistry keeps the given priority order.
func NewRegistry(judges ...Judge) *Registry {
	return &Registry{judges: judges}
}

// Judges returns the adapters in priority order.
func (r *Registry) Judges() []Judge { return r.judges }

// ForOJ returns the adapter serving oj.
func (r *Registry) ForOJ(ctx context.Context, oj string) (Judge, error) {
	for _, j := range r.judges {
		ojs, err := j.OJs(ctx)
		if err != nil {
			continue // that adapter is down; a later one may still serve oj
		}
		for _, o := range ojs {
			if o == oj {
				return j, nil
			}
		}
	}
	return nil, fmt.Errorf("%w: %q", domain.ErrUnsupportedJudge, oj)
}

// OJs lists every origin judge served by some adapter, sorted, each once.
func (r *Registry) OJs(ctx context.Context) []string {
	seen := map[string]bool{}
	var out []string
	for _, j := range r.judges {
		ojs, err := j.OJs(ctx)
		if err != nil {
			continue
		}
		for _, o := range ojs {
			if !seen[o] {
				seen[o] = true
				out = append(out, o)
			}
		}
	}
	sort.Strings(out)
	return out
}

// Owner returns, for each origin judge, the adapter that serves it
// (respecting priority). Used to avoid asking two adapters for the same OJ.
func (r *Registry) Owner(ctx context.Context) map[string]Judge {
	owner := map[string]Judge{}
	for _, j := range r.judges {
		ojs, err := j.OJs(ctx)
		if err != nil {
			continue
		}
		for _, o := range ojs {
			if _, ok := owner[o]; !ok {
				owner[o] = j
			}
		}
	}
	return owner
}
