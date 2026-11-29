package domain

import "testing"

func TestNormalizeVerdict(t *testing.T) {
	tests := map[string]VerdictStatus{
		"Accepted":                 StatusAccepted,
		"AC":                       StatusAccepted,
		"Partially Accepted":       StatusOther,
		"Wrong Answer on test 4":   StatusWrongAnswer,
		"Time Limit Exceeded":      StatusTimeLimit,
		"Memory Limit Exceeded":    StatusMemoryLimit,
		"Runtime Error (SIGSEGV)":  StatusRuntimeError,
		"Compilation Error":        StatusCompileError,
		"Compile Error":            StatusCompileError,
		"Compiling":                StatusRunning,
		"Running (2/6)":            StatusRunning,
		"Judging":                  StatusRunning,
		"Queueing":                 StatusQueued,
		"Pending":                  StatusQueued,
		"":                         StatusQueued,
		"Submit Failed":            StatusJudgeError,
		"Presentation Error":       StatusPresentationError,
		"Output Limit Exceeded":    StatusOutputLimit,
		"Something the judge made": StatusOther,
	}
	for in, want := range tests {
		if got := NormalizeVerdict(in); got != want {
			t.Errorf("NormalizeVerdict(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestParseProgress(t *testing.T) {
	if p := ParseProgress("Running (3/12)"); p == nil || p.Done != 3 || p.Total != 12 {
		t.Fatalf("got %+v", p)
	}
	for _, in := range []string{"Running", "Accepted", "(5/0)", "(9/3)"} {
		if p := ParseProgress(in); p != nil {
			t.Errorf("ParseProgress(%q) = %+v, want nil", in, p)
		}
	}
}

func TestStatusFinal(t *testing.T) {
	if StatusQueued.Final() || StatusRunning.Final() {
		t.Fatal("queued/running must not be final")
	}
	if !StatusAccepted.Final() || !StatusJudgeError.Final() {
		t.Fatal("AC/JE must be final")
	}
}
