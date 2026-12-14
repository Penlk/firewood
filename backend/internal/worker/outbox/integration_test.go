package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/Penlk/firewood/backend/internal/domain/event"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/testdb"
)

type testSender struct {
	failing   bool
	delivered int
}

func (s *testSender) Send(ctx context.Context, payload json.RawMessage) error {
	if s.failing {
		return errors.New("SMTP offline")
	}
	s.delivered++
	return nil
}

func TestDeliveryRetry(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	queue := outbox.New(pool)
	mail := &testSender{failing: true}
	worker := New(queue, mail, nil)
	enqueue := func(ctx context.Context) error {
		return queue.Enqueue(ctx, event.ReceiptCreated, map[string]string{"id": "test"})
	}
	if err := enqueue(ctx); err == nil {
		t.Fatal("outbox insert must require a transaction")
	}
	if err := postgres.NewManager(pool).Do(ctx, enqueue); err != nil {
		t.Fatal(err)
	}
	step := func(expected bool) {
		t.Helper()
		if processed, err := worker.Step(ctx); err != nil || processed != expected {
			t.Fatalf("processed = %v, want %v, err = %v", processed, expected, err)
		}
	}
	step(true)
	var retry bool
	err := pool.QueryRow(ctx, `SELECT attempts=1 AND sent_at IS NULL AND failed_at IS NULL
		AND lease_id IS NULL AND last_error IS NOT NULL AND available_at > now() FROM outbox`).Scan(&retry)
	if err != nil || !retry {
		t.Fatalf("expected delayed retry: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE outbox SET attempts=11, available_at=now()"); err != nil {
		t.Fatal(err)
	}
	step(true)
	step(false)
	tag, err := pool.Exec(ctx, `UPDATE outbox SET available_at=now(), attempts=0, failed_at=NULL
		WHERE attempts=12 AND failed_at IS NOT NULL AND sent_at IS NULL`)
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("expected a failed event available for replay: %v", err)
	}
	mail.failing = false
	step(true)
	step(false)
	if mail.delivered != 1 {
		t.Fatalf("delivered %d times", mail.delivered)
	}
}

func TestWorkerLeaseRecovery(t *testing.T) {
	ctx := t.Context()
	pool := testdb.New(t)
	queue := outbox.New(pool)
	if err := postgres.NewManager(pool).Do(ctx, func(ctx context.Context) error {
		return queue.Enqueue(ctx, event.CatalogChanged, struct{}{})
	}); err != nil {
		t.Fatal(err)
	}
	first, err := queue.Claim(ctx)
	if err != nil || first == nil {
		t.Fatalf("failed to claim event: %v", err)
	}
	if other, err := queue.Claim(ctx); err != nil || other != nil {
		t.Fatalf("another worker must skip an active lease: %v", err)
	}
	if _, err := pool.Exec(ctx, "UPDATE outbox SET available_at=now()"); err != nil {
		t.Fatal(err)
	}
	recovered, err := queue.Claim(ctx)
	if err != nil || recovered == nil || recovered.ID != first.ID || recovered.LeaseID == first.LeaseID {
		t.Fatalf("expected to recover the event with a new lease: %v", err)
	}
	if err := queue.Complete(ctx, first); err == nil {
		t.Fatal("stale worker completed a reclaimed event")
	}
	if err := queue.Complete(ctx, recovered); err != nil {
		t.Fatal(err)
	}
}
