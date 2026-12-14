package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository {
	return &Repository{pool: pool}
}

func (r *Repository) Create(ctx context.Context, email string, password []byte) (auth.User, error) {
	var user auth.User
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO users(email, password_hash) VALUES ($1, $2)
		ON CONFLICT (email) DO NOTHING RETURNING id, email, role`, email, password).
		Scan(&user.ID, &user.Email, &user.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, problem.New(409, "email_already_exists", "Аккаунт с такой почтой уже существует.")
	}
	return user, err
}

func (r *Repository) EnsureAdmin(ctx context.Context, email string, password []byte) error {
	db := postgres.DB(ctx, r.pool)
	_, err := db.Exec(ctx, `
		INSERT INTO users(email, password_hash, role) VALUES ($1, $2, 'admin')
		ON CONFLICT (email) DO NOTHING`, email, password)
	if err != nil {
		return err
	}
	var role string
	if err := db.QueryRow(ctx, "SELECT role FROM users WHERE email = $1", email).Scan(&role); err != nil {
		return err
	}
	if role != "admin" {
		return errors.New("admin email already belongs to a customer")
	}
	return nil
}

func (r *Repository) FindByEmail(ctx context.Context, email string) (auth.User, []byte, error) {
	var user auth.User
	var hash []byte
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		SELECT id, email, role, password_hash FROM users WHERE email = $1`, email).
		Scan(&user.ID, &user.Email, &user.Role, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.User{}, nil, nil
	}
	return user, hash, err
}

func (r *Repository) ProviderUser(ctx context.Context, profile auth.Identity) (auth.User, error) {
	var user auth.User
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		INSERT INTO users(email, provider, provider_subject) VALUES ($1, $2, $3)
		ON CONFLICT (provider, provider_subject) DO UPDATE SET provider_subject = excluded.provider_subject
		RETURNING id, email, role`, profile.Email, profile.Provider, profile.Subject).
		Scan(&user.ID, &user.Email, &user.Role)
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		return user, problem.New(409, "provider_email_conflict", "Эта почта уже зарегистрирована. Войдите по почте и паролю.")
	}
	return user, err
}

func (r *Repository) SaveSession(ctx context.Context, tokenHash []byte, userID string, expires time.Time) error {
	_, err := postgres.DB(ctx, r.pool).Exec(ctx, `
		WITH expired AS (DELETE FROM sessions WHERE expires_at <= now())
		INSERT INTO sessions(token_hash, user_id, expires_at) VALUES ($1, $2, $3)`, tokenHash, userID, expires)
	return err
}

func (r *Repository) SessionUser(ctx context.Context, hash []byte) (auth.User, error) {
	var user auth.User
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		SELECT u.id, u.email, u.role FROM users u JOIN sessions s ON s.user_id = u.id
		WHERE s.token_hash = $1 AND s.expires_at > now()`, hash).Scan(&user.ID, &user.Email, &user.Role)
	if errors.Is(err, pgx.ErrNoRows) {
		return user, auth.ErrUnauthorized
	}
	return user, err
}

func (r *Repository) Logout(ctx context.Context, hash []byte) error {
	tag, err := postgres.DB(ctx, r.pool).Exec(ctx,
		"DELETE FROM sessions WHERE token_hash = $1 AND expires_at > now()", hash)
	if err == nil && tag.RowsAffected() == 0 {
		return auth.ErrUnauthorized
	}
	return err
}

func (r *Repository) LimitAttempts(ctx context.Context, key []byte, limit int) error {
	var attempts int
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		WITH expired AS (DELETE FROM auth_attempts WHERE expires_at <= now() AND key_hash <> $1)
		INSERT INTO auth_attempts AS a(key_hash, attempts, expires_at) VALUES ($1, 1, now() + interval '1 minute')
		ON CONFLICT (key_hash) DO UPDATE SET
			attempts = CASE WHEN a.expires_at <= now() THEN 1 ELSE a.attempts + 1 END,
			expires_at = CASE WHEN a.expires_at <= now() THEN excluded.expires_at ELSE a.expires_at END
		RETURNING attempts`, key).Scan(&attempts)
	if err == nil && attempts > limit {
		return auth.ErrRateLimit
	}
	return err
}
