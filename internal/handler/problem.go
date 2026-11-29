package handler

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/nahidhasan98/ajudge/internal/domain"
)

// ProblemService is what the problem endpoints need. It is defined here, by
// the consumer, so handlers can be tested with a fake.
type ProblemService interface {
	OJs(ctx context.Context) []string
	Search(ctx context.Context, q domain.SearchQuery) (domain.SearchResult, error)
	Problem(ctx context.Context, ref domain.ProblemRef) (domain.Problem, error)
	Languages(ctx context.Context, ref domain.ProblemRef) ([]domain.Language, error)
}

// ProblemHandler serves /api/v1/judges and /api/v1/problems.
type ProblemHandler struct {
	svc ProblemService
	log *slog.Logger
}

func NewProblemHandler(svc ProblemService, log *slog.Logger) *ProblemHandler {
	return &ProblemHandler{svc: svc, log: log}
}

// Routes mounts the endpoints on r.
func (h *ProblemHandler) Routes(r chi.Router) {
	r.Get("/judges", h.judges)
	r.Get("/problems", h.search)
	r.Get("/problems/{oj}/{id}", h.problem)
	r.Get("/problems/{oj}/{id}/languages", h.languages)
}

func (h *ProblemHandler) judges(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, listResponse[string]{Items: nonNil(h.svc.OJs(r.Context()))})
}

func (h *ProblemHandler) search(w http.ResponseWriter, r *http.Request) {
	q := domain.SearchQuery{OJ: r.URL.Query().Get("oj"), Text: r.URL.Query().Get("q")}
	res, err := h.svc.Search(r.Context(), q)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toSearchResponse(res))
}

func (h *ProblemHandler) problem(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Problem(r.Context(), refFrom(r))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toProblemResponse(p))
}

func (h *ProblemHandler) languages(w http.ResponseWriter, r *http.Request) {
	langs, err := h.svc.Languages(r.Context(), refFrom(r))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := make([]languageDTO, 0, len(langs))
	for _, l := range langs {
		out = append(out, languageDTO{ID: l.ID, Name: l.Name})
	}
	writeJSON(w, http.StatusOK, listResponse[languageDTO]{Items: out})
}

func refFrom(r *http.Request) domain.ProblemRef {
	return domain.ProblemRef{OJ: chi.URLParam(r, "oj"), ID: chi.URLParam(r, "id")}
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
