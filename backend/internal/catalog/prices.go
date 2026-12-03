package catalog

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/tcgdex"
)

// tcgplayerFinishes lists, for each printing type, TCGplayer's finish names
// to try in order. TCGdex sometimes calls a card's only printing "normal"
// while TCGplayer files it as "holofoil" (or the reverse), so a card with a
// single printing also tries the other one. See pricesFor.
func tcgplayerFinishes(typ string, onlyPrinting bool) []string {
	switch typ {
	case "normal":
		if onlyPrinting {
			return []string{"normal", "holofoil"}
		}
		return []string{"normal"}
	case "holo", "metal", "lenticular":
		if onlyPrinting {
			return []string{"holofoil", "normal"}
		}
		return []string{"holofoil"}
	case "reverse":
		return []string{"reverse-holofoil"}
	case "firstEdition":
		return []string{"1stEditionHolofoil", "1stEditionNormal"}
	}
	return nil
}

// cardmarketFields lists Cardmarket price fields to try for each printing.
// Cardmarket lists a card's reverse holo under the "-holo" fields; every
// other printing, holo-only rares included, uses the card's own fields.
//
// The 30-day average sell price comes first: for low-volume chase cards the
// "trend" swings with a handful of sales (e.g. €191 trend vs €137 average).
func cardmarketFields(typ string) []string {
	if typ == "reverse" {
		return []string{"avg30-holo", "trend-holo"}
	}
	return []string{"avg30", "trend"}
}

// maxMarketRatio is how far apart (either way) the Cardmarket EUR price and
// the TCGplayer USD price may be before we stop trusting Cardmarket. Real
// regional differences stay well within 3x; a wrongly mapped product (a
// €0.30 common standing in for a $38 special illustration rare) does not.
const maxMarketRatio = 5

// crossCheckFloorCents skips the cross-check for bulk: commons sell for
// €0.03 in Europe and $0.17 in the US, a real 5x+ gap that is worth nothing.
const crossCheckFloorCents = 100

// pricesFor picks a printing's TCGplayer (US cents) and Cardmarket (euro
// cents) prices. rejected reports a Cardmarket price dropped for failing the
// cross-check against TCGplayer. TCGplayer wins such disagreements because
// TCGdex maps it by product per finish, while its Cardmarket mapping is per
// card and has been seen pointing at the wrong product for new sets.
//
// Plain printings share the card's marketplace products and are told apart
// by finish. A special printing (Poké Ball reverse, Cosmos holo, a stamp) is
// priced only from its own product, never from the plain card's.
func pricesFor(c tcgdex.Card, p printing, only bool) (usd, eur pgtype.Int4, rejected bool) {
	pricing := c.Pricing
	tcgFinishes := tcgplayerFinishes(p.v.Type, only)
	cmFields := cardmarketFields(p.v.Type)
	if p.special {
		pricing = p.v.Pricing
		tcgFinishes, cmFields = nil, nil
		if ownProduct(p.v.ThirdParty.TCGPlayer, c, func(v tcgdex.Variant) int { return v.ThirdParty.TCGPlayer }) {
			// The product is this printing alone, whatever finish TCGplayer files it under.
			tcgFinishes = []string{"holofoil", "reverse-holofoil", "normal"}
		}
		if ownProduct(p.v.ThirdParty.Cardmarket, c, func(v tcgdex.Variant) int { return v.ThirdParty.Cardmarket }) {
			cmFields = cardmarketFields(p.v.Type)
			if p.v.Type == "reverse" { // some list the price on the plain fields
				cmFields = append(cmFields, "avg30", "trend")
			}
		}
	}

	for _, finish := range tcgFinishes {
		if cents, ok := pricing.MarketPriceCents(finish); ok {
			usd = pgtype.Int4{Int32: cents, Valid: true}
			break
		}
	}
	for _, field := range cmFields {
		if cents, ok := pricing.CardmarketPriceCents(field); ok {
			eur = pgtype.Int4{Int32: cents, Valid: true}
			break
		}
	}
	if usd.Valid && eur.Valid && max(usd.Int32, eur.Int32) >= crossCheckFloorCents &&
		!withinRatio(eur.Int32, usd.Int32, maxMarketRatio) {
		return usd, pgtype.Int4{}, true
	}
	return usd, eur, false
}

// ownProduct reports whether a special printing has a marketplace product
// of its own, rather than none or the plain card's.
func ownProduct(id int, c tcgdex.Card, idOf func(tcgdex.Variant) int) bool {
	if id == 0 {
		return false
	}
	for _, v := range c.VariantsDetailed {
		if v.Foil == "" && len(v.Stamps) == 0 && idOf(v) == id {
			return false
		}
	}
	return true
}

func withinRatio(a, b int32, max float64) bool {
	ratio := float64(a) / float64(b)
	return ratio <= max && ratio >= 1/max
}
