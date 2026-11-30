package domain

import (
	"fmt"
	"net/mail"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

// User is a registered AJudge account.
type User struct {
	ID              int64
	Username        string
	Email           string
	FullName        string
	PasswordHash    string
	EmailVerifiedAt *time.Time
	CreatedAt       time.Time
}

// EmailVerified reports whether the user confirmed their email address.
func (u User) EmailVerified() bool { return u.EmailVerifiedAt != nil }

// TokenPurpose says what a one-time emailed token is for.
type TokenPurpose string

const (
	TokenVerifyEmail   TokenPurpose = "verify_email"
	TokenResetPassword TokenPurpose = "reset_password"
)

// Password length limits. 8 is the NIST minimum; the maximum keeps hashing cheap.
const (
	MinPasswordLen = 8
	MaxPasswordLen = 128
)

// UsernamePattern is also enforced by the users_username_format check.
const UsernamePattern = `^[A-Za-z0-9_.-]{3,30}$`

var usernameRe = regexp.MustCompile(UsernamePattern)

// ValidateUsername allows 3–30 letters, digits, dots, dashes and
// underscores (v1 allowed dots and dashes, so old accounts keep their names).
func ValidateUsername(s string) error {
	if !usernameRe.MatchString(s) {
		return fmt.Errorf("%w: username must be 3–30 letters, digits, dots, dashes or underscores", ErrInvalidInput)
	}
	return nil
}

// NormalizeEmail trims and validates an address, returning the bare address.
func NormalizeEmail(s string) (string, error) {
	s = strings.TrimSpace(s)
	addr, err := mail.ParseAddress(s)
	if err != nil || addr.Address != s || len(s) > 254 {
		return "", fmt.Errorf("%w: email address is not valid", ErrInvalidInput)
	}
	return s, nil
}

// ValidatePassword checks length only; composition rules annoy users without
// adding much security.
func ValidatePassword(p string) error {
	n := utf8.RuneCountInString(p)
	if n < MinPasswordLen {
		return fmt.Errorf("%w: password must be at least %d characters", ErrInvalidInput, MinPasswordLen)
	}
	if n > MaxPasswordLen {
		return fmt.Errorf("%w: password must be at most %d characters", ErrInvalidInput, MaxPasswordLen)
	}
	return nil
}
