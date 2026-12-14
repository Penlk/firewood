package catalog

import (
	"context"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
)

type repository interface {
	Categories(ctx context.Context, lang string) ([]domain.Category, error)
	Category(ctx context.Context, id, lang string) (domain.Category, error)
	SaveCategory(ctx context.Context, id, lang string, input domain.CategoryInput) (domain.Category, error)
	DeleteCategory(ctx context.Context, id string) error

	Pickups(ctx context.Context, lang string) ([]domain.Pickup, error)
	SavePickup(ctx context.Context, id, lang string, input domain.PickupInput) (domain.Pickup, error)
	DeletePickup(ctx context.Context, id string) error

	DeliveryZones(ctx context.Context) (domain.DeliveryZones, error)
	SaveDeliveryZones(ctx context.Context, zones domain.DeliveryZones) error

	Products(ctx context.Context, lang string, filter domain.Filter) (domain.Page, error)
	Product(ctx context.Context, id, lang string) (domain.Product, error)
	SaveProduct(ctx context.Context, id, lang string, input domain.ProductInput) (domain.Product, error)
	DeleteProduct(ctx context.Context, id string) error

	AddImage(ctx context.Context, image domain.Image) error
	DeleteImage(ctx context.Context, id string) (string, error)
}

type txManager interface {
	Do(ctx context.Context, fn func(context.Context) error) error
}

type storage interface {
	Put(ctx context.Context, key, contentType string, data []byte) error
	URL(id string) string
	Delete(ctx context.Context, key string) error
}

type events interface {
	Enqueue(ctx context.Context, kind string, payload any) error
}
