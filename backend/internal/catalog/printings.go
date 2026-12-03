package catalog

import (
	"slices"
	"strings"

	"github.com/theotheo95/binderdex/internal/tcgdex"
)

// printing is one physical version of a card that a master set needs.
type printing struct {
	key  string // stored as card_variants.variant, e.g. "reverse-pokeball"
	sort int16  // binder order within the card
	// special printings (a patterned foil, or a stamp the card also exists
	// without) are their own marketplace products; see pricesFor.
	special bool
	v       tcgdex.Variant
}

// printingsOf lists a card's printings, the way master-set collectors count
// them (tcgcollector.com, for one):
//
//   - every standard-size printing without a stamp: normal, holo, reverse,
//     and the patterned reverses and holos (Poké Ball, Master Ball, Energy,
//     Cosmos...);
//   - stamped printings only when the card has no unstamped one, so promo
//     sets keep their cards and a set-wide stamp (30th Celebration's) is
//     simply the card. Other stamped versions (staff, prerelease, store and
//     Play! Pokémon prize pack stamps) belong to promo and prize pack sets;
//   - no jumbo cards.
//
// Cards without detailed variants fall back to TCGdex's basic flags.
func printingsOf(c tcgdex.Card) []printing {
	var plain, stamped []tcgdex.Variant
	for _, v := range c.VariantsDetailed {
		if v.Size == "jumbo" || v.Type == "" {
			continue
		}
		if len(v.Stamps) == 0 {
			plain = append(plain, v)
		} else {
			stamped = append(stamped, v)
		}
	}
	chosen, stampsAreSpecial := plain, true
	if len(plain) == 0 {
		chosen, stampsAreSpecial = stamped, false
	}
	if len(chosen) == 0 {
		return flagPrintings(c)
	}

	// Name printings by type and foil; add stamps only where two would
	// otherwise share a name (svp-045's Worlds staff, finalist... stamps).
	base := func(v tcgdex.Variant) string {
		if v.Foil == "" {
			return v.Type
		}
		return v.Type + "-" + v.Foil
	}
	count := map[string]int{}
	for _, v := range chosen {
		count[base(v)]++
	}
	out := make([]printing, 0, len(chosen))
	seen := map[string]bool{}
	for _, v := range chosen {
		key := base(v)
		if count[key] > 1 && len(v.Stamps) > 0 {
			key += "~" + strings.Join(v.Stamps, "~")
		}
		if seen[key] { // TCGdex listed the same printing twice
			continue
		}
		seen[key] = true
		out = append(out, printing{
			key:     key,
			sort:    printingSort(v),
			special: v.Foil != "" || (stampsAreSpecial && len(v.Stamps) > 0),
			v:       v,
		})
	}
	slices.SortStableFunc(out, func(a, b printing) int { return int(a.sort) - int(b.sort) })
	return out
}

// flagPrintings builds printings from the basic variant flags (older data).
func flagPrintings(c tcgdex.Card) []printing {
	var out []printing
	for _, key := range variantsOf(c) {
		out = append(out, printing{key: key, sort: typeRank[key] * 100, v: tcgdex.Variant{Type: key}})
	}
	return out
}

// Binder order: normal, holo, reverse, then the patterned versions of each.
var typeRank = map[string]int16{
	"normal": 1, "holo": 2, "reverse": 3, "firstEdition": 4, "metal": 5, "lenticular": 6, "promo": 7,
}

var foilRank = map[string]int16{
	"pokeball": 1, "masterball": 2, "energy": 3, "team-rocket": 4,
	"duskball": 5, "friendball": 6, "loveball": 7, "quickball": 8,
	"cosmos": 10, "galaxy": 11, "tinsel": 12, "gold": 13, "league": 14, "player-reward": 15,
}

func printingSort(v tcgdex.Variant) int16 {
	rank, ok := typeRank[v.Type]
	if !ok {
		rank = 9
	}
	s := rank * 100
	if v.Foil != "" {
		f, ok := foilRank[v.Foil]
		if !ok {
			f = 30
		}
		s += f
	}
	if len(v.Stamps) > 0 {
		s += 50
	}
	return s
}
