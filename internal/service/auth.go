package service

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/security/password"
)

const (
	verifyTokenTTL = 48 * time.Hour
	resetTokenTTL  = time.Hour
)

// UserRepository is the storage the auth service needs.
type UserRepository interface {
	Create(ctx context.Context, u domain.User) (domain.User, error)
	ByID(ctx context.Context, id int64) (domain.User, error)
	ByUsername(ctx context.Context, username string) (domain.User, error)
	ByEmail(ctx context.Context, email string) (domain.User, error)
	SetPasswordHash(ctx context.Context, id int64, hash string) error
	MarkEmailVerified(ctx context.Context, id int64) error
	CreateToken(ctx context.Context, hash []byte, userID int64, purpose domain.TokenPurpose, expires time.Time) error
	ConsumeToken(ctx context.Context, hash []byte, purpose domain.TokenPurpose) (int64, error)
	DeleteTokens(ctx context.Context, userID int64, purpose domain.TokenPurpose) error
}

// Mailer queues an email for background delivery.
type Mailer interface {
	Enqueue(to, subject, body string) bool
}

// AuthService handles accounts: registration, login, email verification and
// password reset.
type AuthService struct {
	users  UserRepository
	mailer Mailer
	appURL string // frontend base URL used in emailed links
	human  HumanCheck
	log    *slog.Logger
}

// HumanCheck tells people from bots at sign-up (Cloudflare Turnstile).
type HumanCheck interface {
	Verify(ctx context.Context, token, remoteIP string) error
}

// RequireHumanCheck makes Register verify a human-check token.
func (s *AuthService) RequireHumanCheck(h HumanCheck) { s.human = h }

func NewAuthService(users UserRepository, mailer Mailer, appURL string, log *slog.Logger) *AuthService {
	return &AuthService{users: users, mailer: mailer, appURL: strings.TrimSuffix(appURL, "/"), log: log}
}

// RegisterInput is the sign-up form.
type RegisterInput struct {
	Username string
	Email    string
	FullName string
	Password string

	// Honeypot is a form field people never see. Bots that fill every
	// field fill it too.
	Honeypot   string
	HumanToken string // from the human-check widget, when one is required
	RemoteIP   string
}

// Register creates an account and emails a verification link.
func (s *AuthService) Register(ctx context.Context, in RegisterInput) (domain.User, error) {
	if in.Honeypot != "" {
		s.log.WarnContext(ctx, "sign-up rejected: honeypot filled", "ip", in.RemoteIP)
		return domain.User{}, fmt.Errorf("%w: the account could not be created", domain.ErrInvalidInput)
	}
	if s.human != nil {
		if err := s.human.Verify(ctx, in.HumanToken, in.RemoteIP); err != nil {
			return domain.User{}, err
		}
	}
	in.Username = strings.TrimSpace(in.Username)
	in.FullName = strings.TrimSpace(in.FullName)
	if err := domain.ValidateUsername(in.Username); err != nil {
		return domain.User{}, err
	}
	email, err := domain.NormalizeEmail(in.Email)
	if err != nil {
		return domain.User{}, err
	}
	if len(in.FullName) > 100 {
		return domain.User{}, fmt.Errorf("%w: full name is too long", domain.ErrInvalidInput)
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		return domain.User{}, err
	}
	hash, err := password.Hash(in.Password)
	if err != nil {
		return domain.User{}, err
	}
	u, err := s.users.Create(ctx, domain.User{Username: in.Username, Email: email, FullName: in.FullName, PasswordHash: hash})
	if err != nil {
		return domain.User{}, err
	}
	if err := s.sendVerification(ctx, u); err != nil {
		s.log.ErrorContext(ctx, "verification email not queued", "user_id", u.ID, "err", err)
	}
	return u, nil
}

// Login checks a username-or-email and password. It returns
// ErrInvalidCredentials without saying which part was wrong.
func (s *AuthService) Login(ctx context.Context, login, plain string) (domain.User, error) {
	login = strings.TrimSpace(login)
	var (
		u   domain.User
		err error
	)
	if strings.Contains(login, "@") {
		u, err = s.users.ByEmail(ctx, login)
	} else {
		u, err = s.users.ByUsername(ctx, login)
	}
	if errors.Is(err, domain.ErrNotFound) {
		password.Burn(plain) // same timing as a wrong password
		return domain.User{}, domain.ErrInvalidCredentials
	}
	if err != nil {
		return domain.User{}, err
	}

	ok, rehash, err := password.Verify(plain, u.PasswordHash)
	if err != nil {
		return domain.User{}, err
	}
	if !ok {
		return domain.User{}, domain.ErrInvalidCredentials
	}
	if rehash { // upgrade imported bcrypt hashes to argon2id
		if h, err := password.Hash(plain); err == nil {
			if err := s.users.SetPasswordHash(ctx, u.ID, h); err != nil {
				s.log.WarnContext(ctx, "password rehash failed", "user_id", u.ID, "err", err)
			}
		}
	}
	return u, nil
}

// User loads an account by id.
func (s *AuthService) User(ctx context.Context, id int64) (domain.User, error) {
	return s.users.ByID(ctx, id)
}

// VerifyEmail consumes an emailed verification token.
func (s *AuthService) VerifyEmail(ctx context.Context, token string) error {
	id, err := s.consume(ctx, token, domain.TokenVerifyEmail)
	if err != nil {
		return err
	}
	return s.users.MarkEmailVerified(ctx, id)
}

// ResendVerification emails a new link, replacing older ones.
func (s *AuthService) ResendVerification(ctx context.Context, userID int64) error {
	u, err := s.users.ByID(ctx, userID)
	if err != nil {
		return err
	}
	if u.EmailVerified() {
		return nil
	}
	return s.sendVerification(ctx, u)
}

// ForgotPassword emails a reset link if the address is registered. It
// succeeds either way so it cannot be used to find out who has an account.
func (s *AuthService) ForgotPassword(ctx context.Context, email string) error {
	email, err := domain.NormalizeEmail(email)
	if err != nil {
		return err
	}
	u, err := s.users.ByEmail(ctx, email)
	if errors.Is(err, domain.ErrNotFound) {
		return nil
	}
	if err != nil {
		return err
	}
	if err := s.users.DeleteTokens(ctx, u.ID, domain.TokenResetPassword); err != nil {
		return err
	}
	token, err := s.newToken(ctx, u.ID, domain.TokenResetPassword, resetTokenTTL)
	if err != nil {
		return err
	}
	link := s.appURL + "/reset-password?token=" + url.QueryEscape(token)
	s.mailer.Enqueue(u.Email, "Reset your AJudge password",
		"Hi "+u.Username+",\n\nSomeone asked to reset your AJudge password. Open this link within an hour to choose a new one:\n\n"+
			link+"\n\nIf it wasn't you, ignore this email; your password stays the same.\n")
	return nil
}

// ResetPassword sets a new password using an emailed token. Proving access
// to the inbox also verifies the email address.
func (s *AuthService) ResetPassword(ctx context.Context, token, newPassword string) error {
	if err := domain.ValidatePassword(newPassword); err != nil {
		return err
	}
	id, err := s.consume(ctx, token, domain.TokenResetPassword)
	if err != nil {
		return err
	}
	hash, err := password.Hash(newPassword)
	if err != nil {
		return err
	}
	if err := s.users.SetPasswordHash(ctx, id, hash); err != nil {
		return err
	}
	return s.users.MarkEmailVerified(ctx, id)
}

func (s *AuthService) sendVerification(ctx context.Context, u domain.User) error {
	if err := s.users.DeleteTokens(ctx, u.ID, domain.TokenVerifyEmail); err != nil {
		return err
	}
	token, err := s.newToken(ctx, u.ID, domain.TokenVerifyEmail, verifyTokenTTL)
	if err != nil {
		return err
	}
	link := s.appURL + "/verify-email?token=" + url.QueryEscape(token)
	s.mailer.Enqueue(u.Email, "Confirm your AJudge email",
		"Hi "+u.Username+",\n\nWelcome to AJudge! Confirm your email address by opening this link:\n\n"+link+"\n\nThe link works for 48 hours.\n")
	return nil
}

// newToken stores the SHA-256 of a random token and returns the token.
func (s *AuthService) newToken(ctx context.Context, userID int64, purpose domain.TokenPurpose, ttl time.Duration) (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(raw)
	if err := s.users.CreateToken(ctx, hashToken(token), userID, purpose, time.Now().Add(ttl)); err != nil {
		return "", err
	}
	return token, nil
}

func (s *AuthService) consume(ctx context.Context, token string, purpose domain.TokenPurpose) (int64, error) {
	token = strings.TrimSpace(token)
	if token == "" {
		return 0, domain.ErrTokenInvalid
	}
	id, err := s.users.ConsumeToken(ctx, hashToken(token), purpose)
	if errors.Is(err, domain.ErrNotFound) {
		return 0, domain.ErrTokenInvalid
	}
	return id, err
}

func hashToken(token string) []byte {
	sum := sha256.Sum256([]byte(token))
	return sum[:]
}
