package realtime

import (
	"context"
	"log/slog"
	"net/http"
	"net/url"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Hub struct {
	mu      sync.Mutex
	clients map[chan struct{}]struct{}
	origins []string
}

func New(origins []string) *Hub {
	h := &Hub{clients: make(map[chan struct{}]struct{})}
	for _, origin := range origins {
		if u, err := url.Parse(origin); err == nil {
			h.origins = append(h.origins, u.Host)
		}
	}
	return h
}

func (h *Hub) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	conn, err := websocket.Accept(w, r, &websocket.AcceptOptions{OriginPatterns: h.origins})
	if err != nil {
		return
	}
	defer conn.CloseNow()
	ch := make(chan struct{}, 1)
	h.mu.Lock()
	h.clients[ch] = struct{}{}
	h.mu.Unlock()
	defer func() { h.mu.Lock(); delete(h.clients, ch); h.mu.Unlock() }()
	ctx := conn.CloseRead(r.Context())
	ping := time.NewTicker(25 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ch:
			send, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Write(send, websocket.MessageText, []byte(`{"type":"catalog.changed"}`))
			cancel()
		case <-ping.C:
			send, cancel := context.WithTimeout(ctx, 5*time.Second)
			err = conn.Ping(send)
			cancel()
		}
		if err != nil {
			return
		}
	}
}

func (h *Hub) broadcast() {
	h.mu.Lock()
	defer h.mu.Unlock()
	for ch := range h.clients {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
}

func (h *Hub) Listen(ctx context.Context, pool *pgxpool.Pool) {
	for ctx.Err() == nil {
		if err := h.subscribe(ctx, pool); err != nil && ctx.Err() == nil {
			slog.Warn("catalog subscription interrupted")
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

func (h *Hub) subscribe(ctx context.Context, pool *pgxpool.Pool) error {
	conn, err := pgx.ConnectConfig(ctx, pool.Config().ConnConfig)
	if err != nil {
		return err
	}
	defer conn.Close(context.Background())
	if _, err = conn.Exec(ctx, "LISTEN catalog_changed"); err != nil {
		return err
	}
	h.broadcast()
	for {
		if _, err = conn.WaitForNotification(ctx); err != nil {
			return err
		}
		h.broadcast()
	}
}
