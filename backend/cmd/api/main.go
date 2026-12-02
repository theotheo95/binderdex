// Command api runs the BinderDex HTTP API.
//
//	api                 start the server
//	api sync <set>...   import sets from TCGdex (e.g. `api sync sv08 sv07`)
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/theotheo95/binderdex/internal/catalog"
	"github.com/theotheo95/binderdex/internal/db"
	"github.com/theotheo95/binderdex/internal/httpapi"
	"github.com/theotheo95/binderdex/internal/store"
	"github.com/theotheo95/binderdex/internal/tcgdex"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(logger, os.Args[1:]); err != nil {
		logger.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func run(logger *slog.Logger, args []string) error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dsn := env("DATABASE_URL", "postgres://binderdex:binderdex@localhost:5432/binderdex?sslmode=disable")
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return fmt.Errorf("connect to database: %w", err)
	}
	defer pool.Close()

	if err := db.Migrate(ctx, pool); err != nil {
		return err
	}

	if len(args) > 0 && args[0] == "sync" {
		syncer := catalog.NewSyncer(pool, tcgdex.NewClient(os.Getenv("TCGDEX_URL")), logger)
		for _, setID := range args[1:] {
			if err := syncer.SyncSet(ctx, setID); err != nil {
				return fmt.Errorf("sync %s: %w", setID, err)
			}
		}
		return nil
	}

	api := httpapi.New(store.New(pool), pool.Ping, logger)
	origins := strings.Split(env("CORS_ORIGINS", "http://localhost:5173"), ",")
	srv := &http.Server{
		Addr:              ":" + env("PORT", "8080"),
		Handler:           api.Routes(origins),
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		logger.Info("listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
		close(errCh)
	}()

	select {
	case err := <-errCh:
		return err
	case <-ctx.Done():
	}
	logger.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdownCtx)
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
