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
	VariantID int64  `json:"variantId"`
	CardID    string `json:"cardId"`
	LocalID   string `json:"localId"`
	Name      string `json:"name"`
	Variant   string `json:"variant"`
	ImageURL  string `json:"imageUrl,omitempty"`
	Owned     bool   `json:"owned"`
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

// Layout is the full binder plus completion stats.
type Layout struct {
	PocketSize int    `json:"pocketSize"`
	Pages      []Page `json:"pages"`
	Total      int    `json:"total"`
	Owned      int    `json:"owned"`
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
				page.Slots[s].Item = &item
				if item.Owned {
					layout.Owned++
				}
			}
		}
		layout.Pages = append(layout.Pages, page)
	}
	return layout, nil
}
