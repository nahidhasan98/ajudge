package webclient

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestClientSendsUserAgentAndKeepsCookies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/set" {
			http.SetCookie(w, &http.Cookie{Name: "sid", Value: "abc"})
			return
		}
		c, err := r.Cookie("sid")
		if err != nil || c.Value != "abc" {
			http.Error(w, "no cookie", http.StatusUnauthorized)
			return
		}
		w.Write([]byte(r.UserAgent()))
	}))
	defer srv.Close()

	c := New(Options{Name: "test"})
	ctx := context.Background()
	if _, err := c.Get(ctx, srv.URL+"/set", nil); err != nil {
		t.Fatal(err)
	}
	resp, err := c.Get(ctx, srv.URL+"/echo", nil)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Status != http.StatusOK || string(resp.Body) != DefaultUserAgent {
		t.Fatalf("status %d body %q", resp.Status, resp.Body)
	}
}

func TestBreakerOpensAfterRepeatedFailures(t *testing.T) {
	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer srv.Close()

	c := New(Options{Name: "test", FailThreshold: 2, BreakerCooldown: time.Hour})
	for i := 0; i < 3; i++ {
		_, err := c.Get(context.Background(), srv.URL, nil)
		if !errors.Is(err, domain.ErrJudgeUnavailable) {
			t.Fatalf("call %d: err = %v, want ErrJudgeUnavailable", i, err)
		}
	}
	if calls != 2 {
		t.Fatalf("server saw %d calls, want 2 (third must be blocked by the breaker)", calls)
	}
}

func TestCloudflareChallengeIsUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("cf-mitigated", "challenge")
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv.Close()

	_, err := New(Options{Name: "test"}).Get(context.Background(), srv.URL, nil)
	if !errors.Is(err, domain.ErrJudgeUnavailable) {
		t.Fatalf("err = %v, want ErrJudgeUnavailable", err)
	}
}
