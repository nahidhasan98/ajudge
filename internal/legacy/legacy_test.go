package legacy

import (
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

func TestUsernames(t *testing.T) {
	users := []User{
		{UserID: 1, Username: "raihan"},
		{UserID: 2, Username: "Raihan"},
		{UserID: 3, Username: "hassan@gmail.com"},
		{UserID: 4, Username: "পথ_হারা_পথিক_আমি"},
		{UserID: 5, Username: "tanvir.cse"},
		{UserID: 6, Username: "(CSE07208225)"},
		{UserID: 7, Username: "Z"},
		{UserID: 8, Username: "hassan"}, // valid, so it beats user 3's cleaned name
	}
	got := Usernames(users)
	want := map[int64]string{
		1: "raihan", 2: "Raihan_2", 3: "hassan_2", 4: "user4", 5: "tanvir.cse",
		6: "CSE07208225", 7: "user7", 8: "hassan",
	}
	for id, w := range want {
		if got[id] != w {
			t.Errorf("user %d: got %q, want %q", id, got[id], w)
		}
		if err := domain.ValidateUsername(got[id]); err != nil {
			t.Errorf("user %d: %q is not valid: %v", id, got[id], err)
		}
	}
}

func TestVerdict(t *testing.T) {
	tests := []struct {
		in   string
		want domain.VerdictStatus
	}{
		{"Accepted", domain.StatusAccepted},
		{"Wrong answer\non test 2", domain.StatusWrongAnswer},
		{"Wrong Answer (40%)", domain.StatusWrongAnswer},
		{"CPU limit exceeded on test 3", domain.StatusTimeLimit},
		{"Memory limit exceeded on test 1", domain.StatusMemoryLimit},
		{"Runtime error (NZEC)", domain.StatusRuntimeError},
		{"Compilation error", domain.StatusCompileError},
		{"Compile Error", domain.StatusCompileError},
		{"Presentation error (50%)", domain.StatusPresentationError},
		{"Submit Failed", domain.StatusJudgeError},
		{"Pending", domain.StatusOther},
		{"", domain.StatusOther},
		{"Happy New Year!", domain.StatusOther},
	}
	for _, tt := range tests {
		if got, _ := Verdict(tt.in); got != tt.want {
			t.Errorf("Verdict(%q) = %s, want %s", tt.in, got, tt.want)
		}
	}
	if _, text := Verdict("Wrong answer\non test 2"); text != "Wrong answer on test 2" {
		t.Errorf("text = %q", text)
	}
}

func TestFigures(t *testing.T) {
	ms := func(s string) any {
		if p := TimeMS(s); p != nil {
			return *p
		}
		return nil
	}
	kb := func(s string) any {
		if p := MemoryKB(s); p != nil {
			return *p
		}
		return nil
	}
	for in, want := range map[string]any{"15 ms": 15, "0.03s": 30, "1 s": 1000, "N/A": nil, "-1 s": nil, "": nil} {
		if got := ms(in); got != want {
			t.Errorf("TimeMS(%q) = %v, want %v", in, got, want)
		}
	}
	for in, want := range map[string]any{"1232 kB": 1232, "5.5 kB": 6, "2 MB": 2048, "2048 B": 2, "N/A": nil, "-": nil} {
		if got := kb(in); got != want {
			t.Errorf("MemoryKB(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestDuration(t *testing.T) {
	for in, want := range map[string]time.Duration{"03:00": 3 * time.Hour, "500:00": 500 * time.Hour, "1:30": 90 * time.Minute, "10": 10 * time.Minute} {
		if got, ok := Duration(in); !ok || got != want {
			t.Errorf("Duration(%q) = %v %v, want %v", in, got, ok, want)
		}
	}
	for _, in := range []string{"", "1:75", "x"} {
		if _, ok := Duration(in); ok {
			t.Errorf("Duration(%q) ok", in)
		}
	}
}
