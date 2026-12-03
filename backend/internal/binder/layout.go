// Package binder computes where each card goes in a physical binder.
//
// A master set is laid out in set-number order, one pocket per printing
// (normal, reverse holo, ...). Missing cards keep their pocket empty, so
// collectors never have to shift cards along when they find a new one.
package binder

import (
	"errors"
	"fmt"
)

// Pocket sizes for the common binder page formats.
var validPocketSizes = map[int]bool{4: true, 9: true, 12: true}

// ErrInvalidPocketSize is returned for page formats we do not support.
var ErrInvalidPocketSize = errors.New("pocket size must be 4, 9 or 12")

// Item is one printing that needs a pocket, already in set order.
type Item struct {
	VariantID    int64  `json:"variantId"`
	CardID       string `json:"cardId"`
	LocalID      string `json:"localId"`
	Name         string `json:"name"`
	Variant      string `json:"variant"`      // key, e.g. "reverse-pokeball"
	VariantLabel string `json:"variantLabel"` // e.g. "Poké Ball Reverse Holo"
	Rarity       string `json:"rarity,omitempty"`
	ImageURL     string `json:"imageUrl,omitempty"`
	PriceCents   *int32 `json:"priceCents"` // market price; nil when unknown
	Quantity     int32  `json:"quantity"`
	Wishlist     bool   `json:"wishlist"`
	Owned        bool   `json:"owned"`
}

// Slot is a single pocket. Item is nil for the trailing empty pockets on the
// last page.
type Slot struct {
	Position int   `json:"position"` // 1-based within the page
	Item     *Item `json:"item"`
}

// Page is one side of a binder page.
type Page struct {
	Number int    `json:"number"` // 1-based
	Slots  []Slot `json:"slots"`
}

// Layout is the full binder plus completion and value stats.
type Layout struct {
	PocketSize int    `json:"pocketSize"`
	Pages      []Page `json:"pages"`
	Total      int    `json:"total"`
	Owned      int    `json:"owned"`
	Wishlist   int    `json:"wishlist"`
	// Market value of the owned printings (one copy each), in cents.
	OwnedValueCents int64 `json:"ownedValueCents"`
	// What it would cost to buy every missing printing, in cents.
	MissingValueCents int64 `json:"missingValueCents"`
	// Currency and marketplace of every price in the layout, e.g. "EUR" and
	// "Cardmarket". Set by the caller that chose the prices.
	Currency    string `json:"currency,omitempty"`
	PriceSource string `json:"priceSource,omitempty"`
}

// Build lays items out over pages of pocketSize pockets.
func Build(items []Item, pocketSize int) (Layout, error) {
	if !validPocketSizes[pocketSize] {
		return Layout{}, fmt.Errorf("%w: got %d", ErrInvalidPocketSize, pocketSize)
	}

	pageCount := (len(items) + pocketSize - 1) / pocketSize
	layout := Layout{
		PocketSize: pocketSize,
		Pages:      make([]Page, 0, pageCount),
		Total:      len(items),
	}

	for p := 0; p < pageCount; p++ {
		page := Page{Number: p + 1, Slots: make([]Slot, pocketSize)}
		for s := 0; s < pocketSize; s++ {
			page.Slots[s].Position = s + 1
			if i := p*pocketSize + s; i < len(items) {
				item := items[i]
				item.Owned = item.Owned || item.Quantity > 0
				page.Slots[s].Item = &item
				layout.count(item)
			}
		}
		layout.Pages = append(layout.Pages, page)
	}
	return layout, nil
}

func (l *Layout) count(item Item) {
	var price int64
	if item.PriceCents != nil {
		price = int64(*item.PriceCents)
	}
	if item.Owned {
		l.Owned++
		l.OwnedValueCents += price
	} else {
		l.MissingValueCents += price
	}
	if item.Wishlist {
		l.Wishlist++
	}
}
