// Package handler is the HTTP layer: it decodes requests, calls services and
// encodes JSON. It holds no business rules.
package handler

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strings"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

type errorBody struct {
	Error errorDetail `json:"error"`
}

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// writeError maps domain errors to HTTP status codes. Unknown errors are
// logged and hidden behind a generic message.
func writeError(w http.ResponseWriter, r *http.Request, log *slog.Logger, err error) {
	status, code, msg := classify(err)
	if status >= 500 {
		log.ErrorContext(r.Context(), "request failed", "method", r.Method, "path", r.URL.Path, "status", status, "err", err)
	}
	writeJSON(w, status, errorBody{Error: errorDetail{Code: code, Message: msg}})
}

func classify(err error) (status int, code, msg string) {
	var rejected *domain.SubmitRejectedError
	var conflict *domain.ConflictError
	switch {
	case errors.As(err, &conflict):
		return http.StatusConflict, "conflict", "This " + conflict.Field + " is already taken."
	case errors.Is(err, domain.ErrInvalidCredentials):
		return http.StatusUnauthorized, "invalid_credentials", "Wrong username or password."
	case errors.Is(err, domain.ErrUnauthenticated):
		return http.StatusUnauthorized, "unauthenticated", "Please sign in."
	case errors.Is(err, domain.ErrForbidden):
		return http.StatusForbidden, "forbidden", detail(err, domain.ErrForbidden, "You are not allowed to do this.")
	case errors.Is(err, domain.ErrContestClosed):
		return http.StatusConflict, "contest_closed", "The contest is not running."
	case errors.Is(err, domain.ErrTokenInvalid):
		return http.StatusBadRequest, "token_invalid", "This link is invalid or has expired."
	case errors.Is(err, domain.ErrRateLimited):
		return http.StatusTooManyRequests, "rate_limited", "Too many attempts. Please wait a minute and try again."
	case errors.As(err, &rejected):
		return http.StatusUnprocessableEntity, "submit_rejected", rejected.Reason
	case errors.Is(err, domain.ErrInvalidInput):
		return http.StatusBadRequest, "invalid_input", detail(err, domain.ErrInvalidInput, "The request is not valid.")
	case errors.Is(err, domain.ErrNotFound):
		return http.StatusNotFound, "not_found", "Not found."
	case errors.Is(err, domain.ErrUnsupportedJudge):
		return http.StatusNotFound, "unsupported_judge", "This judge is not supported."
	case errors.Is(err, domain.ErrSubmitNotAllowed):
		return http.StatusUnprocessableEntity, "submit_not_allowed", "This judge does not accept submissions through AJudge."
	case errors.Is(err, domain.ErrJudgeAuth):
		return http.StatusBadGateway, "judge_auth", "AJudge could not sign in to the judge. Please try again later."
	case errors.Is(err, domain.ErrJudgeUnavailable), errors.Is(err, context.DeadlineExceeded):
		return http.StatusServiceUnavailable, "judge_unavailable", "The judge is not responding right now. Please try again later."
	default:
		return http.StatusInternalServerError, "internal", "Something went wrong."
	}
}

// detail returns the reason wrapped around base ("not allowed: <reason>")
// as a sentence, or fallback when err is base itself.
func detail(err, base error, fallback string) string {
	reason, ok := strings.CutPrefix(err.Error(), base.Error()+": ")
	if !ok || reason == "" {
		return fallback
	}
	reason = strings.ToUpper(reason[:1]) + reason[1:]
	if !strings.HasSuffix(reason, ".") && !strings.HasSuffix(reason, "?") && !strings.HasSuffix(reason, "!") {
		reason += "."
	}
	return reason
}
