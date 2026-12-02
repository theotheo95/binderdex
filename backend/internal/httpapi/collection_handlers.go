package httpapi

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"github.com/theotheo95/binderdex/internal/store"
)

type collectionItem struct {
	VariantID int64 `json:"variantId"`
	Quantity  int32 `json:"quantity"`
	Wishlist  bool  `json:"wishlist"`
}

const maxQuantity = 999

// putCollectionItem sets how many copies of a printing the user owns and
// whether it is on their wishlist. Setting both to empty removes the row.
// PUT /api/v1/collection/{variantID}  {"quantity": 1, "wishlist": false}
func (s *Server) putCollectionItem(w http.ResponseWriter, r *http.Request) {
	variantID, err := strconv.ParseInt(chi.URLParam(r, "variantID"), 10, 64)
	if err != nil || variantID <= 0 {
		writeError(w, http.StatusBadRequest, "invalid variant id")
		return
	}
	var in struct {
		Quantity *int32 `json:"quantity"`
		Wishlist *bool  `json:"wishlist"`
	}
	if err := decodeJSON(w, r, &in); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if in.Quantity == nil || in.Wishlist == nil {
		writeError(w, http.StatusBadRequest, "quantity and wishlist are required")
		return
	}
	if *in.Quantity < 0 || *in.Quantity > maxQuantity {
		writeError(w, http.StatusBadRequest, "quantity must be between 0 and 999")
		return
	}

	ctx := r.Context()
	exists, err := s.q.VariantExists(ctx, variantID)
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	if !exists {
		writeError(w, http.StatusNotFound, "card not found")
		return
	}

	uid := userID(ctx)
	if *in.Quantity == 0 && !*in.Wishlist {
		if err := s.q.DeleteCollectionItem(ctx, store.DeleteCollectionItemParams{UserID: uid, VariantID: variantID}); err != nil {
			s.serverError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, collectionItem{VariantID: variantID})
		return
	}

	item, err := s.q.UpsertCollectionItem(ctx, store.UpsertCollectionItemParams{
		UserID: uid, VariantID: variantID, Quantity: *in.Quantity, Wishlist: *in.Wishlist,
	})
	if err != nil {
		s.serverError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, collectionItem(item))
}
