package library

import (
	"slices"
	"strings"

	"mitube/internal/words"
)

// Where search finds a word, from the most telling place to the least.
const (
	inTitle  = iota
	inLabels // people, tags and place
	inNotes  // description, who filmed it and camera
	inSpeech // the subtitles
	searchTiers
)

// tierPoints is what a search word counts for, found at the start of a
// word in each tier. As a whole word it counts three times as much, so a
// search for "mar" (the sea) puts "Mar" well before "Marta".
var tierPoints = [searchTiers]int{8, 4, 2, 1}

const wholeWord = 3

// searchText is a video's text folded and ready to search, made when the
// video is indexed or changed rather than on every search.
type searchText [searchTiers]words.Text

// indexDetails: caller holds l.mu or owns v. The subtitles are indexed
// with loadTranscript, as reading them is slow.
func (v *Video) indexDetails() {
	v.search[inTitle] = words.NewText(v.Title)
	v.search[inLabels] = words.NewText(spaced(v.People, v.Tags, []string{v.Place}))
	v.search[inNotes] = words.NewText(spaced([]string{v.Description}, v.Authors, []string{v.Camera}))
}

func spaced(lists ...[]string) string { return strings.Join(slices.Concat(lists...), " ") }

// score is what word, folded, counts for: the best of where it starts a
// word of the text, or 0.
func (s *searchText) score(word string) int {
	best := 0
	for tier, text := range s {
		switch text.Match(word) {
		case words.Whole: // no later tier can do better
			return max(best, tierPoints[tier]*wholeWord)
		case words.Start:
			best = max(best, tierPoints[tier])
		}
	}
	return best
}

// written: some form of a word, folded, starts a word of the video's own
// text, what's said in it aside.
func (s *searchText) written(forms ...string) bool {
	for _, text := range s[:inSpeech] {
		if slices.ContainsFunc(forms, func(word string) bool { return text.Match(word) != words.Missing }) {
			return true
		}
	}
	return false
}

// writtenPhrase: phrase is whole words of the video's own text, what's
// said in it aside.
func (s *searchText) writtenPhrase(phrase string) bool {
	return slices.ContainsFunc(s[:inSpeech], func(text words.Text) bool { return text.Has(phrase) })
}

// hasAll: every phrase is whole words of one tier or another.
func (s *searchText) hasAll(phrases []string) bool {
	for _, p := range phrases {
		if !slices.ContainsFunc(s[:], func(text words.Text) bool { return text.Has(p) }) {
			return false
		}
	}
	return true
}

// titleScore counts the phrases the title says; elsewhere they only let a
// video filmed at another time match.
func (s *searchText) titleScore(phrases []string) int {
	score := 0
	for _, p := range phrases {
		if s[inTitle].Has(p) {
			score += tierPoints[inTitle] * wholeWord
		}
	}
	return score
}
