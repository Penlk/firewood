package checkout_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	domain "github.com/Penlk/firewood/backend/internal/domain/checkout"
	"github.com/Penlk/firewood/backend/internal/domain/problem"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	repo "github.com/Penlk/firewood/backend/internal/repository/checkout"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/testdb"
	"github.com/Penlk/firewood/backend/internal/usecase/checkout"
)

func wantCode(t *testing.T, err error, code string) {
	t.Helper()
	var p *problem.Problem
	if !errors.As(err, &p) || p.Code != code {
		t.Fatalf("expected %s, got %v", code, err)
	}
}

const productID = "00000000-0000-4000-8000-000000000201"
const pickupID = "00000000-0000-4000-8000-000000000301"

func TestAtomicCheckoutAndConcurrentRetry(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	service := checkout.New(repo.New(pool), postgres.NewManager(pool), outbox.New(pool))
	_, token, err := service.Cart(ctx, domain.Owner{}, "ru")
	if err != nil || token == "" {
		t.Fatalf("guest: %v", err)
	}
	guest := domain.Owner{GuestToken: token}
	cart, err := service.Put(ctx, guest, productID, 2, "ru")
	if err != nil || cart.TotalPrice != 840000 {
		t.Fatalf("cart: %v, %v", cart, err)
	}
	key := uuid.NewString()
	order := domain.Order{
		Customer:     domain.Contact{Name: "Test", Email: "buyer@example.com"},
		DeliveryType: "pickup", PickupID: pickupID, ExpectedTotal: cart.TotalPrice,
	}
	const disableOutbox = "ALTER TABLE outbox ADD CONSTRAINT stop_sending CHECK (kind <> 'receipt.created')"
	if _, err = pool.Exec(ctx, disableOutbox); err != nil {
		t.Fatal(err)
	}
	if _, err = service.Create(ctx, guest, order, key, "ru"); err == nil {
		t.Fatal("expected outbox insert failure")
	}
	var count int
	if err = pool.QueryRow(ctx, "SELECT count(*) FROM receipts").Scan(&count); err != nil || count != 0 {
		t.Fatalf("receipt survived rollback: %d, %v", count, err)
	}
	if _, err = pool.Exec(ctx, "ALTER TABLE outbox DROP CONSTRAINT stop_sending"); err != nil {
		t.Fatal(err)
	}
	type result struct {
		receipt domain.Receipt
		err     error
	}
	results := make(chan result, 8)
	for range cap(results) {
		go func() {
			receipt, err := service.Create(ctx, guest, order, key, "ru")
			results <- result{receipt, err}
		}()
	}
	var id string
	for range cap(results) {
		got := <-results
		if got.err != nil || got.receipt.ID == "" || (id != "" && got.receipt.ID != id) {
			t.Fatalf("unexpected receipt %q, err=%v", got.receipt.ID, got.err)
		}
		id = got.receipt.ID
	}
	const countEvents = "SELECT count(*) FROM outbox WHERE kind='receipt.created'"
	if err = pool.QueryRow(ctx, countEvents).Scan(&count); err != nil || count != 1 {
		t.Fatalf("events: %d, %v", count, err)
	}
	empty, _, err := service.Cart(ctx, guest, "ru")
	if err != nil || len(empty.Items) > 0 {
		t.Fatalf("cart after checkout: %v, %v", empty, err)
	}
	if _, err = pool.Exec(ctx, "DELETE FROM pickup_locations; DELETE FROM products"); err != nil {
		t.Fatal(err)
	}
	saved, err := service.Create(ctx, guest, order, key, "en")
	if err != nil || saved.ID != id || saved.Delivery.PickupLocation == nil || len(saved.Items) != 1 ||
		saved.Delivery.PickupLocation.Title != "Firewood warehouse" || saved.Items[0].Title != "Birch firewood, 1 m³" {
		t.Fatalf("invalid snapshot: %v", err)
	}
	order.Customer.Name = "Other"
	_, err = service.Create(ctx, guest, order, key, "ru")
	wantCode(t, err, "idempotency_conflict")
	_, other, err := service.Cart(ctx, domain.Owner{}, "ru")
	if err != nil {
		t.Fatal(err)
	}
	_, err = service.Receipt(ctx, domain.Owner{GuestToken: other}, id, "ru")
	wantCode(t, err, "not_found")
}

func TestMergeOnceAndKeepLastKnownPrice(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	tx := postgres.NewManager(pool)
	service := checkout.New(repo.New(pool), tx, outbox.New(pool))
	var user domain.Owner
	const insertUser = "INSERT INTO users (email,password_hash) VALUES ('buyer@example.com','test') RETURNING id"
	err := pool.QueryRow(ctx, insertUser).Scan(&user.UserID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Put(ctx, user, productID, 1, "ru"); err != nil {
		t.Fatal(err)
	}
	_, token, err := service.Cart(ctx, domain.Owner{}, "ru")
	if err != nil {
		t.Fatal(err)
	}
	guest := domain.Owner{GuestToken: token}
	if _, err = service.Put(ctx, guest, productID, 3, "ru"); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		err = tx.Do(ctx, func(ctx context.Context) error { return service.MergeGuest(ctx, user.UserID, token) })
		if err != nil {
			t.Fatal(err)
		}
	}
	_, err = service.Put(ctx, guest, productID, 1, "ru")
	wantCode(t, err, "guest_session_required")
	if _, err = pool.Exec(ctx, `UPDATE products SET price=250,title_en='Logs'; DELETE FROM products`); err != nil {
		t.Fatal(err)
	}
	cart, _, err := service.Cart(ctx, user, "en")
	if err != nil || len(cart.Items) != 1 || cart.Items[0].IsAvailable ||
		cart.Items[0].Title != "Logs" || cart.TotalPrice != 1000 {
		t.Fatalf("invalid merged cart: %v, %v", cart, err)
	}
	wantCode(t, cart.Check(cart.TotalPrice), "product_unavailable")
	if _, err = service.Remove(ctx, user, productID, "ru"); err != nil {
		t.Fatal(err)
	}
}
