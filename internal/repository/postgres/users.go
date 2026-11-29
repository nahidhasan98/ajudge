package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/nahidhasan98/ajudge/internal/domain"
	"github.com/nahidhasan98/ajudge/internal/repository/postgres/sqlcdb"
)

// UserRepo stores users and their one-time tokens.
type UserRepo struct {
	q *sqlcdb.Queries
}

func NewUserRepo(pool *pgxpool.Pool) *UserRepo { return &UserRepo{q: sqlcdb.New(pool)} }

func (r *UserRepo) Create(ctx context.Context, u domain.User) (domain.User, error) {
	row, err := r.q.CreateUser(ctx, sqlcdb.CreateUserParams{
		Username: u.Username, Email: u.Email, FullName: u.FullName, PasswordHash: u.PasswordHash,
	})
	if err != nil {
		return domain.User{}, mapErr(err)
	}
	return toUser(row), nil
}

func (r *UserRepo) ByID(ctx context.Context, id int64) (domain.User, error) {
	row, err := r.q.GetUserByID(ctx, id)
	return toUser(row), mapErr(err)
}

func (r *UserRepo) ByUsername(ctx context.Context, username string) (domain.User, error) {
	row, err := r.q.GetUserByUsername(ctx, username)
	return toUser(row), mapErr(err)
}

func (r *UserRepo) ByEmail(ctx context.Context, email string) (domain.User, error) {
	row, err := r.q.GetUserByEmail(ctx, email)
	return toUser(row), mapErr(err)
}

func (r *UserRepo) SetPasswordHash(ctx context.Context, id int64, hash string) error {
	return mapErr(r.q.UpdatePasswordHash(ctx, sqlcdb.UpdatePasswordHashParams{ID: id, PasswordHash: hash}))
}

func (r *UserRepo) MarkEmailVerified(ctx context.Context, id int64) error {
	return mapErr(r.q.MarkEmailVerified(ctx, id))
}

func (r *UserRepo) CreateToken(ctx context.Context, hash []byte, userID int64, purpose domain.TokenPurpose, expires time.Time) error {
	return mapErr(r.q.CreateUserToken(ctx, sqlcdb.CreateUserTokenParams{
		TokenHash: hash, UserID: userID, Purpose: string(purpose), ExpiresAt: expires,
	}))
}

// ConsumeToken deletes a valid token and returns its user; it can be used once.
func (r *UserRepo) ConsumeToken(ctx context.Context, hash []byte, purpose domain.TokenPurpose) (int64, error) {
	id, err := r.q.ConsumeUserToken(ctx, sqlcdb.ConsumeUserTokenParams{TokenHash: hash, Purpose: string(purpose)})
	return id, mapErr(err)
}

func (r *UserRepo) DeleteTokens(ctx context.Context, userID int64, purpose domain.TokenPurpose) error {
	return mapErr(r.q.DeleteUserTokens(ctx, sqlcdb.DeleteUserTokensParams{UserID: userID, Purpose: string(purpose)}))
}

func toUser(r sqlcdb.User) domain.User {
	return domain.User{
		ID: r.ID, Username: r.Username, Email: r.Email, FullName: r.FullName,
		PasswordHash: r.PasswordHash, EmailVerifiedAt: r.EmailVerifiedAt, CreatedAt: r.CreatedAt,
	}
}
