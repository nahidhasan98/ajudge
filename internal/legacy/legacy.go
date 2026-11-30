// Package legacy maps AJudge v1 (MongoDB) records onto the v2 schema. The
// functions here are pure; cmd/ajudge-import reads Mongo and writes Postgres.
package legacy

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
)

// User is a v1 "user" document.
type User struct {
	UserID     int64  `bson:"userID"`
	Username   string `bson:"username"`
	FullName   string `bson:"fullName"`
	Email      string `bson:"email"`
	Password   string `bson:"password"` // bcrypt; v2 verifies and upgrades it on login
	CreatedAt  int64  `bson:"createdAt"`
	IsVerified bool   `bson:"isVerified"`
}

// Submission is a v1 "submission" document.
type Submission struct {
	SubID       int64   `bson:"subID"`
	Username    string  `bson:"username"`
	OJ          string  `bson:"OJ"`
	PNum        string  `bson:"pNum"`
	PName       string  `bson:"pName"`
	Language    string  `bson:"language"`
	SubmittedAt int64   `bson:"submittedAt"`
	VID         string  `bson:"vID"`
	SourceCode  string  `bson:"sourceCode"`
	MemoryExec  string  `bson:"memoryExec"`
	TimeExec    string  `bson:"timeExec"`
	Verdict     string  `bson:"verdict"`
	ContestID   float64 `bson:"contestID"` // stored as int or double
	SerialIndex string  `bson:"serialIndex"`
}

// Contest is a v1 "contest" document.
type Contest struct {
	ContestID  int64            `bson:"contestID"`
	Title      string           `bson:"title"`
	StartAt    int64            `bson:"startAt"`
	Duration   string           `bson:"duration"`   // "HH:MM", hours may exceed 24
	FrozenTime string           `bson:"frozenTime"` // "HH:MM" before the end, or ""
	Author     string           `bson:"author"`
	ProblemSet []ContestProblem `bson:"problemSet"`
}

// ContestProblem is one entry of a v1 problem set.
type ContestProblem struct {
	SerialIndex string `bson:"serialIndex"`
	OJ          string `bson:"OJ"`
	PNum        string `bson:"pNum"`
	PName       string `bson:"pName"`
	CustomName  string `bson:"customName"`
}

// Usernames turns v1 usernames into valid, case-insensitively unique v2
// ones. The result maps the v1 user ID to the new name. Users are taken in
// the given order, so an earlier account keeps a contested name.
func Usernames(users []User) map[int64]string {
	taken := map[string]bool{}
	out := make(map[int64]string, len(users))
	// Valid names first, so a cleaned-up name never takes a real one.
	for pass := 0; pass < 2; pass++ {
		for _, u := range users {
			valid := domain.ValidateUsername(u.Username) == nil
			if (pass == 0) != valid {
				continue
			}
			name := u.Username
			if !valid {
				name = cleanUsername(u.Username, u.UserID)
			}
			base, n := name, 2
			for taken[strings.ToLower(name)] {
				suffix := "_" + strconv.Itoa(n)
				name = truncate(base, 30-len(suffix)) + suffix
				n++
			}
			taken[strings.ToLower(name)] = true
			out[u.UserID] = name
		}
	}
	return out
}

var invalidRun = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func cleanUsername(s string, id int64) string {
	s = strings.Split(s, "@")[0] // an email used as a username
	s = invalidRun.ReplaceAllString(s, "_")
	s = strings.Trim(s, "_.-")
	s = truncate(s, 30)
	if len(s) < 3 {
		return fmt.Sprintf("user%d", id)
	}
	return s
}

func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}

// Verdict maps v1 verdict text (as the judges wrote it) to a status. Old
// submissions that never got a verdict will not get one now; they become
// OTHER.
func Verdict(text string) (domain.VerdictStatus, string) {
	t := strings.Join(strings.Fields(text), " ")
	l := strings.ToLower(t)
	switch {
	case strings.HasPrefix(l, "accepted"):
		return domain.StatusAccepted, t
	case strings.Contains(l, "wrong answer"):
		return domain.StatusWrongAnswer, t
	case strings.Contains(l, "time limit"), strings.Contains(l, "cpu limit"):
		return domain.StatusTimeLimit, t
	case strings.Contains(l, "memory limit"):
		return domain.StatusMemoryLimit, t
	case strings.Contains(l, "output limit"):
		return domain.StatusOutputLimit, t
	case strings.Contains(l, "runtime error"):
		return domain.StatusRuntimeError, t
	case strings.Contains(l, "compil"), strings.Contains(l, "compile"):
		return domain.StatusCompileError, t
	case strings.Contains(l, "presentation"):
		return domain.StatusPresentationError, t
	case strings.Contains(l, "submit failed"), strings.Contains(l, "judge error"), strings.Contains(l, "system error"):
		return domain.StatusJudgeError, t
	case l == "", l == "pending", l == "in queue", l == "submitted", l == "new", l == "judging", l == "running":
		return domain.StatusOther, "Not judged"
	}
	return domain.StatusOther, t
}

// HasFigures reports whether time and memory mean anything for a status:
// a program that never ran (CE) or was never judged has none.
func HasFigures(s domain.VerdictStatus) bool {
	switch s {
	case domain.StatusCompileError, domain.StatusJudgeError, domain.StatusOther:
		return false
	}
	return true
}

var number = regexp.MustCompile(`^(-?[0-9]+(?:\.[0-9]+)?)\s*([A-Za-z]*)`)

// TimeMS parses "15 ms", "0.03s" or "1 s". Unknown values give nil.
func TimeMS(s string) *int {
	m := number.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return nil
	}
	switch strings.ToLower(m[2]) {
	case "ms":
	case "s", "sec":
		v *= 1000
	default:
		return nil
	}
	n := int(v + 0.5)
	return &n
}

// MemoryKB parses "1232 kB", "5.5 kB", "2 MB" or "512 B". Unknown values give nil.
func MemoryKB(s string) *int {
	m := number.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return nil
	}
	v, err := strconv.ParseFloat(m[1], 64)
	if err != nil || v < 0 {
		return nil
	}
	switch strings.ToLower(m[2]) {
	case "kb", "k":
	case "mb", "m":
		v *= 1024
	case "b":
		v /= 1024
	default:
		return nil
	}
	n := int(v + 0.5)
	return &n
}

// Duration parses "HH:MM" (hours may exceed 24) or a bare number of minutes.
func Duration(s string) (time.Duration, bool) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, false
	}
	h, m, found := strings.Cut(s, ":")
	if !found {
		n, err := strconv.Atoi(s)
		return time.Duration(n) * time.Minute, err == nil && n >= 0
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || mm < 0 || mm >= 60 {
		return 0, false
	}
	return time.Duration(hh)*time.Hour + time.Duration(mm)*time.Minute, true
}
