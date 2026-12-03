package catalog

import (
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/theotheo95/binderdex/internal/tcgdex"
)

// tcgplayerFinishes lists, for each printing, TCGplayer's finish names to try
// in order. TCGdex sometimes calls a card's only printing "normal" while
// TCGplayer files it as "holofoil" (or the reverse), so a card with a single
// printing also tries the other one. See pricesFor.
func tcgplayerFinishes(variant string, onlyPrinting bool) []string {
	switch variant {
	case "normal":
		if onlyPrinting {
			return []string{"normal", "holofoil"}
		}
		return []string{"normal"}
	case "holo":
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
func cardmarketFields(variant string) []string {
	switch variant {
	case "normal", "holo", "firstEdition":
		return []string{"avg30", "trend"}
	case "reverse":
		return []string{"avg30-holo", "trend-holo"}
	}
	return nil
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
func pricesFor(c tcgdex.Card, variant string, printings []string) (usd, eur pgtype.Int4, rejected bool) {
	only := len(printings) == 1
	for _, finish := range tcgplayerFinishes(variant, only) {
		if cents, ok := c.MarketPriceCents(finish); ok {
			usd = pgtype.Int4{Int32: cents, Valid: true}
			break
		}
	}
	for _, field := range cardmarketFields(variant) {
		if cents, ok := c.CardmarketPriceCents(field); ok {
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

func withinRatio(a, b int32, max float64) bool {
	ratio := float64(a) / float64(b)
	return ratio <= max && ratio >= 1/max
}
