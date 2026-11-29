package handler

import (
	"bufio"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/live"
	"github.com/nahidhasan98/ajudge/internal/service"
)

type fakeSubs struct {
	mu   sync.Mutex
	last domain.SubmitInput
}

func (f *fakeSubs) Submit(_ context.Context, userID int64, in domain.SubmitInput) (domain.Submission, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.last = in
	if err := in.Validate(); err != nil {
		return domain.Submission{}, err
	}
	return domain.Submission{ID: 1, UserID: userID, Username: "alice", Problem: in.Problem, Source: in.Source,
		Verdict: domain.Verdict{Status: domain.StatusQueued, Text: "Queued"}}, nil
}
func (f *fakeSubs) Get(_ context.Context, viewer, id int64) (domain.Submission, error) {
	if id != 1 {
		return domain.Submission{}, domain.ErrNotFound
	}
	s := domain.Submission{ID: 1, UserID: alice.ID, Verdict: domain.Verdict{Status: domain.StatusAccepted}}
	if viewer == alice.ID {
		s.Source = "int main(){}"
	}
	return s, nil
}
func (f *fakeSubs) List(_ context.Context, _ int64, fl domain.SubmissionFilter, _ bool) ([]domain.Submission, error) {
	if fl.Limit == 0 {
		fl.Limit = 50
	}
	out := []domain.Submission{}
	for id := int64(10); id > 0 && len(out) < fl.Limit; id-- {
		if fl.BeforeID == 0 || id < fl.BeforeID {
			out = append(out, domain.Submission{ID: id, Verdict: domain.Verdict{Status: domain.StatusAccepted}})
		}
	}
	return out, nil
}

var (
	testSubs = &fakeSubs{}
	testHub  = live.NewHub[domain.Submission](8)
)

func TestSubmitNeedsLogin(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	body := `{"oj":"HDU","problemId":"1000","languageId":"0","source":"int main(){}"}`
	if code, _ := api.post("/api/v1/submissions", body); code != http.StatusUnauthorized {
		t.Fatalf("anonymous submit: %d", code)
	}
	api.post("/api/v1/auth/login", `{"login":"alice","password":"password1"}`)
	code, resp := api.post("/api/v1/submissions", body)
	if code != http.StatusCreated || resp["verdict"].(map[string]any)["status"] != "QUEUED" || resp["verdict"].(map[string]any)["final"] != false {
		t.Fatalf("submit: %d %v", code, resp)
	}
	if code, _ := api.post("/api/v1/submissions", `{"oj":"HDU","problemId":"1000","languageId":"0","source":""}`); code != http.StatusBadRequest {
		t.Fatalf("empty source: %d", code)
	}
}

func TestSubmissionSourceAndPaging(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	if _, body := api.do(http.MethodGet, "/api/v1/submissions/1", "", ""); body["source"] != nil {
		t.Fatal("anonymous viewer got source")
	}
	api.post("/api/v1/auth/login", `{"login":"alice","password":"password1"}`)
	if _, body := api.do(http.MethodGet, "/api/v1/submissions/1", "", ""); body["source"] != "int main(){}" {
		t.Fatal("author did not get source")
	}
	if code, _ := api.do(http.MethodGet, "/api/v1/submissions/abc", "", ""); code != http.StatusNotFound {
		t.Fatalf("bad id: %d", code)
	}

	_, page := api.do(http.MethodGet, "/api/v1/submissions?limit=4", "", "")
	if len(page["items"].([]any)) != 4 || page["nextBefore"] != float64(7) {
		t.Fatalf("page 1: %v", page)
	}
	_, page = api.do(http.MethodGet, "/api/v1/submissions?limit=4&before=7", "", "")
	if page["items"].([]any)[0].(map[string]any)["id"] != float64(6) {
		t.Fatalf("page 2: %v", page)
	}
	if code, _ := api.do(http.MethodGet, "/api/v1/submissions?limit=x", "", ""); code != http.StatusBadRequest {
		t.Fatalf("bad limit: %d", code)
	}
}

func TestSubmissionStream(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	if code, _ := api.do(http.MethodGet, "/api/v1/submissions/stream", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("anonymous stream: %d", code)
	}
	api.post("/api/v1/auth/login", `{"login":"alice","password":"password1"}`)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, api.srv.URL+"/api/v1/submissions/stream", nil)
	resp, err := api.c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("content type %q", ct)
	}

	// wait until the handler has subscribed, then publish
	topic := service.UserTopic(alice.ID)
	for testHub.Subscribers(topic) == 0 {
		time.Sleep(5 * time.Millisecond)
	}
	testHub.Publish(domain.Submission{ID: 42, UserID: alice.ID, Verdict: domain.Verdict{Status: domain.StatusAccepted, Text: "Accepted"}}, topic)
	testHub.Publish(domain.Submission{ID: 99, UserID: 1234}, service.UserTopic(1234)) // someone else's

	sc := bufio.NewScanner(resp.Body)
	for sc.Scan() {
		line := sc.Text()
		if !strings.HasPrefix(line, "data: ") {
			continue
		}
		var got map[string]any
		if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &got); err != nil {
			t.Fatal(err)
		}
		if got["id"] != float64(42) || got["verdict"].(map[string]any)["final"] != true {
			t.Fatalf("event = %v", got)
		}
		return
	}
	t.Fatalf("stream ended without an event: %v", sc.Err())
}
