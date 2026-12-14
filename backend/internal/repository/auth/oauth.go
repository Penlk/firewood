package auth

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/Penlk/firewood/backend/internal/domain/auth"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

func (r *Repository) SaveAttempt(ctx context.Context, attempt auth.Attempt) error {
	_, err := postgres.DB(ctx, r.pool).Exec(ctx, `
		WITH expired AS (DELETE FROM oauth_attempts WHERE expires_at <= now())
		INSERT INTO oauth_attempts(state_hash, browser_hash, provider, redirect_uri, verifier, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`, attempt.StateHash, attempt.BrowserHash, attempt.Provider,
		attempt.RedirectURI, attempt.Verifier, attempt.ExpiresAt)
	return err
}

func (r *Repository) ConsumeAttempt(ctx context.Context, attempt auth.Attempt) (string, error) {
	var verifier string
	var expires time.Time
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
		DELETE FROM oauth_attempts
		WHERE state_hash = $1 AND browser_hash = $2 AND provider = $3 AND redirect_uri = $4
		RETURNING verifier, expires_at`, attempt.StateHash, attempt.BrowserHash, attempt.Provider, attempt.RedirectURI).
		Scan(&verifier, &expires)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", auth.ErrInvalidState
	}
	if err == nil && !expires.After(time.Now()) {
		return "", problem.New(401, "oauth_expired", "Время входа истекло. Начните заново.")
	}
	return verifier, err
}
