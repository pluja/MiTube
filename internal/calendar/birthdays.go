package calendar

import (
	"regexp"
	"strconv"
	"strings"
)

type birthdayTitles struct{ born, one, many string }

var birthdays = map[string]birthdayTitles{
	"en": {"{name} is born", "{name} turns 1", "{name} turns {age}"},
	"es": {"Nace {name}", "{name} cumple 1 año", "{name} cumple {age} años"},
	"ca": {"Neix {name}", "{name} fa 1 any", "{name} fa {age} anys"},
	"it": {"Nasce {name}", "{name} compie 1 anno", "{name} compie {age} anni"},
	"fr": {"Bienvenue {name}", "{name} fête son premier anniversaire", "{name} fête ses {age} ans"},
	"de": {"{name} ist da", "{name} wird 1", "{name} wird {age}"},
	"pt": {"Nasce {name}", "{name} faz 1 ano", "{name} faz {age} anos"},
}

// Birthday titles someone's birthday: "Ana turns 6". Age 0 is being born.
func Birthday(name string, age int, lang string) string {
	titles, ok := birthdays[lang]
	if !ok {
		titles = birthdays["en"]
	}
	title := titles.many
	switch age {
	case 0:
		title = titles.born
	case 1:
		title = titles.one
	}
	return strings.NewReplacer("{name}", name, "{age}", strconv.Itoa(age)).Replace(title)
}

// Parts of words count ("Kindergeburtstag"), but not in Spanish: "cumplen"
// may be years married, and "aniversario" is an anniversary. It's a
// birthday in Portuguese, as "aniversari" is in Catalan and "anniversaire"
// in French, unless it's a wedding's.
var (
	birthdayWords        = regexp.MustCompile(`birthday|compleann|geburtstag|\bcumple(s|anos)?\b|\baniversaris?\b|\banniversaires?\b`)
	portugueseBirthday   = regexp.MustCompile(`\baniversarios?\b`)
	weddingAnniversaries = regexp.MustCompile(`\b(aniversari|aniversario|anniversaire)s? de (casament|casamento|noces|mariage)\b`)
)

// SaysBirthday: a folded text (words.Fold) in a library of lang mentions a
// birthday.
func SaysBirthday(text, lang string) bool {
	text = weddingAnniversaries.ReplaceAllString(text, "")
	return birthdayWords.MatchString(text) || lang == "pt" && portugueseBirthday.MatchString(text)
}
