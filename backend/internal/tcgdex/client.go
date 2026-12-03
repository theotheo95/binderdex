// Package tcgdex is a small client for the public TCGdex API (https://tcgdex.dev).
package tcgdex

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

const DefaultBaseURL = "https://api.tcgdex.net/v2/en"

type Client struct {
	baseURL string
	http    *http.Client
}

func NewClient(baseURL string) *Client {
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	return &Client{baseURL: baseURL, http: &http.Client{Timeout: 15 * time.Second}}
}

type Set struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	ReleaseDate string `json:"releaseDate"`
	Logo        string `json:"logo"`
	Symbol      string `json:"symbol"`
	// Abbreviation.Official is the set code printed on cards, e.g. "JTG".
	Abbreviation struct {
		Official string `json:"official"`
	} `json:"abbreviation"`
	CardCount struct {
		Official int `json:"official"`
		Total    int `json:"total"`
	} `json:"cardCount"`
	Serie struct {
		Name string `json:"name"`
	} `json:"serie"`
	Cards []CardBrief `json:"cards"`
}

type CardBrief struct {
	ID      string `json:"id"`
	LocalID string `json:"localId"`
	Name    string `json:"name"`
	Image   string `json:"image"`
}

type Card struct {
	CardBrief
	Rarity   string `json:"rarity"`
	Variants struct {
		Normal       bool `json:"normal"`
		Holo         bool `json:"holo"`
		Reverse      bool `json:"reverse"`
		FirstEdition bool `json:"firstEdition"`
		WPromo       bool `json:"wPromo"`
	} `json:"variants"`
	// Every physical printing, including special foils (Poké Ball reverse,
	// Cosmos holo...) and stamped promos, each with its own prices.
	VariantsDetailed []Variant `json:"variants_detailed"`
	Pricing          Pricing   `json:"pricing"`
}

// Variant is one printing of a card.
type Variant struct {
	Type   string   `json:"type"`  // normal, holo, reverse, metal, lenticular...
	Size   string   `json:"size"`  // standard or jumbo
	Foil   string   `json:"foil"`  // pokeball, masterball, cosmos, energy...; empty for the plain finish
	Stamps []string `json:"stamp"` // e.g. player-rewards-program, staff, pre-release
	// Marketplace product IDs; a special printing with its own IDs has its
	// own prices, otherwise it shares the plain card's.
	ThirdParty struct {
		Cardmarket int `json:"cardmarket"`
		TCGPlayer  int `json:"tcgplayer"`
	} `json:"thirdParty"`
	Pricing Pricing `json:"pricing"`
}

type Pricing struct {
	// TCGplayer prices in USD, keyed by finish: "normal", "holofoil",
	// "reverse-holofoil", "1stEditionHolofoil", ...
	TCGPlayer map[string]json.RawMessage `json:"tcgplayer"`
	// Cardmarket prices in EUR: "trend", "avg30", ... for the card, and
	// the same with a "-holo" suffix for its reverse holo.
	Cardmarket map[string]json.RawMessage `json:"cardmarket"`
}

// CardmarketPriceCents returns a Cardmarket price field (e.g. "trend" or
// "trend-holo") in euro cents. Zero means "no price" on Cardmarket.
func (p Pricing) CardmarketPriceCents(field string) (int32, bool) {
	raw, ok := p.Cardmarket[field]
	if !ok {
		return 0, false
	}
	var price *float64
	if err := json.Unmarshal(raw, &price); err != nil || price == nil || *price <= 0 {
		return 0, false
	}
	return int32(*price*100 + 0.5), true
}

type tcgplayerPrice struct {
	MarketPrice *float64 `json:"marketPrice"`
}

// MarketPriceCents returns the TCGplayer market price for a finish, in cents.
func (p Pricing) MarketPriceCents(finish string) (int32, bool) {
	raw, ok := p.TCGPlayer[finish]
	if !ok {
		return 0, false
	}
	var tp tcgplayerPrice
	if err := json.Unmarshal(raw, &tp); err != nil || tp.MarketPrice == nil {
		return 0, false
	}
	return int32(*tp.MarketPrice*100 + 0.5), true
}

// Shorthands for the card-level prices.
func (c Card) CardmarketPriceCents(field string) (int32, bool) {
	return c.Pricing.CardmarketPriceCents(field)
}
func (c Card) MarketPriceCents(finish string) (int32, bool) {
	return c.Pricing.MarketPriceCents(finish)
}

type Series struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Sets []struct {
		ID string `json:"id"`
	} `json:"sets"`
}

func (c *Client) GetSeries(ctx context.Context, id string) (Series, error) {
	var s Series
	err := c.get(ctx, "/series/"+url.PathEscape(id), &s)
	return s, err
}

func (c *Client) GetSet(ctx context.Context, id string) (Set, error) {
	var s Set
	err := c.get(ctx, "/sets/"+url.PathEscape(id), &s)
	return s, err
}

func (c *Client) GetCard(ctx context.Context, id string) (Card, error) {
	var card Card
	err := c.get(ctx, "/cards/"+url.PathEscape(id), &card)
	return card, err
}

func (c *Client) get(ctx context.Context, path string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+path, nil)
	if err != nil {
		return err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("tcgdex GET %s: %w", path, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("tcgdex GET %s: status %d", path, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
