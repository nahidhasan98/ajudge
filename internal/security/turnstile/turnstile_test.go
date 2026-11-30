package turnstile

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestVerify(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("secret") != "s3cret" || r.Form.Get("remoteip") != "203.0.113.7" {
			t.Errorf("form = %v", r.Form)
		}
		switch r.Form.Get("response") {
		case "good":
			_, _ = w.Write([]byte(`{"success":true}`))
		case "broken":
			w.WriteHeader(http.StatusBadGateway)
		default:
			_, _ = w.Write([]byte(`{"success":false,"error-codes":["invalid-input-response"]}`))
		}
	}))
	defer srv.Close()
	v := New("s3cret")
	v.endpoint = srv.URL
	ctx := context.Background()

	if err := v.Verify(ctx, "good", "203.0.113.7"); err != nil {
		t.Errorf("good token: %v", err)
	}
	if err := v.Verify(ctx, "bad", "203.0.113.7"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("bad token: %v", err)
	}
	if err := v.Verify(ctx, " ", "203.0.113.7"); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("empty token: %v", err)
	}
	if err := v.Verify(ctx, "broken", "203.0.113.7"); err == nil || errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("Cloudflare down should be a server error, got %v", err)
	}
}
