package suggest

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/library"
)

var alex = library.ByPerson("u_alex", "Alex")

// reviewing is a service whose suggestions wait in file, for a library of
// videos with these details, by folder.
func reviewing(t *testing.T, file string, videos map[string]string) (*Service, *library.Library) {
	t.Helper()
	root := t.TempDir()
	for id, details := range videos {
		os.MkdirAll(filepath.Join(root, id), 0o755)
		os.WriteFile(filepath.Join(root, id, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(root, id, library.MetaFile),
			[]byte(`{`+details+`,"date":"2020-05-03","video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib, err := library.Open(root, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Wait)
	lib.Scan()
	waiting, err := OpenWaiting(file)
	if err != nil {
		t.Fatal(err)
	}
	return New(lib, ai.Endpoint{URL: "http://127.0.0.1:1/v1", Model: "qwen2.5vl:7b"}, "en", nil, nil, waiting), lib
}

func video(t *testing.T, lib *library.Library, id string) library.Video {
	t.Helper()
	v, ok := lib.Get(id)
	if !ok {
		t.Fatalf("no video %s", id)
	}
	return v
}

var kites = Suggestion{Title: "Kites over the dunes", Description: "Two kites tangle.", Tags: []string{"kite", "beach"}}

// Applied directly, a suggestion only replaces made-up titles and
// descriptions that are missing or an AI's, and adds no tags.
func TestApplyOnlyWhereTheAIMayWrite(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{
		"made-up":   `"title":"3 May 2020","autoTitle":true`,
		"written":   `"title":"Sports day","description":"Ana wins the sack race."`,
		"ai":        `"title":"Kite day","autoTitle":true,"titleModel":"old-model","description":"Kites.","descriptionModel":"old-model"`,
		"old-words": `"title":"Kite day","autoTitle":true,"titleModel":"old-model","description":"Written before descriptionModel."`,
	})
	for _, id := range []string{"made-up", "written", "ai", "old-words"} {
		if err := s.apply(id, kites, []string{"run_1"}); err != nil {
			t.Fatal(err)
		}
	}
	for id, want := range map[string]library.Meta{
		"made-up":   {Title: kites.Title, TitleModel: "qwen2.5vl:7b", Description: kites.Description, DescriptionModel: "qwen2.5vl:7b"},
		"written":   {Title: "Sports day", Description: "Ana wins the sack race."},
		"ai":        {Title: kites.Title, TitleModel: "qwen2.5vl:7b", Description: kites.Description, DescriptionModel: "qwen2.5vl:7b"},
		"old-words": {Title: kites.Title, TitleModel: "qwen2.5vl:7b", Description: "Written before descriptionModel."},
	} {
		v := video(t, lib, id)
		if v.Title != want.Title || v.TitleModel != want.TitleModel || v.Description != want.Description || v.DescriptionModel != want.DescriptionModel || v.Tags != nil {
			t.Errorf("%s: %+v", id, v.Meta)
		}
	}
	h, _ := lib.History("made-up")
	if len(h) != 2 || h[0].By.Kind != "ai" || !slices.Equal(h[0].By.Runs, []string{"run_1"}) || h[0].By.Name != "" {
		t.Errorf("history: %+v", h)
	}
}

// Applied directly, a newer suggestion takes the place of one waiting for
// review, as it does when it's sent for review too.
func TestApplyReplacesTheSuggestionWaiting(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{
		"ai":    `"title":"Kite day","autoTitle":true,"titleModel":"old-model"`,
		"other": `"title":"4 May 2020","autoTitle":true`,
	})
	for _, id := range []string{"ai", "other"} {
		if err := s.waiting.Offer(video(t, lib, id), Suggestion{Title: "Kites at the beach"}, "old-model", []string{"run_1"}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.apply("ai", kites, []string{"run_2"}); err != nil {
		t.Fatal(err)
	}
	if reviews, total := s.Reviews(0, 10); total != 1 || reviews[0].Video.ID != "other" {
		t.Errorf("waiting: %+v", reviews)
	}
}

// A video is applied to only if each run it's queued for says so.
func TestRunsChooseTheMode(t *testing.T) {
	s, _ := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), nil)
	s.modes = map[string]Mode{"run_apply": ModeApply, "run_review": ModeReview}
	for _, c := range []struct {
		runs []string
		want bool
	}{
		{nil, false},
		{[]string{"run_apply"}, true},
		{[]string{"run_review"}, false},
		{[]string{"run_apply", "run_review"}, false},
		{[]string{"run_unknown"}, false},
	} {
		if got := s.appliesDirectly(c.runs); got != c.want {
			t.Errorf("%v: %v", c.runs, got)
		}
	}
}

func TestOfferKeepsWhatTheAIMayChange(t *testing.T) {
	file := filepath.Join(t.TempDir(), "suggestions.json")
	s, lib := reviewing(t, file, map[string]string{
		"made-up": `"title":"3 May 2020","autoTitle":true,"tags":["Beach"]`,
		"written": `"title":"Sports day","description":"Ana wins the sack race.","tags":["kite","beach"]`,
		"named":   `"title":"Kite day"`,
	})
	for _, id := range []string{"made-up", "written", "named"} {
		if err := s.waiting.Offer(video(t, lib, id), kites, "qwen2.5vl:7b", []string{"run_1"}); err != nil {
			t.Fatal(err)
		}
	}
	reviews, total := s.Reviews(0, 10)
	if total != 2 {
		t.Fatalf("waiting: %+v; nothing new for the video someone wrote everything for", reviews)
	}
	madeUp, named := reviews[0], reviews[1]
	if madeUp.Video.ID != "made-up" || madeUp.Title != kites.Title || madeUp.Description != kites.Description || !slices.Equal(madeUp.Tags, []string{"kite"}) ||
		madeUp.Model != "qwen2.5vl:7b" || len(madeUp.Changed) != 0 {
		t.Errorf("for a made-up title: %+v", madeUp)
	}
	if named.Video.ID != "named" || named.Title != "" || named.Description != kites.Description {
		t.Errorf("for a title someone wrote: %+v", named)
	}

	// A newer suggestion takes the older one's place.
	if err := s.waiting.Offer(video(t, lib, "made-up"), Suggestion{Title: "Kite flying"}, "qwen2.5vl:7b", nil); err != nil {
		t.Fatal(err)
	}
	if reviews, total := s.Reviews(0, 10); total != 2 || reviews[1].Video.ID != "made-up" || reviews[1].Title != "Kite flying" || reviews[1].ID == madeUp.ID {
		t.Errorf("after a newer one: %+v", reviews)
	}
}

func TestWaitingSurvivesARestart(t *testing.T) {
	file := filepath.Join(t.TempDir(), "suggestions.json")
	s, lib := reviewing(t, file, map[string]string{"made-up": `"title":"3 May 2020","autoTitle":true`})
	if err := s.waiting.Offer(video(t, lib, "made-up"), kites, "qwen2.5vl:7b", []string{"run_1"}); err != nil {
		t.Fatal(err)
	}
	before, _ := s.Reviews(0, 10)

	again, err := OpenWaiting(file)
	if err != nil {
		t.Fatal(err)
	}
	after := again.list()
	if len(after) != 1 || after[0].ID != before[0].ID || after[0].Title != kites.Title || after[0].Was.Title != "3 May 2020" ||
		!slices.Equal(after[0].Runs, []string{"run_1"}) || !after[0].At.Equal(before[0].At) {
		t.Errorf("read again: %+v", after)
	}
	b, _ := os.ReadFile(file)
	var stored map[string][]map[string]any
	if err := json.Unmarshal(b, &stored); err != nil || len(stored["suggestions"]) != 1 || stored["suggestions"][0]["video"] != "made-up" {
		t.Errorf("suggestions.json: %v %s", err, b)
	}
	if info, _ := os.Stat(file); info.Mode().Perm() != 0o600 {
		t.Errorf("suggestions.json is %v", info.Mode())
	}

	os.WriteFile(file, []byte("{not json"), 0o600)
	if _, err := OpenWaiting(file); err == nil {
		t.Error("a damaged suggestions.json was read as empty")
	}
}

func TestAcceptRecordsWhoWroteWhat(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{
		"as-is":  `"title":"3 May 2020","autoTitle":true,"tags":["beach"]`,
		"edited": `"title":"3 May 2020","autoTitle":true`,
	})
	for _, id := range []string{"as-is", "edited"} {
		s.waiting.Offer(video(t, lib, id), kites, "qwen2.5vl:7b", []string{"run_1"})
	}
	reviews, _ := s.Reviews(0, 10)

	v, err := s.Accept(reviews[0].ID, Edits{}, alex)
	if err != nil || v.Title != kites.Title || !v.AutoTitle || v.TitleModel != "qwen2.5vl:7b" || v.DescriptionModel != "qwen2.5vl:7b" ||
		!slices.Equal(v.Tags, []string{"beach", "kite"}) {
		t.Fatalf("as the AI wrote it: %v %+v", err, v.Meta)
	}
	h, _ := lib.History("as-is")
	for _, c := range h {
		if c.By.Kind != "ai" || c.By.Model != "qwen2.5vl:7b" || c.By.Name != "Alex" || c.By.Account != "u_alex" || !slices.Equal(c.By.Runs, []string{"run_1"}) {
			t.Errorf("%s, accepted: %+v", c.Field, c.By)
		}
	}

	mine, none := "  Our   kites ", []string{}
	v, err = s.Accept(reviews[1].ID, Edits{Title: &mine, Tags: &none}, alex)
	if err != nil || v.Title != "Our kites" || v.AutoTitle || v.TitleModel != "" || v.DescriptionModel != "qwen2.5vl:7b" || v.Tags != nil {
		t.Fatalf("edited: %v %+v", err, v.Meta)
	}
	h, _ = lib.History("edited")
	authors := map[string]string{}
	for _, c := range h {
		authors[c.Field] = c.By.Kind
	}
	if len(authors) != 2 || authors["title"] != "person" || authors["description"] != "ai" {
		t.Errorf("who wrote what: %v", authors)
	}
	if _, total := s.Reviews(0, 10); total != 0 {
		t.Errorf("%d still waiting", total)
	}
	if _, err := s.Accept(reviews[0].ID, Edits{}, alex); err == nil || !strings.Contains(err.Error(), "dealt with already") {
		t.Errorf("accepted twice: %v", err)
	}
}

func TestAcceptLeavesWhatSomeoneChangedSince(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{
		"renamed":   `"title":"3 May 2020","autoTitle":true`,
		"described": `"title":"Kite day"`,
		"untouched": `"title":"3 May 2020","autoTitle":true`,
	})
	for _, id := range []string{"renamed", "described", "untouched"} {
		s.waiting.Offer(video(t, lib, id), kites, "qwen2.5vl:7b", nil)
	}
	reviews, _ := s.Reviews(0, 10)
	lib.SetDetails("renamed", library.Details{Title: "Our kites", Date: "2020-05-03"}, alex)
	lib.SetDetails("described", library.Details{Title: "Kite day", Description: "Windy.", Date: "2020-05-03"}, alex)

	if now, _ := s.Reviews(0, 10); !slices.Equal(now[0].Changed, []string{"title"}) || !slices.Equal(now[1].Changed, []string{"description"}) {
		t.Errorf("changed since: %+v", now)
	}
	if _, err := s.Accept(reviews[0].ID, Edits{}, alex); err == nil || !strings.HasPrefix(err.Error(), "This video's title changed since") {
		t.Errorf("accepted over a new title: %v", err)
	}
	accepted, err := s.AcceptAll([]string{reviews[0].ID, reviews[1].ID, reviews[2].ID, reviews[2].ID}, alex)
	if err != nil || accepted.Accepted != 1 || len(accepted.Skipped) != 2 || !strings.Contains(accepted.Skipped[1].Reason, "description") ||
		accepted.Skipped[1].Title != "Kite day" {
		t.Errorf("accept all: %+v %v", accepted, err)
	}
	if v := video(t, lib, "renamed"); v.Title != "Our kites" {
		t.Errorf("a title someone wrote was replaced: %q", v.Title)
	}

	// Rewritten by the reviewer, it's theirs to put where they like.
	windy := "Windy, and two kites tangle."
	if v, err := s.Accept(reviews[1].ID, Edits{Description: &windy}, alex); err != nil || v.Description != windy || v.DescriptionModel != "" {
		t.Errorf("rewritten over a change: %v %+v", err, v.Meta)
	}
	if err := s.Reject(reviews[0].ID); err != nil {
		t.Fatal(err)
	}
	if err := s.Reject(reviews[0].ID); err == nil {
		t.Error("rejected twice")
	}
	if _, total := s.Reviews(0, 10); total != 0 {
		t.Errorf("%d still waiting", total)
	}
}

func TestReviewOnlyWhatTheAIMayChange(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{"named": `"title":"Kite day"`})
	s.waiting.Offer(video(t, lib, "named"), kites, "qwen2.5vl:7b", nil)
	reviews, _ := s.Reviews(0, 10)
	mine, long := "Kites!", strings.Repeat("kite", 20)
	if _, err := s.Accept(reviews[0].ID, Edits{Title: &mine}, alex); err == nil || !strings.HasPrefix(err.Error(), "The AI may not change this video's title") {
		t.Errorf("a title for a video someone named: %v", err)
	}
	if _, err := s.Accept(reviews[0].ID, Edits{Tags: &[]string{long}}, alex); err == nil || !strings.HasPrefix(err.Error(), "Keep each tag under") {
		t.Errorf("a tag too long: %v", err)
	}
	if v := video(t, lib, "named"); v.Description != "" || v.Tags != nil {
		t.Errorf("changed by a refused accept: %+v", v.Meta)
	}
}

func TestForgetATrashedVideo(t *testing.T) {
	file := filepath.Join(t.TempDir(), "suggestions.json")
	s, lib := reviewing(t, file, map[string]string{"kept": `"title":"Kite day"`, "trashed": `"title":"Beach day"`})
	s.waiting.Offer(video(t, lib, "kept"), kites, "qwen2.5vl:7b", nil)
	s.waiting.Offer(video(t, lib, "trashed"), kites, "qwen2.5vl:7b", nil)
	if err := lib.Trash("trashed"); err != nil {
		t.Fatal(err)
	}
	if reviews, total := s.Reviews(0, 10); total != 1 || reviews[0].Video.ID != "kept" {
		t.Errorf("a trashed video's suggestion is shown: %+v", reviews)
	}
	if err := s.Forget("trashed"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(file); strings.Contains(string(b), "trashed") || !strings.Contains(string(b), "kept") {
		t.Errorf("suggestions.json: %s", b)
	}
}

func TestTidyTags(t *testing.T) {
	got := tidyTags([]string{" #Beach ", "beach", "", "Sand  castle", strings.Repeat("x", 41), "a", "b", "c", "d"})
	if !slices.Equal(got, []string{"beach", "sand castle", "a", "b", "c"}) {
		t.Errorf("got %q", got)
	}
}

// Accepted untouched, a suggestion is the AI's, however its model wrote
// it: lines ending in CRLF, a title cut short after a space.
func TestAcceptedAsItIsStaysTheAIs(t *testing.T) {
	long := strings.Repeat("a", library.MaxTitle-1) + " and more"
	sug, err := tidy(Suggestion{Title: long, Description: "Two kites tangle.\r\nThen they fall.", Tags: []string{"Kite"}})
	if err != nil {
		t.Fatal(err)
	}
	r, err := Pending{Title: sug.Title, Description: sug.Description, Tags: sug.Tags}.reviewed(Edits{})
	if err != nil {
		t.Fatal(err)
	}
	for field, rewritten := range r.rewritten {
		if rewritten {
			t.Errorf("%s counts as the reviewer's: %q", field, map[string]string{"title": sug.Title, "description": sug.Description}[field])
		}
	}
}

// Suggesting again for a video whose suggestion waits for review would
// pay for a new one and change it under its reviewer: only a redo does.
func TestWaitingSuggestionsAreLeftForReview(t *testing.T) {
	s, lib := reviewing(t, filepath.Join(t.TempDir(), "suggestions.json"), map[string]string{
		"waiting": `"title":"3 May 2020","autoTitle":true`,
		"new":     `"title":"4 May 2020","autoTitle":true`,
		"ai":      `"title":"Kite day","autoTitle":true,"titleModel":"old-model","description":"Kites.","descriptionModel":"old-model"`,
	})
	for _, id := range []string{"waiting", "ai"} {
		if err := s.waiting.Offer(video(t, lib, id), kites, "qwen2.5vl:7b", nil); err != nil {
			t.Fatal(err)
		}
	}
	for name, got := range map[string][]string{"untitled": s.Untitled(), "unwritten": s.Unwritten()} {
		if !slices.Equal(got, []string{"new"}) {
			t.Errorf("%s: %v", name, got)
		}
	}
	if got := s.AIWritten(); !slices.Equal(got, []string{"ai"}) {
		t.Errorf("a redo leaves out %v", got)
	}
	if !s.Reviewing(video(t, lib, "waiting")) || s.Reviewing(video(t, lib, "new")) {
		t.Error("reviewing")
	}
}
