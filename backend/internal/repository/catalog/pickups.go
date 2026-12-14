package catalog

import (
	"context"

	"github.com/jackc/pgx/v5"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

func (r *Repository) Pickups(ctx context.Context, lang string) ([]domain.Pickup, error) {
	rows, err := postgres.DB(ctx, r.pool).Query(ctx, `
        SELECT id, CASE WHEN $1 = 'en' THEN coalesce(title_en, title) ELSE title END,
            CASE WHEN $1 = 'en' THEN coalesce(address_en, address) ELSE address END
        FROM pickup_locations ORDER BY id`, lang)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Pickup])
}

func (r *Repository) SavePickup(ctx context.Context, id, lang string, in domain.PickupInput) (domain.Pickup, error) {
	db := postgres.DB(ctx, r.pool)
	var row pgx.Row
	if id == "" {
		row = db.QueryRow(ctx, `
            INSERT INTO pickup_locations (title, address, title_en, address_en)
            VALUES ($1, $2, CASE WHEN $3 = 'en' THEN $1 END, CASE WHEN $3 = 'en' THEN $2 END)
            RETURNING id`, in.Title, in.Address, lang)
	} else if lang == "en" {
		row = db.QueryRow(ctx, "UPDATE pickup_locations SET title_en=$1, address_en=$2 WHERE id=$3 RETURNING id",
			in.Title, in.Address, id)
	} else {
		row = db.QueryRow(ctx, "UPDATE pickup_locations SET title=$1, address=$2 WHERE id=$3 RETURNING id",
			in.Title, in.Address, id)
	}
	if err := row.Scan(&id); err != nil {
		return domain.Pickup{}, missing(err)
	}
	return domain.Pickup{ID: id, Title: in.Title, Address: in.Address}, nil
}

func (r *Repository) DeletePickup(ctx context.Context, id string) error {
	return r.deleteRow(ctx, "DELETE FROM pickup_locations WHERE id=$1", id)
}
