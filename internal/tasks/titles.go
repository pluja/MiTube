package tasks

import (
	"mitube/internal/suggest"
	"mitube/internal/usererr"
)

func titleModeOption() Option {
	return Option{ID: "mode", Title: "Suggestions", Choices: []Choice{
		{string(suggest.ModeReview), "Send to the Inbox for review"},
		{string(suggest.ModeApply), "Apply directly"},
	}}
}

// titleModeWords end a run's title.
var titleModeWords = map[suggest.Mode]string{suggest.ModeReview: "for review", suggest.ModeApply: "applied directly"}

func titleMode(o Options) (Options, error) {
	switch suggest.Mode(o.Mode) {
	case "":
		return Options{Mode: string(suggest.ModeReview)}, nil
	case suggest.ModeReview, suggest.ModeApply:
		return Options{Mode: o.Mode}, nil
	}
	return Options{}, usererr.Error("Pick what to do with the suggestions.")
}

func (m *Manager) addTitles(id, run string, o Options) error {
	mode := suggest.Mode(o.Mode)
	if mode == "" { // a run from before the choice, when they were all applied
		mode = suggest.ModeApply
	}
	m.svc.Suggest.RequestForRun(id, run, mode)
	return nil
}
