package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

var someone = ByPerson("u_alex", "Alex")

func historyOf(t *testing.T, lib *Library, id string) []Entry {
	t.Helper()
	h, err := lib.History(id)
	if err != nil {
		t.Fatal(err)
	}
	return h
}

// value reads one key of a change's old or new value.
func value[T any](t *testing.T, v Value, key string) T {
	t.Helper()
	var out T
	if raw, ok := v[key]; ok {
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatal(err)
		}
	}
	return out
}

func TestEditsAreRecordedWithWhoMadeThem(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	lib := scanned(t, root, Options{})
	if _, err := lib.SetDetails("a", Details{Title: "Sledging", Date: "2001-01-02", Tags: []string{"snow"}}, someone); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.EditMeta("a", ByAI("qwen2.5vl:7b", []string{"run_1"}), func(m *Meta) error {
		m.Title, m.AutoTitle, m.TitleModel = "First run down the hill", true, "qwen2.5vl:7b"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.EditMeta("a", ByMiTube(), func(m *Meta) error { m.People = append(m.People, "Maya"); return nil }); err != nil {
		t.Fatal(err)
	}

	h := historyOf(t, lib, "a")
	var got []string
	for _, e := range h {
		got = append(got, fmt.Sprintf("%s by %s, restorable %v", e.Field, e.By.Kind, e.Restorable))
	}
	want := []string{ // newest first; only the newest change of a field can be restored
		"people by mitube, restorable true",
		"title by ai, restorable true",
		"tags by person, restorable true",
		"date by person, restorable true",
		"title by person, restorable false",
	}
	if !slices.Equal(got, want) {
		t.Fatalf("history:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	ai, person := h[1], h[4]
	if ai.By.Model != "qwen2.5vl:7b" || !slices.Equal(ai.By.Runs, []string{"run_1"}) ||
		value[string](t, ai.Old, "title") != "Sledging" || value[string](t, ai.New, "titleModel") != "qwen2.5vl:7b" {
		t.Errorf("the AI's change: %+v", ai)
	}
	if person.By.Account != "u_alex" || person.By.Name != "Alex" || value[string](t, person.Old, "title") != "a" ||
		value[string](t, person.New, "title") != "Sledging" || person.At.IsZero() || person.ID == "" {
		t.Errorf("the person's change: %+v", person)
	}
	if tags := h[2]; value[[]string](t, tags.Old, "tags") == nil || !slices.Equal(value[[]string](t, tags.New, "tags"), []string{"snow"}) {
		t.Errorf("an empty list is written as one: %+v", tags)
	}

	b, err := os.ReadFile(filepath.Join(root, "a", HistoryFile))
	if err != nil || !strings.HasPrefix(string(b), "{\n  \"changes\": [\n") || !strings.Contains(string(b), `"name": "Alex"`) {
		t.Errorf("history.json should be indented JSON: %v\n%s", err, b)
	}
}

// What MiTube fills in or makes, and edits that change nothing, leave no
// history.
func TestTechnicalUpdatesAreNotRecorded(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	lib := scanned(t, root, Options{})
	if _, err := lib.UpdateMeta("a", func(m *Meta) error { m.Web, m.Title = WebFile, "Made up by MiTube"; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.EditMeta("a", someone, func(m *Meta) error { m.Duration = 12; return nil }); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetDetails("a", Details{Title: "Made up by MiTube", Date: "2001-01-01"}, someone); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "a", HistoryFile)); err == nil {
		t.Errorf("history.json written: %+v", historyOf(t, lib, "a"))
	}
}

func TestHistoryKeepsTheNewestChanges(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	for i := range historyLength + 10 {
		if _, err := lib.EditMeta("a", someone, func(m *Meta) error { m.Tags = []string{fmt.Sprint(i)}; return nil }); err != nil {
			t.Fatal(err)
		}
	}
	h := historyOf(t, lib, "a")
	if len(h) != historyLength || !slices.Equal(value[[]string](t, h[0].New, "tags"), []string{fmt.Sprint(historyLength + 9)}) ||
		!slices.Equal(value[[]string](t, h[len(h)-1].Old, "tags"), []string{"9"}) {
		t.Errorf("%d changes kept, newest %s, oldest from %s", len(h), h[0].New["tags"], h[len(h)-1].Old["tags"])
	}
}

func TestDamagedHistoryStopsEdits(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	lib := scanned(t, root, Options{})
	os.WriteFile(filepath.Join(root, "a", HistoryFile), []byte("{not json"), 0o644)
	if _, err := lib.SetDetails("a", Details{Title: "Renamed", Date: "2001-01-01"}, someone); err == nil || !strings.Contains(err.Error(), "history.json can't be read") {
		t.Errorf("edit over a damaged history: %v", err)
	}
	if v, _ := lib.Get("a"); v.Title != "a" {
		t.Errorf("title changed to %q without its history", v.Title)
	}
	if b, _ := os.ReadFile(filepath.Join(root, "a", HistoryFile)); string(b) != "{not json" {
		t.Error("a damaged history.json was replaced")
	}
}

func TestHistoryGoesToTheTrashWithItsVideo(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	lib := scanned(t, root, Options{})
	lib.SetDetails("a", Details{Title: "Renamed", Date: "2001-01-01"}, someone)
	if err := lib.Trash("a"); err != nil {
		t.Fatal(err)
	}
	if found, _ := filepath.Glob(filepath.Join(root, ".trash", "*_a", HistoryFile)); len(found) != 1 {
		t.Error("history.json isn't in the trash with its video")
	}
}

func TestHistoryIsNotAVideo(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	os.MkdirAll(filepath.Join(root, "only-history"), 0o755)
	os.WriteFile(filepath.Join(root, "only-history", HistoryFile), []byte(`{"changes": []}`), 0o644)
	lib := scanned(t, root, Options{})
	lib.FoldersChanged()
	lib.SetDetails("a", Details{Title: "Renamed", Date: "2001-01-01"}, someone)
	if changed, _ := lib.FoldersChanged(); changed {
		t.Error("writing history.json counts as a new file")
	}
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	if all, total := lib.List(Query{}); total != 1 || all[0].Title != "Renamed" || len(lib.Loose()) != 0 {
		t.Errorf("after a rescan: %d videos, loose %+v", total, lib.Loose())
	}
}

// A new video's details from its file and camera are MiTube's first
// reading; reading it again with a newer MiTube changes them.
func TestRereadingAVideoIsRecorded(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "picnic")
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "video.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-metadata", "creation_time=2024-05-05T10:00:00Z")
	lib := scanned(t, root, Options{})
	lib.Wait()
	if v, _ := lib.Get("picnic"); v.Date != "2024-05-05" || len(historyOf(t, lib, "picnic")) != 0 {
		t.Fatalf("a new video's first reading: %s, %+v", v.Date, historyOf(t, lib, "picnic"))
	}

	os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"Picnic","date":"2024","video":"video.mp4","probed":1}`), 0o644)
	lib.Scan()
	lib.Wait()
	h := historyOf(t, lib, "picnic")
	if len(h) != 1 || h[0].By.Kind != "mitube" || value[string](t, h[0].Old, "date") != "2024" || value[string](t, h[0].New, "date") != "2024-05-05" {
		t.Errorf("reading it again: %+v", h)
	}
}

func TestUploadRecordsTheDetailsGiven(t *testing.T) {
	src := filepath.Join(t.TempDir(), "IMG_0042.mp4")
	makeClip(t, src, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-metadata", "creation_time=2024-05-05T10:00:00Z")
	data, _ := os.ReadFile(src)
	lib := openLib(t, t.TempDir(), Options{})
	u, _ := lib.StartUpload("IMG_0042.mp4", int64(len(data)))
	lib.UploadChunk(u.ID, 0, strings.NewReader(string(data)))
	// The date is the camera's, which made the one typed exact.
	v, err := lib.FinishUpload(u.ID, Details{Title: "Kite flying", Date: "2024", Tags: []string{"park"}}, false, someone)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, e := range historyOf(t, lib, v.ID) {
		if e.Old != nil || e.Restorable || e.By.Name != "Alex" {
			t.Errorf("a detail it was added with: %+v", e)
		}
		got = append(got, e.Field)
	}
	if !slices.Equal(got, []string{"tags", "title"}) {
		t.Errorf("recorded: %v", got)
	}
}

func TestHistoryComesAlongWhenImported(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
	makeClip(t, filepath.Join(sources, "NAS", "kites.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	src := waiting[0]
	if _, err := lib.SetDetails(src.ID, Details{Title: "Kites on the beach", Date: src.Date}, someone); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.EditMeta(src.ID, ByAI("qwen2.5vl:7b", nil), func(m *Meta) error {
		m.Description, m.DescriptionModel = "Two kites tangle in the wind.", "qwen2.5vl:7b"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := lib.Import(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if h := historyOf(t, lib, got.ID); len(h) != 2 || value[string](t, h[1].New, "title") != "Kites on the beach" || !h[0].Restorable {
		t.Errorf("imported video's history: %+v", h)
	}
	if got.DescriptionModel != "qwen2.5vl:7b" {
		t.Errorf("the AI's description became nobody's: %+v", got.Meta)
	}
}

// A description is the AI's until someone changes it; saving the form
// with it as it was keeps it the AI's.
func TestEditedDescriptionsArePeoples(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	if _, err := lib.EditMeta("a", ByAI("qwen2.5vl:7b", nil), func(m *Meta) error {
		m.Description, m.DescriptionModel = "Frost on the fields.", "qwen2.5vl:7b"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	v, err := lib.SetDetails("a", Details{Title: "Frosty morning", Description: "Frost on the fields.", Date: "2001-01-01"}, someone)
	if err != nil || v.DescriptionModel != "qwen2.5vl:7b" {
		t.Fatalf("a new title only: %v %+v", err, v.Meta)
	}
	v, err = lib.SetDetails("a", Details{Title: "Frosty morning", Description: "Frost on the fields, and Leo's sledge.", Date: "2001-01-01"}, someone)
	if err != nil || v.DescriptionModel != "" {
		t.Fatalf("a description someone changed: %v %+v", err, v.Meta)
	}
	changed := historyOf(t, lib, "a")[0]
	if changed.Field != "description" || value[string](t, changed.Old, "descriptionModel") != "qwen2.5vl:7b" || changed.New["descriptionModel"] != nil {
		t.Errorf("the change: %+v", changed)
	}
	if v, err := lib.Restore("a", changed.ID, someone); err != nil || v.Description != "Frost on the fields." || v.DescriptionModel != "qwen2.5vl:7b" {
		t.Errorf("restored: %v %+v", err, v.Meta)
	}
}

func TestEachFieldItsAuthor(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	ai := ByAI("qwen2.5vl:7b", []string{"run_1"})
	authors := map[string]Author{"title": ai.AcceptedBy(someone), "description": someone}
	if _, err := lib.EditMetaAs("a", func(field string) Author { return authors[field] }, func(m *Meta) error {
		m.Title, m.AutoTitle, m.TitleModel = "Sledging", true, "qwen2.5vl:7b"
		m.Description = "Leo's first run."
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	h := historyOf(t, lib, "a")
	byField := map[string]Author{}
	for _, e := range h {
		byField[e.Field] = e.By
	}
	if title := byField["title"]; len(h) != 2 || title.Kind != "ai" || title.Model != "qwen2.5vl:7b" || !slices.Equal(title.Runs, []string{"run_1"}) ||
		title.Account != "u_alex" || title.Name != "Alex" {
		t.Errorf("the title, accepted: %+v", h)
	}
	if description := byField["description"]; description.Kind != "person" || description.Name != "Alex" {
		t.Errorf("the description, written: %+v", description)
	}
}

// An AI's title comes along with its model, so the change stays
// restorable, a run's undo finds it, and the video isn't titled again.
func TestImportKeepsTheTitlesModel(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
	makeClip(t, filepath.Join(sources, "NAS", "kites.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 1 {
		t.Fatalf("waiting: %d", len(waiting))
	}
	src := waiting[0]
	if _, err := lib.EditMeta(src.ID, ByAI("qwen2.5vl:7b", []string{"run_1"}), func(m *Meta) error {
		m.Title, m.TitleModel = "Kites on the beach", "qwen2.5vl:7b"
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	got, err := lib.Import(src.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.TitleModel != "qwen2.5vl:7b" {
		t.Errorf("imported title's model: %q", got.TitleModel)
	}
	if h := historyOf(t, lib, got.ID); len(h) == 0 || h[0].Field != "title" || !h[0].Restorable {
		t.Errorf("imported video's history: %+v", h)
	}
	if undone := lib.UndoRun("run_1", someone); undone.Restored != 1 || len(undone.Skipped) != 0 {
		t.Errorf("undone: %+v", undone)
	}
	if v, _ := lib.Get(got.ID); v.Title != src.Title || v.TitleModel != "" {
		t.Errorf("after undo: %q by %q, want %q", v.Title, v.TitleModel, src.Title)
	}
}
