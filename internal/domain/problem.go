// Package domain holds the core types of AJudge. It depends on nothing else
// in the project, so every other layer can use it.
package domain

import (
	"fmt"
	"strings"
)

// ProblemRef identifies a problem on its origin judge, e.g. {OJ: "HDU", ID: "1000"}.
type ProblemRef struct {
	OJ string
	ID string
}

func (r ProblemRef) String() string { return r.OJ + "-" + r.ID }

// Validate checks that both parts are present.
func (r ProblemRef) Validate() error {
	if strings.TrimSpace(r.OJ) == "" || strings.TrimSpace(r.ID) == "" {
		return fmt.Errorf("%w: judge and problem id are required", ErrInvalidInput)
	}
	return nil
}

// ProblemSummary is one search result.
type ProblemSummary struct {
	Ref   ProblemRef
	Title string
}

// SearchQuery is what the user typed. OJ is empty to search every judge.
type SearchQuery struct {
	OJ   string
	Text string
}

// SearchResult holds the merged results plus judges that could not be searched.
type SearchResult struct {
	Items       []ProblemSummary
	Unavailable []string
}

// Limits are shown exactly as the judge words them ("1000 ms", "CPU 1s").
type Limits struct {
	Time   string
	Memory string
	Source string
}

// Section is one titled part of a statement; HTML is already sanitized.
type Section struct {
	Title string
	HTML  string
}

// Sample is one example input/output pair.
type Sample struct {
	Input  string
	Output string
}

// Problem is a full problem statement.
type Problem struct {
	Ref           ProblemRef
	Title         string
	OriginURL     string
	Limits        Limits
	Sections      []Section
	Samples       []Sample
	SubmitAllowed bool
}

// Language is a submission language as the judge identifies it.
type Language struct {
	ID   string
	Name string
}

// SubmitRequest is a solution to send to a judge.
type SubmitRequest struct {
	Problem    ProblemRef
	LanguageID string
	Source     string
}

// Validate checks the request before it reaches a judge.
func (s SubmitRequest) Validate() error {
	if err := s.Problem.Validate(); err != nil {
		return err
	}
	if strings.TrimSpace(s.LanguageID) == "" {
		return fmt.Errorf("%w: language is required", ErrInvalidInput)
	}
	if strings.TrimSpace(s.Source) == "" {
		return fmt.Errorf("%w: source code is empty", ErrInvalidInput)
	}
	return nil
}
