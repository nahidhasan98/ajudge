package service

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nahidhasan98/ajudge/internal/domain"
	"golang.org/x/crypto/bcrypt"
)

// memUsers is an in-memory UserRepository.
type memUsers struct {
	mu     sync.Mutex
	users  map[int64]domain.User
	tokens map[string]memToken
}

type memToken struct {
	user    int64
	purpose domain.TokenPurpose
	expires time.Time
}

func newMemUsers() *memUsers {
	return &memUsers{users: map[int64]domain.User{}, tokens: map[string]memToken{}}
}

func (m *memUsers) Create(_ context.Context, u domain.User) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, x := range m.users {
		if strings.EqualFold(x.Username, u.Username) {
			return domain.User{}, &domain.ConflictError{Field: "username"}
		}
		if strings.EqualFold(x.Email, u.Email) {
			return domain.User{}, &domain.ConflictError{Field: "email"}
		}
	}
	u.ID = int64(len(m.users) + 1)
	u.CreatedAt = time.Now()
	m.users[u.ID] = u
	return u, nil
}
func (m *memUsers) find(f func(domain.User) bool) (domain.User, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, u := range m.users {
		if f(u) {
			return u, nil
		}
	}
	return domain.User{}, domain.ErrNotFound
}
func (m *memUsers) ByID(_ context.Context, id int64) (domain.User, error) {
	return m.find(func(u domain.User) bool { return u.ID == id })
}
func (m *memUsers) ByUsername(_ context.Context, n string) (domain.User, error) {
	return m.find(func(u domain.User) bool { return strings.EqualFold(u.Username, n) })
}
func (m *memUsers) ByEmail(_ context.Context, e string) (domain.User, error) {
	return m.find(func(u domain.User) bool { return strings.EqualFold(u.Email, e) })
}
func (m *memUsers) SetPasswordHash(_ context.Context, id int64, h string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[id]
	u.PasswordHash = h
	m.users[id] = u
	return nil
}
func (m *memUsers) MarkEmailVerified(_ context.Context, id int64) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	u := m.users[id]
	now := time.Now()
	u.EmailVerifiedAt = &now
	m.users[id] = u
	return nil
}
func (m *memUsers) CreateToken(_ context.Context, h []byte, id int64, p domain.TokenPurpose, exp time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.tokens[string(h)] = memToken{user: id, purpose: p, expires: exp}
	return nil
}
func (m *memUsers) ConsumeToken(_ context.Context, h []byte, p domain.TokenPurpose) (int64, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	t, ok := m.tokens[string(h)]
	if !ok || t.purpose != p || time.Now().After(t.expires) {
		return 0, domain.ErrNotFound
	}
	delete(m.tokens, string(h))
	return t.user, nil
}
func (m *memUsers) DeleteTokens(_ context.Context, id int64, p domain.TokenPurpose) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	for k, t := range m.tokens {
		if t.user == id && t.purpose == p {
			delete(m.tokens, k)
		}
	}
	return nil
}

type memMailer struct {
	mu   sync.Mutex
	sent []string // bodies
}

func (m *memMailer) Enqueue(_, _, body string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.sent = append(m.sent, body)
	return true
}

var tokenInLink = regexp.MustCompile(`token=([^\s]+)`)

func (m *memMailer) lastToken(t *testing.T) string {
	t.Helper()
	m.mu.Lock()
	defer m.mu.Unlock()
	if len(m.sent) == 0 {
		t.Fatal("no email sent")
	}
	match := tokenInLink.FindStringSubmatch(m.sent[len(m.sent)-1])
	if match == nil {
		t.Fatal("no token in email")
	}
	tok, _ := url.QueryUnescape(match[1])
	return tok
}

func newAuth() (*AuthService, *memUsers, *memMailer) {
	users, mailer := newMemUsers(), &memMailer{}
	return NewAuthService(users, mailer, "http://app.test/", slog.New(slog.NewTextHandler(io.Discard, nil))), users, mailer
}

func TestRegisterLoginVerify(t *testing.T) {
	svc, _, mailer := newAuth()
	ctx := context.Background()

	u, err := svc.Register(ctx, RegisterInput{Username: "rahim_99", Email: " rahim@example.com ", FullName: "Rahim", Password: "long enough"})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "rahim@example.com" || u.EmailVerified() || strings.Contains(u.PasswordHash, "long enough") {
		t.Fatalf("user = %+v", u)
	}
	if !strings.Contains(mailer.sent[0], "http://app.test/verify-email?token=") {
		t.Fatalf("email body = %q", mailer.sent[0])
	}

	for _, login := range []string{"rahim_99", "RAHIM_99", "rahim@example.com"} {
		if _, err := svc.Login(ctx, login, "long enough"); err != nil {
			t.Errorf("login %q: %v", login, err)
		}
	}
	if _, err := svc.Login(ctx, "rahim_99", "wrong pass"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("wrong password: %v", err)
	}
	if _, err := svc.Login(ctx, "nobody", "long enough"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Errorf("unknown user: %v", err)
	}

	tok := mailer.lastToken(t)
	if err := svc.VerifyEmail(ctx, tok); err != nil {
		t.Fatal(err)
	}
	if err := svc.VerifyEmail(ctx, tok); !errors.Is(err, domain.ErrTokenInvalid) {
		t.Fatalf("token reuse: %v", err)
	}
	got, _ := svc.User(ctx, u.ID)
	if !got.EmailVerified() {
		t.Fatal("email not verified")
	}
}

func TestRegisterValidation(t *testing.T) {
	svc, _, _ := newAuth()
	ctx := context.Background()
	bad := []RegisterInput{
		{Username: "ab", Email: "a@b.co", Password: "long enough"},
		{Username: "has space", Email: "a@b.co", Password: "long enough"},
		{Username: "okname", Email: "not-an-email", Password: "long enough"},
		{Username: "okname", Email: "a@b.co", Password: "short"},
	}
	for _, in := range bad {
		if _, err := svc.Register(ctx, in); !errors.Is(err, domain.ErrInvalidInput) {
			t.Errorf("%+v: err = %v", in, err)
		}
	}
	_, _ = svc.Register(ctx, RegisterInput{Username: "taken", Email: "a@b.co", Password: "long enough"})
	if _, err := svc.Register(ctx, RegisterInput{Username: "TAKEN", Email: "c@d.co", Password: "long enough"}); !errors.Is(err, domain.ErrConflict) {
		t.Errorf("duplicate: err = %v", err)
	}
}

func TestPasswordReset(t *testing.T) {
	svc, _, mailer := newAuth()
	ctx := context.Background()
	_, _ = svc.Register(ctx, RegisterInput{Username: "karim", Email: "karim@example.com", Password: "first password"})

	sentBefore := len(mailer.sent)
	if err := svc.ForgotPassword(ctx, "nobody@example.com"); err != nil {
		t.Fatalf("unknown email must not error: %v", err)
	}
	if len(mailer.sent) != sentBefore {
		t.Fatal("email sent to unknown address")
	}

	if err := svc.ForgotPassword(ctx, "karim@example.com"); err != nil {
		t.Fatal(err)
	}
	if err := svc.ResetPassword(ctx, mailer.lastToken(t), "second password"); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Login(ctx, "karim", "first password"); !errors.Is(err, domain.ErrInvalidCredentials) {
		t.Fatal("old password still works")
	}
	u, err := svc.Login(ctx, "karim", "second password")
	if err != nil || !u.EmailVerified() {
		t.Fatalf("u=%+v err=%v", u, err)
	}
}

func TestLegacyBcryptUserIsUpgraded(t *testing.T) {
	svc, users, _ := newAuth()
	ctx := context.Background()
	legacy, _ := bcrypt.GenerateFromPassword([]byte("imported pw"), bcrypt.MinCost)
	u, _ := users.Create(ctx, domain.User{Username: "old_user", Email: "old@example.com", PasswordHash: string(legacy)})

	if _, err := svc.Login(ctx, "old_user", "imported pw"); err != nil {
		t.Fatal(err)
	}
	after, _ := users.ByID(ctx, u.ID)
	if !strings.HasPrefix(after.PasswordHash, "$argon2id$") || bytes.Equal([]byte(after.PasswordHash), legacy) {
		t.Fatalf("hash not upgraded: %q", after.PasswordHash)
	}
	if _, err := svc.Login(ctx, "old_user", "imported pw"); err != nil {
		t.Fatalf("login after upgrade: %v", err)
	}
}

type fakeHuman struct{ gotToken, gotIP string }

func (f *fakeHuman) Verify(_ context.Context, token, ip string) error {
	f.gotToken, f.gotIP = token, ip
	if token != "ok" {
		return fmt.Errorf("%w: human check failed", domain.ErrInvalidInput)
	}
	return nil
}

func TestRegisterBotChecks(t *testing.T) {
	svc, users, _ := newAuth()
	ctx := context.Background()
	in := RegisterInput{Username: "human", Email: "h@example.com", Password: "long enough", RemoteIP: "203.0.113.9"}

	bot := in
	bot.Honeypot = "http://spam.example"
	if _, err := svc.Register(ctx, bot); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("honeypot: err = %v", err)
	}

	human := &fakeHuman{}
	svc.RequireHumanCheck(human)
	if _, err := svc.Register(ctx, in); !errors.Is(err, domain.ErrInvalidInput) {
		t.Errorf("no token: err = %v", err)
	}
	in.HumanToken = "ok"
	if _, err := svc.Register(ctx, in); err != nil {
		t.Fatalf("with token: %v", err)
	}
	if human.gotIP != "203.0.113.9" {
		t.Errorf("ip = %q", human.gotIP)
	}
	if _, err := users.ByUsername(ctx, "human"); err != nil {
		t.Errorf("user not created: %v", err)
	}
}
