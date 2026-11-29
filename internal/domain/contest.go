package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Contest limits.
const (
	MaxContestProblems    = 26 // labels A..Z
	MinContestDuration    = 10 * time.Minute
	MaxContestDuration    = 30 * 24 * time.Hour
	MaxContestTitle       = 120
	MaxContestDescription = 10_000

	// WrongTryPenalty is added per rejected try on a solved problem (ICPC rules).
	WrongTryPenalty = 20 // minutes
)

// Contest is a timed set of problems from any supported judge.
type Contest struct {
	ID          int64
	OwnerID     int64
	OwnerName   string
	Title       string
	Description string
	StartsAt    time.Time
	EndsAt      time.Time
	FreezeAt    *time.Time // nil: no freeze
	CreatedAt   time.Time
	Problems    []ContestProblem
}

// ContestProblem is one problem of a contest, addressed by its label.
type ContestProblem struct {
	Label   string
	Problem ProblemRef
	Title   string
}

// ContestPhase is where a contest is in time.
type ContestPhase string

const (
	PhaseUpcoming ContestPhase = "upcoming"
	PhaseRunning  ContestPhase = "running"
	PhaseEnded    ContestPhase = "ended"
)

func (c Contest) Phase(now time.Time) ContestPhase {
	switch {
	case now.Before(c.StartsAt):
		return PhaseUpcoming
	case now.Before(c.EndsAt):
		return PhaseRunning
	}
	return PhaseEnded
}

// FrozenAt reports whether t falls in the freeze window.
func (c Contest) FrozenAt(t time.Time) bool {
	return c.FreezeAt != nil && !t.Before(*c.FreezeAt) && t.Before(c.EndsAt)
}

// ProblemByLabel finds a contest problem.
func (c Contest) ProblemByLabel(label string) (ContestProblem, bool) {
	for _, p := range c.Problems {
		if strings.EqualFold(p.Label, label) {
			return p, true
		}
	}
	return ContestProblem{}, false
}

// ContestLabel is the label of the i-th problem (0 → "A").
func ContestLabel(i int) string { return string(rune('A' + i)) }

// ContestInput is what an owner sends to create or replace a contest.
type ContestInput struct {
	Title       string
	Description string
	StartsAt    time.Time
	Duration    time.Duration
	Freeze      time.Duration // how long before the end the standings freeze; 0 for none
	Problems    []ProblemRef  // labelled A, B, ... in this order
}

// Validate checks the input and normalises the title.
func (in *ContestInput) Validate() error {
	in.Title = strings.TrimSpace(in.Title)
	switch n := utf8.RuneCountInString(in.Title); {
	case n == 0:
		return fmt.Errorf("%w: the contest needs a title", ErrInvalidInput)
	case n > MaxContestTitle:
		return fmt.Errorf("%w: the title is longer than %d characters", ErrInvalidInput, MaxContestTitle)
	}
	if utf8.RuneCountInString(in.Description) > MaxContestDescription {
		return fmt.Errorf("%w: the description is longer than %d characters", ErrInvalidInput, MaxContestDescription)
	}
	if in.StartsAt.IsZero() {
		return fmt.Errorf("%w: choose a start time", ErrInvalidInput)
	}
	if in.Duration < MinContestDuration || in.Duration > MaxContestDuration {
		return fmt.Errorf("%w: a contest lasts between 10 minutes and 30 days", ErrInvalidInput)
	}
	if in.Freeze < 0 || in.Freeze > in.Duration {
		return fmt.Errorf("%w: the freeze must be between 0 and the contest duration", ErrInvalidInput)
	}
	if len(in.Problems) == 0 || len(in.Problems) > MaxContestProblems {
		return fmt.Errorf("%w: a contest has 1 to %d problems", ErrInvalidInput, MaxContestProblems)
	}
	seen := map[ProblemRef]bool{}
	for _, p := range in.Problems {
		if err := p.Validate(); err != nil {
			return err
		}
		if seen[p] {
			return fmt.Errorf("%w: %s is listed twice", ErrInvalidInput, p)
		}
		seen[p] = true
	}
	return nil
}

// ContestFilter selects contests for a list.
type ContestFilter struct {
	Phase  ContestPhase // required
	Limit  int
	Offset int
}

// StandingsEntry is one contest submission as the standings see it.
type StandingsEntry struct {
	SubmissionID int64
	UserID       int64
	Username     string
	Label        string
	Status       VerdictStatus
	CreatedAt    time.Time
	HiddenUntil  *time.Time
}

// Standings is the ICPC-style scoreboard of a contest.
type Standings struct {
	Frozen   bool // verdicts after the freeze are hidden from this viewer
	Problems []ProblemStat
	Rows     []StandingRow
}

// ProblemStat counts contestants per problem.
type ProblemStat struct {
	Label  string
	Solved int
	Tried  int
}

// StandingRow is one contestant.
type StandingRow struct {
	Rank     int
	UserID   int64
	Username string
	Solved   int
	Penalty  int            // minutes
	Cells    []StandingCell // one per contest problem, in label order
	lastAC   int
}

// StandingCell is one contestant's result on one problem.
type StandingCell struct {
	Label    string
	Solved   bool
	First    bool // first to solve this problem
	Tries    int  // rejected tries (before the accepted one, if solved)
	Pending  int  // tries without a verdict yet, or hidden by the freeze
	SolvedAt int  // minutes from the start
}

// countsAsTry reports whether a final verdict costs a penalty try. Compile
// errors and judge failures are not the contestant's fault.
func countsAsTry(s VerdictStatus) bool {
	switch s {
	case StatusCompileError, StatusJudgeError, StatusOther:
		return false
	}
	return true
}

// ComputeStandings builds the scoreboard from the contest's submissions,
// which must be ordered oldest first. Verdicts hidden by the freeze count as
// pending unless the viewer is the contest owner or the submission's author.
func ComputeStandings(c Contest, entries []StandingsEntry, viewerID int64, now time.Time) Standings {
	owner := viewerID != 0 && viewerID == c.OwnerID
	st := Standings{Frozen: !owner && c.FrozenAt(now), Problems: make([]ProblemStat, len(c.Problems))}
	col := map[string]int{}
	for i, p := range c.Problems {
		col[p.Label] = i
		st.Problems[i].Label = p.Label
	}
	firstDone := make([]bool, len(c.Problems))

	rows := map[int64]*StandingRow{}
	var order []int64
	for _, e := range entries {
		i, ok := col[e.Label]
		if !ok {
			continue
		}
		r := rows[e.UserID]
		if r == nil {
			r = &StandingRow{UserID: e.UserID, Username: e.Username, Cells: make([]StandingCell, len(c.Problems))}
			for j, p := range c.Problems {
				r.Cells[j].Label = p.Label
			}
			rows[e.UserID] = r
			order = append(order, e.UserID)
		}
		cell := &r.Cells[i]
		if cell.Solved {
			continue
		}
		hidden := !owner && e.UserID != viewerID && e.HiddenUntil != nil && now.Before(*e.HiddenUntil)
		switch {
		case hidden || !e.Status.Final():
			cell.Pending++
		case e.Status == StatusAccepted:
			cell.Solved = true
			cell.SolvedAt = int(e.CreatedAt.Sub(c.StartsAt) / time.Minute)
			if !firstDone[i] {
				cell.First, firstDone[i] = true, true
			}
			r.Solved++
			r.Penalty += cell.SolvedAt + WrongTryPenalty*cell.Tries
			r.lastAC = max(r.lastAC, cell.SolvedAt)
		case countsAsTry(e.Status):
			cell.Tries++
		}
	}

	st.Rows = make([]StandingRow, 0, len(order))
	for _, id := range order {
		r := rows[id]
		for i, cell := range r.Cells {
			if cell.Solved {
				st.Problems[i].Solved++
			}
			if cell.Solved || cell.Tries > 0 || cell.Pending > 0 {
				st.Problems[i].Tried++
			}
		}
		st.Rows = append(st.Rows, *r)
	}
	sortStandings(st.Rows)
	return st
}

func sortStandings(rows []StandingRow) {
	better := func(a, b StandingRow) int {
		switch {
		case a.Solved != b.Solved:
			return b.Solved - a.Solved
		case a.Penalty != b.Penalty:
			return a.Penalty - b.Penalty
		case a.lastAC != b.lastAC:
			return a.lastAC - b.lastAC
		}
		return 0
	}
	slices.SortStableFunc(rows, func(a, b StandingRow) int {
		if d := better(a, b); d != 0 {
			return d
		}
		return strings.Compare(strings.ToLower(a.Username), strings.ToLower(b.Username))
	})
	for i := range rows {
		// rows equal on every tie-break share a rank
		if i > 0 && better(rows[i], rows[i-1]) == 0 {
			rows[i].Rank = rows[i-1].Rank
		} else {
			rows[i].Rank = i + 1
		}
	}
}
