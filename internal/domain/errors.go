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
)

// SubmitRejectedError carries the judge's reason for refusing a submission.
// errors.Is(err, ErrSubmitRejected) matches it.
type SubmitRejectedError struct {
	Reason string
}

func (e *SubmitRejectedError) Error() string { return "submission rejected: " + e.Reason }

// Is makes errors.Is(err, ErrSubmitRejected) true.
func (e *SubmitRejectedError) Is(target error) bool { return target == ErrSubmitRejected }
