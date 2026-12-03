// Command prizepacks regenerates internal/catalog/prizepacks.json, the card
// lists of the Play! Pokémon Prize Pack series, from Bulbapedia (text
// available under CC BY-NC-SA 2.5). TCGdex has no prize pack sets, so the
// lists are kept in the repo and `api sync --prize-packs` matches each
// entry to its TCGdex card.
//
//	go run ./cmd/prizepacks > internal/catalog/prizepacks.json
//
// Add a new series to the series list below when Bulbapedia publishes it.
package main

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/theotheo95/binderdex/internal/catalog"
)

var series = []string{"One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}

// Bulbapedia set names TCGdex spells differently.
var setAliases = map[string]string{
	"SVE Basic Energies": "sve",
	"MEE":                "mee",
}

const userAgent = "binderdex-prizepacks/1.0 (open-source card collection app)"

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "prizepacks:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer) error {
	setIDs, err := tcgdexSetIDs(ctx)
	if err != nil {
		return err
	}
	data := catalog.PrizePackData{
		Source: "Bulbapedia, https://bulbapedia.bulbagarden.net (CC BY-NC-SA 2.5)",
	}
	for i, name := range series {
		page := fmt.Sprintf("Play! Pokémon Prize Pack Series %s (TCG)", name)
		text, err := wikitext(ctx, page)
		if err != nil {
			return fmt.Errorf("%s: %w", page, err)
		}
		pack, err := parse(text, setIDs)
		if err != nil {
			return fmt.Errorf("%s: %w", page, err)
		}
		pack.ID = fmt.Sprintf("pp%d", i+1)
		pack.Name = "Play! Pokémon Prize Pack Series " + name
		data.Series = append(data.Series, pack)
		fmt.Fprintf(os.Stderr, "%s: %d printings\n", pack.Name, len(pack.Cards))
		time.Sleep(time.Second) // be gentle with Bulbapedia
	}
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(data)
}

var (
	periodRe   = regexp.MustCompile(`\|period=([^\n]+)`)
	symbolRe   = regexp.MustCompile(`link=([^\]]+?) \(TCG\)\]\]\s*([^\s|]+)`)
	shortSetRe = regexp.MustCompile(`^\[\[([A-Z]+)\]\]\s*(\S+)$`)
	promoRe    = regexp.MustCompile(`^SWSH\d+$`)
	noteRe     = regexp.MustCompile(`\{\{tt\|.*?\}\}`)
	ordinalRe  = regexp.MustCompile(`(\d+)(st|nd|rd|th)`)
)

func parse(text string, setIDs map[string]string) (catalog.PrizePack, error) {
	var pack catalog.PrizePack
	if m := periodRe.FindStringSubmatch(text); m != nil {
		pack.ReleaseDate = parseDate(m[1])
	}
	for _, line := range entries(text) {
		f := splitFields(strings.TrimSuffix(strings.TrimPrefix(strings.TrimSpace(line), "{{Setlist/entry|"), "}}"))
		if len(f) < 7 {
			return pack, fmt.Errorf("unexpected entry %q", line)
		}
		card := catalog.PrizePackCard{
			Name: cardName(f[2]),
			Foil: strings.Contains(noteRe.ReplaceAllString(f[len(f)-1], ""), "Foil"),
		}
		num := strings.TrimSpace(f[0])
		switch {
		case num == "—": // an unnumbered basic Energy
		case promoRe.MatchString(num):
			card.Set, card.Number = "swshp", num
		default:
			var setName, n string
			if m := symbolRe.FindStringSubmatch(num); m != nil {
				setName, n = m[1], m[2]
			} else if m := shortSetRe.FindStringSubmatch(num); m != nil {
				setName, n = m[1], m[2]
			} else {
				return pack, fmt.Errorf("can't read the number in %q", line)
			}
			id, ok := setAliases[setName]
			if !ok {
				id, ok = setIDs[setName]
			}
			if !ok {
				return pack, fmt.Errorf("no TCGdex set named %q", setName)
			}
			card.Set, card.Number = id, strings.SplitN(n, "/", 2)[0]
		}
		pack.Cards = append(pack.Cards, card)
	}
	if len(pack.Cards) == 0 {
		return pack, fmt.Errorf("no cards found")
	}
	return pack, nil
}

// entries returns each {{Setlist/entry|...}} template, joining the ones
// that span several lines.
func entries(text string) []string {
	var out []string
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		if !strings.HasPrefix(lines[i], "{{Setlist/entry|") {
			continue
		}
		entry := lines[i]
		for strings.Count(entry, "{{") > strings.Count(entry, "}}") && i+1 < len(lines) {
			i++
			entry += " " + lines[i]
		}
		out = append(out, entry)
	}
	return out
}

// splitFields splits template arguments on "|" outside nested {{ }} and [[ ]].
func splitFields(s string) []string {
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(s); i++ {
		switch {
		case strings.HasPrefix(s[i:], "{{") || strings.HasPrefix(s[i:], "[["):
			depth++
			i++
		case strings.HasPrefix(s[i:], "}}") || strings.HasPrefix(s[i:], "]]"):
			depth--
			i++
		case s[i] == '|' && depth == 0:
			out = append(out, s[start:i])
			start = i + 1
		}
	}
	return append(out, s[start:])
}

var (
	tcgIDRe = regexp.MustCompile(`\{\{TCG ID\|[^|]+\|([^|}]+)`)
	linkRe  = regexp.MustCompile(`\[\[([^|\]]+?) \([^)]*\)\|`)
	tcgRe   = regexp.MustCompile(`\{\{TCG\|([^|}]+)`)
)

// cardName reads the card's name from {{TCG ID|Set|Name|...}},
// [[Name (Set 123)|...]] or {{TCG|Basic Grass Energy}}.
func cardName(field string) string {
	for _, re := range []*regexp.Regexp{tcgIDRe, linkRe, tcgRe} {
		if m := re.FindStringSubmatch(field); m != nil {
			return strings.TrimSpace(m[1])
		}
	}
	return strings.TrimSpace(field)
}

// parseDate reads "August 14th, 2025" or "November 9 2022".
func parseDate(s string) string {
	s = strings.ReplaceAll(ordinalRe.ReplaceAllString(strings.TrimSpace(s), "$1"), ",", "")
	t, err := time.Parse("January 2 2006", s)
	if err != nil {
		return ""
	}
	return t.Format("2006-01-02")
}

func wikitext(ctx context.Context, page string) (string, error) {
	u := "https://bulbapedia.bulbagarden.net/w/api.php?" + url.Values{
		"action": {"parse"}, "page": {page}, "prop": {"wikitext"}, "format": {"json"}, "formatversion": {"2"},
	}.Encode()
	var resp struct {
		Parse struct {
			Wikitext string `json:"wikitext"`
		} `json:"parse"`
		Error *struct {
			Info string `json:"info"`
		} `json:"error"`
	}
	if err := getJSON(ctx, u, &resp); err != nil {
		return "", err
	}
	if resp.Error != nil {
		return "", fmt.Errorf("bulbapedia: %s", resp.Error.Info)
	}
	return resp.Parse.Wikitext, nil
}

func tcgdexSetIDs(ctx context.Context) (map[string]string, error) {
	var sets []struct{ ID, Name string }
	if err := getJSON(ctx, "https://api.tcgdex.net/v2/en/sets", &sets); err != nil {
		return nil, err
	}
	ids := make(map[string]string, len(sets))
	for _, s := range sets {
		ids[s.Name] = s.ID
	}
	return ids, nil
}

func getJSON(ctx context.Context, u string, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("GET %s: status %d", u, resp.StatusCode)
	}
	return json.NewDecoder(resp.Body).Decode(out)
}
