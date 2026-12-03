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

// Binder order of printings for the same card number.
var variantOrder = map[string]int16{
	"normal": 1, "holo": 2, "reverse": 3, "firstEdition": 4, "pokeball": 5, "masterball": 6, "promo": 7,
}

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

// SyncSet fetches one set and all its cards, then writes them in a single transaction.
func (s *Syncer) SyncSet(ctx context.Context, setID string) error {
	start := time.Now()
	set, err := s.api.GetSet(ctx, setID)
	if err != nil {
		return err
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

	var rejected []string // printings whose Cardmarket price failed the cross-check
	err = pgx.BeginFunc(ctx, s.pool, func(tx pgx.Tx) error {
		rejected = nil
		q := store.New(tx)
		if err := q.UpsertSet(ctx, store.UpsertSetParams{
			ID:           set.ID,
			Name:         set.Name,
			Series:       set.Serie.Name,
			ReleaseDate:  parseDate(set.ReleaseDate),
			PrintedTotal: int32(set.CardCount.Official),
			Total:        int32(set.CardCount.Total),
			LogoUrl:      optText(set.Logo),
			SymbolUrl:    optText(set.Symbol),
		}); err != nil {
			return fmt.Errorf("upsert set: %w", err)
		}
		for _, c := range cards {
			if err := q.UpsertCard(ctx, store.UpsertCardParams{
				ID:         c.ID,
				SetID:      set.ID,
				LocalID:    c.LocalID,
				NumberSort: numberSort(c.LocalID),
				Name:       c.Name,
				Rarity:     optText(c.Rarity),
				ImageUrl:   optText(imageURL(c.Image)),
			}); err != nil {
				return fmt.Errorf("upsert card %s: %w", c.ID, err)
			}
			printings := variantsOf(c)
			for _, v := range printings {
				usd, eur, dropped := pricesFor(c, v, printings)
				if dropped {
					rejected = append(rejected, c.ID+"/"+v)
				}
				if err := q.UpsertCardVariant(ctx, store.UpsertCardVariantParams{
					CardID: c.ID, Variant: v, SortOrder: variantOrder[v],
					MarketPriceCents: usd, CardmarketPriceCents: eur,
				}); err != nil {
					return fmt.Errorf("upsert variant %s/%s: %w", c.ID, v, err)
				}
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	if len(rejected) > 0 {
		s.logger.Warn("dropped Cardmarket prices that disagree with TCGplayer by more than 5x",
			"set", set.ID, "count", len(rejected), "printings", rejected)
	}
	s.logger.Info("set synced", "set", set.ID, "cards", len(cards), "took", time.Since(start).Round(time.Millisecond).String())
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

// numberSort extracts the numeric part of a card number ("025" -> 25, "TG05" -> 5).
// Letter-prefixed subsets sort after the main set via an offset per prefix length.
func numberSort(localID string) pgtype.Int4 {
	digits := strings.TrimLeftFunc(localID, func(r rune) bool { return !unicode.IsDigit(r) })
	digits = strings.TrimRightFunc(digits, func(r rune) bool { return !unicode.IsDigit(r) })
	n, err := strconv.Atoi(digits)
	if err != nil {
		return pgtype.Int4{}
	}
	if prefix := len(localID) - len(strings.TrimLeftFunc(localID, func(r rune) bool { return !unicode.IsDigit(r) })); prefix > 0 {
		n += 10000
	}
	return pgtype.Int4{Int32: int32(n), Valid: true}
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
