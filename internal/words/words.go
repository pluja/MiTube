// Package words normalizes text for searching, the same way everywhere.
package words

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// Fold makes "Cap d'Any" match "cap dany", "cumpleaños" match "cumpleanos"
// and "Saint-Jean" match "saint jean".
func Fold(s string) string {
	return strings.Map(func(r rune) rune {
		switch r {
		case '\'', '’', '·': // "New Year's", "col·legi"
			return -1
		case '-', '_':
			return ' '
		}
		if plain, ok := unaccented[r]; ok {
			return plain
		}
		return r
	}, strings.ToLower(s))
}

var unaccented = func() map[rune]rune {
	m := map[rune]rune{}
	for plain, accented := range map[rune]string{
		'a': "àáâãäåāăą", 'c': "çćč", 'e': "èéêëēėęě", 'i': "ìíîïīį", 'n': "ñń",
		'o': "òóôõöøō", 'u': "ùúûüūů", 'y': "ýÿ", 's': "śš", 'z': "źżž", 'l': "ł",
	} {
		for _, r := range accented {
			m[r] = plain
		}
	}
	return m
}()

// Has matches whole words only: text and phrase are folded already, and
// punctuation around the phrase doesn't matter.
func Has(text, phrase string) bool {
	if phrase == "" {
		return false
	}
	for from := 0; ; {
		i := strings.Index(text[from:], phrase)
		if i < 0 {
			return false
		}
		i += from
		prev, _ := utf8.DecodeLastRuneInString(text[:i])
		next, _ := utf8.DecodeRuneInString(text[i+len(phrase):])
		if (i == 0 || !isWord(prev)) && (i+len(phrase) == len(text) || !isWord(next)) {
			return true
		}
		from = i + 1
	}
}

func isWord(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }
