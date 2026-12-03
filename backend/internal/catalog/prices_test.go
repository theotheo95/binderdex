package catalog

import (
	"encoding/json"
	"testing"

	"github.com/theotheo95/binderdex/internal/tcgdex"
)

func card(t *testing.T, pricing string) tcgdex.Card {
	t.Helper()
	var c tcgdex.Card
	if err := json.Unmarshal([]byte(`{"pricing":`+pricing+`}`), &c); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestPricesFor(t *testing.T) {
	tests := []struct {
		name      string
		pricing   string
		variant   string
		printings []string
		usd, eur  int32 // 0 = no price
		rejected  bool
	}{
		{
			// Delta Reign's Mega Rayquaza ex SIR as TCGdex served it: listed as a
			// "normal" printing, priced by TCGplayer as "holofoil", and mapped to
			// the wrong (common-priced) Cardmarket product.
			name: "single printing falls back to holofoil; implausible Cardmarket dropped",
			pricing: `{"tcgplayer":{"holofoil":{"marketPrice":302.85}},
				"cardmarket":{"trend":2.38,"avg30":3.54}}`,
			variant: "normal", printings: []string{"normal"},
			usd: 30285, eur: 0, rejected: true,
		},
		{
			// Mega Greninja ex MHR: trend €191.56 runs well ahead of sales.
			name: "30-day average preferred over trend",
			pricing: `{"tcgplayer":{"holofoil":{"marketPrice":104.15}},
				"cardmarket":{"trend":191.56,"avg30":136.72}}`,
			variant: "holo", printings: []string{"holo"},
			usd: 10415, eur: 13672,
		},
		{
			name:    "falls back to trend without a 30-day average",
			pricing: `{"cardmarket":{"trend":0.5,"avg30":null}}`,
			variant: "normal", printings: []string{"normal", "reverse"},
			eur: 50,
		},
		{
			name: "reverse holo uses the -holo fields",
			pricing: `{"tcgplayer":{"normal":{"marketPrice":0.2},"reverse-holofoil":{"marketPrice":0.18}},
				"cardmarket":{"avg30":0.03,"avg30-holo":0.09}}`,
			variant: "reverse", printings: []string{"normal", "reverse"},
			usd: 18, eur: 9,
		},
		{
			// With a reverse holo too, "normal" must not borrow another finish.
			name:    "no fallback when the card has several printings",
			pricing: `{"tcgplayer":{"holofoil":{"marketPrice":5}}}`,
			variant: "normal", printings: []string{"normal", "reverse"},
		},
		{
			name:    "Cardmarket alone is kept (nothing to cross-check)",
			pricing: `{"cardmarket":{"avg30":3.54}}`,
			variant: "holo", printings: []string{"holo"},
			eur: 354,
		},
		{
			name: "regional difference within 5x is kept",
			pricing: `{"tcgplayer":{"holofoil":{"marketPrice":174.85}},
				"cardmarket":{"avg30":340.1}}`,
			variant: "holo", printings: []string{"holo"},
			usd: 17485, eur: 34010,
		},
		{
			// sv01-003 Shroomish: bulk is cheaper in Europe, and that's fine.
			name: "bulk below the floor is never cross-checked",
			pricing: `{"tcgplayer":{"normal":{"marketPrice":0.17}},
				"cardmarket":{"avg30":0.03}}`,
			variant: "normal", printings: []string{"normal", "reverse"},
			usd: 17, eur: 3,
		},
		{
			// me06-104 Masquerain IR mapped to a €0.03 product.
			name: "illustration rare priced as bulk is dropped",
			pricing: `{"tcgplayer":{"holofoil":{"marketPrice":1.59}},
				"cardmarket":{"avg30":0.03}}`,
			variant: "normal", printings: []string{"normal"},
			usd: 159, rejected: true,
		},
		{
			name: "Cardmarket far above TCGplayer is dropped too",
			pricing: `{"tcgplayer":{"normal":{"marketPrice":0.1}},
				"cardmarket":{"avg30":25}}`,
			variant: "normal", printings: []string{"normal"},
			usd: 10, rejected: true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := printing{key: tt.variant, v: tcgdex.Variant{Type: tt.variant}}
			usd, eur, rejected := pricesFor(card(t, tt.pricing), p, len(tt.printings) == 1)
			if usd.Int32 != tt.usd || usd.Valid != (tt.usd != 0) {
				t.Errorf("usd = %+v, want %d", usd, tt.usd)
			}
			if eur.Int32 != tt.eur || eur.Valid != (tt.eur != 0) {
				t.Errorf("eur = %+v, want %d", eur, tt.eur)
			}
			if rejected != tt.rejected {
				t.Errorf("rejected = %v, want %v", rejected, tt.rejected)
			}
		})
	}
}
