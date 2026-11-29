package domain

import (
	"errors"
	"testing"
	"time"
)

func TestContestInputValidate(t *testing.T) {
	ok := ContestInput{Title: " Weekly #1 ", StartsAt: time.Now(), Duration: 2 * time.Hour, Freeze: time.Hour,
		Problems: []ProblemRef{{OJ: "HDU", ID: "1000"}, {OJ: "Toph", ID: "add-them-up"}}}
	if err := ok.Validate(); err != nil || ok.Title != "Weekly #1" {
		t.Fatalf("valid input: %v %q", err, ok.Title)
	}
	for name, mod := range map[string]func(*ContestInput){
		"no title":       func(in *ContestInput) { in.Title = "  " },
		"short":          func(in *ContestInput) { in.Duration = time.Minute },
		"freeze too big": func(in *ContestInput) { in.Freeze = 3 * time.Hour },
		"no problems":    func(in *ContestInput) { in.Problems = nil },
		"duplicate":      func(in *ContestInput) { in.Problems = append(in.Problems, ProblemRef{OJ: "HDU", ID: "1000"}) },
		"no start":       func(in *ContestInput) { in.StartsAt = time.Time{} },
	} {
		in := ok
		in.Problems = append([]ProblemRef(nil), ok.Problems...)
		mod(&in)
		if err := in.Validate(); !errors.Is(err, ErrInvalidInput) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestComputeStandings(t *testing.T) {
	start := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)
	freeze := start.Add(4 * time.Hour)
	c := Contest{OwnerID: 100, StartsAt: start, EndsAt: start.Add(5 * time.Hour), FreezeAt: &freeze,
		Problems: []ContestProblem{{Label: "A"}, {Label: "B"}}}
	at := func(min int) time.Time { return start.Add(time.Duration(min) * time.Minute) }
	hidden := c.EndsAt
	var id int64
	e := func(user int64, name, label string, st VerdictStatus, min int) StandingsEntry {
		id++
		en := StandingsEntry{SubmissionID: id, UserID: user, Username: name, Label: label, Status: st, CreatedAt: at(min)}
		if c.FrozenAt(en.CreatedAt) {
			en.HiddenUntil = &hidden
		}
		return en
	}
	entries := []StandingsEntry{
		e(1, "ana", "A", StatusWrongAnswer, 5),
		e(1, "ana", "A", StatusCompileError, 6), // free
		e(1, "ana", "A", StatusAccepted, 10),    // 10 + 20
		e(2, "bob", "A", StatusAccepted, 30),    // 30
		e(2, "bob", "B", StatusTimeLimit, 40),
		e(2, "bob", "B", StatusAccepted, 250), // during freeze: 250 + 20
		e(3, "cyd", "B", StatusRunning, 60),
		e(1, "ana", "A", StatusWrongAnswer, 70), // after AC: ignored
	}
	now := at(280) // frozen

	// a contestant sees bob's frozen AC as pending
	st := ComputeStandings(c, entries, 1, now)
	if !st.Frozen || len(st.Rows) != 3 {
		t.Fatalf("frozen view: %+v", st)
	}
	if r := st.Rows[0]; r.Username != "ana" || r.Rank != 1 || r.Solved != 1 || r.Penalty != 30 {
		t.Fatalf("row 1 = %+v", r)
	}
	if r := st.Rows[1]; r.Username != "bob" || r.Penalty != 30 || r.Rank != 2 || r.Cells[1].Pending != 1 || r.Cells[1].Tries != 1 {
		t.Fatalf("row 2 = %+v", r) // same penalty as ana, but a later last AC
	}
	if !st.Rows[0].Cells[0].First || st.Rows[1].Cells[0].First {
		t.Fatal("first solver of A should be ana")
	}
	if st.Problems[0].Solved != 2 || st.Problems[1].Tried != 2 || st.Problems[1].Solved != 0 {
		t.Fatalf("problem stats = %+v", st.Problems)
	}

	tie := ComputeStandings(c, []StandingsEntry{e(5, "zed", "A", StatusAccepted, 9), e(4, "yan", "A", StatusAccepted, 9)}, 0, at(20))
	if tie.Rows[0].Username != "yan" || tie.Rows[0].Rank != 1 || tie.Rows[1].Rank != 1 {
		t.Fatalf("full tie: %+v", tie.Rows)
	}

	// bob sees his own frozen AC; the owner sees everything
	for _, viewer := range []int64{2, 100} {
		st = ComputeStandings(c, entries, viewer, now)
		if r := st.Rows[0]; r.Username != "bob" || r.Solved != 2 || r.Penalty != 30+270 {
			t.Fatalf("viewer %d: row 1 = %+v", viewer, r)
		}
		if viewer == 100 && st.Frozen {
			t.Fatal("owner view must not be frozen")
		}
	}

	// after the end the freeze is lifted for everyone
	if st = ComputeStandings(c, entries, 0, c.EndsAt); st.Frozen || st.Rows[0].Username != "bob" {
		t.Fatalf("after end: %+v", st.Rows[0])
	}
}
