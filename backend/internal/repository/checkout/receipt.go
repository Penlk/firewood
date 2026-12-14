package checkout

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

// A concurrent edit must not change the rate between the price check and the receipt commit.
func (r *Repository) LockDeliveryZones(ctx context.Context) (catalog.DeliveryZones, error) {
	var zones catalog.DeliveryZones
	db := postgres.DB(ctx, r.pool)
	err := db.QueryRow(ctx, "SELECT zones FROM delivery_zones FOR SHARE").Scan(&zones.Zones)
	return zones, err
}

func (r *Repository) Pickup(ctx context.Context, id string) (*domain.Pickup, *domain.Pickup, error) {
	var ru, en domain.Pickup
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
        SELECT id, title, address, coalesce(title_en, title), coalesce(address_en, address)
        FROM pickup_locations WHERE id=$1 FOR SHARE`, id).Scan(&ru.ID, &ru.Title, &ru.Address, &en.Title, &en.Address)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil, problem.New(409, "pickup_location_unavailable", "Выберите действующий пункт самовывоза.")
	}
	if err != nil {
		return nil, nil, err
	}
	en.ID = ru.ID
	return &ru, &en, nil
}

func (r *Repository) ByKey(ctx context.Context, cartID, key string) (domain.Snapshot, []byte, error) {
	var snapshot domain.Snapshot
	var hash []byte
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
        SELECT snapshot_ru, snapshot_en, request_hash FROM receipts WHERE cart_id=$1 AND idempotency_key=$2`,
		cartID, key).Scan(&snapshot.RU, &snapshot.EN, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Snapshot{}, nil, nil
	}
	return snapshot, hash, err
}

func (r *Repository) ByID(ctx context.Context, cartID, id string) (domain.Snapshot, error) {
	var snapshot domain.Snapshot
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, `
        SELECT snapshot_ru, snapshot_en FROM receipts WHERE cart_id=$1 AND id=$2`,
		cartID, id).Scan(&snapshot.RU, &snapshot.EN)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Snapshot{}, problem.NotFound()
	}
	return snapshot, err
}

func (r *Repository) Save(ctx context.Context, snapshot domain.Snapshot, key string, hash []byte) error {
	db := postgres.DB(ctx, r.pool)
	_, err := db.Exec(ctx, `
        INSERT INTO receipts(id, cart_id, idempotency_key, request_hash, snapshot_ru, snapshot_en, created_at)
        VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		snapshot.RU.ID, snapshot.RU.CartID, key, hash, snapshot.RU, snapshot.EN, snapshot.RU.CreatedAt)
	if err != nil {
		return err
	}
	_, err = db.Exec(ctx, "DELETE FROM cart_items WHERE cart_id=$1", snapshot.RU.CartID)
	return err
}
