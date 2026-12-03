package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/auth"
	"github.com/theotheo95/binderdex/internal/binder"
	"github.com/theotheo95/binderdex/internal/store"
)

// fakeStore is an in-memory Querier with one set of printings.
type fakeStore struct {
	mu         sync.Mutex
	variants   []store.ListSetVariantsRow
	users      map[string]store.User // by email
	collection map[string]store.UpsertCollectionItemRow
}

func newFakeStore(n int) *fakeStore {
	f := &fakeStore{users: map[string]store.User{}, collection: map[string]store.UpsertCollectionItemRow{}}
	for i := range n {
		f.variants = append(f.variants, store.ListSetVariantsRow{
			VariantID:        int64(i + 1),
			CardID:           fmt.Sprintf("sv08-%03d", i+1),
			LocalID:          fmt.Sprintf("%03d", i+1),
			Name:             fmt.Sprintf("Card %d", i+1),
			Variant:          "normal",
			MarketPriceCents: pgtype.Int4{Int32: 100 * int32(i+1), Valid: true},
			// Cardmarket (EUR) has prices for every card except the first.
			CardmarketPriceCents: pgtype.Int4{Int32: 90 * int32(i+1), Valid: i > 0},
		})
	}
	return f
}

func collectionKey(u pgtype.UUID, v int64) string { return fmt.Sprintf("%s/%d", u.String(), v) }

func (f *fakeStore) ListSets(context.Context, pgtype.UUID) ([]store.ListSetsRow, error) {
	return []store.ListSetsRow{{ID: "sv08", Name: "Surging Sparks"}}, nil
}
func (f *fakeStore) GetSet(_ context.Context, id string) (store.Set, error) {
	if id != "sv08" {
		return store.Set{}, pgx.ErrNoRows
	}
	return store.Set{ID: "sv08"}, nil
}
func (f *fakeStore) ListSetVariants(_ context.Context, arg store.ListSetVariantsParams) ([]store.ListSetVariantsRow, error) {
	if arg.SetID != "sv08" {
		return nil, nil
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	rows := make([]store.ListSetVariantsRow, len(f.variants))
	for i, v := range f.variants {
		if arg.UserID.Valid {
			if c, ok := f.collection[collectionKey(arg.UserID, v.VariantID)]; ok {
				v.Quantity, v.Wishlist = c.Quantity, c.Wishlist
			}
		}
		rows[i] = v
	}
	return rows, nil
}
func (f *fakeStore) CreateUser(_ context.Context, arg store.CreateUserParams) (store.CreateUserRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if _, ok := f.users[arg.Email]; ok {
		return store.CreateUserRow{}, &pgconn.PgError{Code: "23505"}
	}
	var id pgtype.UUID
	_ = id.Scan(fmt.Sprintf("00000000-0000-0000-0000-%012d", len(f.users)+1))
	f.users[arg.Email] = store.User{ID: id, Email: arg.Email, PasswordHash: arg.PasswordHash}
	return store.CreateUserRow{ID: id, Email: arg.Email}, nil
}
func (f *fakeStore) GetUserByEmail(_ context.Context, email string) (store.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.users[email]
	if !ok {
		return store.User{}, pgx.ErrNoRows
	}
	return u, nil
}
func (f *fakeStore) GetUserByID(_ context.Context, id pgtype.UUID) (store.GetUserByIDRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.ID == id {
			return store.GetUserByIDRow{ID: u.ID, Email: u.Email}, nil
		}
	}
	return store.GetUserByIDRow{}, pgx.ErrNoRows
}
func (f *fakeStore) UpsertCollectionItem(_ context.Context, arg store.UpsertCollectionItemParams) (store.UpsertCollectionItemRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	row := store.UpsertCollectionItemRow{VariantID: arg.VariantID, Quantity: arg.Quantity, Wishlist: arg.Wishlist}
	f.collection[collectionKey(arg.UserID, arg.VariantID)] = row
	return row, nil
}
func (f *fakeStore) DeleteCollectionItem(_ context.Context, arg store.DeleteCollectionItemParams) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.collection, collectionKey(arg.UserID, arg.VariantID))
	return nil
}
func (f *fakeStore) VariantExists(_ context.Context, id int64) (bool, error) {
	return id >= 1 && id <= int64(len(f.variants)), nil
}

var testTokens, _ = auth.NewTokens([]byte(strings.Repeat("k", 32)), time.Hour)

func newTestServer(q Querier) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ping := func(context.Context) error { return nil }
	s := New(q, testTokens, ping, logger)
	// Same 10-attempt budget, but refilling over an hour instead of a minute,
	// so slow runs (bcrypt under -race) can't refill it mid-test.
	s.authLimiter = newIPRateLimiter(10, time.Hour)
	return s.Routes([]string{"*"})
}

// do sends a request and decodes a JSON response into out (if non-nil).
func do(t *testing.T, h http.Handler, method, path, token string, body, out any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		_ = json.NewEncoder(&buf).Encode(body)
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "192.0.2.1:1234"
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if out != nil && rec.Code < 300 {
		if err := json.NewDecoder(rec.Body).Decode(out); err != nil {
			t.Fatalf("%s %s: decode: %v", method, path, err)
		}
	}
	return rec
}

func register(t *testing.T, h http.Handler, email string) string {
	t.Helper()
	var s sessionResponse
	rec := do(t, h, "POST", "/api/v1/auth/register", "", credentials{Email: email, Password: "pikachu-123"}, &s)
	if rec.Code != http.StatusCreated {
		t.Fatalf("register: status %d, body %s", rec.Code, rec.Body)
	}
	return s.Token
}

func TestSetLayoutSignedOut(t *testing.T) {
	h := newTestServer(newFakeStore(5))
	var got binder.Layout
	rec := do(t, h, "GET", "/api/v1/sets/sv08/layout?pocket=4", "", nil, &got)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	if got.Total != 5 || len(got.Pages) != 2 || got.Owned != 0 {
		t.Errorf("total=%d pages=%d owned=%d, want 5, 2, 0", got.Total, len(got.Pages), got.Owned)
	}
	if got.MissingValueCents != 1500 { // 1+2+3+4+5 dollars
		t.Errorf("missing value = %d, want 1500", got.MissingValueCents)
	}
}

func TestSetLayoutPriceSources(t *testing.T) {
	h := newTestServer(newFakeStore(3))
	tests := []struct {
		query              string
		currency, source   string
		missing, firstCard int64
	}{
		{"", "USD", "TCGplayer", 600, 100},
		{"?currency=usd", "USD", "TCGplayer", 600, 100},
		{"?currency=EUR", "EUR", "Cardmarket", 450, -1}, // card 1 has no EUR price
	}
	for _, tt := range tests {
		t.Run(tt.currency+tt.query, func(t *testing.T) {
			var got binder.Layout
			if rec := do(t, h, "GET", "/api/v1/sets/sv08/layout"+tt.query, "", nil, &got); rec.Code != http.StatusOK {
				t.Fatalf("status %d", rec.Code)
			}
			if got.Currency != tt.currency || got.PriceSource != tt.source || got.MissingValueCents != tt.missing {
				t.Errorf("got %s/%s missing %d, want %s/%s missing %d",
					got.Currency, got.PriceSource, got.MissingValueCents, tt.currency, tt.source, tt.missing)
			}
			first := got.Pages[0].Slots[0].Item.PriceCents
			if (tt.firstCard < 0) != (first == nil) || (first != nil && int64(*first) != tt.firstCard) {
				t.Errorf("first card price = %v, want %d (-1 = none)", first, tt.firstCard)
			}
		})
	}

	rec := do(t, h, "GET", "/api/v1/sets/sv08/missing.csv?currency=eur", "", nil, nil)
	header, _ := csv.NewReader(rec.Body).Read()
	if got := header[len(header)-1]; got != "Cardmarket price (EUR)" {
		t.Errorf("csv price column = %q, want Cardmarket price (EUR)", got)
	}
}

func TestSetLayoutErrors(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	tests := []struct {
		name, url string
		want      int
	}{
		{"bad pocket size", "/api/v1/sets/sv08/layout?pocket=6", http.StatusBadRequest},
		{"non-numeric pocket", "/api/v1/sets/sv08/layout?pocket=abc", http.StatusBadRequest},
		{"unknown currency", "/api/v1/sets/sv08/layout?currency=gbp", http.StatusBadRequest},
		{"unknown currency csv", "/api/v1/sets/sv08/missing.csv?currency=jpy", http.StatusBadRequest},
		{"unknown set", "/api/v1/sets/nope/layout", http.StatusNotFound},
		{"get unknown set", "/api/v1/sets/nope", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := do(t, h, "GET", tt.url, "", nil, nil); rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}

func TestCollectionFlow(t *testing.T) {
	h := newTestServer(newFakeStore(3))
	token := register(t, h, "Ash@Example.com")

	var me userResponse
	if rec := do(t, h, "GET", "/api/v1/me", token, nil, &me); rec.Code != http.StatusOK || me.Email != "ash@example.com" {
		t.Fatalf("me: status %d, email %q (want lower-cased)", rec.Code, me.Email)
	}

	// Own two copies of card 2 and wishlist card 3.
	if rec := do(t, h, "PUT", "/api/v1/collection/2", token, map[string]any{"quantity": 2, "wishlist": false}, nil); rec.Code != http.StatusOK {
		t.Fatalf("put 2: status %d, body %s", rec.Code, rec.Body)
	}
	do(t, h, "PUT", "/api/v1/collection/3", token, map[string]any{"quantity": 0, "wishlist": true}, nil)

	var layout binder.Layout
	do(t, h, "GET", "/api/v1/sets/sv08/layout", token, nil, &layout)
	if layout.Owned != 1 || layout.Wishlist != 1 || layout.OwnedValueCents != 200 || layout.MissingValueCents != 400 {
		t.Errorf("owned=%d wishlist=%d value=%d missing=%d, want 1, 1, 200, 400",
			layout.Owned, layout.Wishlist, layout.OwnedValueCents, layout.MissingValueCents)
	}

	// Another user sees none of it.
	other := register(t, h, "misty@example.com")
	do(t, h, "GET", "/api/v1/sets/sv08/layout", other, nil, &layout)
	if layout.Owned != 0 || layout.Wishlist != 0 {
		t.Errorf("other user sees owned=%d wishlist=%d, want 0, 0", layout.Owned, layout.Wishlist)
	}

	// Clearing both removes the item.
	do(t, h, "PUT", "/api/v1/collection/2", token, map[string]any{"quantity": 0, "wishlist": false}, nil)
	do(t, h, "GET", "/api/v1/sets/sv08/layout", token, nil, &layout)
	if layout.Owned != 0 {
		t.Errorf("owned = %d after clearing, want 0", layout.Owned)
	}

	// The missing list is a CSV of everything not owned.
	rec := do(t, h, "GET", "/api/v1/sets/sv08/missing.csv", token, nil, nil)
	records, err := csv.NewReader(rec.Body).ReadAll()
	if err != nil || len(records) != 4 { // header + 3 cards
		t.Fatalf("csv: %d records, err %v", len(records), err)
	}
	if records[3][4] != "true" || records[3][5] != "3.00" {
		t.Errorf("csv row 3 = %v, want wishlist true and price 3.00", records[3])
	}
}

func TestCollectionValidation(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	token := register(t, h, "brock@example.com")
	tests := []struct {
		name  string
		token string
		path  string
		body  any
		want  int
	}{
		{"signed out", "", "/api/v1/collection/1", map[string]any{"quantity": 1, "wishlist": false}, http.StatusUnauthorized},
		{"bad token", "nope", "/api/v1/collection/1", map[string]any{"quantity": 1, "wishlist": false}, http.StatusUnauthorized},
		{"unknown variant", token, "/api/v1/collection/99", map[string]any{"quantity": 1, "wishlist": false}, http.StatusNotFound},
		{"bad variant id", token, "/api/v1/collection/abc", map[string]any{"quantity": 1, "wishlist": false}, http.StatusBadRequest},
		{"negative quantity", token, "/api/v1/collection/1", map[string]any{"quantity": -1, "wishlist": false}, http.StatusBadRequest},
		{"missing field", token, "/api/v1/collection/1", map[string]any{"quantity": 1}, http.StatusBadRequest},
		{"unknown field", token, "/api/v1/collection/1", map[string]any{"quantity": 1, "wishlist": false, "admin": true}, http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := do(t, h, "PUT", tt.path, tt.token, tt.body, nil); rec.Code != tt.want {
				t.Errorf("status = %d, want %d (body %s)", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestBadRequestMessages(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	token := register(t, h, "erika@example.com")
	send := func(body string) string {
		req := httptest.NewRequest("PUT", "/api/v1/collection/1", strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		var out map[string]string
		_ = json.NewDecoder(rec.Body).Decode(&out)
		return out["error"]
	}
	tests := map[string]string{
		`{"quantity": 1, "wishlist": false, "admin": true}`: `Unknown field "admin".`,
		`{"quantity": "one", "wishlist": false}`:            `"quantity" has the wrong type.`,
		`{not json`:                                         `The request body isn't valid JSON.`,
		`{"quantity": 1}`:                                   `Send both quantity and wishlist.`,
	}
	for body, want := range tests {
		if got := send(body); got != want {
			t.Errorf("body %s: error = %q, want %q", body, got, want)
		}
	}
}

func TestOptionalAuthRejectsBadToken(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	if rec := do(t, h, "GET", "/api/v1/sets", "expired-or-forged", nil, nil); rec.Code != http.StatusUnauthorized {
		t.Errorf("status = %d, want 401", rec.Code)
	}
}

func TestAuth(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	register(t, h, "gary@example.com")

	tests := []struct {
		name, path string
		body       credentials
		want       int
	}{
		{"duplicate email", "/api/v1/auth/register", credentials{"GARY@example.com", "another-pass"}, http.StatusConflict},
		{"invalid email", "/api/v1/auth/register", credentials{"not-an-email", "long-enough"}, http.StatusBadRequest},
		{"display-name email", "/api/v1/auth/register", credentials{"Gary <g@example.com>", "long-enough"}, http.StatusBadRequest},
		{"short password", "/api/v1/auth/register", credentials{"new@example.com", "short"}, http.StatusBadRequest},
		{"login ok", "/api/v1/auth/login", credentials{"Gary@Example.com", "pikachu-123"}, http.StatusOK},
		{"wrong password", "/api/v1/auth/login", credentials{"gary@example.com", "wrong-pass"}, http.StatusUnauthorized},
		{"unknown email", "/api/v1/auth/login", credentials{"nobody@example.com", "pikachu-123"}, http.StatusUnauthorized},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if rec := do(t, h, "POST", tt.path, "", tt.body, nil); rec.Code != tt.want {
				t.Errorf("status = %d, want %d (body %s)", rec.Code, tt.want, rec.Body)
			}
		})
	}
}

func TestAuthRateLimit(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	var last int
	for range 11 {
		last = do(t, h, "POST", "/api/v1/auth/login", "", credentials{"x@example.com", "whatever-1"}, nil).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("11th attempt: status = %d, want 429", last)
	}
}
