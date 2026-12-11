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
	lines  []int // byte offsets in folded where each line starts, for a text made by NewLines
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

// NewLines is NewText of lines one after another, which also knows where
// each line starts, to tell on which one a word is (see LinesWith).
func NewLines(lines []string) Text {
	t := NewText(strings.Join(lines, " "))
	t.lines = make([]int, len(lines))
	start := 0
	for i, line := range lines {
		t.lines[i] = start
		start += len(Fold(line)) + len(" ") // the text is folded rune by rune, apostrophes left out
	}
	return t
}

// Elided maps the words of s an apostrophe joins, folded, to their one
// part longer than two letters: "mayas" of "Maya's" to "maya",
// "lanniversaire" of "l'anniversaire" to "anniversaire". The short parts
// are an elided article or a possessive, which a text may leave out. A
// word of two long parts ("aujourd'hui") is only itself.
func Elided(s string) map[string]string {
	t := NewText(s)
	out := map[string]string{}
	end := 0
	for _, word := range Split(t.folded) {
		start := end + strings.Index(t.folded[end:], word)
		end = start + len(word)
		var long []string
		from := start
		for _, cut := range append(t.jointsWithin(start, end), end) {
			if part := t.folded[from:cut]; utf8.RuneCountInString(part) > 2 {
				long = append(long, part)
			}
			from = cut
		}
		if len(long) == 1 && long[0] != word {
			out[word] = long[0]
		}
	}
	return out
}

func (t Text) jointsWithin(start, end int) []int {
	from, _ := slices.BinarySearch(t.joints, start+1)
	to, _ := slices.BinarySearch(t.joints, end)
	return slices.Clone(t.joints[from:to])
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

// LinesWith lists the lines on which word, folded, starts a word of the
// text (see Match), in order. The text is made by NewLines.
func (t Text) LinesWith(word string) []int {
	return t.linesWhere(word, t.splits)
}

// LinesHaving lists the lines on which phrase, folded, starts as whole
// words (see Has), in order. The text is made by NewLines.
func (t Text) LinesHaving(phrase string) []int {
	return t.linesWhere(phrase, func(at int) bool { return wholeAt(t.folded, phrase, at) })
}

// linesWhere lists the lines on which needle is found where found says it
// counts, each once.
func (t Text) linesWhere(needle string, found func(at int) bool) []int {
	var lines []int
	for from := 0; needle != "" && len(t.lines) > 0; {
		i := strings.Index(t.folded[from:], needle)
		if i < 0 {
			break
		}
		i += from
		if !found(i) {
			from = i + 1
			continue
		}
		line, _ := slices.BinarySearch(t.lines, i+1) // the first line starting after it
		lines = append(lines, line-1)
		if line == len(t.lines) {
			break
		}
		from = t.lines[line]
	}
	return lines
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
