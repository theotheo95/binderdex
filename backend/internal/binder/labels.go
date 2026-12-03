package binder

import "strings"

// VariantLabel names a printing for people: "reverse-pokeball" is
// "Poké Ball Reverse Holo", "holo-cosmos" is "Cosmos Holo", "normal" is
// "Normal". Stamps follow in parentheses: "Normal (Worlds 2023, Staff)".
func VariantLabel(key string) string {
	key, stampPart, _ := strings.Cut(key, "~")
	typ, foil, _ := strings.Cut(key, "-")

	label := typeLabels[typ]
	if label == "" {
		label = titleWords(typ)
	}
	if foil != "" {
		f := foilLabels[foil]
		if f == "" {
			f = titleWords(foil)
		}
		switch typ {
		case "normal": // a non-holo with a special finish: "League"
			label = f
		case "holo":
			label = f + " Holo"
		default:
			label = f + " " + label
		}
	}
	if stampPart != "" {
		var stamps []string
		for _, s := range strings.Split(stampPart, "~") {
			stamps = append(stamps, stampLabel(s))
		}
		label += " (" + strings.Join(stamps, ", ") + ")"
	}
	return label
}

var typeLabels = map[string]string{
	"normal": "Normal", "holo": "Holo", "reverse": "Reverse Holo",
	"firstEdition": "1st Edition", "promo": "Promo",
	"pokeball": "Poké Ball Reverse Holo", "masterball": "Master Ball Reverse Holo", // pre-2026 keys
}

var foilLabels = map[string]string{
	"pokeball": "Poké Ball", "masterball": "Master Ball", "duskball": "Dusk Ball",
	"friendball": "Friend Ball", "loveball": "Love Ball", "quickball": "Quick Ball",
	"energy": "Energy Symbol", "team-rocket": "Team Rocket",
}

var stampLabels = map[string]string{
	"player-rewards-program": "Play! Pokémon", "pre-release": "Prerelease",
	"pokemon-center": "Pokémon Center", "gamestop": "GameStop", "eb-games": "EB Games",
	"top-eight": "Top 8", "top-sixteen": "Top 16", "top-thirty-two": "Top 32",
}

func stampLabel(s string) string {
	if l, ok := stampLabels[s]; ok {
		return l
	}
	return titleWords(s)
}

// titleWords turns "worlds-2023" into "Worlds 2023".
func titleWords(s string) string {
	words := strings.FieldsFunc(s, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}
	return strings.Join(words, " ")
}
