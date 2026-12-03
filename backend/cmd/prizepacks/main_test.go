package main

import "testing"

// Entries in each format Bulbapedia's prize pack lists use.
const sample = `{{TCGPromoInfobox
|period=August 14th, 2025
}}
{{Setlist/entry|[[Image:SetSymbolJourney Together.png|x18px|link=Journey Together (TCG)]] 055/159|I|{{TCG ID|Journey Together|Iono's Kilowattrel|55}}|Lightning||Rare|Standard Set}}
{{Setlist/entry|[[Image:SetSymbolJourney Together.png|x18px|link=Journey Together (TCG)]] 111/159|I|{{TCG ID|Journey Together|Hop's Zacian ex|111|Hop
's Zacian}}{{ex}}|Metal||Double Rare|Standard Set Foil}}
{{Setlist/entry|SWSH111|E|[[Galarian Rapidash V (SWSH Promo 111)|Galarian Rapidash]]{{TCGV}}|Psychic||None|Standard Set Foil}}
{{Setlist/entry|[[MEE]] 001|—|{{TCG|Basic Grass Energy}}|Energy|Grass|None|Standard Set}}
{{Setlist/entry|—|—|{{TCG|Basic Fire Energy}}|Energy|Fire|None|Standard Set Foil}}
{{Setlist/entry|[[Image:SetSymbolPhantasmal Flames.png|x18px|link=Phantasmal Flames (TCG)]] 017/094|I|{{TCG ID|Phantasmal Flames|Reshiram|17}}|Fire||Rare|Standard Set {{tt|*|Erroneously listed as Standard Set Foil on the official setlist.}}}}
`

func TestParse(t *testing.T) {
	pack, err := parse(sample, map[string]string{"Journey Together": "sv09", "Phantasmal Flames": "me02"})
	if err != nil {
		t.Fatal(err)
	}
	if pack.ReleaseDate != "2025-08-14" {
		t.Errorf("release date = %q", pack.ReleaseDate)
	}
	want := []string{
		"sv09 055 Iono's Kilowattrel false",
		"sv09 111 Hop's Zacian ex true",
		"swshp SWSH111 Galarian Rapidash V true",
		"mee 001 Basic Grass Energy false",
		"  Basic Fire Energy true",
		"me02 017 Reshiram false", // the note mentions "Foil"; the finish doesn't
	}
	if len(pack.Cards) != len(want) {
		t.Fatalf("got %d cards, want %d: %+v", len(pack.Cards), len(want), pack.Cards)
	}
	for i, c := range pack.Cards {
		got := c.Set + " " + c.Number + " " + c.Name + " " + map[bool]string{true: "true", false: "false"}[c.Foil]
		if got != want[i] {
			t.Errorf("card %d = %q, want %q", i, got, want[i])
		}
	}
}

func TestParseUnknownSet(t *testing.T) {
	if _, err := parse(sample, map[string]string{}); err == nil {
		t.Error("want an error for a set TCGdex doesn't know")
	}
}
