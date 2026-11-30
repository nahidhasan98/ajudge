package handler

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

func TestSPA(t *testing.T) {
	dist := fstest.MapFS{
		"index.html":      {Data: []byte("<!doctype html><div id=root></div>")},
		"assets/app-1.js": {Data: []byte("console.log(1)")},
		"favicon.svg":     {Data: []byte("<svg/>")},
	}
	spa, err := SPA(dist)
	if err != nil {
		t.Fatal(err)
	}
	deps := testDeps(&fakeProblems{}, &fakeAuth{})
	deps.Web = spa
	router := NewRouter(deps)

	tests := []struct {
		path, wantType, wantCache string
		wantStatus                int
		wantBody                  string
	}{
		{"/", "text/html", "no-cache", 200, "id=root"},
		{"/contests/12/standings", "text/html", "no-cache", 200, "id=root"},
		{"/assets/app-1.js", "javascript", "immutable", 200, "console.log"},
		{"/favicon.svg", "image/svg", "max-age=3600", 200, "<svg"},
		{"/assets/missing.js", "", "", 404, ""},
		{"/api/v1/nope", "application/json", "", 404, "not_found"},
	}
	for _, tt := range tests {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.path, nil))
		if rec.Code != tt.wantStatus {
			t.Errorf("%s: status %d, want %d", tt.path, rec.Code, tt.wantStatus)
			continue
		}
		if !strings.Contains(rec.Header().Get("Content-Type"), tt.wantType) {
			t.Errorf("%s: content type %q, want %q", tt.path, rec.Header().Get("Content-Type"), tt.wantType)
		}
		if !strings.Contains(rec.Header().Get("Cache-Control"), tt.wantCache) {
			t.Errorf("%s: cache %q, want %q", tt.path, rec.Header().Get("Cache-Control"), tt.wantCache)
		}
		if !strings.Contains(rec.Body.String(), tt.wantBody) {
			t.Errorf("%s: body %q lacks %q", tt.path, rec.Body.String(), tt.wantBody)
		}
	}

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "script-src 'self'") {
		t.Errorf("index has CSP %q", csp)
	}
}
