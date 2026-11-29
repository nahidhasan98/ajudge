package postgres

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nahidhasan98/ajudge/internal/domain"
)

// testPool connects to TEST_DATABASE_URL, migrates, and empties every table.
// Tests are skipped when the variable is unset. The database must be
// dedicated to tests: its data is deleted.
func testPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv("TEST_DATABASE_URL")
	if url == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	_, err = pool.Exec(ctx, `DO $$ DECLARE r record; BEGIN
		FOR r IN SELECT tablename FROM pg_tables WHERE schemaname = 'public' AND tablename <> 'goose_db_version' LOOP
			EXECUTE 'TRUNCATE TABLE ' || quote_ident(r.tablename) || ' RESTART IDENTITY CASCADE';
		END LOOP; END $$`)
	if err != nil {
		t.Fatal(err)
	}
	return pool
}

func TestUserRepo(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepo(testPool(t))

	u, err := repo.Create(ctx, domain.User{Username: "Rahim_99", Email: "rahim@example.com", PasswordHash: "h"})
	if err != nil {
		t.Fatal(err)
	}
	if u.ID == 0 || u.CreatedAt.IsZero() || u.EmailVerified() {
		t.Fatalf("created = %+v", u)
	}

	// usernames and emails are case-insensitive
	if got, err := repo.ByUsername(ctx, "rahim_99"); err != nil || got.ID != u.ID {
		t.Fatalf("ByUsername: %+v %v", got, err)
	}
	if got, err := repo.ByEmail(ctx, "RAHIM@example.com"); err != nil || got.ID != u.ID {
		t.Fatalf("ByEmail: %+v %v", got, err)
	}

	_, err = repo.Create(ctx, domain.User{Username: "RAHIM_99", Email: "other@example.com", PasswordHash: "h"})
	var conflict *domain.ConflictError
	if !errors.As(err, &conflict) || conflict.Field != "username" {
		t.Fatalf("duplicate username: err = %v", err)
	}
	_, err = repo.Create(ctx, domain.User{Username: "karim", Email: "Rahim@Example.com", PasswordHash: "h"})
	if !errors.As(err, &conflict) || conflict.Field != "email" {
		t.Fatalf("duplicate email: err = %v", err)
	}

	if _, err := repo.ByID(ctx, 999); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("missing user: err = %v", err)
	}

	if err := repo.MarkEmailVerified(ctx, u.ID); err != nil {
		t.Fatal(err)
	}
	if err := repo.SetPasswordHash(ctx, u.ID, "h2"); err != nil {
		t.Fatal(err)
	}
	got, _ := repo.ByID(ctx, u.ID)
	if !got.EmailVerified() || got.PasswordHash != "h2" {
		t.Fatalf("after updates: %+v", got)
	}
}

func TestTokensAreSingleUseAndExpire(t *testing.T) {
	ctx := context.Background()
	repo := NewUserRepo(testPool(t))
	u, _ := repo.Create(ctx, domain.User{Username: "tok", Email: "tok@example.com", PasswordHash: "h"})

	if err := repo.CreateToken(ctx, []byte("live"), u.ID, domain.TokenVerifyEmail, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := repo.CreateToken(ctx, []byte("old"), u.ID, domain.TokenVerifyEmail, time.Now().Add(-time.Minute)); err != nil {
		t.Fatal(err)
	}

	if _, err := repo.ConsumeToken(ctx, []byte("live"), domain.TokenResetPassword); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("wrong purpose accepted: %v", err)
	}
	if id, err := repo.ConsumeToken(ctx, []byte("live"), domain.TokenVerifyEmail); err != nil || id != u.ID {
		t.Fatalf("consume: id=%d err=%v", id, err)
	}
	if _, err := repo.ConsumeToken(ctx, []byte("live"), domain.TokenVerifyEmail); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("token reused: %v", err)
	}
	if _, err := repo.ConsumeToken(ctx, []byte("old"), domain.TokenVerifyEmail); !errors.Is(err, domain.ErrNotFound) {
		t.Fatalf("expired token accepted: %v", err)
	}
}
