package calendar

import (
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

// Parts of words, so "Kindergeburtstag" and "cumpleanos" count.
var birthdayWords = []string{"birthday", "cumple", "aniversari", "anniversaire", "compleann", "geburtstag"}

// SaysBirthday: a folded text (words.Fold) mentions a birthday.
func SaysBirthday(text string) bool {
	for _, w := range birthdayWords {
		if strings.Contains(text, w) {
			return true
		}
	}
	return false
}
