package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/alexedwards/scs/v2"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"golang.org/x/time/rate"
)

const (
	sessionUserKey = "user_id"
	maxBodyBytes   = 1 << 20 // 1 MiB; source code limits are far below this
)

type ctxKey int

const userIDKey ctxKey = iota

// Sessions wraps scs with the few operations handlers need.
type Sessions struct {
	sm *scs.SessionManager
}

func NewSessions(sm *scs.SessionManager) *Sessions { return &Sessions{sm: sm} }

// Login stores the user in a fresh session token (prevents session fixation).
func (s *Sessions) Login(ctx context.Context, userID int64) error {
	if err := s.sm.RenewToken(ctx); err != nil {
		return err
	}
	s.sm.Put(ctx, sessionUserKey, userID)
	return nil
}

// Logout destroys the session.
func (s *Sessions) Logout(ctx context.Context) error { return s.sm.Destroy(ctx) }

// UserID returns the signed-in user, if any.
func (s *Sessions) UserID(ctx context.Context) (int64, bool) {
	id, ok := s.sm.Get(ctx, sessionUserKey).(int64)
	return id, ok && id > 0
}

// loadReadOnly loads the session without scs.LoadAndSave, which buffers the
// whole response and so cannot be used for streams. The session is not
// saved afterwards, so handlers behind it must not modify it.
func (s *Sessions) loadReadOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := ""
		if c, err := r.Cookie(s.sm.Cookie.Name); err == nil {
			token = c.Value
		}
		ctx, err := s.sm.Load(r.Context(), token) // "" gives an empty session
		if err != nil {
			http.Error(w, "session unavailable", http.StatusInternalServerError)
			return
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// requireUser rejects requests without a signed-in user and puts the user id
// in the request context.
func (s *Sessions) requireUser(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			id, ok := s.UserID(r.Context())
			if !ok {
				writeError(w, r, log, domain.ErrUnauthenticated)
				return
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), userIDKey, id)))
		})
	}
}

// currentUserID is set by requireUser.
func currentUserID(ctx context.Context) int64 {
	id, _ := ctx.Value(userIDKey).(int64)
	return id
}

// requireJSONWrites rejects state-changing requests that are not JSON.
// Browsers cannot send a cross-site application/json request without a CORS
// preflight (which we never allow), so together with SameSite cookies this
// blocks CSRF. DELETE has no body and always needs a preflight cross-site.
func requireJSONWrites(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions, http.MethodDelete:
		default:
			mt, _, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
			if mt != "application/json" {
				writeJSON(w, http.StatusUnsupportedMediaType, errorBody{Error: errorDetail{
					Code: "unsupported_media_type", Message: "Send the request body as application/json.",
				}})
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// decodeJSON reads a size-limited JSON body into dst, rejecting unknown fields.
func decodeJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	dec := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBodyBytes))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		var maxErr *http.MaxBytesError
		switch {
		case errors.Is(err, io.EOF):
			return fmt.Errorf("%w: request body is empty", domain.ErrInvalidInput)
		case errors.As(err, &maxErr):
			return fmt.Errorf("%w: request body is too large", domain.ErrInvalidInput)
		default:
			return fmt.Errorf("%w: malformed JSON: %v", domain.ErrInvalidInput, err)
		}
	}
	if dec.More() {
		return fmt.Errorf("%w: request body must be a single JSON object", domain.ErrInvalidInput)
	}
	return nil
}

// ipLimiter is a per-client token bucket, used on login-type endpoints.
type ipLimiter struct {
	mu      sync.Mutex
	clients map[string]*clientLimit
	every   rate.Limit
	burst   int
}

type clientLimit struct {
	lim  *rate.Limiter
	seen time.Time
}

func newIPLimiter(perMinute, burst int) *ipLimiter {
	return &ipLimiter{clients: map[string]*clientLimit{}, every: rate.Limit(float64(perMinute) / 60), burst: burst}
}

func (l *ipLimiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	if len(l.clients) > 10_000 { // forget idle clients so memory stays bounded
		for k, c := range l.clients {
			if now.Sub(c.seen) > 10*time.Minute {
				delete(l.clients, k)
			}
		}
	}
	c, ok := l.clients[key]
	if !ok {
		c = &clientLimit{lim: rate.NewLimiter(l.every, l.burst)}
		l.clients[key] = c
	}
	c.seen = now
	return c.lim.Allow()
}

func (l *ipLimiter) middleware(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !l.allow(strings.ToLower(clientIP(r))) {
				w.Header().Set("Retry-After", "60")
				writeError(w, r, log, domain.ErrRateLimited)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// clientIP is the address of the client. Behind a trusted reverse proxy,
// TRUST_PROXY_HEADERS makes chi's RealIP middleware put the forwarded
// address into RemoteAddr first.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
