package catalog

import (
	"context"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

func (r *Repository) DeliveryZones(ctx context.Context) (domain.DeliveryZones, error) {
	var zones domain.DeliveryZones
	db := postgres.DB(ctx, r.pool)
	err := db.QueryRow(ctx, "SELECT zones FROM delivery_zones").Scan(&zones.Zones)
	return zones, err
}

func (r *Repository) SaveDeliveryZones(ctx context.Context, zones domain.DeliveryZones) error {
	db := postgres.DB(ctx, r.pool)
	_, err := db.Exec(ctx, `INSERT INTO delivery_zones (zones) VALUES ($1)
		ON CONFLICT (singleton) DO UPDATE SET zones = EXCLUDED.zones`, zones.Zones)
	return err
}
