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
	CardCount   struct {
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
