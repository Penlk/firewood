package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/Penlk/firewood/backend/internal/config"
	"github.com/Penlk/firewood/backend/internal/container"
)

func main() {
	if err := run(); err != nil {
		slog.Error("api stopped", "error", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg, err := config.NewConfig()
	if err != nil {
		return err
	}
	app, err := container.New(ctx, cfg)
	if err != nil {
		return err
	}
	defer app.Pool.Close()
	startup, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()
	if err = app.Prepare(startup); err != nil {
		return err
	}
	handler, err := app.Handler(ctx)
	if err != nil {
		return err
	}
	server := &http.Server{
		Addr: cfg.Addr, Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 30 * time.Second,
		WriteTimeout: 35 * time.Second, IdleTimeout: 90 * time.Second,
	}
	done := make(chan error, 1)
	go func() { done <- server.ListenAndServe() }()
	slog.Info("api listening", "addr", cfg.Addr)
	select {
	case err = <-done:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
