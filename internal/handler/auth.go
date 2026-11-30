package handler

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/service"
)

// AuthService is what the account endpoints need.
type AuthService interface {
	Register(ctx context.Context, in service.RegisterInput) (domain.User, error)
	Login(ctx context.Context, login, password string) (domain.User, error)
	User(ctx context.Context, id int64) (domain.User, error)
	VerifyEmail(ctx context.Context, token string) error
	ResendVerification(ctx context.Context, userID int64) error
	ForgotPassword(ctx context.Context, email string) error
	ResetPassword(ctx context.Context, token, newPassword string) error
}

// AuthHandler serves /api/v1/auth.
type AuthHandler struct {
	svc      AuthService
	sessions *Sessions
	limiter  *ipLimiter
	log      *slog.Logger
}

func NewAuthHandler(svc AuthService, sessions *Sessions, log *slog.Logger) *AuthHandler {
	return &AuthHandler{svc: svc, sessions: sessions, limiter: newIPLimiter(10, 10), log: log}
}

// Routes mounts the endpoints under /auth.
func (h *AuthHandler) Routes(r chi.Router) {
	r.Route("/auth", func(r chi.Router) {
		r.Group(func(r chi.Router) {
			r.Use(h.limiter.middleware(h.log)) // slow down password guessing and email spam
			r.Post("/register", h.register)
			r.Post("/login", h.login)
			r.Post("/forgot-password", h.forgotPassword)
			r.Post("/reset-password", h.resetPassword)
			r.Post("/verify-email", h.verifyEmail)
		})
		r.Post("/logout", h.logout)
		r.Group(func(r chi.Router) {
			r.Use(h.sessions.requireUser(h.log))
			r.Get("/me", h.me)
			r.With(h.limiter.middleware(h.log)).Post("/resend-verification", h.resendVerification)
		})
	})
}

type userDTO struct {
	ID            int64     `json:"id"`
	Username      string    `json:"username"`
	Email         string    `json:"email"`
	FullName      string    `json:"fullName"`
	EmailVerified bool      `json:"emailVerified"`
	CreatedAt     time.Time `json:"createdAt"`
}

func toUserDTO(u domain.User) userDTO {
	return userDTO{ID: u.ID, Username: u.Username, Email: u.Email, FullName: u.FullName, EmailVerified: u.EmailVerified(), CreatedAt: u.CreatedAt}
}

func (h *AuthHandler) register(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username   string `json:"username"`
		Email      string `json:"email"`
		FullName   string `json:"fullName"`
		Password   string `json:"password"`
		Website    string `json:"website"` // honeypot
		HumanToken string `json:"humanToken"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	u, err := h.svc.Register(r.Context(), service.RegisterInput{
		Username: in.Username, Email: in.Email, FullName: in.FullName, Password: in.Password,
		Honeypot: in.Website, HumanToken: in.HumanToken, RemoteIP: clientIP(r),
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.sessions.Login(r.Context(), u.ID); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toUserDTO(u))
}

func (h *AuthHandler) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Login    string `json:"login"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	u, err := h.svc.Login(r.Context(), in.Login, in.Password)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.sessions.Login(r.Context(), u.ID); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (h *AuthHandler) logout(w http.ResponseWriter, r *http.Request) {
	if err := h.sessions.Logout(r.Context()); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) me(w http.ResponseWriter, r *http.Request) {
	u, err := h.svc.User(r.Context(), currentUserID(r.Context()))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toUserDTO(u))
}

func (h *AuthHandler) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token string `json:"token"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.svc.VerifyEmail(r.Context(), in.Token); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *AuthHandler) resendVerification(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.ResendVerification(r.Context(), currentUserID(r.Context())); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusAccepted)
}

func (h *AuthHandler) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email string `json:"email"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.svc.ForgotPassword(r.Context(), in.Email); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusAccepted) // same answer whether or not the email is registered
}

func (h *AuthHandler) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Token    string `json:"token"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.svc.ResetPassword(r.Context(), in.Token, in.Password); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
