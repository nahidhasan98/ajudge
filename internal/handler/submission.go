package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/service"
)

// SubmissionService is what the submission endpoints need.
type SubmissionService interface {
	Submit(ctx context.Context, userID int64, in domain.SubmitInput) (domain.Submission, error)
	Get(ctx context.Context, viewerID, id int64) (domain.Submission, error)
	List(ctx context.Context, viewerID int64, f domain.SubmissionFilter, revealHidden bool) ([]domain.Submission, error)
}

// SubmissionStream lets a handler follow live submission updates.
type SubmissionStream interface {
	Subscribe(topic string) (<-chan domain.Submission, func())
}

const streamPing = 25 * time.Second

// SubmissionHandler serves /api/v1/submissions.
type SubmissionHandler struct {
	svc      SubmissionService
	stream   SubmissionStream
	sessions *Sessions
	done     <-chan struct{} // closed on server shutdown to end open streams
	log      *slog.Logger
}

func NewSubmissionHandler(svc SubmissionService, stream SubmissionStream, sessions *Sessions, done <-chan struct{}, log *slog.Logger) *SubmissionHandler {
	return &SubmissionHandler{svc: svc, stream: stream, sessions: sessions, done: done, log: log}
}

// Routes mounts the regular endpoints.
func (h *SubmissionHandler) Routes(r chi.Router) {
	r.Get("/submissions", h.list)
	r.Get("/submissions/{id}", h.get)
	r.With(h.sessions.requireUser(h.log)).Post("/submissions", h.submit)
}

// StreamRoute mounts the event stream. It must sit outside response
// buffering and request timeouts.
func (h *SubmissionHandler) StreamRoute(r chi.Router) {
	r.With(h.sessions.loadReadOnly, h.sessions.requireUser(h.log)).Get("/submissions/stream", h.streamEvents)
}

type verdictDTO struct {
	Status   string       `json:"status"`
	Text     string       `json:"text"`
	Final    bool         `json:"final"`
	Progress *progressDTO `json:"progress"`
	TimeMS   *int         `json:"timeMs"`
	MemoryKB *int         `json:"memoryKb"`
}

type progressDTO struct {
	Done  int `json:"done"`
	Total int `json:"total"`
}

type submissionDTO struct {
	ID           int64      `json:"id"`
	Username     string     `json:"username"`
	OJ           string     `json:"oj"`
	ProblemID    string     `json:"problemId"`
	ProblemTitle string     `json:"problemTitle"`
	LanguageID   string     `json:"languageId"`
	LanguageName string     `json:"languageName"`
	Verdict      verdictDTO `json:"verdict"`
	CreatedAt    time.Time  `json:"createdAt"`
	ContestID    int64      `json:"contestId,omitempty"`
	ContestLabel string     `json:"contestLabel,omitempty"`
	Source       string     `json:"source,omitempty"`
}

func toSubmissionDTO(s domain.Submission) submissionDTO {
	v := verdictDTO{
		Status: string(s.Verdict.Status), Text: s.Verdict.Text, Final: s.Verdict.Status.Final(),
		TimeMS: s.Verdict.TimeMS, MemoryKB: s.Verdict.MemoryKB,
	}
	if p := s.Verdict.Progress; p != nil && !v.Final {
		v.Progress = &progressDTO{Done: p.Done, Total: p.Total}
	}
	return submissionDTO{
		ID: s.ID, Username: s.Username, OJ: s.Problem.OJ, ProblemID: s.Problem.ID, ProblemTitle: s.ProblemTitle,
		LanguageID: s.LanguageID, LanguageName: s.LanguageName, Verdict: v, CreatedAt: s.CreatedAt,
		ContestID: s.ContestID, ContestLabel: s.ContestLabel, Source: s.Source,
	}
}

func (h *SubmissionHandler) submit(w http.ResponseWriter, r *http.Request) {
	var in struct {
		OJ         string `json:"oj"`
		ProblemID  string `json:"problemId"`
		LanguageID string `json:"languageId"`
		Source     string `json:"source"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sub, err := h.svc.Submit(r.Context(), currentUserID(r.Context()), domain.SubmitInput{
		Problem: domain.ProblemRef{OJ: in.OJ, ID: in.ProblemID}, LanguageID: in.LanguageID, Source: in.Source,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSubmissionDTO(sub))
}

func (h *SubmissionHandler) get(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		writeError(w, r, h.log, domain.ErrNotFound)
		return
	}
	viewer, _ := h.sessions.UserID(r.Context())
	sub, err := h.svc.Get(r.Context(), viewer, id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, toSubmissionDTO(sub))
}

type submissionPage struct {
	Items      []submissionDTO `json:"items"`
	NextBefore *int64          `json:"nextBefore"` // pass as ?before= for the next page
}

// list supports ?mine=true, ?user=, ?oj=, ?problemId=, ?status=, ?before=, ?limit=.
func (h *SubmissionHandler) list(w http.ResponseWriter, r *http.Request) {
	viewer, _ := h.sessions.UserID(r.Context())
	f, err := submissionFilter(r, viewer)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	f.Problem = domain.ProblemRef{OJ: r.URL.Query().Get("oj"), ID: r.URL.Query().Get("problemId")}
	subs, err := h.svc.List(r.Context(), viewer, f, false)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubmissionPage(subs, f))
}

// submissionFilter reads the query parameters every submission list shares.
func submissionFilter(r *http.Request, viewer int64) (domain.SubmissionFilter, error) {
	q := r.URL.Query()
	f := domain.SubmissionFilter{Username: q.Get("user"), Status: domain.VerdictStatus(q.Get("status"))}
	if q.Get("mine") == "true" {
		if viewer == 0 {
			return f, domain.ErrUnauthenticated
		}
		f.UserID = viewer
	}
	var err error
	if f.BeforeID, err = optionalInt(q.Get("before")); err != nil {
		return f, err
	}
	limit, err := optionalInt(q.Get("limit"))
	f.Limit = int(limit)
	return f, err
}

func newSubmissionPage(subs []domain.Submission, f domain.SubmissionFilter) submissionPage {
	page := submissionPage{Items: make([]submissionDTO, 0, len(subs))}
	for _, s := range subs {
		page.Items = append(page.Items, toSubmissionDTO(s))
	}
	if n := len(subs); n > 0 && n >= f.PageSize() {
		last := subs[n-1].ID
		page.NextBefore = &last
	}
	return page
}

func optionalInt(s string) (int64, error) {
	if s == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil || n < 0 {
		return 0, fmt.Errorf("%w: %q is not a valid number", domain.ErrInvalidInput, s)
	}
	return n, nil
}

// streamEvents sends the signed-in user's submission updates as
// Server-Sent Events ("event: submission").
func (h *SubmissionHandler) streamEvents(w http.ResponseWriter, r *http.Request) {
	events, unsubscribe := h.stream.Subscribe(service.UserTopic(currentUserID(r.Context())))
	defer unsubscribe()
	serveEvents(w, r, h.done, events, func(s domain.Submission) (domain.Submission, bool) { return s, true })
}

// serveEvents writes events as SSE until the client leaves or the server
// shuts down. view may rewrite an event for this viewer or drop it.
func serveEvents(w http.ResponseWriter, r *http.Request, done <-chan struct{}, events <-chan domain.Submission,
	view func(domain.Submission) (domain.Submission, bool)) {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Time{}) // a stream outlives the server's write timeout

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // tell nginx not to buffer
	w.WriteHeader(http.StatusOK)
	fmt.Fprint(w, "retry: 3000\n\n")
	if err := rc.Flush(); err != nil {
		return
	}

	ping := time.NewTicker(streamPing)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-done:
			return
		case s, ok := <-events:
			if !ok {
				return
			}
			s, ok = view(s)
			if !ok {
				continue
			}
			s.Source = ""
			data, _ := json.Marshal(toSubmissionDTO(s))
			fmt.Fprintf(w, "event: submission\ndata: %s\n\n", data)
		case <-ping.C:
			fmt.Fprint(w, ": ping\n\n")
		}
		if err := rc.Flush(); err != nil {
			return
		}
	}
}
