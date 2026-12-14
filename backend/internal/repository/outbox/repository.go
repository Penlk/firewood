package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Penlk/firewood/backend/internal/domain/event"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

type Repository struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool) *Repository { return &Repository{pool: pool} }

func (r *Repository) Enqueue(ctx context.Context, kind string, payload any) error {
	tx, ok := postgres.Transaction(ctx)
	if !ok {
		return errors.New("outbox insert requires a transaction")
	}
	data, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, "INSERT INTO outbox (kind, payload) VALUES ($1, $2)", kind, data)
	return err
}

func (r *Repository) Claim(ctx context.Context) (*event.Event, error) {
	const query = `
		WITH next AS (
			SELECT id FROM outbox
			WHERE sent_at IS NULL AND failed_at IS NULL AND available_at <= now()
			ORDER BY available_at, id
			LIMIT 1 FOR UPDATE SKIP LOCKED
		)
		UPDATE outbox o
		SET lease_id = gen_random_uuid(), attempts = attempts + 1, available_at = now() + interval '45 seconds'
		FROM next WHERE o.id = next.id
		RETURNING o.id, kind, payload, attempts, lease_id`
	var e event.Event
	err := r.pool.QueryRow(ctx, query).Scan(&e.ID, &e.Kind, &e.Payload, &e.Attempts, &e.LeaseID)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &e, nil
}

func (r *Repository) Complete(ctx context.Context, e *event.Event) error {
	return pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE outbox SET sent_at = now(), lease_id = NULL, last_error = NULL
			WHERE id = $1 AND lease_id = $2`, e.ID, e.LeaseID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() != 1 {
			return errors.New("outbox lease lost")
		}
		if e.Kind == event.CatalogChanged {
			_, err = tx.Exec(ctx, "NOTIFY catalog_changed")
		}
		return err
	})
}

func (r *Repository) Fail(ctx context.Context, e *event.Event, delay time.Duration, reason string) error {
	tag, err := r.pool.Exec(ctx, `
		UPDATE outbox SET lease_id = NULL, last_error = $3, available_at = now() + $4::interval,
			failed_at = CASE WHEN attempts >= 12 THEN now() END
		WHERE id = $1 AND lease_id = $2`, e.ID, e.LeaseID, reason, delay)
	if err != nil {
		return err
	}
	if tag.RowsAffected() != 1 {
		return errors.New("outbox lease lost")
	}
	return nil
}
