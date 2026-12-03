package catalog

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/theotheo95/binderdex/internal/tcgdex"
)

func detailedCard(t *testing.T, js string) tcgdex.Card {
	t.Helper()
	var c tcgdex.Card
	if err := json.Unmarshal([]byte(js), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func keys(ps []printing) string {
	var out []string
	for _, p := range ps {
		out = append(out, p.key)
	}
	return strings.Join(out, " ")
}

func TestPrintingsOf(t *testing.T) {
	tests := []struct{ name, card, want string }{
		{
			// Prismatic Evolutions 001, as TCGdex lists it.
			"patterned reverses, binder order",
			`{"variants_detailed":[
				{"type":"reverse","foil":"masterball","size":"standard"},
				{"type":"normal","size":"standard"},
				{"type":"reverse","foil":"pokeball","size":"standard"},
				{"type":"reverse","size":"standard"}]}`,
			"normal reverse reverse-pokeball reverse-masterball",
		},
		{
			"stamped and jumbo versions are left to promo and prize pack sets",
			`{"variants_detailed":[
				{"type":"normal","size":"standard"},
				{"type":"holo","foil":"cosmos","size":"standard"},
				{"type":"normal","size":"standard","stamp":["player-rewards-program"]},
				{"type":"holo","size":"jumbo"}]}`,
			"normal holo-cosmos",
		},
		{
			// 30th Celebration: every printing carries the set's stamp.
			"set-wide stamp is just the card",
			`{"variants_detailed":[{"type":"holo","size":"standard","stamp":["30th-anniversary"]}]}`,
			"holo",
		},
		{
			// svp-045: only stamped Worlds versions; stamps tell them apart.
			"stamps name printings only to disambiguate",
			`{"variants_detailed":[
				{"type":"normal","size":"standard","stamp":["worlds-2023"]},
				{"type":"normal","size":"standard","stamp":["worlds-2023","staff"]},
				{"type":"holo","size":"standard","stamp":["worlds-2023"]}]}`,
			"normal~worlds-2023 normal~worlds-2023~staff holo",
		},
		{
			"falls back to the basic flags",
			`{"variants":{"normal":true,"reverse":true}}`,
			"normal reverse",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := keys(printingsOf(detailedCard(t, tt.card))); got != tt.want {
				t.Errorf("printings = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSpecialPrintingPrices(t *testing.T) {
	// Abridged sv08.5-001: the plain printings share products 805390/610356;
	// the Master Ball reverse is its own product with its own prices.
	c := detailedCard(t, `{
		"pricing":{"tcgplayer":{"normal":{"marketPrice":0.09},"reverse-holofoil":{"marketPrice":0.16}},
		           "cardmarket":{"avg30":0.02,"avg30-holo":0.07}},
		"variants_detailed":[
			{"type":"normal","size":"standard","thirdParty":{"cardmarket":805390,"tcgplayer":610356}},
			{"type":"reverse","size":"standard","thirdParty":{"cardmarket":805390,"tcgplayer":610356}},
			{"type":"reverse","foil":"masterball","size":"standard","thirdParty":{"cardmarket":806409,"tcgplayer":610637},
			 "pricing":{"tcgplayer":{"holofoil":{"marketPrice":1.04}},"cardmarket":{"avg30":null,"avg30-holo":1.89}}},
			{"type":"holo","foil":"cosmos","size":"standard","thirdParty":{"cardmarket":805390},
			 "pricing":{"cardmarket":{"avg30":0.02}}}]}`)
	want := map[string][2]int32{ // key -> usd, eur (0 = none)
		"normal":             {9, 2},
		"reverse":            {16, 7},
		"reverse-masterball": {104, 189},
		"holo-cosmos":        {0, 0}, // shares the plain card's product: no price rather than the wrong one
	}
	ps := printingsOf(c)
	for _, p := range ps {
		usd, eur, _ := pricesFor(c, p, len(ps) == 1)
		if got := [2]int32{usd.Int32, eur.Int32}; got != want[p.key] {
			t.Errorf("%s: prices = %v, want %v", p.key, got, want[p.key])
		}
	}
}

func TestSameNumber(t *testing.T) {
	for _, tt := range []struct {
		a, b string
		want bool
	}{
		{"25", "025", true}, // Sword & Shield sets aren't zero-padded in TCGdex
		{"055", "055", true},
		{"GG05", "GG5", true},
		{"SWSH111", "swsh111", true},
		{"TG05", "GG05", false},
		{"025", "026", false},
	} {
		if got := sameNumber(tt.a, tt.b); got != tt.want {
			t.Errorf("sameNumber(%q, %q) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}
