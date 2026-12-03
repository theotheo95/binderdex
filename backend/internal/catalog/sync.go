// Package catalog imports card data from TCGdex into Postgres.
package catalog

import (
	"context"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"time"
	"unicode"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/sync/errgroup"

	"github.com/theotheo95/binderdex/internal/store"
	"github.com/theotheo95/binderdex/internal/tcgdex"
)

// subset is a TCGdex set that was printed as part of another set, like a
// "Classic Collection" inside a celebration set. Its cards go in the
// parent's binder, after the main set, numbered with prefix (e.g. "CC01")
// so they don't clash with the parent's own 001, 002...
type subset struct {
	parent string
	prefix string
	rarity string // TCGdex gives these cards no rarity; show this instead
}

var subsets = map[string]subset{
	"30th-c": {parent: "30th", prefix: "CC", rarity: "Classic Collection"},
}

// Binder order: numbered cards, then letter-prefixed extras (TG05 at
// 10005), then cards with no number at all (30th Celebration's B, G and R
// Mews), then merged subsets.
const (
	noNumberSort     = 19999
	subsetSortOffset = 20000
)

type Syncer struct {
	pool   *pgxpool.Pool
	api    *tcgdex.Client
	logger *slog.Logger
	// Max concurrent card requests to TCGdex; keep it polite.
	Concurrency int
}

func NewSyncer(pool *pgxpool.Pool, api *tcgdex.Client, logger *slog.Logger) *Syncer {
	return &Syncer{pool: pool, api: api, logger: logger, Concurrency: 8}
}

// SyncSet fetches one set and all its cards, then writes them in a single
// transaction. A subset's cards are written into its parent set.
func (s *Syncer) SyncSet(ctx context.Context, setID string) error {
	start := time.Now()
	set, err := s.api.GetSet(ctx, setID)
	if err != nil {
		return err
	}
	sub, isSubset := subsets[set.ID]
	target := set // the set whose row and binder the cards belong to
	if isSubset {
		if target, err = s.api.GetSet(ctx, sub.parent); err != nil {
			return fmt.Errorf("parent set %s: %w", sub.parent, err)
		}
	}

	// Card details (rarity, variants) need one request per card.
	cards := make([]tcgdex.Card, len(set.Cards))
	g, gctx := errgroup.WithContext(ctx)
	g.SetLimit(s.Concurrency)
	for i, brief := range set.Cards {
		g.Go(func() error {
			card, err := s.api.GetCard(gctx, brief.ID)
			if err != nil {
				return err
			}
			cards[i] = card
			return nil
		})
	}
	if err := g.Wait(); err != nil {
		return err
	}

	var rejected []string  // printings whose Cardmarket price failed the cross-check
	var keptStale []string // printings TCGdex dropped that someone still tracks
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rejected, keptStale = nil, nil
		q := store.New(tx)
		if err := q.UpsertSet(ctx, store.UpsertSetParams{
			ID:           target.ID,
			Name:         target.Name,
			Series:       target.Serie.Name,
			ReleaseDate:  parseDate(target.ReleaseDate),
			PrintedTotal: int32(target.CardCount.Official),
			Total:        int32(target.CardCount.Total),
			LogoUrl:      optText(target.Logo),
			SymbolUrl:    optText(target.Symbol),
		}); err != nil {
			return fmt.Errorf("upsert set: %w", err)
		}
		for _, c := range cards {
			card := store.UpsertCardParams{
				ID:         c.ID,
				SetID:      target.ID,
				LocalID:    c.LocalID,
				NumberSort: numberSort(c.LocalID),
				Name:       c.Name,
				Rarity:     optText(rarity(c.Rarity)),
				ImageUrl:   optText(imageURL(c.Image)),
			}
			if isSubset {
				card.LocalID, card.NumberSort = sub.number(c.LocalID)
				if !card.Rarity.Valid {
					card.Rarity = optText(sub.rarity)
				}
			}
			if err := q.UpsertCard(ctx, card); err != nil {
				return fmt.Errorf("upsert card %s: %w", c.ID, err)
			}
			printings := printingsOf(c)
			keys := make([]string, len(printings))
			for i, p := range printings {
				keys[i] = p.key
				usd, eur, dropped := pricesFor(c, p, len(printings) == 1)
				if dropped {
					rejected = append(rejected, c.ID+"/"+p.key)
				}
				if err := q.UpsertCardVariant(ctx, store.UpsertCardVariantParams{
					CardID: c.ID, Variant: p.key, SortOrder: p.sort,
					MarketPriceCents: usd, CardmarketPriceCents: eur,
				}); err != nil {
					return fmt.Errorf("upsert variant %s/%s: %w", c.ID, p.key, err)
				}
			}
			kept, err := q.DeleteStaleVariants(ctx, store.DeleteStaleVariantsParams{CardID: c.ID, Keep: keys})
			if err != nil {
				return fmt.Errorf("remove stale variants of %s: %w", c.ID, err)
			}
			for _, k := range kept {
				keptStale = append(keptStale, c.ID+"/"+k)
			}
		}
		if isSubset { // cards imported before subsets were merged have now moved
			if err := q.DeleteEmptySet(ctx, set.ID); err != nil {
				return fmt.Errorf("remove merged set %s: %w", set.ID, err)
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(keptStale) > 0 {
		s.logger.Warn("kept printings TCGdex no longer lists because collections track them",
			"set", set.ID, "count", len(keptStale), "printings", keptStale)
	}
	if len(rejected) > 0 {
		s.logger.Warn("dropped Cardmarket prices that disagree with TCGplayer by more than 5x",
			"set", set.ID, "count", len(rejected), "printings", rejected)
	}
	s.logger.Info("set synced", "set", set.ID, "into", target.ID, "cards", len(cards), "took", time.Since(start).Round(time.Millisecond).String())
	return nil
}

// SyncSeries imports every set in a series (e.g. "sv" for Scarlet & Violet),
// one set at a time. It stops at the first failure.
func (s *Syncer) SyncSeries(ctx context.Context, seriesID string) error {
	series, err := s.api.GetSeries(ctx, seriesID)
	if err != nil {
		return err
	}
	s.logger.Info("syncing series", "series", series.Name, "sets", len(series.Sets))
	for _, set := range series.Sets {
		if err := s.SyncSet(ctx, set.ID); err != nil {
			return fmt.Errorf("set %s: %w", set.ID, err)
		}
	}
	return nil
}

// number turns a subset card's "007" into "CC07", sorted after the main set.
func (sub subset) number(localID string) (string, pgtype.Int4) {
	n, err := strconv.Atoi(localID)
	if err != nil {
		return sub.prefix + localID, pgtype.Int4{Int32: subsetSortOffset, Valid: true}
	}
	return fmt.Sprintf("%s%02d", sub.prefix, n), pgtype.Int4{Int32: int32(subsetSortOffset + n), Valid: true}
}

func variantsOf(c tcgdex.Card) []string {
	var out []string
	if c.Variants.Normal {
		out = append(out, "normal")
	}
	if c.Variants.Holo {
		out = append(out, "holo")
	}
	if c.Variants.Reverse {
		out = append(out, "reverse")
	}
	if c.Variants.FirstEdition {
		out = append(out, "firstEdition")
	}
	if c.Variants.WPromo {
		out = append(out, "promo")
	}
	if len(out) == 0 { // every card has at least one printing
		out = append(out, "normal")
	}
	return out
}

// numberSort extracts the numeric part of a card number ("025" -> 25,
// "TG05" -> 10005); see noNumberSort for the full order.
func numberSort(localID string) pgtype.Int4 {
	digits := strings.TrimLeftFunc(localID, func(r rune) bool { return !unicode.IsDigit(r) })
	digits = strings.TrimRightFunc(digits, func(r rune) bool { return !unicode.IsDigit(r) })
	n, err := strconv.Atoi(digits)
	if err != nil {
		return pgtype.Int4{Int32: noNumberSort, Valid: true}
	}
	if prefix := len(localID) - len(strings.TrimLeftFunc(localID, func(r rune) bool { return !unicode.IsDigit(r) })); prefix > 0 {
		n += 10000
	}
	return pgtype.Int4{Int32: int32(n), Valid: true}
}

// rarity drops TCGdex's "None" placeholder, so it shows as no rarity.
func rarity(r string) string {
	if r == "None" {
		return ""
	}
	return r
}

func imageURL(base string) string {
	if base == "" {
		return ""
	}
	return base + "/high.webp"
}

func optText(s string) pgtype.Text {
	return pgtype.Text{String: s, Valid: s != ""}
}

func parseDate(s string) pgtype.Date {
	t, err := time.Parse("2006-01-02", s)
	if err != nil {
		return pgtype.Date{}
	}
	return pgtype.Date{Time: t, Valid: true}
}
