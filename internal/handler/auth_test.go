package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/alexedwards/scs/v2"
	"github.com/alexedwards/scs/v2/memstore"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/service"
)

func newTestRouter(ps ProblemService, as AuthService) http.Handler {
	return NewRouter(testDeps(ps, as))
}

func testDeps(ps ProblemService, as AuthService) Deps {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sm := scs.New()
	sm.Store = memstore.New()
	sessions := NewSessions(sm)
	return Deps{
		Log:         log,
		Sessions:    sm,
		Problems:    NewProblemHandler(ps, log),
		Auth:        NewAuthHandler(as, sessions, log),
		Submissions: NewSubmissionHandler(testSubs, testHub, sessions, make(chan struct{}), log),
		Contests:    NewContestHandler(testContests, testHub, sessions, make(chan struct{}), log),
		Profiles:    NewProfileHandler(testProfiles, log),
	}
}

// fakeAuth accepts one account: alice / "password1".
type fakeAuth struct{ resetCalls int }

var alice = domain.User{ID: 7, Username: "alice", Email: "alice@example.com"}

func (f *fakeAuth) Register(_ context.Context, in service.RegisterInput) (domain.User, error) {
	if in.Username == "alice" {
		return domain.User{}, &domain.ConflictError{Field: "username"}
	}
	return domain.User{ID: 8, Username: in.Username, Email: in.Email}, nil
}
func (f *fakeAuth) Login(_ context.Context, login, pw string) (domain.User, error) {
	if login == "alice" && pw == "password1" {
		return alice, nil
	}
	return domain.User{}, domain.ErrInvalidCredentials
}
func (f *fakeAuth) User(_ context.Context, id int64) (domain.User, error) {
	if id == alice.ID {
		return alice, nil
	}
	return domain.User{ID: id, Username: "new"}, nil
}
func (f *fakeAuth) VerifyEmail(context.Context, string) error           { return domain.ErrTokenInvalid }
func (f *fakeAuth) ResendVerification(context.Context, int64) error     { return nil }
func (f *fakeAuth) ForgotPassword(context.Context, string) error        { f.resetCalls++; return nil }
func (f *fakeAuth) ResetPassword(context.Context, string, string) error { return nil }

type apiClient struct {
	t   *testing.T
	srv *httptest.Server
	c   *http.Client
}

func newAPIClient(t *testing.T, h http.Handler) *apiClient {
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	jar, _ := cookiejar.New(nil)
	return &apiClient{t: t, srv: srv, c: &http.Client{Jar: jar}}
}

func (a *apiClient) do(method, path, contentType, body string) (int, map[string]any) {
	a.t.Helper()
	req, _ := http.NewRequest(method, a.srv.URL+path, strings.NewReader(body))
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	resp, err := a.c.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func (a *apiClient) post(path, body string) (int, map[string]any) {
	return a.do(http.MethodPost, path, "application/json", body)
}

func TestLoginSessionLogout(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))

	if code, _ := api.do(http.MethodGet, "/api/v1/auth/me", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("me before login: %d", code)
	}
	if code, body := api.post("/api/v1/auth/login", `{"login":"alice","password":"nope"}`); code != http.StatusUnauthorized || body["error"].(map[string]any)["code"] != "invalid_credentials" {
		t.Fatalf("bad login: %d %v", code, body)
	}
	if code, body := api.post("/api/v1/auth/login", `{"login":"alice","password":"password1"}`); code != http.StatusOK || body["username"] != "alice" {
		t.Fatalf("login: %d %v", code, body)
	}
	if code, body := api.do(http.MethodGet, "/api/v1/auth/me", "", ""); code != http.StatusOK || body["email"] != "alice@example.com" {
		t.Fatalf("me: %d %v", code, body)
	}
	if code, _ := api.post("/api/v1/auth/logout", `{}`); code != http.StatusNoContent {
		t.Fatalf("logout: %d", code)
	}
	if code, _ := api.do(http.MethodGet, "/api/v1/auth/me", "", ""); code != http.StatusUnauthorized {
		t.Fatalf("me after logout: %d", code)
	}
}

func TestRegisterAndErrors(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))

	if code, body := api.post("/api/v1/auth/register", `{"username":"alice","email":"a@b.co","password":"password1"}`); code != http.StatusConflict ||
		body["error"].(map[string]any)["message"] != "This username is already taken." {
		t.Fatalf("duplicate: %d %v", code, body)
	}
	if code, body := api.post("/api/v1/auth/register", `{"username":"bob","email":"b@b.co","password":"password1"}`); code != http.StatusCreated || body["username"] != "bob" {
		t.Fatalf("register: %d %v", code, body)
	}
	if code, body := api.do(http.MethodGet, "/api/v1/auth/me", "", ""); code != http.StatusOK || body["id"] != float64(8) {
		t.Fatalf("register must sign in: %d %v", code, body)
	}
	if code, _ := api.post("/api/v1/auth/register", `{"username":"x","surprise":1}`); code != http.StatusBadRequest {
		t.Fatalf("unknown field: %d", code)
	}
	if code, body := api.post("/api/v1/auth/verify-email", `{"token":"bad"}`); code != http.StatusBadRequest || body["error"].(map[string]any)["code"] != "token_invalid" {
		t.Fatalf("bad token: %d %v", code, body)
	}
}

func TestWritesMustBeJSON(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	code, _ := api.do(http.MethodPost, "/api/v1/auth/login", "application/x-www-form-urlencoded", "login=alice&password=password1")
	if code != http.StatusUnsupportedMediaType {
		t.Fatalf("form post: %d, want 415 (CSRF protection)", code)
	}
}

func TestLoginIsRateLimited(t *testing.T) {
	api := newAPIClient(t, newTestRouter(&fakeProblems{}, &fakeAuth{}))
	var last int
	for i := 0; i < 12; i++ {
		last, _ = api.post("/api/v1/auth/login", `{"login":"alice","password":"wrong"}`)
	}
	if last != http.StatusTooManyRequests {
		t.Fatalf("12th attempt: %d, want 429", last)
	}
}

func TestPublicConfig(t *testing.T) {
	deps := testDeps(&fakeProblems{}, &fakeAuth{})
	deps.Public = PublicConfig{TurnstileSiteKey: "0x4AAA"}
	rec := httptest.NewRecorder()
	NewRouter(deps).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/config", nil))
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), `"turnstileSiteKey":"0x4AAA"`) {
		t.Errorf("config: %d %s", rec.Code, rec.Body)
	}
}

func TestInvalidInputMessage(t *testing.T) {
	_, _, msg := classify(fmt.Errorf("%w: the start time is in the past", domain.ErrInvalidInput))
	if msg != "The start time is in the past." {
		t.Errorf("msg = %q", msg)
	}
	if _, _, msg = classify(domain.ErrInvalidInput); msg != "The request is not valid." {
		t.Errorf("bare msg = %q", msg)
	}
}
