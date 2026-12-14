package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/Penlk/firewood/backend/internal/config"
	"github.com/Penlk/firewood/backend/internal/container"
)

func main() {
	if err := run(); err != nil {
		slog.Error("worker stopped", "error", err)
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
	slog.Info("outbox worker started")
	app.Worker().Run(ctx)
	return nil
}
