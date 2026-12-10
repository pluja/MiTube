package words

import (
	"strings"
	"testing"
)

func TestHas(t *testing.T) {
	for _, c := range []struct {
		text, phrase string
		want         bool
	}{
		{"christmas, 2002", "christmas", true},
		{"merry christmas!", "christmas", true},
		{"christmas 2002", "christmas 2002", true},
		{"christmases", "christmas", false},
		{"a christmassy day", "christmas", false},
		{"xchristmas christmas", "christmas", true},
		{"cumpleanos de maya", "maya", true},
		{"anything", "", false},
	} {
		if got := Has(c.text, c.phrase); got != c.want {
			t.Errorf("Has(%q, %q) = %v", c.text, c.phrase, got)
		}
	}
}

func TestSplit(t *testing.T) {
	if got := strings.Join(Split(Fold("Maya, Leo & the dog: 1996-97!")), "|"); got != "maya|leo|the|dog|1996|97" {
		t.Errorf("Split: %s", got)
	}
}

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       Match
	}{
		{"Mar i muntanya", "mar", Whole},
		{"Marta", "mar", Start},
		{"tomar el sol", "mar", Missing},
		{"tomar, mar", "mar", Whole},
		{"Marta i el mar", "mar", Whole},
		{"José", "jose", Whole},
		{"Cumpleaños", "cumple", Start},
		{"L'aniversari de la Mia", "aniversari", Whole},
		{"L'aniversari de la Mia", "laniversari", Whole},
		{"L'aniversari de la Mia", "aniver", Start},
		{"L'aniversari de la Mia", "niversari", Missing},
		{"Maya’s party", "maya", Whole},
		{"Maya's party", "mayas", Whole},
		{"rock 'n' roll", "n", Whole},
		{"Saint-Jean", "jean", Whole},
		{"Summer '96", "96", Whole},
		{"Summer 1996", "96", Missing},
		{"Summer 1996", "199", Start},
		{"col·legi", "legi", Missing},
		{"col·legi", "collegi", Whole},
		{"", "mar", Missing},
		{"mar", "", Missing},
	} {
		if got := NewText(c.text).Match(c.word); got != c.want {
			t.Errorf("NewText(%q).Match(%q) = %v, want %v", c.text, c.word, got, c.want)
		}
	}
}

func TestTextHasPhrasesAsFolded(t *testing.T) {
	text := NewText("Nit de Cap d'Any")
	if !text.Has("cap dany") || text.Has("any") {
		t.Error("a phrase is found as Fold leaves the text: an apostrophe joins its words")
	}
}

// macOS writes an accent apart from its letter in file and folder names.
func TestFoldDropsCombiningAccents(t *testing.T) {
	if got := Fold("Nu\u0301ria Pen\u0303a"); got != "nuria pena" {
		t.Errorf("Fold: %q", got)
	}
}

func TestElided(t *testing.T) {
	for search, want := range map[string]string{
		"Maya's birthday":       "mayas:maya",
		"L’anniversaire de Léo": "lanniversaire:anniversaire",
		"Cap d'Any":             "dany:any",
		"O'Brien":               "obrien:brien",
		"aujourd'hui":           "", // two words, neither elided
		"rock'n'roll":           "",
		"it's":                  "",
		"Summer '96":            "",
		"birthday":              "",
	} {
		var got []string
		for word, part := range Elided(search) {
			got = append(got, word+":"+part)
		}
		if strings.Join(got, " ") != want {
			t.Errorf("Elided(%q) = %v, want %q", search, got, want)
		}
	}
}
