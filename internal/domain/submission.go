package domain

import (
	"fmt"
	"strings"
	"time"
)

// MaxSourceBytes caps submitted source code; judges reject far smaller files.
const MaxSourceBytes = 64 * 1024

// Submission is one solution a user sent through AJudge.
type Submission struct {
	ID           int64
	UserID       int64
	Username     string
	Problem      ProblemRef
	ProblemTitle string
	LanguageID   string
	LanguageName string
	Source       string // empty when the viewer may not see it
	Judge        string // adapter name
	RemoteID     string // run id on the remote judge
	Verdict      Verdict
	CreatedAt    time.Time
}

// SubmitInput is what a user sends to submit a solution.
type SubmitInput struct {
	Problem    ProblemRef
	LanguageID string
	Source     string
}

// Validate checks the input before anything reaches a judge.
func (in SubmitInput) Validate() error {
	if err := in.Problem.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(in.LanguageID) == "" {
		return fmt.Errorf("%w: choose a language", ErrInvalidInput)
	}
	if strings.TrimSpace(in.Source) == "" {
		return fmt.Errorf("%w: source code is empty", ErrInvalidInput)
	}
	if len(in.Source) > MaxSourceBytes {
		return fmt.Errorf("%w: source code is larger than %d KB", ErrInvalidInput, MaxSourceBytes/1024)
	}
	return nil
}

// SubmissionFilter selects submissions for a list. Zero values mean "any".
type SubmissionFilter struct {
	UserID   int64
	Username string
	Problem  ProblemRef // OJ and/or ID may be set
	Status   VerdictStatus
	BeforeID int64 // keyset pagination: only ids below this
	Limit    int
}

const (
	DefaultPageSize = 50
	MaxPageSize     = 100
)

// PageSize is Limit clamped to [1, MaxPageSize], with DefaultPageSize for zero.
func (f SubmissionFilter) PageSize() int {
	switch {
	case f.Limit <= 0:
		return DefaultPageSize
	case f.Limit > MaxPageSize:
		return MaxPageSize
	}
	return f.Limit
}

// DueCheck is a submission whose verdict the worker should check now.
type DueCheck struct {
	ID        int64
	OJ        string
	RemoteID  string
	Attempts  int
	CreatedAt time.Time
}
