package checkout

import (
	"context"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
)

type repository interface {
	LockUser(ctx context.Context, userID string) (string, error)
	LockGuest(ctx context.Context, tokenHash []byte) (string, error)
	NewGuest(ctx context.Context, tokenHash []byte, ttl time.Duration) (string, error)
	Merge(ctx context.Context, guestID, userCartID string) error
	Put(ctx context.Context, cartID, productID string, quantity int64) error
	Remove(ctx context.Context, cartID, productID string) error
	Items(ctx context.Context, cartID string, lockPrices bool) ([]domain.CartItem, error)
	Pickup(ctx context.Context, id string) (*domain.Pickup, *domain.Pickup, error)
	LockDeliveryZones(ctx context.Context) (catalog.DeliveryZones, error)
	ByKey(ctx context.Context, cartID, key string) (domain.Snapshot, []byte, error)
	ByID(ctx context.Context, cartID, id string) (domain.Snapshot, error)
	Save(ctx context.Context, snapshot domain.Snapshot, key string, hash []byte) error
}

type txManager interface {
	Do(ctx context.Context, fn func(context.Context) error) error
}

type events interface {
	Enqueue(ctx context.Context, kind string, payload any) error
}

type Usecase struct {
	repo   repository
	tx     txManager
	events events
}

func New(repo repository, tx txManager, events events) *Usecase {
	return &Usecase{repo: repo, tx: tx, events: events}
}
