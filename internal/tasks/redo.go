package tasks

import (
	"mitube/internal/library"
	"mitube/internal/subtitles"
	"mitube/internal/usererr"
)

// Which subtitles to redo.
const (
	olderSubtitles = "older" // made before subtitles got cleaner
	allSubtitles   = "all"
)

func whichSubtitlesOption() Option {
	return Option{ID: "which", Title: "Which subtitles", Choices: []Choice{
		{olderSubtitles, "Made before " + cleanerDay() + ", when subtitles got cleaner"},
		{allSubtitles, "All"},
	}}
}

func cleanerDay() string { return subtitles.Cleaner.Format("2 Jan 2006") }

func redoOptions(subs *subtitles.Service) func(Options) (Options, error) {
	language := languageOf(subs)
	return func(o Options) (Options, error) {
		checked, err := language(o)
		if err != nil {
			return Options{}, err
		}
		switch o.Which {
		case "", olderSubtitles:
			checked.Which = olderSubtitles
		case allSubtitles:
			checked.Which = allSubtitles
		default:
			return Options{}, usererr.Error("Pick which subtitles to redo.")
		}
		return checked, nil
	}
}

// redoable: a redo would undo what someone fixed by hand in the others.
func redoable(v library.Video) bool { return subtitles.Redoable(v) && !v.SubtitlesEdited }

func fixedByHand(v library.Video) bool { return subtitles.Redoable(v) && v.SubtitlesEdited }

func whichSubtitles(o Options) func(library.Video) bool {
	if o.Which == allSubtitles {
		return func(library.Video) bool { return true }
	}
	return subtitles.MadeBeforeCleaner
}
