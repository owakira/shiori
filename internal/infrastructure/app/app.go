package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/owakira/shiori/internal/infrastructure/config"
	"github.com/owakira/shiori/pkg/graceful"
)

const shutdownTimeout = 5 * time.Second

type App struct {
	logger *slog.Logger
	cfg    config.Config
	closer *graceful.Closer
}

func New(logger *slog.Logger, cfg config.Config, closer *graceful.Closer) *App {
	return &App{logger: logger, cfg: cfg, closer: closer}
}

func (a *App) Run(ctx context.Context) error {
	const op = "internal.infrastructure.app.Run"
	logger := a.logger.With(slog.String("op", op))

	logger.Info("starting server")

	r := chi.NewRouter()

	r.Get("/api/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	})

	addr := fmt.Sprintf("%s:%d", a.cfg.Server.Host, a.cfg.Server.Port)
	server := &http.Server{
		Addr:    addr,
		Handler: r,
	}

	go func() {
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server shutdown", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()

	a.closer.Add(server.Shutdown)

	<-ctx.Done()

	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	if err := a.closer.Close(shutdownCtx); err != nil {
		return fmt.Errorf("closer: %v", err)
	}

	return nil
}
