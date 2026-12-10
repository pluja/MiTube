package suggest

import (
	"slices"

	"mitube/internal/library"
)

// Mode is what a task run does with the AI's suggestions.
type Mode string

const (
	ModeReview Mode = "review" // they wait in the Inbox
	ModeApply  Mode = "apply"  // they go straight into the videos
)

// RequestForRun queues the video for a task run, whose mode says what
// becomes of its suggestion.
func (s *Service) RequestForRun(id, run string, mode Mode) {
	s.mu.Lock()
	s.modes[run] = mode
	s.mu.Unlock()
	s.applying.AddForRun(id, run)
}

// write makes the video's suggestion for the task runs it's queued for. It
// goes straight into the video only if each of them asks for that; the runs
// are read once the AI has answered, as more may join while it looks.
func (s *Service) write(id string) error {
	sug, err := s.suggest(id)
	if err != nil {
		return err
	}
	runs := s.applying.Runs(id)
	if s.appliesDirectly(runs) {
		return s.apply(id, sug, runs)
	}
	return s.offer(id, sug, runs)
}

func (s *Service) appliesDirectly(runs []string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(runs) > 0 && !slices.ContainsFunc(runs, func(run string) bool { return s.modes[run] != ModeApply })
}

// mayRetitle: a title MiTube or an AI made up, never one someone wrote.
func mayRetitle(m library.Meta) bool { return m.AutoTitle }

// mayDescribe: no description, or one an AI wrote that nobody changed
// since. Before descriptionModel, nothing told an AI's from someone's.
func mayDescribe(m library.Meta) bool { return m.Description == "" || m.DescriptionModel != "" }

// apply puts the title and description where the AI may write them. Tags
// are only ever offered for review. It takes the place of a suggestion
// waiting for the video, as a newer one sent for review would.
func (s *Service) apply(id string, sug Suggestion, runs []string) error {
	model := s.api.Model
	_, err := s.lib.EditMeta(id, library.ByAI(model, runs), func(m *library.Meta) error {
		if mayRetitle(*m) && sug.Title != "" {
			m.Title, m.TitleModel = sug.Title, model
		}
		if mayDescribe(*m) && sug.Description != "" {
			m.Description, m.DescriptionModel = sug.Description, model
		}
		return nil
	})
	if err != nil {
		return err
	}
	return s.waiting.drop(func(p Pending) bool { return p.Video == id })
}

func (s *Service) offer(id string, sug Suggestion, runs []string) error {
	v, ok := s.lib.Get(id)
	if !ok {
		return library.ErrNotFound
	}
	return s.waiting.Offer(v, sug, s.api.Model, runs)
}
