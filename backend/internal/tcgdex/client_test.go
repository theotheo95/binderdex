package tcgdex

import (
	"encoding/json"
	"testing"
)

func TestCardmarketPriceCents(t *testing.T) {
	var c Card
	err := json.Unmarshal([]byte(`{"pricing":{"cardmarket":{
		"unit":"EUR","trend":221.81,"trend-holo":0,"avg30-holo":null,"avg30":0.035}}}`), &c)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		field string
		want  int32
		ok    bool
	}{
		{"trend", 22181, true},
		{"avg30", 4, true},       // rounds half up
		{"trend-holo", 0, false}, // 0 means no price
		{"avg30-holo", 0, false}, // null
		{"unit", 0, false},       // not a number
		{"low", 0, false},        // absent
	}
	for _, tt := range tests {
		got, ok := c.CardmarketPriceCents(tt.field)
		if got != tt.want || ok != tt.ok {
			t.Errorf("CardmarketPriceCents(%q) = %d, %v; want %d, %v", tt.field, got, ok, tt.want, tt.ok)
		}
	}
}

func TestMarketPriceCents(t *testing.T) {
	var c Card
	err := json.Unmarshal([]byte(`{"pricing":{"tcgplayer":{
		"unit":"USD","updated":"2026-12-01T22:24:10.744Z",
		"normal":{"marketPrice":0.2},
		"holofoil":{"marketPrice":206.92},
		"reverse-holofoil":{"lowPrice":0.01}}}}`), &c)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		finish string
		want   int32
		ok     bool
	}{
		{"normal", 20, true},
		{"holofoil", 20692, true},
		{"reverse-holofoil", 0, false}, // no market price
		{"unit", 0, false},             // not a price object
		{"missing", 0, false},
	}
	for _, tt := range tests {
		got, ok := c.MarketPriceCents(tt.finish)
		if got != tt.want || ok != tt.ok {
			t.Errorf("MarketPriceCents(%q) = %d, %v; want %d, %v", tt.finish, got, ok, tt.want, tt.ok)
		}
	}
}
