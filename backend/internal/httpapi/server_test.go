package httpapi

import (
	"bytes"
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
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
	codes      map[string]*fakeCode  // by email
	collection map[string]store.UpsertCollectionItemRow
}

type fakeCode struct {
	hash             []byte
	attempts         int16
	expires, created time.Time
}

func newFakeStore(n int) *fakeStore {
	f := &fakeStore{users: map[string]store.User{}, codes: map[string]*fakeCode{}, collection: map[string]store.UpsertCollectionItemRow{}}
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
func (f *fakeStore) UpsertUser(_ context.Context, email string) (store.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if u, ok := f.users[email]; ok {
		return u, nil
	}
	var id pgtype.UUID
	_ = id.Scan(fmt.Sprintf("00000000-0000-0000-0000-%012d", len(f.users)+1))
	f.users[email] = store.User{ID: id, Email: email}
	return f.users[email], nil
}
func (f *fakeStore) GetUserByID(_ context.Context, id pgtype.UUID) (store.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, u := range f.users {
		if u.ID == id {
			return u, nil
		}
	}
	return store.User{}, pgx.ErrNoRows
}
func (f *fakeStore) SaveLoginCode(_ context.Context, arg store.SaveLoginCodeParams) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if c, ok := f.codes[arg.Email]; ok && time.Since(c.created) < time.Minute {
		return "", pgx.ErrNoRows
	}
	f.codes[arg.Email] = &fakeCode{hash: arg.CodeHash, expires: arg.ExpiresAt.Time, created: time.Now()}
	return arg.Email, nil
}
func (f *fakeStore) UseLoginCodeAttempt(_ context.Context, arg store.UseLoginCodeAttemptParams) ([]byte, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	c, ok := f.codes[arg.Email]
	if !ok || time.Now().After(c.expires) || c.attempts >= arg.MaxAttempts {
		return nil, pgx.ErrNoRows
	}
	c.attempts++
	return c.hash, nil
}
func (f *fakeStore) DeleteLoginCode(_ context.Context, email string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.codes, email)
	return nil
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

var testSecret = []byte(strings.Repeat("k", 32))
var testTokens, _ = auth.NewTokens(testSecret, time.Hour)

// fakeMail keeps the last code emailed to each address.
type fakeMail struct {
	mu    sync.Mutex
	codes map[string]string
	fail  bool
}

var codeInSubject = regexp.MustCompile(`\d{6}$`)

func (m *fakeMail) Send(_ context.Context, to, subject, _ string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.fail {
		return errors.New("smtp: connection refused")
	}
	m.codes[to] = codeInSubject.FindString(subject)
	return nil
}

func (m *fakeMail) code(to string) string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.codes[to]
}

type testEnv struct {
	h    http.Handler
	mail *fakeMail
}

func newTestEnv(q Querier) testEnv {
	m := &fakeMail{codes: map[string]string{}}
	s := New(Deps{
		Store:  q,
		Tokens: testTokens,
		Codes:  auth.NewCodes(testSecret),
		Mail:   m,
		Ping:   func(context.Context) error { return nil },
		Logger: slog.New(slog.NewTextHandler(io.Discard, nil)),
	})
	// Same 10-request budget, but refilling over an hour instead of a
	// minute, so slow runs (-race) can't refill it mid-test.
	s.authLimiter = newIPRateLimiter(10, time.Hour)
	return testEnv{h: s.Routes([]string{"*"}), mail: m}
}

func newTestServer(q Querier) http.Handler { return newTestEnv(q).h }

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

// signIn runs the emailed-code flow and returns a session token.
func signIn(t *testing.T, env testEnv, email string) string {
	t.Helper()
	if rec := do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{email}, nil); rec.Code != http.StatusNoContent {
		t.Fatalf("request code: status %d, body %s", rec.Code, rec.Body)
	}
	normalized := strings.ToLower(email)
	var s sessionResponse
	rec := do(t, env.h, "POST", "/api/v1/auth/verify", "", codeVerification{email, env.mail.code(normalized)}, &s)
	if rec.Code != http.StatusOK {
		t.Fatalf("verify: status %d, body %s", rec.Code, rec.Body)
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
	env := newTestEnv(newFakeStore(3))
	h := env.h
	token := signIn(t, env, "Ash@Example.com")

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
	other := signIn(t, env, "misty@example.com")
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
	env := newTestEnv(newFakeStore(1))
	h := env.h
	token := signIn(t, env, "brock@example.com")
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
	env := newTestEnv(newFakeStore(1))
	h := env.h
	token := signIn(t, env, "erika@example.com")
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

func TestSignInWithCode(t *testing.T) {
	f := newFakeStore(1)
	env := newTestEnv(f)
	token := signIn(t, env, "Gary@Example.com")

	var me userResponse
	if rec := do(t, env.h, "GET", "/api/v1/me", token, nil, &me); rec.Code != http.StatusOK || me.Email != "gary@example.com" {
		t.Fatalf("me: status %d, email %q", rec.Code, me.Email)
	}
	// The code is single-use.
	rec := do(t, env.h, "POST", "/api/v1/auth/verify", "", codeVerification{"gary@example.com", env.mail.code("gary@example.com")}, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("reused code: status = %d, want 401", rec.Code)
	}
	// Signing in again (after the cooldown) finds the same account.
	f.codes = map[string]*fakeCode{}
	again := signIn(t, env, "gary@example.com")
	var me2 userResponse
	do(t, env.h, "GET", "/api/v1/me", again, nil, &me2)
	if me2.ID != me.ID {
		t.Errorf("second sign-in made a new account: %s vs %s", me2.ID, me.ID)
	}
}

func TestRequestCodeErrors(t *testing.T) {
	env := newTestEnv(newFakeStore(1))
	for _, email := range []string{"not-an-email", "Gary <g@example.com>"} {
		if rec := do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{email}, nil); rec.Code != http.StatusBadRequest {
			t.Errorf("%q: status = %d, want 400", email, rec.Code)
		}
	}
	do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{"ash@example.com"}, nil)
	if rec := do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{"ash@example.com"}, nil); rec.Code != http.StatusTooManyRequests {
		t.Errorf("second request within a minute: status = %d, want 429", rec.Code)
	}

	env.mail.fail = true
	if rec := do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{"misty@example.com"}, nil); rec.Code != http.StatusServiceUnavailable {
		t.Errorf("mail down: status = %d, want 503", rec.Code)
	}
	env.mail.fail = false
	// A failed send doesn't leave the address in its cooldown.
	if rec := do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{"misty@example.com"}, nil); rec.Code != http.StatusNoContent {
		t.Errorf("retry after mail failure: status = %d, want 204", rec.Code)
	}
}

func TestVerifyCodeErrors(t *testing.T) {
	env := newTestEnv(newFakeStore(1))
	verify := func(email, code string) int {
		return do(t, env.h, "POST", "/api/v1/auth/verify", "", codeVerification{email, code}, nil).Code
	}
	if got := verify("brock@example.com", "123456"); got != http.StatusUnauthorized {
		t.Errorf("no code sent: status = %d, want 401", got)
	}
	if got := verify("brock@example.com", "12ab56"); got != http.StatusBadRequest {
		t.Errorf("malformed code: status = %d, want 400", got)
	}

	do(t, env.h, "POST", "/api/v1/auth/code", "", codeRequest{"brock@example.com"}, nil)
	right := env.mail.code("brock@example.com")
	wrong := fmt.Sprintf("%06d", (mustAtoi(t, right)+1)%1_000_000)
	if got := verify("misty@example.com", right); got != http.StatusUnauthorized {
		t.Errorf("code used for another email: status = %d, want 401", got)
	}
	for i := range maxCodeAttempts {
		if got := verify("brock@example.com", wrong); got != http.StatusUnauthorized {
			t.Fatalf("wrong guess %d: status = %d, want 401", i+1, got)
		}
	}
	// Out of guesses: even the right code no longer works.
	rec := do(t, env.h, "POST", "/api/v1/auth/verify", "", codeVerification{"brock@example.com", right}, nil)
	if rec.Code != http.StatusUnauthorized || !strings.Contains(rec.Body.String(), "Ask for a new one") {
		t.Errorf("right code after %d wrong guesses: status %d, body %s", maxCodeAttempts, rec.Code, rec.Body)
	}
}

func mustAtoi(t *testing.T, s string) int {
	t.Helper()
	n, err := strconv.Atoi(s)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAuthRateLimit(t *testing.T) {
	h := newTestServer(newFakeStore(1))
	var last int
	for range 11 {
		last = do(t, h, "POST", "/api/v1/auth/verify", "", codeVerification{"x@example.com", "123456"}, nil).Code
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("11th attempt: status = %d, want 429", last)
	}
}
