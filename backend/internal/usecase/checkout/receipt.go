package checkout

import (
	"bytes"
	"context"

	"github.com/Penlk/firewood/backend/internal/domain/catalog"
	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/event"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

func (u *Usecase) Create(ctx context.Context, owner domain.Owner, order domain.Order, key, lang string) (domain.Receipt, error) {
	if err := order.Validate(); err != nil {
		return domain.Receipt{}, err
	}
	hash := order.Fingerprint()
	var receipt domain.Receipt
	err := u.withCart(ctx, owner, func(ctx context.Context, id string) error {
		previous, savedHash, err := u.repo.ByKey(ctx, id, key)
		if err != nil {
			return err
		}
		if savedHash != nil {
			if !bytes.Equal(savedHash, hash) {
				return problem.New(409, "idempotency_conflict", "Этот ключ уже использован.")
			}
			receipt = previous.Localize(lang)
			return nil
		}
		cart, err := u.read(ctx, id, "ru", true)
		if err != nil {
			return err
		}
		if err := cart.Check(order.ExpectedTotal); err != nil {
			return err
		}
		var ru, en *domain.Pickup
		var zone *catalog.DeliveryTariff
		if order.DeliveryType == "pickup" {
			ru, en, err = u.repo.Pickup(ctx, order.PickupID)
			if err != nil {
				return err
			}
		} else if order.Point != nil {
			zones, err := u.repo.LockDeliveryZones(ctx)
			if err != nil {
				return err
			}
			zone = zones.TariffAt(*order.Point)
		}
		snapshot, err := domain.NewSnapshot(cart, order, ru, en, zone)
		if err != nil {
			return err
		}
		if err := u.repo.Save(ctx, snapshot, key, hash); err != nil {
			return err
		}
		receipt = snapshot.Localize(lang)
		return u.events.Enqueue(ctx, event.ReceiptCreated, receipt)
	})
	return receipt, err
}

func (u *Usecase) Receipt(ctx context.Context, owner domain.Owner, id, lang string) (domain.Receipt, error) {
	var result domain.Receipt
	err := u.withCart(ctx, owner, func(ctx context.Context, cartID string) error {
		snapshot, err := u.repo.ByID(ctx, cartID, id)
		result = snapshot.Localize(lang)
		return err
	})
	return result, err
}
