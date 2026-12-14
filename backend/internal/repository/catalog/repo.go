package catalog

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

type Repository struct {
	pool *pgxpool.Pool
}

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func missing(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return problem.NotFound()
	}
	return err
}

func foreignKeyError(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23503"
}

func (r *Repository) deleteRow(ctx context.Context, query, id string) error {
	tag, err := postgres.DB(ctx, r.pool).Exec(ctx, query, id)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return problem.NotFound()
	}
	return nil
}
