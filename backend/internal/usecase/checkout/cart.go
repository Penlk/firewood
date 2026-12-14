package checkout

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"time"

	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
)

const GuestLifetime = 30 * 24 * time.Hour

func digest(token string) []byte {
	hash := sha256.Sum256([]byte(token))
	return hash[:]
}

func (u *Usecase) lock(ctx context.Context, owner domain.Owner) (string, error) {
	if owner.UserID != "" {
		return u.repo.LockUser(ctx, owner.UserID)
	}
	if owner.GuestToken == "" {
		return "", nil
	}
	return u.repo.LockGuest(ctx, digest(owner.GuestToken))
}

func (u *Usecase) withCart(ctx context.Context, owner domain.Owner, fn func(context.Context, string) error) error {
	return u.tx.Do(ctx, func(ctx context.Context) error {
		id, err := u.lock(ctx, owner)
		if err != nil {
			return err
		}
		if id == "" {
			return problem.New(401, "guest_session_required", "Гостевая сессия истекла. Обновите корзину.")
		}
		return fn(ctx, id)
	})
}

func (u *Usecase) read(ctx context.Context, id, lang string, lockPrices bool) (domain.Cart, error) {
	items, err := u.repo.Items(ctx, id, lockPrices)
	if err != nil {
		return domain.Cart{}, err
	}
	return domain.NewCart(id, items, lang)
}

func (u *Usecase) Cart(ctx context.Context, owner domain.Owner, lang string) (domain.Cart, string, error) {
	var cart domain.Cart
	var token string
	err := u.tx.Do(ctx, func(ctx context.Context) error {
		id, err := u.lock(ctx, owner)
		if err != nil {
			return err
		}
		if id == "" {
			token = rand.Text()
			id, err = u.repo.NewGuest(ctx, digest(token), GuestLifetime)
			if err != nil {
				return err
			}
		}
		cart, err = u.read(ctx, id, lang, false)
		return err
	})
	return cart, token, err
}

func (u *Usecase) Put(ctx context.Context, owner domain.Owner, productID string, qty int64, lang string) (domain.Cart, error) {
	if qty <= 0 {
		return domain.Cart{}, problem.Invalid("Количество должно быть целым и ≥ 1.")
	}
	var cart domain.Cart
	err := u.withCart(ctx, owner, func(ctx context.Context, id string) error {
		if err := u.repo.Put(ctx, id, productID, qty); err != nil {
			return err
		}
		var err error
		cart, err = u.read(ctx, id, lang, false)
		return err
	})
	return cart, err
}

func (u *Usecase) Remove(ctx context.Context, owner domain.Owner, productID, lang string) (domain.Cart, error) {
	var cart domain.Cart
	err := u.withCart(ctx, owner, func(ctx context.Context, id string) error {
		if err := u.repo.Remove(ctx, id, productID); err != nil {
			return err
		}
		var err error
		cart, err = u.read(ctx, id, lang, false)
		return err
	})
	return cart, err
}

func (u *Usecase) MergeGuest(ctx context.Context, userID, guestToken string) error {
	if guestToken == "" {
		return nil
	}
	guestID, err := u.repo.LockGuest(ctx, digest(guestToken))
	if err != nil || guestID == "" {
		return err
	}
	userCartID, err := u.repo.LockUser(ctx, userID)
	if err != nil {
		return err
	}
	if err := u.repo.Merge(ctx, guestID, userCartID); err != nil {
		return err
	}
	_, err = u.read(ctx, userCartID, "ru", false)
	return err
}
