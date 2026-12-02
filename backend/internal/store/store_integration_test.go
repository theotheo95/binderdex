package store_test

import (
	"context"
	"os"
	"testing"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/theotheo95/binderdex/internal/db"
	"github.com/theotheo95/binderdex/internal/store"
)

// Runs against a real Postgres: set TEST_DATABASE_URL (CI does this).
func TestCollectionQueriesIntegration(t *testing.T) {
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
	q := store.New(pool)

	// A set with two printings of one card.
	must(t, q.UpsertSet(ctx, store.UpsertSetParams{ID: "col1", Name: "Collection Test", Series: "Test"}))
	must(t, q.UpsertCard(ctx, store.UpsertCardParams{ID: "col1-001", SetID: "col1", LocalID: "001", Name: "Alpha"}))
	must(t, q.UpsertCardVariant(ctx, store.UpsertCardVariantParams{CardID: "col1-001", Variant: "normal", SortOrder: 1,
		MarketPriceCents: pgtype.Int4{Int32: 50, Valid: true}}))
	must(t, q.UpsertCardVariant(ctx, store.UpsertCardVariantParams{CardID: "col1-001", Variant: "reverse", SortOrder: 3}))

	rows, err := q.ListSetVariants(ctx, store.ListSetVariantsParams{SetID: "col1"})
	if err != nil || len(rows) != 2 {
		t.Fatalf("ListSetVariants: %d rows, err %v", len(rows), err)
	}
	normal, reverse := rows[0].VariantID, rows[1].VariantID

	ash := createUser(t, q, "ash-it@example.com")
	misty := createUser(t, q, "misty-it@example.com")

	if _, err := q.UpsertCollectionItem(ctx, store.UpsertCollectionItemParams{UserID: ash, VariantID: normal, Quantity: 3}); err != nil {
		t.Fatal(err)
	}
	if _, err := q.UpsertCollectionItem(ctx, store.UpsertCollectionItemParams{UserID: ash, VariantID: reverse, Wishlist: true}); err != nil {
		t.Fatal(err)
	}

	// A row that is neither owned nor wished for violates the CHECK constraint.
	if _, err := q.UpsertCollectionItem(ctx, store.UpsertCollectionItemParams{UserID: misty, VariantID: normal}); err == nil {
		t.Error("expected CHECK violation for an empty collection row")
	}

	progress := func(user pgtype.UUID) (owned, total int32) {
		t.Helper()
		sets, err := q.ListSets(ctx, user)
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sets {
			if s.ID == "col1" {
				return s.OwnedVariants, s.TotalVariants
			}
		}
		t.Fatal("set col1 not listed")
		return 0, 0
	}
	// Wishlist-only rows don't count as owned.
	if owned, total := progress(ash); owned != 1 || total != 2 {
		t.Errorf("ash progress = %d/%d, want 1/2", owned, total)
	}
	if owned, _ := progress(misty); owned != 0 {
		t.Errorf("misty owned = %d, want 0", owned)
	}
	if owned, total := progress(pgtype.UUID{}); owned != 0 || total != 2 {
		t.Errorf("signed-out progress = %d/%d, want 0/2", owned, total)
	}

	rows, _ = q.ListSetVariants(ctx, store.ListSetVariantsParams{UserID: ash, SetID: "col1"})
	if rows[0].Quantity != 3 || !rows[1].Wishlist || rows[1].Quantity != 0 {
		t.Errorf("ash rows = %+v", rows)
	}

	must(t, q.DeleteCollectionItem(ctx, store.DeleteCollectionItemParams{UserID: ash, VariantID: normal}))
	if owned, _ := progress(ash); owned != 0 {
		t.Errorf("owned after delete = %d, want 0", owned)
	}
}

func createUser(t *testing.T, q *store.Queries, email string) pgtype.UUID {
	t.Helper()
	ctx := context.Background()
	if u, err := q.GetUserByEmail(ctx, email); err == nil {
		return u.ID // left over from an earlier run against the same database
	}
	u, err := q.CreateUser(ctx, store.CreateUserParams{Email: email, PasswordHash: "x"})
	if err != nil {
		t.Fatal(err)
	}
	return u.ID
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
