package container

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/Penlk/firewood/backend/internal/config"
	"github.com/Penlk/firewood/backend/internal/gateway/mail"
	"github.com/Penlk/firewood/backend/internal/gateway/oauth"
	"github.com/Penlk/firewood/backend/internal/gateway/storage"
	authhttp "github.com/Penlk/firewood/backend/internal/http/auth"
	cataloghttp "github.com/Penlk/firewood/backend/internal/http/catalog"
	checkouthttp "github.com/Penlk/firewood/backend/internal/http/checkout"
	"github.com/Penlk/firewood/backend/internal/http/media"
	"github.com/Penlk/firewood/backend/internal/http/middleware"
	"github.com/Penlk/firewood/backend/internal/http/realtime"
	"github.com/Penlk/firewood/backend/internal/infra/postgres"
	authrepo "github.com/Penlk/firewood/backend/internal/repository/auth"
	catalogrepo "github.com/Penlk/firewood/backend/internal/repository/catalog"
	checkoutrepo "github.com/Penlk/firewood/backend/internal/repository/checkout"
	"github.com/Penlk/firewood/backend/internal/repository/outbox"
	"github.com/Penlk/firewood/backend/internal/usecase/auth"
	"github.com/Penlk/firewood/backend/internal/usecase/catalog"
	"github.com/Penlk/firewood/backend/internal/usecase/checkout"
	worker "github.com/Penlk/firewood/backend/internal/worker/outbox"
)

type Container struct {
	Pool  *pgxpool.Pool
	Files *storage.Storage
	Queue *outbox.Repository
	cfg   *config.Config
}

func New(ctx context.Context, cfg *config.Config) (*Container, error) {
	opts, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, errors.New("invalid DATABASE_URL")
	}
	opts.ConnConfig.ConnectTimeout = 5 * time.Second
	pool, err := pgxpool.NewWithConfig(ctx, opts)
	if err != nil {
		return nil, errors.New("cannot create database pool")
	}
	if err = pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, errors.New("cannot connect to PostgreSQL")
	}
	files, err := storage.New(cfg)
	if err != nil {
		pool.Close()
		return nil, err
	}
	return &Container{Pool: pool, Files: files, Queue: outbox.New(pool), cfg: cfg}, nil
}

func (c *Container) Worker() *worker.Worker {
	return worker.New(c.Queue, mail.New(c.cfg.SMTPAddr, c.cfg.MailFrom), c.Files)
}

func (c *Container) Prepare(ctx context.Context) error {
	if err := postgres.Migrate(ctx, c.Pool, os.DirFS("migrations")); err != nil {
		return err
	}
	rows, err := c.Pool.Query(ctx, "SELECT storage_key FROM images WHERE storage_key LIKE 'seed/%'")
	if err != nil {
		return err
	}
	keys, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return err
	}
	if err = c.Files.Prepare(ctx, c.cfg.SeedDir, keys); err != nil {
		return fmt.Errorf("prepare storage: %w", err)
	}
	return nil
}

func (c *Container) Handler(ctx context.Context) (http.Handler, error) {
	tx := postgres.NewManager(c.Pool)
	orders := checkout.New(checkoutrepo.New(c.Pool), tx, c.Queue)
	providers := oauth.New(c.cfg.YandexClientID, c.cfg.VKClientID)
	accounts := auth.New(authrepo.New(c.Pool), tx, orders, providers, c.cfg.AllowedOrigins)
	if err := accounts.EnsureAdmin(ctx, c.cfg.AdminEmail, c.cfg.AdminPassword); err != nil {
		return nil, err
	}
	inventory := catalogrepo.New(c.Pool)
	products := catalog.New(inventory, tx, c.Files, c.Queue)
	mux := http.NewServeMux()
	authhttp.New(accounts, c.cfg.SecureCookies).Register(mux)
	checkouthttp.New(orders, c.cfg.SecureCookies).Register(mux)
	cataloghttp.New(products).Register(mux)
	mux.HandleFunc("GET /api/v1/media/{id}", media.Handler(inventory, c.Files))
	hub := realtime.New(c.cfg.AllowedOrigins)
	mux.Handle("GET /api/v1/ws/catalog", hub)
	go hub.Listen(ctx, c.Pool)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) })
	mux.HandleFunc("GET /ready", func(w http.ResponseWriter, r *http.Request) {
		ping, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		if c.Pool.Ping(ping) != nil {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	return middleware.Access(mux, accounts, c.cfg.AllowedOrigins), nil
}
