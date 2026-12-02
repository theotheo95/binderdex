package tcgdex

import (
	"encoding/json"
	"testing"
)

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
