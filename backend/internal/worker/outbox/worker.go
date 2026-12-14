package outbox

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	"github.com/Penlk/firewood/backend/internal/domain/event"
)

type queue interface {
	Claim(context.Context) (*event.Event, error)
	Complete(context.Context, *event.Event) error
	Fail(context.Context, *event.Event, time.Duration, string) error
}

type mailer interface {
	Send(context.Context, json.RawMessage) error
}

type storage interface {
	Delete(context.Context, string) error
}

type Worker struct {
	queue queue
	mail  mailer
	files storage
}

func New(q queue, mail mailer, files storage) *Worker {
	return &Worker{queue: q, mail: mail, files: files}
}

func (w *Worker) Run(ctx context.Context) {
	for ctx.Err() == nil {
		processed, err := w.Step(ctx)
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			slog.Error("outbox database operation failed", "error", err)
		}
		if processed && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(300 * time.Millisecond):
		}
	}
}

func (w *Worker) Step(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	e, err := w.queue.Claim(ctx)
	if err != nil || e == nil {
		return false, err
	}

	sendCtx, stop := context.WithTimeout(ctx, 12*time.Second)
	defer stop()
	if err = w.deliver(sendCtx, e); err != nil {
		retry := time.Second << min(e.Attempts-1, 8)
		slog.Warn("outbox delivery failed", "event", e.ID, "kind", e.Kind, "attempt", e.Attempts, "reason", err)
		return true, w.queue.Fail(ctx, e, retry, err.Error())
	}
	return true, w.queue.Complete(ctx, e)
}

func (w *Worker) deliver(ctx context.Context, e *event.Event) error {
	switch e.Kind {
	case event.ReceiptCreated:
		if err := w.mail.Send(ctx, e.Payload); err != nil {
			return errors.New("receipt delivery failed")
		}
	case event.ImageDelete:
		var data struct {
			Key string `json:"key"`
		}
		if json.Unmarshal(e.Payload, &data) != nil || data.Key == "" {
			return errors.New("invalid object key")
		}
		if err := w.files.Delete(ctx, data.Key); err != nil {
			return errors.New("object deletion failed")
		}
	case event.CatalogChanged:
		return nil
	default:
		return errors.New("unknown event type")
	}
	return nil
}
