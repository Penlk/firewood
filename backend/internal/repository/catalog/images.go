package catalog

import (
	"context"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
)

func (r *Repository) AddImage(ctx context.Context, image domain.Image) error {
	_, err := postgres.DB(ctx, r.pool).Exec(ctx, "INSERT INTO images (id, storage_key) VALUES ($1, $2)",
		image.ID, image.StorageKey)
	return err
}

func (r *Repository) ImageKey(ctx context.Context, id string) (string, error) {
	var key string
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, "SELECT storage_key FROM images WHERE id=$1", id).Scan(&key)
	return key, missing(err)
}

func (r *Repository) DeleteImage(ctx context.Context, id string) (string, error) {
	var key string
	err := postgres.DB(ctx, r.pool).QueryRow(ctx, "DELETE FROM images WHERE id=$1 RETURNING storage_key", id).Scan(&key)
	if foreignKeyError(err) {
		return "", problem.New(409, "resource_in_use", "Сначала уберите изображение из всех товаров.")
	}
	return key, missing(err)
}
