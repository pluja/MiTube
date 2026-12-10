package words

import (
	"slices"
	"strings"
	"unicode/utf8"
)

// Text is folded text (see Fold) that still knows where it lost an
// apostrophe between two letters, so that "aniversari" and "laniversari"
// are both words of "l'aniversari", and "maya" one of "Maya's".
type Text struct {
	folded string
	joints []int // byte offsets in folded where an apostrophe was
}

func NewText(s string) Text {
	var folded strings.Builder
	folded.Grow(len(s)) // folding seldom lengthens text, and the text keeps any room left
	var joints []int
	for _, part := range strings.FieldsFunc(s, isApostrophe) {
		part = Fold(part)
		before, _ := utf8.DecodeLastRuneInString(folded.String())
		after, _ := utf8.DecodeRuneInString(part)
		if isWord(before) && isWord(after) {
			joints = append(joints, folded.Len())
		}
		folded.WriteString(part)
	}
	return Text{folded: folded.String(), joints: joints}
}

// Match is how a word is found in a text.
type Match int

const (
	Missing Match = iota
	Start         // some word starts with it
	Whole         // it is a word of the text
)

// Match looks for word, folded, at the start of the text's words, never
// inside one: "mar" is a whole word of "mar i muntanya", the start of
// "Marta", and missing from "tomar".
func (t Text) Match(word string) Match {
	found := Missing
	for from := 0; word != "" && found != Whole; {
		i := strings.Index(t.folded[from:], word)
		if i < 0 {
			break
		}
		i += from
		from = i + 1
		switch {
		case !t.splits(i):
		case t.splits(i + len(word)):
			found = Whole
		default:
			found = Start
		}
	}
	return found
}

// Has is words.Has on the text as Fold leaves it, where an apostrophe
// joins words: "Cap d'Any" has "cap dany", not "any".
func (t Text) Has(phrase string) bool { return Has(t.folded, phrase) }

// splits: offset i of the folded text isn't inside a word.
func (t Text) splits(i int) bool {
	before, _ := utf8.DecodeLastRuneInString(t.folded[:i])
	after, _ := utf8.DecodeRuneInString(t.folded[i:])
	if !isWord(before) || !isWord(after) {
		return true
	}
	_, joint := slices.BinarySearch(t.joints, i)
	return joint
}
