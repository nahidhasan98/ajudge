package handler

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/service"
)

// ContestService is what the contest endpoints need.
type ContestService interface {
	Create(ctx context.Context, ownerID int64, in domain.ContestInput) (domain.Contest, error)
	Update(ctx context.Context, userID, id int64, in domain.ContestInput) (domain.Contest, error)
	Delete(ctx context.Context, userID, id int64) error
	Get(ctx context.Context, viewerID, id int64) (domain.Contest, error)
	List(ctx context.Context, f domain.ContestFilter) ([]domain.Contest, error)
	Submit(ctx context.Context, userID, contestID int64, in service.ContestSubmitInput) (domain.Submission, error)
	Submissions(ctx context.Context, viewerID, contestID int64, f domain.SubmissionFilter) ([]domain.Submission, error)
	Standings(ctx context.Context, viewerID, contestID int64) (domain.Contest, domain.Standings, error)
}

// ContestHandler serves /api/v1/contests.
type ContestHandler struct {
	svc      ContestService
	stream   SubmissionStream
	sessions *Sessions
	done     <-chan struct{}
	log      *slog.Logger
	now      func() time.Time
}

func NewContestHandler(svc ContestService, stream SubmissionStream, sessions *Sessions, done <-chan struct{}, log *slog.Logger) *ContestHandler {
	return &ContestHandler{svc: svc, stream: stream, sessions: sessions, done: done, log: log, now: time.Now}
}

func (h *ContestHandler) Routes(r chi.Router) {
	auth := h.sessions.requireUser(h.log)
	r.Get("/contests", h.list)
	r.With(auth).Post("/contests", h.create)
	r.Get("/contests/{id}", h.get)
	r.With(auth).Put("/contests/{id}", h.update)
	r.With(auth).Delete("/contests/{id}", h.delete)
	r.Get("/contests/{id}/standings", h.standings)
	r.Get("/contests/{id}/submissions", h.submissions)
	r.With(auth).Post("/contests/{id}/submissions", h.submit)
}

// StreamRoute mounts the public contest event stream (outside buffering and timeouts).
func (h *ContestHandler) StreamRoute(r chi.Router) {
	r.With(h.sessions.loadReadOnly).Get("/contests/{id}/stream", h.streamEvents)
}

type contestProblemDTO struct {
	Label     string `json:"label"`
	OJ        string `json:"oj"`
	ProblemID string `json:"problemId"`
	Title     string `json:"title"`
}

type contestDTO struct {
	ID              int64               `json:"id"`
	Title           string              `json:"title"`
	Description     string              `json:"description"`
	Owner           string              `json:"owner"`
	StartsAt        time.Time           `json:"startsAt"`
	EndsAt          time.Time           `json:"endsAt"`
	FreezeAt        *time.Time          `json:"freezeAt"`
	DurationMinutes int                 `json:"durationMinutes"`
	Phase           domain.ContestPhase `json:"phase"`
	ProblemsHidden  bool                `json:"problemsHidden"`
	Problems        []contestProblemDTO `json:"problems,omitempty"`
}

func (h *ContestHandler) toDTO(c domain.Contest, viewer int64, withProblems bool) contestDTO {
	now := h.now()
	d := contestDTO{
		ID: c.ID, Title: c.Title, Description: c.Description, Owner: c.OwnerName,
		StartsAt: c.StartsAt, EndsAt: c.EndsAt, FreezeAt: c.FreezeAt,
		DurationMinutes: int(c.EndsAt.Sub(c.StartsAt) / time.Minute),
		Phase:           c.Phase(now), ProblemsHidden: service.ProblemsHidden(c, viewer, now),
	}
	if withProblems && !d.ProblemsHidden {
		d.Problems = make([]contestProblemDTO, 0, len(c.Problems))
		for _, p := range c.Problems {
			d.Problems = append(d.Problems, contestProblemDTO{Label: p.Label, OJ: p.Problem.OJ, ProblemID: p.Problem.ID, Title: p.Title})
		}
	}
	return d
}

type contestInputDTO struct {
	Title           string    `json:"title"`
	Description     string    `json:"description"`
	StartsAt        time.Time `json:"startsAt"`
	DurationMinutes int       `json:"durationMinutes"`
	FreezeMinutes   int       `json:"freezeMinutes"`
	Problems        []struct {
		OJ        string `json:"oj"`
		ProblemID string `json:"problemId"`
	} `json:"problems"`
}

func decodeContestInput(w http.ResponseWriter, r *http.Request) (domain.ContestInput, error) {
	var in contestInputDTO
	if err := decodeJSON(w, r, &in); err != nil {
		return domain.ContestInput{}, err
	}
	out := domain.ContestInput{
		Title: in.Title, Description: in.Description, StartsAt: in.StartsAt,
		Duration: time.Duration(in.DurationMinutes) * time.Minute, Freeze: time.Duration(in.FreezeMinutes) * time.Minute,
	}
	for _, p := range in.Problems {
		out.Problems = append(out.Problems, domain.ProblemRef{OJ: p.OJ, ID: p.ProblemID})
	}
	return out, nil
}

func contestID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id <= 0 {
		return 0, domain.ErrNotFound
	}
	return id, nil
}

func (h *ContestHandler) viewer(r *http.Request) int64 {
	id, _ := h.sessions.UserID(r.Context())
	return id
}

// list supports ?phase=upcoming|running|ended (default running), ?limit=, ?offset=.
func (h *ContestHandler) list(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	limit, err := optionalInt(q.Get("limit"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	offset, err := optionalInt(q.Get("offset"))
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	cs, err := h.svc.List(r.Context(), domain.ContestFilter{Phase: domain.ContestPhase(q.Get("phase")), Limit: int(limit), Offset: int(offset)})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	viewer := h.viewer(r)
	items := make([]contestDTO, 0, len(cs))
	for _, c := range cs {
		items = append(items, h.toDTO(c, viewer, false))
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *ContestHandler) create(w http.ResponseWriter, r *http.Request) {
	in, err := decodeContestInput(w, r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	uid := currentUserID(r.Context())
	c, err := h.svc.Create(r.Context(), uid, in)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, h.toDTO(c, uid, true))
}

func (h *ContestHandler) get(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	viewer := h.viewer(r)
	c, err := h.svc.Get(r.Context(), viewer, id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, h.toDTO(c, viewer, true))
}

func (h *ContestHandler) update(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	in, err := decodeContestInput(w, r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	uid := currentUserID(r.Context())
	c, err := h.svc.Update(r.Context(), uid, id, in)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, h.toDTO(c, uid, true))
}

func (h *ContestHandler) delete(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	if err := h.svc.Delete(r.Context(), currentUserID(r.Context()), id); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *ContestHandler) submit(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	var in struct {
		Label      string `json:"label"`
		LanguageID string `json:"languageId"`
		Source     string `json:"source"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, r, h.log, err)
		return
	}
	sub, err := h.svc.Submit(r.Context(), currentUserID(r.Context()), id, service.ContestSubmitInput{
		Label: in.Label, LanguageID: in.LanguageID, Source: in.Source,
	})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusCreated, toSubmissionDTO(sub))
}

// submissions supports the /submissions filters plus ?label=.
func (h *ContestHandler) submissions(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	viewer := h.viewer(r)
	f, err := submissionFilter(r, viewer)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	f.Label = r.URL.Query().Get("label")
	subs, err := h.svc.Submissions(r.Context(), viewer, id, f)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	writeJSON(w, http.StatusOK, newSubmissionPage(subs, f))
}

type standingsDTO struct {
	Contest  contestDTO       `json:"contest"`
	Frozen   bool             `json:"frozen"`
	Problems []problemStatDTO `json:"problems"`
	Rows     []standingRowDTO `json:"rows"`
}

type problemStatDTO struct {
	Label  string `json:"label"`
	Title  string `json:"title"`
	Solved int    `json:"solved"`
	Tried  int    `json:"tried"`
}

type standingRowDTO struct {
	Rank     int               `json:"rank"`
	Username string            `json:"username"`
	Solved   int               `json:"solved"`
	Penalty  int               `json:"penalty"`
	Cells    []standingCellDTO `json:"cells"`
}

type standingCellDTO struct {
	Label    string `json:"label"`
	Solved   bool   `json:"solved"`
	First    bool   `json:"first"`
	Tries    int    `json:"tries"`
	Pending  int    `json:"pending"`
	SolvedAt *int   `json:"solvedAt"` // minutes from the start
}

func (h *ContestHandler) standings(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	viewer := h.viewer(r)
	c, st, err := h.svc.Standings(r.Context(), viewer, id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := standingsDTO{Contest: h.toDTO(c, viewer, false), Frozen: st.Frozen,
		Problems: make([]problemStatDTO, 0, len(st.Problems)), Rows: make([]standingRowDTO, 0, len(st.Rows))}
	for i, p := range st.Problems {
		ps := problemStatDTO{Label: p.Label, Solved: p.Solved, Tried: p.Tried}
		if i < len(c.Problems) {
			ps.Title = c.Problems[i].Title
		}
		out.Problems = append(out.Problems, ps)
	}
	for _, row := range st.Rows {
		rd := standingRowDTO{Rank: row.Rank, Username: row.Username, Solved: row.Solved, Penalty: row.Penalty,
			Cells: make([]standingCellDTO, 0, len(row.Cells))}
		for _, cell := range row.Cells {
			cd := standingCellDTO{Label: cell.Label, Solved: cell.Solved, First: cell.First, Tries: cell.Tries, Pending: cell.Pending}
			if cell.Solved {
				at := cell.SolvedAt
				cd.SolvedAt = &at
			}
			rd.Cells = append(rd.Cells, cd)
		}
		out.Rows = append(out.Rows, rd)
	}
	writeJSON(w, http.StatusOK, out)
}

// streamEvents sends every submission update of the contest, with verdicts
// hidden by the freeze replaced. Clients refresh the standings on each event.
func (h *ContestHandler) streamEvents(w http.ResponseWriter, r *http.Request) {
	id, err := contestID(r)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	viewer := h.viewer(r)
	c, err := h.svc.Get(r.Context(), viewer, id)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	owner := viewer != 0 && viewer == c.OwnerID

	events, unsubscribe := h.stream.Subscribe(service.ContestTopic(id))
	defer unsubscribe()
	serveEvents(w, r, h.done, events, func(s domain.Submission) (domain.Submission, bool) {
		if !owner && s.VerdictHidden(viewer, h.now()) {
			s = s.WithoutVerdict()
		}
		return s, true
	})
}
