package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/jackc/pgx/v5"

	"github.com/theotheo95/binderdex/internal/binder"
	"github.com/theotheo95/binderdex/internal/store"
)

type fakeQuerier struct {
	variants []store.ListSetVariantsRow
}

func (f fakeQuerier) ListSets(context.Context) ([]store.Set, error) { return nil, nil }
func (f fakeQuerier) GetSet(context.Context, string) (store.Set, error) {
	return store.Set{}, pgx.ErrNoRows
}
func (f fakeQuerier) ListSetVariants(context.Context, string) ([]store.ListSetVariantsRow, error) {
	return f.variants, nil
}

func newTestServer(q Querier) http.Handler {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ping := func(context.Context) error { return nil }
	return New(q, ping, logger).Routes([]string{"*"})
}

func TestSetLayout(t *testing.T) {
	rows := make([]store.ListSetVariantsRow, 5)
	for i := range rows {
		rows[i] = store.ListSetVariantsRow{VariantID: int64(i + 1), CardID: "sv08-001", Variant: "normal"}
	}
	h := newTestServer(fakeQuerier{variants: rows})

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/sets/sv08/layout?pocket=4", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, body = %s", rec.Code, rec.Body)
	}
	var got binder.Layout
	if err := json.NewDecoder(rec.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 5 || len(got.Pages) != 2 {
		t.Errorf("total=%d pages=%d, want 5 and 2", got.Total, len(got.Pages))
	}
}

func TestSetLayoutErrors(t *testing.T) {
	withRows := fakeQuerier{variants: []store.ListSetVariantsRow{{VariantID: 1}}}
	tests := []struct {
		name string
		q    Querier
		url  string
		want int
	}{
		{"bad pocket size", withRows, "/api/v1/sets/sv08/layout?pocket=6", http.StatusBadRequest},
		{"non-numeric pocket", withRows, "/api/v1/sets/sv08/layout?pocket=abc", http.StatusBadRequest},
		{"unknown set", fakeQuerier{}, "/api/v1/sets/nope/layout", http.StatusNotFound},
		{"get unknown set", fakeQuerier{}, "/api/v1/sets/nope", http.StatusNotFound},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			newTestServer(tt.q).ServeHTTP(rec, httptest.NewRequest(http.MethodGet, tt.url, nil))
			if rec.Code != tt.want {
				t.Errorf("status = %d, want %d", rec.Code, tt.want)
			}
		})
	}
}
