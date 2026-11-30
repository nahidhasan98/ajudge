package handler

import (
	"bytes"
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// contentSecurityPolicy keeps the frontend to its own scripts. Statement
// images come from the origin judges, so images may load from anywhere.
// Turnstile, when on, adds Cloudflare's script and frame.
func contentSecurityPolicy(turnstile bool) string {
	script, frame := "'self'", "'none'"
	if turnstile {
		script, frame = "'self' https://challenges.cloudflare.com", "https://challenges.cloudflare.com"
	}
	return "default-src 'self'; script-src " + script + "; frame-src " + frame + "; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data: https: http:; font-src 'self' data:; connect-src 'self'; " +
		"object-src 'none'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'"
}

// SPAOptions tunes the frontend's security headers.
type SPAOptions struct {
	Turnstile bool // allow the Cloudflare Turnstile widget
}

// SPA serves the built frontend. Files under /assets/ have hashed names and
// are cached for a year; any other path that is not a file gets index.html,
// so client-side routes work on reload.
func SPA(dist fs.FS, opt SPAOptions) (http.Handler, error) {
	index, err := fs.ReadFile(dist, "index.html")
	if err != nil {
		return nil, errors.New("frontend build has no index.html")
	}
	files := http.FileServerFS(dist)
	csp := contentSecurityPolicy(opt.Turnstile)
	start := time.Now()

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "strict-origin-when-cross-origin")

		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		if name != "" && name != "index.html" {
			if st, err := fs.Stat(dist, name); err == nil && !st.IsDir() {
				if strings.HasPrefix(name, "assets/") {
					h.Set("Cache-Control", "public, max-age=31536000, immutable")
				} else {
					h.Set("Cache-Control", "public, max-age=3600")
				}
				files.ServeHTTP(w, r)
				return
			}
			// A missing file with an extension is a real 404, not a page.
			if path.Ext(name) != "" {
				http.NotFound(w, r)
				return
			}
		}
		h.Set("Content-Type", "text/html; charset=utf-8")
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", csp)
		h.Set("X-Frame-Options", "DENY")
		http.ServeContent(w, r, "index.html", start, bytes.NewReader(index))
	}), nil
}
