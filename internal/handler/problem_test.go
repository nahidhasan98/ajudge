package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

type fakeProblems struct {
	err     error
	lastRef domain.ProblemRef
}

func (f *fakeProblems) OJs(context.Context) []string { return []string{"HDU", "Toph"} }
func (f *fakeProblems) Search(_ context.Context, q domain.SearchQuery) (domain.SearchResult, error) {
	if f.err != nil {
		return domain.SearchResult{}, f.err
	}
	return domain.SearchResult{Items: []domain.ProblemSummary{{Ref: domain.ProblemRef{OJ: "HDU", ID: "1000"}, Title: q.Text}}}, nil
}
func (f *fakeProblems) Problem(_ context.Context, ref domain.ProblemRef) (domain.Problem, error) {
	f.lastRef = ref
	if f.err != nil {
		return domain.Problem{}, f.err
	}
	return domain.Problem{Ref: ref, Title: "A + B", Samples: []domain.Sample{{Input: "1 1\n", Output: "2\n"}}}, nil
}
func (f *fakeProblems) Languages(context.Context, domain.ProblemRef) ([]domain.Language, error) {
	return []domain.Language{{ID: "0", Name: "G++"}}, f.err
}

func serve(t *testing.T, svc ProblemService, path string) (*httptest.ResponseRecorder, map[string]any) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	rec := httptest.NewRecorder()
	NewRouter(log, NewProblemHandler(svc, log)).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("%s: response is not JSON: %q", path, rec.Body.String())
	}
	return rec, body
}

func TestProblemEndpoints(t *testing.T) {
	svc := &fakeProblems{}

	rec, body := serve(t, svc, "/api/v1/problems?q=sum")
	if rec.Code != http.StatusOK || body["items"].([]any)[0].(map[string]any)["title"] != "sum" {
		t.Errorf("search: %d %v", rec.Code, body)
	}
	if _, ok := body["unavailable"].([]any); !ok {
		t.Errorf("unavailable must be an array, got %v", body["unavailable"])
	}

	rec, body = serve(t, svc, "/api/v1/problems/%E8%AE%A1%E8%92%9C%E5%AE%A2/T1001")
	if rec.Code != http.StatusOK || svc.lastRef.OJ != "计蒜客" || svc.lastRef.ID != "T1001" {
		t.Errorf("problem: %d ref=%+v", rec.Code, svc.lastRef)
	}
	if body["samples"].([]any)[0].(map[string]any)["output"] != "2\n" {
		t.Errorf("problem body: %v", body)
	}

	rec, body = serve(t, svc, "/api/v1/judges")
	if rec.Code != http.StatusOK || len(body["items"].([]any)) != 2 {
		t.Errorf("judges: %d %v", rec.Code, body)
	}
}

func TestErrorMapping(t *testing.T) {
	cases := []struct {
		err    error
		status int
		code   string
	}{
		{fmt.Errorf("%w: q", domain.ErrInvalidInput), 400, "invalid_input"},
		{domain.ErrNotFound, 404, "not_found"},
		{domain.ErrUnsupportedJudge, 404, "unsupported_judge"},
		{fmt.Errorf("x: %w", domain.ErrJudgeUnavailable), 503, "judge_unavailable"},
		{domain.ErrJudgeAuth, 502, "judge_auth"},
		{&domain.SubmitRejectedError{Reason: "too long"}, 422, "submit_rejected"},
		{fmt.Errorf("boom"), 500, "internal"},
	}
	for _, c := range cases {
		rec, body := serve(t, &fakeProblems{err: c.err}, "/api/v1/problems/HDU/1000")
		got := body["error"].(map[string]any)["code"]
		if rec.Code != c.status || got != c.code {
			t.Errorf("%v: got %d %v, want %d %s", c.err, rec.Code, got, c.status, c.code)
		}
	}
	_, body := serve(t, &fakeProblems{err: fmt.Errorf("secret db detail")}, "/api/v1/problems/HDU/1000")
	if body["error"].(map[string]any)["message"] != "Something went wrong." {
		t.Error("internal error details must not leak")
	}
}
