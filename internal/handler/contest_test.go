package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/service"
)

// fakeContests holds contest 1, owned by alice, running and frozen.
type fakeContests struct{ lastInput domain.ContestInput }

var testContests = &fakeContests{}

func runningContest() domain.Contest {
	now := time.Now()
	freeze := now.Add(-time.Minute)
	return domain.Contest{ID: 1, OwnerID: alice.ID, OwnerName: "alice", Title: "Round 1",
		StartsAt: now.Add(-time.Hour), EndsAt: now.Add(time.Hour), FreezeAt: &freeze,
		Problems: []domain.ContestProblem{{Label: "A", Problem: domain.ProblemRef{OJ: "HDU", ID: "1000"}, Title: "A + B"}}}
}

func (f *fakeContests) Create(_ context.Context, owner int64, in domain.ContestInput) (domain.Contest, error) {
	if err := in.Validate(); err != nil {
		return domain.Contest{}, err
	}
	f.lastInput = in
	c := runningContest()
	c.StartsAt, c.EndsAt, c.FreezeAt = in.StartsAt, in.StartsAt.Add(in.Duration), nil
	return c, nil
}
func (f *fakeContests) Update(context.Context, int64, int64, domain.ContestInput) (domain.Contest, error) {
	return domain.Contest{}, fmt.Errorf("%w: the contest has started and can no longer be changed", domain.ErrForbidden)
}
func (f *fakeContests) Delete(_ context.Context, user, id int64) error { return nil }
func (f *fakeContests) Get(_ context.Context, _ int64, id int64) (domain.Contest, error) {
	if id != 1 {
		return domain.Contest{}, domain.ErrNotFound
	}
	return runningContest(), nil
}
func (f *fakeContests) List(_ context.Context, fl domain.ContestFilter) ([]domain.Contest, error) {
	if fl.Phase != "" && fl.Phase != domain.PhaseRunning {
		return nil, domain.ErrInvalidInput
	}
	return []domain.Contest{runningContest()}, nil
}
func (f *fakeContests) Submit(_ context.Context, user, id int64, in service.ContestSubmitInput) (domain.Submission, error) {
	return domain.Submission{ID: 5, UserID: user, ContestID: id, ContestLabel: in.Label, Verdict: domain.Verdict{Status: domain.StatusQueued}}, nil
}
func (f *fakeContests) Submissions(context.Context, int64, int64, domain.SubmissionFilter) ([]domain.Submission, error) {
	return []domain.Submission{{ID: 5, ContestID: 1, ContestLabel: "A"}}, nil
}
func (f *fakeContests) Standings(_ context.Context, viewer, id int64) (domain.Contest, domain.Standings, error) {
	c := runningContest()
	return c, domain.Standings{Frozen: true, Problems: []domain.ProblemStat{{Label: "A", Solved: 1, Tried: 1}},
		Rows: []domain.StandingRow{{Rank: 1, Username: "bob", Solved: 1, Penalty: 12,
			Cells: []domain.StandingCell{{Label: "A", Solved: true, SolvedAt: 12}}}}}, nil
}

func TestContestEndpoints(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))

	_, page := api.do(http.MethodGet, "/api/v1/contests", "", "")
	item := page["items"].([]any)[0].(map[string]any)
	if item["phase"] != "running" || item["durationMinutes"] != float64(120) || item["problems"] != nil {
		t.Fatalf("list item = %v", item)
	}
	if code, _ := api.do(http.MethodGet, "/api/v1/contests?phase=soon", "", ""); code != http.StatusBadRequest {
		t.Fatalf("bad phase: %d", code)
	}

	_, c := api.do(http.MethodGet, "/api/v1/contests/1", "", "")
	if c["problems"].([]any)[0].(map[string]any)["label"] != "A" || c["problemsHidden"] != false {
		t.Fatalf("contest = %v", c)
	}
	if code, _ := api.do(http.MethodGet, "/api/v1/contests/2", "", ""); code != http.StatusNotFound {
		t.Fatalf("missing contest: %d", code)
	}

	_, st := api.do(http.MethodGet, "/api/v1/contests/1/standings", "", "")
	row := st["rows"].([]any)[0].(map[string]any)
	cell := row["cells"].([]any)[0].(map[string]any)
	if st["frozen"] != true || row["penalty"] != float64(12) || cell["solvedAt"] != float64(12) ||
		st["problems"].([]any)[0].(map[string]any)["title"] != "A + B" {
		t.Fatalf("standings = %v", st)
	}

	body := `{"title":"Round 2","startsAt":"2030-01-01T10:00:00Z","durationMinutes":90,"freezeMinutes":0,"problems":[{"oj":"HDU","problemId":"1000"}]}`
	if code, _ := api.post("/api/v1/contests", body); code != http.StatusUnauthorized {
		t.Fatalf("anonymous create: %d", code)
	}
	api.post("/api/v1/auth/login", `{"login":"alice","password":"password1"}`)
	code, created := api.post("/api/v1/contests", body)
	if code != http.StatusCreated || created["endsAt"] != "2030-01-01T11:30:00Z" || testContests.lastInput.Duration != 90*time.Minute {
		t.Fatalf("create: %d %v", code, created)
	}
	code, resp := api.do(http.MethodPut, "/api/v1/contests/1", "application/json", body)
	if code != http.StatusForbidden || !strings.Contains(resp["error"].(map[string]any)["message"].(string), "has started") {
		t.Fatalf("update after start: %d %v", code, resp)
	}
	if code, _ := api.do(http.MethodDelete, "/api/v1/contests/1", "", ""); code != http.StatusNoContent {
		t.Fatalf("delete: %d", code)
	}
	code, sub := api.post("/api/v1/contests/1/submissions", `{"label":"A","languageId":"0","source":"x"}`)
	if code != http.StatusCreated || sub["contestId"] != float64(1) || sub["contestLabel"] != "A" {
		t.Fatalf("contest submit: %d %v", code, sub)
	}
}

func TestContestStreamHidesFrozenVerdicts(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api.srv.URL+"/api/v1/contests/1/stream", nil)
	resp, err := api.c.Do(req) // anonymous viewer
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	topic := service.ContestTopic(1)
	for testHub.Subscribers(topic) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	until := time.Now().Add(time.Hour)
	testHub.Publish(domain.Submission{ID: 8, UserID: 42, ContestID: 1, ContestLabel: "A", HiddenUntil: &until,
		Source: "secret", Verdict: domain.Verdict{Status: domain.StatusAccepted, Text: "Accepted"}}, topic)

	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line, ok := strings.CutPrefix(sc.Text(), "data: ")
		if !ok {
			continue
		}
		var got map[string]any
		_ = json.Unmarshal([]byte(line), &got)
		if got["verdict"].(map[string]any)["status"] != "FROZEN" || got["source"] != nil {
			t.Fatalf("event = %v", got)
		}
		return
	}
	t.Fatal("no event")
}
