package handler

import (
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
)

// requestTimeout bounds one API call. A problem page can need two judge
// requests, so this is above the scraper's per-request timeout.
const requestTimeout = 45 * time.Second

// Deps are the handlers the router mounts.
type Deps struct {
	Log         *slog.Logger
	Sessions    *scs.SessionManager
	Problems    *ProblemHandler
	Auth        *AuthHandler
	Submissions *SubmissionHandler
	Contests    *ContestHandler
	Profiles    *ProfileHandler
	// Web serves the frontend for every path outside /api; nil in development.
	Web http.Handler
	// Public is configuration the frontend needs, served at /api/v1/config.
	Public PublicConfig
	// TrustProxyHeaders takes the client address from X-Forwarded-For.
	TrustProxyHeaders bool
}

// PublicConfig is safe to show anyone.
type PublicConfig struct {
	TurnstileSiteKey string `json:"turnstileSiteKey"`
}

// NewRouter builds the HTTP routes.
func NewRouter(d Deps) http.Handler {
	r := chi.NewRouter()
	if d.TrustProxyHeaders {
		r.Use(middleware.RealIP)
	}
	r.Use(middleware.RequestID)
	r.Use(requestLogger(d.Log))
	r.Use(middleware.Recoverer)

	r.Get("/healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})

	r.Route("/api/v1", func(api chi.Router) {
		api.Use(requireJSONWrites)

		// Long-lived event streams: no timeout, no response buffering.
		api.Group(d.Submissions.StreamRoute)
		api.Group(d.Contests.StreamRoute)

		api.Group(func(api chi.Router) {
			api.Use(middleware.Timeout(requestTimeout))
			api.Use(d.Sessions.LoadAndSave)
			api.Get("/config", func(w http.ResponseWriter, _ *http.Request) {
				writeJSON(w, http.StatusOK, d.Public)
			})
			d.Problems.Routes(api)
			d.Auth.Routes(api)
			d.Submissions.Routes(api)
			d.Contests.Routes(api)
			d.Profiles.Routes(api)
		})
	})

	apiNotFound := func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, errorBody{Error: errorDetail{Code: "not_found", Message: "No such endpoint."}})
	}
	r.NotFound(func(w http.ResponseWriter, r *http.Request) {
		if d.Web == nil || r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			apiNotFound(w, r)
			return
		}
		d.Web.ServeHTTP(w, r)
	})
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusMethodNotAllowed, errorBody{Error: errorDetail{Code: "method_not_allowed", Message: "Method not allowed."}})
	})
	return r
}

// requestLogger writes one structured line per request.
func requestLogger(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
			next.ServeHTTP(ww, r)
			log.InfoContext(r.Context(), "http",
				"method", r.Method,
				"path", r.URL.Path,
				"status", ww.Status(),
				"bytes", ww.BytesWritten(),
				"duration_ms", time.Since(start).Milliseconds(),
				"request_id", middleware.GetReqID(r.Context()),
			)
		})
	}
}
