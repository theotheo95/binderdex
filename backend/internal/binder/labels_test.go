package binder

import "testing"

func TestVariantLabel(t *testing.T) {
	for key, want := range map[string]string{
		"normal":                      "Normal",
		"holo":                        "Holo",
		"reverse":                     "Reverse Holo",
		"reverse-pokeball":            "Poké Ball Reverse Holo",
		"reverse-energy":              "Energy Symbol Reverse Holo",
		"reverse-team-rocket":         "Team Rocket Reverse Holo",
		"holo-cosmos":                 "Cosmos Holo",
		"metal-gold":                  "Gold Metal",
		"normal-league":               "League",
		"normal~worlds-2023~staff":    "Normal (Worlds 2023, Staff)",
		"holo~player-rewards-program": "Holo (Play! Pokémon)",
		"firstEdition":                "1st Edition",
	} {
		if got := VariantLabel(key); got != want {
			t.Errorf("VariantLabel(%q) = %q, want %q", key, got, want)
		}
	}
}
