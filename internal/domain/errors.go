package domain

import "errors"

// Sentinel errors shared by all layers. Handlers map them to HTTP status codes.
var (
	ErrNotFound         = errors.New("not found")
	ErrInvalidInput     = errors.New("invalid input")
	ErrUnsupportedJudge = errors.New("unsupported judge")
	ErrJudgeUnavailable = errors.New("judge unavailable")
	ErrJudgeAuth        = errors.New("judge login failed")
	ErrSubmitNotAllowed = errors.New("submission not allowed for this problem")
	ErrSubmitRejected   = errors.New("submission rejected by judge")

	ErrConflict           = errors.New("already exists")
	ErrInvalidCredentials = errors.New("invalid username or password")
	ErrUnauthenticated    = errors.New("not signed in")
	ErrForbidden          = errors.New("not allowed")
	ErrTokenInvalid       = errors.New("link is invalid or has expired")
	ErrRateLimited        = errors.New("too many requests")
	ErrContestClosed      = errors.New("contest is not running")
)

// ConflictError says which unique field clashed (e.g. "username").
// errors.Is(err, ErrConflict) matches it.
type ConflictError struct {
	Field string
}

func (e *ConflictError) Error() string { return e.Field + " is already taken" }

// Is makes errors.Is(err, ErrConflict) true.
func (e *ConflictError) Is(target error) bool { return target == ErrConflict }

// SubmitRejectedError carries the judge's reason for refusing a submission.
// errors.Is(err, ErrSubmitRejected) matches it.
type SubmitRejectedError struct {
	Reason string
}

func (e *SubmitRejectedError) Error() string { return "submission rejected: " + e.Reason }

// Is makes errors.Is(err, ErrSubmitRejected) true.
func (e *SubmitRejectedError) Is(target error) bool { return target == ErrSubmitRejected }
