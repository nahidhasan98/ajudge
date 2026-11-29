package domain

import (
	"regexp"
	"strconv"
	"strings"
)

// VerdictStatus is a judge-independent verdict code.
type VerdictStatus string

const (
	StatusQueued            VerdictStatus = "QUEUED"
	StatusRunning           VerdictStatus = "RUNNING"
	StatusAccepted          VerdictStatus = "AC"
	StatusWrongAnswer       VerdictStatus = "WA"
	StatusTimeLimit         VerdictStatus = "TLE"
	StatusMemoryLimit       VerdictStatus = "MLE"
	StatusOutputLimit       VerdictStatus = "OLE"
	StatusRuntimeError      VerdictStatus = "RE"
	StatusCompileError      VerdictStatus = "CE"
	StatusPresentationError VerdictStatus = "PE"
	StatusJudgeError        VerdictStatus = "JE" // submit failed / system error on the judge
	StatusOther             VerdictStatus = "OTHER"

	// StatusFrozen is never stored: it replaces a verdict the contest
	// freeze hides from the viewer.
	StatusFrozen VerdictStatus = "FROZEN"
)

// Final reports whether the judge has finished with the submission.
func (s VerdictStatus) Final() bool {
	return s != StatusQueued && s != StatusRunning && s != StatusFrozen
}

// Progress is "test Done of Total" while running, when the judge reports it.
type Progress struct {
	Done  int
	Total int
}

// Verdict is the current state of a remote submission.
type Verdict struct {
	Status   VerdictStatus
	Text     string // the judge's own wording, e.g. "Wrong Answer on test 4"
	Progress *Progress
	TimeMS   *int
	MemoryKB *int
}

var canonical = map[string]VerdictStatus{
	"AC": StatusAccepted, "WA": StatusWrongAnswer, "TLE": StatusTimeLimit,
	"MLE": StatusMemoryLimit, "OLE": StatusOutputLimit, "RE": StatusRuntimeError,
	"CE": StatusCompileError, "PE": StatusPresentationError,
}

// The order matters: "compiling" must be checked before "compil" (CE),
// and "accepted" only as a prefix so "partially accepted" is not AC.
var verdictRules = []struct {
	match  func(string) bool
	status VerdictStatus
}{
	{has("queue", "pending", "waiting", "submitted", "in queue"), StatusQueued},
	{has("running", "judging", "compiling", "testing", "processing"), StatusRunning},
	{func(s string) bool { return strings.HasPrefix(s, "accepted") || s == "ok" }, StatusAccepted},
	{has("wrong answer"), StatusWrongAnswer},
	{has("time limit"), StatusTimeLimit},
	{has("memory limit"), StatusMemoryLimit},
	{has("output limit"), StatusOutputLimit},
	{has("runtime error", "segmentation", "floating point", "crash"), StatusRuntimeError},
	{has("compil"), StatusCompileError},
	{has("presentation"), StatusPresentationError},
	{has("submit failed", "system error", "judge error", "failed", "unknown error"), StatusJudgeError},
}

func has(subs ...string) func(string) bool {
	return func(s string) bool {
		for _, sub := range subs {
			if strings.Contains(s, sub) {
				return true
			}
		}
		return false
	}
}

// NormalizeVerdict maps a judge's verdict text (or a short code like "WA")
// to a VerdictStatus.
func NormalizeVerdict(text string) VerdictStatus {
	t := strings.TrimSpace(text)
	if st, ok := canonical[strings.ToUpper(t)]; ok {
		return st
	}
	lower := strings.ToLower(t)
	if lower == "" {
		return StatusQueued
	}
	for _, r := range verdictRules {
		if r.match(lower) {
			return r.status
		}
	}
	return StatusOther
}

var progressRe = regexp.MustCompile(`(\d+)\s*/\s*(\d+)`)

// ParseProgress extracts "3/12" style progress from verdict text.
func ParseProgress(text string) *Progress {
	m := progressRe.FindStringSubmatch(text)
	if m == nil {
		return nil
	}
	done, _ := strconv.Atoi(m[1])
	total, _ := strconv.Atoi(m[2])
	if total == 0 || done > total {
		return nil
	}
	return &Progress{Done: done, Total: total}
}
