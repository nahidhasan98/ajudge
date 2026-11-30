package handler

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/nahidhasan98/ajudge/internal/domain"
)

// ProfileService is what the profile and leaderboard endpoints need.
type ProfileService interface {
	Profile(ctx context.Context, username string, loc *time.Location) (domain.Profile, error)
	Leaderboard(ctx context.Context, f domain.LeaderboardFilter) (domain.Leaderboard, error)
	JudgeTotals(ctx context.Context) ([]domain.JudgeTotal, error)
}

// ProfileHandler serves /api/v1/users/{username} and /api/v1/leaderboard.
type ProfileHandler struct {
	svc ProfileService
	log *slog.Logger
}

func NewProfileHandler(svc ProfileService, log *slog.Logger) *ProfileHandler {
	return &ProfileHandler{svc: svc, log: log}
}

func (h *ProfileHandler) Routes(r chi.Router) {
	r.Get("/users/{username}", h.profile)
	r.Get("/leaderboard", h.leaderboard)
	r.Get("/leaderboard/judges", h.judges)
}

type judgeSolvedDTO struct {
	OJ     string `json:"oj"`
	Solved int    `json:"solved"`
}

type dayCountDTO struct {
	Day   string `json:"day"`
	Count int    `json:"count"`
}

type profileDTO struct {
	Username    string           `json:"username"`
	FullName    string           `json:"fullName"`
	JoinedAt    time.Time        `json:"joinedAt"`
	Rank        *int             `json:"rank"` // null until something is solved
	Solved      int              `json:"solved"`
	Tried       int              `json:"tried"`
	Submissions int              `json:"submissions"`
	Accepted    int              `json:"accepted"`
	Verdicts    map[string]int   `json:"verdicts"`
	Judges      []judgeSolvedDTO `json:"judges"`
	Activity    []dayCountDTO    `json:"activity"`
	TimeZone    string           `json:"timeZone"`
}

func (h *ProfileHandler) profile(w http.ResponseWriter, r *http.Request) {
	// Activity days follow the viewer's zone (?tz=Asia/Dhaka); UTC otherwise.
	loc := time.UTC
	if tz := r.URL.Query().Get("tz"); tz != "" {
		l, err := time.LoadLocation(tz)
		if err != nil || tz == "Local" {
			writeError(w, r, h.log, fmt.Errorf("%w: unknown time zone %q", domain.ErrInvalidInput, tz))
			return
		}
		loc = l
	}
	p, err := h.svc.Profile(r.Context(), chi.URLParam(r, "username"), loc)
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	out := profileDTO{
		Username: p.Username, FullName: p.FullName, JoinedAt: p.JoinedAt,
		Solved: p.Solved, Tried: p.Tried, Submissions: p.Submissions, Accepted: p.Accepted,
		Verdicts: make(map[string]int, len(p.Verdicts)), Judges: make([]judgeSolvedDTO, 0, len(p.Judges)),
		Activity: make([]dayCountDTO, 0, len(p.Activity)), TimeZone: loc.String(),
	}
	if p.Rank > 0 {
		out.Rank = &p.Rank
	}
	for k, v := range p.Verdicts {
		out.Verdicts[string(k)] = v
	}
	for _, j := range p.Judges {
		out.Judges = append(out.Judges, judgeSolvedDTO{OJ: j.OJ, Solved: j.Solved})
	}
	for _, d := range p.Activity {
		out.Activity = append(out.Activity, dayCountDTO{Day: d.Day, Count: d.Count})
	}
	writeJSON(w, http.StatusOK, out)
}

type leaderboardEntryDTO struct {
	Rank     int    `json:"rank"`
	Username string `json:"username"`
	FullName string `json:"fullName"`
	Solved   int    `json:"solved"`
}

func (h *ProfileHandler) leaderboard(w http.ResponseWriter, r *http.Request) {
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
	lb, err := h.svc.Leaderboard(r.Context(), domain.LeaderboardFilter{OJ: q.Get("oj"), Limit: int(limit), Offset: int(offset)})
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	items := make([]leaderboardEntryDTO, 0, len(lb.Items))
	for _, e := range lb.Items {
		items = append(items, leaderboardEntryDTO{Rank: e.Rank, Username: e.Username, FullName: e.FullName, Solved: e.Solved})
	}
	writeJSON(w, http.StatusOK, map[string]any{"total": lb.Total, "items": items})
}

type judgeTotalDTO struct {
	OJ       string `json:"oj"`
	Problems int    `json:"problems"`
	Users    int    `json:"users"`
}

func (h *ProfileHandler) judges(w http.ResponseWriter, r *http.Request) {
	ts, err := h.svc.JudgeTotals(r.Context())
	if err != nil {
		writeError(w, r, h.log, err)
		return
	}
	items := make([]judgeTotalDTO, 0, len(ts))
	for _, t := range ts {
		items = append(items, judgeTotalDTO{OJ: t.OJ, Problems: t.Problems, Users: t.Users})
	}
	writeJSON(w, http.StatusOK, listResponse[judgeTotalDTO]{Items: items})
}
