package binder

import (
	"errors"
	"fmt"
	"testing"
)

func makeItems(n int) []Item {
	items := make([]Item, n)
	for i := range items {
		items[i] = Item{VariantID: int64(i + 1), LocalID: fmt.Sprint(i + 1), Owned: i%2 == 0}
	}
	return items
}

func TestBuild(t *testing.T) {
	tests := []struct {
		name       string
		items      int
		pocketSize int
		wantPages  int
		wantOwned  int
	}{
		{"empty set", 0, 9, 0, 0},
		{"exactly one page", 9, 9, 1, 5},
		{"partial last page", 10, 9, 2, 5},
		{"four pocket pages", 17, 4, 5, 9},
		{"twelve pocket pages", 24, 12, 2, 12},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := Build(makeItems(tt.items), tt.pocketSize)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if len(got.Pages) != tt.wantPages {
				t.Errorf("pages = %d, want %d", len(got.Pages), tt.wantPages)
			}
			if got.Total != tt.items || got.Owned != tt.wantOwned {
				t.Errorf("total/owned = %d/%d, want %d/%d", got.Total, got.Owned, tt.items, tt.wantOwned)
			}
			for _, page := range got.Pages {
				if len(page.Slots) != tt.pocketSize {
					t.Errorf("page %d has %d slots, want %d", page.Number, len(page.Slots), tt.pocketSize)
				}
			}
		})
	}
}

func TestBuildKeepsOrderAndPadsLastPage(t *testing.T) {
	got, err := Build(makeItems(10), 9)
	if err != nil {
		t.Fatal(err)
	}
	if id := got.Pages[1].Slots[0].Item.VariantID; id != 10 {
		t.Errorf("first slot of page 2 holds variant %d, want 10", id)
	}
	for _, slot := range got.Pages[1].Slots[1:] {
		if slot.Item != nil {
			t.Errorf("slot %d on last page should be empty", slot.Position)
		}
	}
}

func TestBuildRejectsInvalidPocketSize(t *testing.T) {
	if _, err := Build(makeItems(3), 6); !errors.Is(err, ErrInvalidPocketSize) {
		t.Errorf("err = %v, want ErrInvalidPocketSize", err)
	}
}
