package catalog

import (
	"context"
	"strings"

	domain "github.com/Penlk/firewood/backend/internal/domain/catalog"
	"github.com/Penlk/firewood/backend/internal/domain/event"
)

type Usecase struct {
	repo    repository
	tx      txManager
	storage storage
	events  events
}

func New(repo repository, tx txManager, files storage, outbox events) *Usecase {
	return &Usecase{repo: repo, tx: tx, storage: files, events: outbox}
}

func (u *Usecase) Categories(ctx context.Context, lang string) ([]domain.Category, error) {
	return u.repo.Categories(ctx, lang)
}

func (u *Usecase) Category(ctx context.Context, id, lang string) (domain.Category, error) {
	return u.repo.Category(ctx, id, lang)
}

func (u *Usecase) Pickups(ctx context.Context, lang string) ([]domain.Pickup, error) {
	return u.repo.Pickups(ctx, lang)
}

func (u *Usecase) DeliveryZones(ctx context.Context) (domain.DeliveryZones, error) {
	return u.repo.DeliveryZones(ctx)
}

func (u *Usecase) SaveDeliveryZones(ctx context.Context, zones domain.DeliveryZones) error {
	if err := zones.Validate(); err != nil {
		return err
	}
	return u.change(ctx, func(ctx context.Context) error { return u.repo.SaveDeliveryZones(ctx, zones) })
}

func (u *Usecase) Products(ctx context.Context, lang string, filter domain.Filter) (domain.Page, error) {
	if err := filter.Validate(); err != nil {
		return domain.Page{}, err
	}
	filter.Search = strings.TrimSpace(filter.Search)
	page, err := u.repo.Products(ctx, lang, filter)
	if err != nil {
		return domain.Page{}, err
	}
	for i := range page.Items {
		u.setURLs(page.Items[i].Images)
	}
	return page, nil
}

func (u *Usecase) Product(ctx context.Context, id, lang string) (domain.Product, error) {
	product, err := u.repo.Product(ctx, id, lang)
	if err != nil {
		return domain.Product{}, err
	}
	u.setURLs(product.Images)
	return product, nil
}

func (u *Usecase) change(ctx context.Context, write func(context.Context) error) error {
	return u.tx.Do(ctx, func(ctx context.Context) error {
		if err := write(ctx); err != nil {
			return err
		}
		return u.events.Enqueue(ctx, event.CatalogChanged, struct{}{})
	})
}

func (u *Usecase) SaveProduct(ctx context.Context, id, lang string, in domain.ProductInput) (domain.Product, error) {
	if err := in.Validate(); err != nil {
		return domain.Product{}, err
	}
	var product domain.Product
	err := u.change(ctx, func(ctx context.Context) error {
		var err error
		product, err = u.repo.SaveProduct(ctx, id, lang, in)
		return err
	})
	if err != nil {
		return domain.Product{}, err
	}
	u.setURLs(product.Images)
	return product, nil
}

func (u *Usecase) SaveCategory(ctx context.Context, id, lang string, in domain.CategoryInput) (domain.Category, error) {
	if err := in.Validate(); err != nil {
		return domain.Category{}, err
	}
	var category domain.Category
	err := u.change(ctx, func(ctx context.Context) error {
		var err error
		category, err = u.repo.SaveCategory(ctx, id, lang, in)
		return err
	})
	return category, err
}

func (u *Usecase) SavePickup(ctx context.Context, id, lang string, in domain.PickupInput) (domain.Pickup, error) {
	if err := in.Validate(); err != nil {
		return domain.Pickup{}, err
	}
	var pickup domain.Pickup
	err := u.change(ctx, func(ctx context.Context) error {
		var err error
		pickup, err = u.repo.SavePickup(ctx, id, lang, in)
		return err
	})
	return pickup, err
}

func (u *Usecase) DeleteProduct(ctx context.Context, id string) error {
	return u.change(ctx, func(ctx context.Context) error { return u.repo.DeleteProduct(ctx, id) })
}

func (u *Usecase) DeleteCategory(ctx context.Context, id string) error {
	return u.change(ctx, func(ctx context.Context) error { return u.repo.DeleteCategory(ctx, id) })
}

func (u *Usecase) DeletePickup(ctx context.Context, id string) error {
	return u.change(ctx, func(ctx context.Context) error { return u.repo.DeletePickup(ctx, id) })
}
