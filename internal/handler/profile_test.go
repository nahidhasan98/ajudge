package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

type fakeProfiles struct {
	gotLoc    *time.Location
	gotFilter domain.LeaderboardFilter
}

var testProfiles = &fakeProfiles{}

func (f *fakeProfiles) Profile(_ context.Context, name string, loc *time.Location) (domain.Profile, error) {
	f.gotLoc = loc
	switch name {
	case "noman":
		return domain.Profile{
			Username: "Noman", FullName: "Noman A", Rank: 1, Solved: 191, Tried: 200, Submissions: 300, Accepted: 220,
			Verdicts: map[domain.VerdictStatus]int{domain.StatusAccepted: 220},
			Judges:   []domain.JudgeSolved{{OJ: "Toph", Solved: 100}},
			Activity: []domain.DayCount{{Day: "2026-11-30", Count: 4}},
		}, nil
	case "newbie":
		return domain.Profile{Username: "newbie"}, nil
	}
	return domain.Profile{}, domain.ErrNotFound
}

func (f *fakeProfiles) Leaderboard(_ context.Context, lf domain.LeaderboardFilter) (domain.Leaderboard, error) {
	f.gotFilter = lf
	return domain.Leaderboard{Total: 1, Items: []domain.LeaderboardEntry{{Rank: 1, Username: "Noman", Solved: 191}}}, nil
}

func (f *fakeProfiles) JudgeTotals(context.Context) ([]domain.JudgeTotal, error) {
	return []domain.JudgeTotal{{OJ: "Toph", Problems: 300, Users: 40}}, nil
}

func TestProfileEndpoints(t *testing.T) {
	router := newTestRouter(&fakeProblems{}, &fakeAuth{})
	get := func(path string) (*httptest.ResponseRecorder, map[string]any) {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		var body map[string]any
		_ = json.Unmarshal(rec.Body.Bytes(), &body)
		return rec, body
	}

	rec, body := get("/api/v1/users/noman?tz=Asia/Dhaka")
	if rec.Code != 200 || body["username"] != "Noman" || body["rank"] != 1.0 || body["timeZone"] != "Asia/Dhaka" {
		t.Fatalf("profile: %d %v", rec.Code, body)
	}
	if testProfiles.gotLoc.String() != "Asia/Dhaka" {
		t.Errorf("loc = %v", testProfiles.gotLoc)
	}
	if _, ok := body["email"]; ok {
		t.Error("profile exposes the email address")
	}
	if v := body["verdicts"].(map[string]any); v["AC"] != 220.0 {
		t.Errorf("verdicts = %v", v)
	}

	if _, body = get("/api/v1/users/newbie"); body["rank"] != nil || body["judges"] == nil || body["activity"] == nil {
		t.Errorf("empty profile = %v", body)
	}
	if rec, _ = get("/api/v1/users/ghost"); rec.Code != 404 {
		t.Errorf("missing user: %d", rec.Code)
	}
	if rec, _ = get("/api/v1/users/noman?tz=Mars/Base"); rec.Code != 400 {
		t.Errorf("bad tz: %d", rec.Code)
	}

	rec, body = get("/api/v1/leaderboard?oj=Toph&limit=10&offset=20")
	if rec.Code != 200 || body["total"] != 1.0 || testProfiles.gotFilter != (domain.LeaderboardFilter{OJ: "Toph", Limit: 10, Offset: 20}) {
		t.Errorf("leaderboard: %d %v %+v", rec.Code, body, testProfiles.gotFilter)
	}
	if rec, _ = get("/api/v1/leaderboard?limit=x"); rec.Code != 400 {
		t.Errorf("bad limit: %d", rec.Code)
	}
	if rec, body = get("/api/v1/leaderboard/judges"); rec.Code != 200 || len(body["items"].([]any)) != 1 {
		t.Errorf("judges: %d %v", rec.Code, body)
	}
}
