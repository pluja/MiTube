package calendar

import (
	"fmt"
	"strconv"
	"testing"
	"time"

	"mitube/internal/words"
)

func d(s string) time.Time { t, _ := time.Parse(time.DateOnly, s); return t }

func TestMatch(t *testing.T) {
	for _, c := range []struct {
		query, rest string
		in, out     []string
	}{
		{"Christmas 2002", "", []string{"2002-12-20", "2002-12-25", "2003-01-05"}, []string{"2002-12-10", "2003-12-25", "2001-12-25"}},
		{"Semana Santa 2009", "", []string{"2009-04-05", "2009-04-13"}, []string{"2009-03-29", "2010-04-01"}},
		{"Nadal a casa l'àvia", "a casa lavia", []string{"1999-12-24", "2020-01-02"}, []string{"2020-02-01"}},
		{"nit de nadal", "", []string{"2010-12-24"}, []string{"2010-12-25"}},
		{"Cap d'Any 2010", "", []string{"2010-01-01"}, []string{"2010-12-31"}},
		{"verano 2015 playa", "playa", []string{"2015-07-10"}, []string{"2015-10-01", "2016-07-10"}},
		{"agosto 2015", "", []string{"2015-08-01", "2015-08-31"}, []string{"2015-09-01"}},
		{"Weihnachten", "", []string{"1995-12-24"}, []string{"1995-11-24"}},
		{"Pâques", "", []string{"2024-03-31"}, []string{"2024-04-14"}},
		{"Oktoberfest 2023", "", []string{"2023-09-16", "2023-10-03"}, []string{"2023-10-04"}},
		{"thanksgiving 2024", "", []string{"2024-11-28"}, []string{"2024-11-21"}},
		{"2009", "", []string{"2009-06-01"}, []string{"2010-06-01"}},
		{"winter 2010", "", []string{"2010-02-01", "2010-12-25"}, []string{"2010-07-01"}},
	} {
		rest, _, when := Match(words.Fold(c.query))
		if rest != c.rest || when == nil {
			t.Errorf("%q: rest %q, when nil: %v", c.query, rest, when == nil)
			continue
		}
		for _, s := range c.in {
			if !when(d(s)) {
				t.Errorf("%q should include %s", c.query, s)
			}
		}
		for _, s := range c.out {
			if when(d(s)) {
				t.Errorf("%q should not include %s", c.query, s)
			}
		}
	}
	if _, _, when := Match("beach day"); when != nil {
		t.Error("no occasion, no date filter")
	}
}

func TestName(t *testing.T) {
	for _, c := range []struct{ date, lang, want string }{
		{"2003-01-03", "en", "Christmas 2002"},
		{"2002-12-24", "es", "Nochebuena 2002"},
		{"2009-04-10", "es", "Semana Santa 2009"}, // Good Friday: Spanish says Semana Santa…
		{"2009-04-10", "de", "Ostern 2009"},       // …German says Easter
		{"2009-04-23", "ca", "Sant Jordi 2009"},
		{"2009-04-23", "en", ""}, // not an English-speaking occasion
		{"2015-08-15", "it", "Ferragosto 2015"},
		{"2015-07-20", "en", ""}, // just summer: no title from it
	} {
		got := ""
		if name, y, ok := Name(d(c.date), c.lang); ok {
			got = name + " " + strconv.Itoa(y)
		}
		if got != c.want {
			t.Errorf("%s in %s: %q, want %q", c.date, c.lang, got, c.want)
		}
	}
}

func TestLongDate(t *testing.T) {
	for lang, want := range map[string]string{
		"en": "14 August 2009", "es": "14 de agosto de 2009", "ca": "14 d'agost de 2009",
		"it": "14 agosto 2009", "fr": "14 août 2009", "de": "14. August 2009", "pt": "14 de agosto de 2009",
	} {
		if got := LongDate(d("2009-08-14"), lang); got != want {
			t.Errorf("%s: %q, want %q", lang, got, want)
		}
	}
}

func TestEaster(t *testing.T) {
	for y, want := range map[int]string{2002: "2002-03-31", 2009: "2009-04-12", 2024: "2024-03-31", 2038: "2038-04-25"} {
		if got := easterSunday(y).Format(time.DateOnly); got != want {
			t.Errorf("Easter %d: %s, want %s", y, got, want)
		}
	}
}

func TestMentioned(t *testing.T) {
	for _, c := range []struct{ text, from, to, want string }{
		{"dinar de nadal", "1996-01-01", "1996-12-31", "Christmas 1996"},
		{"nit de nadal a casa", "1996-01-01", "1996-12-31", "Christmas 1996"}, // Christmas Eve is part of Christmas
		{"nadal", "1997-01-01", "1997-01-31", "Christmas 1996"},
		{"semana_santa en la playa", "1996-01-01", "1996-12-31", "Holy Week 1996"},
		{"carnaval escola", "1996-02-01", "1996-02-29", "Carnival 1996"},
		{"estiu a la platja", "1996-01-01", "1996-12-31", ""}, // a season says too little
		{"agost", "1996-01-01", "1996-12-31", ""},             // and so does a month
		{"dinar de nadal", "1996-08-10", "1996-08-10", ""},    // not when it was filmed
		{"nadal", "1975-01-01", "1982-12-31", ""},             // which one?
	} {
		got := ""
		if day, ok := Mentioned(words.Fold(c.text), d(c.from), d(c.to)); ok {
			name, year, _ := Broad(day, "en")
			got = name + " " + strconv.Itoa(year)
		}
		if got != c.want {
			t.Errorf("%q in %s–%s: %q, want %q", c.text, c.from, c.to, got, c.want)
		}
	}
}

func TestBirthday(t *testing.T) {
	for _, c := range []struct {
		age        int
		lang, want string
	}{
		{6, "en", "Ana turns 6"}, {1, "es", "Ana cumple 1 año"}, {6, "es", "Ana cumple 6 años"}, {6, "ca", "Ana fa 6 anys"},
		{1, "fr", "Ana fête son premier anniversaire"}, {6, "de", "Ana wird 6"}, {0, "it", "Nasce Ana"}, {6, "xx", "Ana turns 6"},
	} {
		if got := Birthday("Ana", c.age, c.lang); got != c.want {
			t.Errorf("%d in %s: %q, want %q", c.age, c.lang, got, c.want)
		}
	}
	for _, c := range []struct {
		text, lang string
		want       bool
	}{
		{"cumpleanos de ana", "es", true}, {"cumple de ana", "es", true}, {"kindergeburtstag", "de", true},
		{"aniversari de la mia", "ca", true}, {"ana s 5th birthday", "en", true}, {"buon compleanno", "it", true},
		{"joyeux anniversaire", "fr", true}, {"aniversario da maria", "pt", true},
		{"dia de reis", "ca", false}, {"la boda", "es", false}, {"cumplir", "es", false},
		// Anniversaries: Spanish has a word of its own; the others' is their birthday's.
		{"50 aniversario de pepe y carmen", "es", false}, {"pepe y carmen cumplen 50 anos de casados", "es", false},
		{"aniversari de casament dels avis", "ca", false}, {"anniversaire de mariage", "fr", false},
		{"aniversario de casamento", "pt", false},
		// As titles are typed: "l'" and "d'" lose their apostrophe in folding.
		{"L'anniversaire de Léa", "fr", true}, {"Fête d'anniversaire de Paul", "fr", true},
		{"L'aniversari de la Mia", "ca", true}, {"Festa d'aniversari de l'Àlex", "ca", true},
		{"La cumpleañera", "es", true}, {"A aniversariante", "pt", true},
		{"L'aniversari de casament", "ca", false}, {"L'anniversaire de mariage", "fr", false},
	} {
		if got := SaysBirthday(words.Fold(c.text), c.lang); got != c.want {
			t.Errorf("SaysBirthday(%q, %s) = %v", c.text, c.lang, got)
		}
	}
}

func TestThemes(t *testing.T) {
	for _, c := range []struct{ day, lang, want string }{
		{"2026-12-15", "en", "[Christmas December]"}, // Christmas starts within a week
		{"2026-12-09", "en", "[December]"},
		{"2026-10-26", "en", "[Halloween October]"},
		{"2026-07-20", "es", "[Verano Julio]"},
		{"2026-07-20", "xx", "[Summer July]"},
	} {
		if got := fmt.Sprint(Themes(d(c.day), c.lang)); got != c.want {
			t.Errorf("%s in %s: %s, want %s", c.day, c.lang, got, c.want)
		}
	}
}
