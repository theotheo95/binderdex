package httpapi

import (
	"encoding/csv"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/jackc/pgx/v5"

	"github.com/theotheo95/binderdex/internal/binder"
	"github.com/theotheo95/binderdex/internal/store"
)

func (s *Server) listSets(w http.ResponseWriter, r *http.Request) {
	sets, err := s.q.ListSets(r.Context(), userID(r.Context()))
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sets": sets})
}

func (s *Server) getSet(w http.ResponseWriter, r *http.Request) {
	set, err := s.q.GetSet(r.Context(), chi.URLParam(r, "setID"))
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, http.StatusNotFound, "Set not found.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, set)
}

// priceSource is where prices come from: TCGplayer in US dollars, or
// Cardmarket (the main European marketplace) in euros.
type priceSource struct {
	Currency string // ISO 4217, as sent to clients
	Market   string
}

var (
	usdTCGplayer  = priceSource{Currency: "USD", Market: "TCGplayer"}
	eurCardmarket = priceSource{Currency: "EUR", Market: "Cardmarket"}
)

// priceSourceParam reads ?currency=usd|eur (default usd). It writes a 400 and
// returns ok=false for anything else.
func priceSourceParam(w http.ResponseWriter, r *http.Request) (priceSource, bool) {
	switch strings.ToLower(r.URL.Query().Get("currency")) {
	case "", "usd":
		return usdTCGplayer, true
	case "eur":
		return eurCardmarket, true
	default:
		writeError(w, http.StatusBadRequest, "Currency must be usd (TCGplayer) or eur (Cardmarket).")
		return priceSource{}, false
	}
}

// setItems loads a set's printings in binder order with the user's collection
// state and prices from src. It writes the error response itself and returns
// ok=false on failure.
func (s *Server) setItems(w http.ResponseWriter, r *http.Request, src priceSource) ([]binder.Item, bool) {
	rows, err := s.q.ListSetVariants(r.Context(), store.ListSetVariantsParams{
		UserID: userID(r.Context()),
		SetID:  chi.URLParam(r, "setID"),
	})
	if err != nil {
		s.serverError(w, r, err)
		return nil, false
	}
	if len(rows) == 0 {
		writeError(w, http.StatusNotFound, "This set hasn't been imported yet.")
		return nil, false
	}
	items := make([]binder.Item, len(rows))
	for i, row := range rows {
		items[i] = binder.Item{
			VariantID:    row.VariantID,
			CardID:       row.CardID,
			LocalID:      row.LocalID,
			Name:         row.Name,
			Variant:      row.Variant,
			VariantLabel: binder.VariantLabel(row.Variant),
			Rarity:       row.Rarity.String,
			ImageURL:     row.ImageUrl.String,
			Quantity:     row.Quantity,
			Wishlist:     row.Wishlist,
		}
		price := row.MarketPriceCents
		if src == eurCardmarket {
			price = row.CardmarketPriceCents
		}
		if price.Valid {
			items[i].PriceCents = &price.Int32
		}
	}
	return items, true
}

// setLayout returns the master set laid out over binder pages.
// GET /api/v1/sets/{setID}/layout?pocket=9
func (s *Server) setLayout(w http.ResponseWriter, r *http.Request) {
	pocket := 9
	if p := r.URL.Query().Get("pocket"); p != "" {
		n, err := strconv.Atoi(p)
		if err != nil {
			writeError(w, http.StatusBadRequest, "Pockets per page must be 4, 9 or 12.")
			return
		}
		pocket = n
	}

	src, ok := priceSourceParam(w, r)
	if !ok {
		return
	}
	items, ok := s.setItems(w, r, src)
	if !ok {
		return
	}
	layout, err := binder.Build(items, pocket)
	if errors.Is(err, binder.ErrInvalidPocketSize) {
		writeError(w, http.StatusBadRequest, "Pockets per page must be 4, 9 or 12.")
		return
	}
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	layout.Currency, layout.PriceSource = src.Currency, src.Market
	writeJSON(w, http.StatusOK, layout)
}

// missingCSV exports the printings the user still needs, as a shopping list.
// GET /api/v1/sets/{setID}/missing.csv?currency=eur
func (s *Server) missingCSV(w http.ResponseWriter, r *http.Request) {
	src, ok := priceSourceParam(w, r)
	if !ok {
		return
	}
	items, ok := s.setItems(w, r, src)
	if !ok {
		return
	}
	setID := chi.URLParam(r, "setID")
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s-missing.csv"`, setID))

	out := csv.NewWriter(w)
	_ = out.Write([]string{"Number", "Name", "Variant", "Rarity", "Wishlist",
		fmt.Sprintf("%s price (%s)", src.Market, src.Currency)})
	for _, it := range items {
		if it.Quantity > 0 {
			continue
		}
		price := ""
		if it.PriceCents != nil {
			price = fmt.Sprintf("%.2f", float64(*it.PriceCents)/100)
		}
		_ = out.Write([]string{
			it.LocalID, csvSafe(it.Name), it.VariantLabel, csvSafe(it.Rarity), strconv.FormatBool(it.Wishlist), price,
		})
	}
	out.Flush()
}

// csvSafe stops spreadsheet apps from treating a cell as a formula.
func csvSafe(v string) string {
	if v != "" && (v[0] == '=' || v[0] == '+' || v[0] == '-' || v[0] == '@') {
		return "'" + v
	}
	return v
}
