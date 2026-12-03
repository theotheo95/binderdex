// Command api runs the BinderDex HTTP API.
//
//	api                 start the server
//	api sync <set>...   import sets from TCGdex (e.g. `api sync sv08 sv07`)
//	api sync --series <id>   import every set in a series (e.g. `api sync --series sv`)
//	api sync --prize-packs   import the Play! Pokémon Prize Pack series as sets
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/theotheo95/binderdex/internal/auth"
	"github.com/theotheo95/binderdex/internal/catalog"
	"github.com/theotheo95/binderdex/internal/db"
	"github.com/theotheo95/binderdex/internal/httpapi"
	"github.com/theotheo95/binderdex/internal/mail"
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
		return runSync(ctx, catalog.NewSyncer(pool, tcgdex.NewClient(os.Getenv("TCGDEX_URL")), logger), args[1:])
	}

	secret := tokenSecret(logger)
	tokens, err := auth.NewTokens(secret, 7*24*time.Hour)
	if err != nil {
		return err
	}
	api := httpapi.New(httpapi.Deps{
		Store:  store.New(pool),
		Tokens: tokens,
		Codes:  auth.NewCodes(secret),
		Mail:   mailer(logger),
		Ping:   pool.Ping,
		Logger: logger,
	})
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

// runSync imports sets: `sync sv08 sv07`, a whole series with
// `sync --series sv`, or the prize packs with `sync --prize-packs`.
func runSync(ctx context.Context, syncer *catalog.Syncer, args []string) error {
	if len(args) == 0 {
		return errors.New("usage: api sync <set-id>... | api sync --series <series-id> | api sync --prize-packs")
	}
	if args[0] == "--prize-packs" {
		return syncer.SyncPrizePacks(ctx)
	}
	if args[0] == "--series" {
		if len(args) != 2 {
			return errors.New("usage: api sync --series <series-id>")
		}
		return syncer.SyncSeries(ctx, args[1])
	}
	for _, setID := range args {
		if err := syncer.SyncSet(ctx, setID); err != nil {
			return fmt.Errorf("sync %s: %w", setID, err)
		}
	}
	return nil
}

// mailer sends through SMTP_HOST when set; otherwise emails (sign-in codes
// included) go to the log, which is only fit for local development.
func mailer(logger *slog.Logger) mail.Sender {
	host := os.Getenv("SMTP_HOST")
	if host == "" {
		logger.Warn("SMTP_HOST not set; sign-in codes will be written to the log instead of emailed")
		return mail.Log{Logger: logger}
	}
	return mail.SMTP{
		Addr:     net.JoinHostPort(host, env("SMTP_PORT", "587")),
		Username: os.Getenv("SMTP_USERNAME"),
		Password: os.Getenv("SMTP_PASSWORD"),
		From:     env("MAIL_FROM", "BinderDex <no-reply@binderdex.local>"),
	}
}

// tokenSecret reads JWT_SECRET (it also keys sign-in codes). Without one,
// it makes a random secret so local runs work, at the cost of signing
// everyone out on restart.
func tokenSecret(logger *slog.Logger) []byte {
	if s := os.Getenv("JWT_SECRET"); s != "" {
		return []byte(s)
	}
	logger.Warn("JWT_SECRET not set; using a random secret, sessions end when the server restarts")
	secret := make([]byte, 32)
	_, _ = rand.Read(secret)
	return secret
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
