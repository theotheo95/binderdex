package catalog

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/theotheo95/binderdex/internal/db"
	"github.com/theotheo95/binderdex/internal/store"
	"github.com/theotheo95/binderdex/internal/tcgdex"
)

// Runs against a real Postgres: set TEST_DATABASE_URL (CI does this).
func TestSyncSetIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := db.Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}

	// Fake TCGdex: a 3-card set, where card 002 also has a reverse holo
	// and TG01 is a subset card that must sort last.
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/sets/tst1":
			_, _ = io.WriteString(w, `{"id":"tst1","name":"Test Set","releaseDate":"2025-01-01",
				"cardCount":{"official":2,"total":3},"serie":{"name":"Test"},
				"cards":[{"id":"tst1-TG01","localId":"TG01","name":"Gamma"},
				         {"id":"tst1-002","localId":"002","name":"Beta"},
				         {"id":"tst1-001","localId":"001","name":"Alpha"}]}`)
		case strings.HasPrefix(r.URL.Path, "/cards/"):
			id := strings.TrimPrefix(r.URL.Path, "/cards/")
			card := map[string]any{"id": id, "localId": strings.TrimPrefix(id, "tst1-"), "name": id,
				"variants": map[string]bool{"normal": true, "reverse": id == "tst1-002"},
				"pricing": map[string]any{
					"tcgplayer":  map[string]any{"normal": map[string]float64{"marketPrice": 1.25}},
					"cardmarket": map[string]any{"unit": "EUR", "trend": 0.5, "trend-holo": 0.9},
				}}
			_ = json.NewEncoder(w).Encode(card)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	syncer := NewSyncer(pool, tcgdex.NewClient(fake.URL), logger)
	// Syncing twice must be idempotent.
	for range 2 {
		if err := syncer.SyncSet(ctx, "tst1"); err != nil {
			t.Fatal(err)
		}
	}

	rows, err := store.New(pool).ListSetVariants(ctx, store.ListSetVariantsParams{SetID: "tst1"})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range rows {
		got = append(got, r.LocalID+"/"+r.Variant)
	}
	want := "001/normal 002/normal 002/reverse TG01/normal"
	if strings.Join(got, " ") != want {
		t.Errorf("binder order = %v, want %s", got, want)
	}
	// Normal printings have a TCGplayer price in the fake; reverse holos don't.
	if p := rows[0].MarketPriceCents; !p.Valid || p.Int32 != 125 {
		t.Errorf("001/normal price = %+v, want 125 cents", p)
	}
	if p := rows[2].MarketPriceCents; p.Valid {
		t.Errorf("002/reverse price = %+v, want none", p)
	}
	// Cardmarket: normal printings use "trend", reverse holos "trend-holo".
	if p := rows[0].CardmarketPriceCents; !p.Valid || p.Int32 != 50 {
		t.Errorf("001/normal Cardmarket price = %+v, want 50 cents", p)
	}
	if p := rows[2].CardmarketPriceCents; !p.Valid || p.Int32 != 90 {
		t.Errorf("002/reverse Cardmarket price = %+v, want 90 cents", p)
	}
}
