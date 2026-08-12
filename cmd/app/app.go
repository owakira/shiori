package main

import (
	"context"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/owakira/shiori/internal/infrastructure/app"
	"github.com/owakira/shiori/internal/infrastructure/config"
	"github.com/owakira/shiori/pkg/graceful"
	"github.com/owakira/shiori/pkg/logging"
)

func main() {
	cfg, err := config.New()

	if err != nil {
		slog.Error(err.Error())
		os.Exit(1)
	}
	logger := logging.Configure(cfg.Server.Debug)

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	a := app.New(logger, cfg, graceful.NewCloser())
	if err := a.Run(ctx); err != nil {
		logger.Error(err.Error())
		os.Exit(1)
	}
}
