package library

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestRestorePutsBackWhatItWas(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	lib.UpdateMeta("a", func(m *Meta) error { m.Title, m.AutoTitle = "1 January 2001", true; return nil })
	lib.EditMeta("a", ByAI("qwen2.5vl:7b", nil), func(m *Meta) error {
		m.Title, m.TitleModel, m.Description = "New Year's walk", "qwen2.5vl:7b", "Frost on the fields."
		return nil
	})
	h := historyOf(t, lib, "a")
	title := h[slices.IndexFunc(h, func(e Entry) bool { return e.Field == "title" })]

	v, err := lib.Restore("a", title.ID, someone)
	if err != nil {
		t.Fatal(err)
	}
	// Made up again, so MiTube and the AI may title it later.
	if v.Title != "1 January 2001" || !v.AutoTitle || v.TitleModel != "" || v.Description != "Frost on the fields." {
		t.Errorf("after restoring the title: %+v", v.Meta)
	}
	if now := historyOf(t, lib, "a")[0]; now.By.Name != "Alex" || now.Field != "title" || value[string](t, now.New, "title") != "1 January 2001" {
		t.Errorf("the restore is a change of its own: %+v", now)
	}
	if _, err := lib.Restore("a", title.ID, someone); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Errorf("restoring it twice: %v", err)
	}
	if _, err := lib.Restore("a", "h_nonsense", someone); err == nil {
		t.Error("restored a change that isn't there")
	}
}

// Going back step by step: each restore makes the change before it the
// newest again.
func TestRestoreOnlyTheNewestChange(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	for _, title := range []string{"Snow", "Snow day"} {
		if _, err := lib.SetDetails("a", Details{Title: title, Date: "2001-01-01"}, someone); err != nil {
			t.Fatal(err)
		}
	}
	h := historyOf(t, lib, "a")
	second, first := h[0], h[1]
	if _, err := lib.Restore("a", first.ID, someone); err == nil || err.Error() != "The title changed since." {
		t.Fatalf("restoring under a newer change: %v", err)
	}
	if v, _ := lib.Get("a"); v.Title != "Snow day" {
		t.Errorf("a refused restore changed the title to %q", v.Title)
	}
	if _, err := lib.Restore("a", second.ID, someone); err != nil {
		t.Fatal(err)
	}
	v, err := lib.Restore("a", first.ID, someone)
	if err != nil || v.Title != "a" {
		t.Errorf("back to the first title: %q, %v", v.Title, err)
	}
}

func TestUndoRunSkipsWhatChangedSince(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01", "b": "2002-01-01", "c": "2003-01-01"}), Options{})
	titled := func(id, run string) {
		t.Helper()
		if _, err := lib.EditMeta(id, ByAI("qwen2.5vl:7b", []string{run}), func(m *Meta) error {
			m.Title, m.TitleModel, m.Description = "Titled "+id, "qwen2.5vl:7b", "Described "+id
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	titled("a", "run_1")
	titled("b", "run_1")
	titled("c", "run_2")
	lib.SetDetails("b", Details{Title: "Bike ride", Description: "Described b", Date: "2002-01-01"}, someone)

	undone := lib.UndoRun("run_1", ByPerson("u_sam", "Sam"))
	if undone.Restored != 2 || len(undone.Skipped) != 1 ||
		undone.Skipped[0] != (Skipped{ID: "b", Title: "Bike ride", Reason: "The title changed since."}) {
		t.Errorf("undone: %+v", undone)
	}
	for id, want := range map[string][2]string{"a": {"a", ""}, "b": {"Bike ride", ""}, "c": {"Titled c", "Described c"}} {
		if v, _ := lib.Get(id); v.Title != want[0] || v.Description != want[1] {
			t.Errorf("%s after undo: %q, %q; want %q", id, v.Title, v.Description, want)
		}
	}
	if newest := historyOf(t, lib, "a")[0]; newest.By.Name != "Sam" {
		t.Errorf("the undo is recorded as Sam's: %+v", newest)
	}
	if again := lib.UndoRun("run_1", someone); again.Restored != 0 || len(again.Skipped) != 1 {
		t.Errorf("undoing again: %+v", again)
	}
}

// A video whose folder can't be written to is skipped; it doesn't keep
// the others from being put back.
func TestUndoRunPutsBackWhatItCan(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root writes to any folder")
	}
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01", "b": "2002-01-01", "c": "2003-01-01"}), Options{})
	for _, id := range []string{"a", "b", "c"} {
		if _, err := lib.EditMeta(id, ByAI("qwen2.5vl:7b", []string{"run_1"}), func(m *Meta) error {
			m.Title, m.TitleModel = "Titled "+id, "qwen2.5vl:7b"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	locked, _ := lib.Get("b")
	if err := os.Chmod(locked.Dir(), 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(locked.Dir(), 0o755) })

	undone := lib.UndoRun("run_1", someone)
	if undone.Restored != 2 || len(undone.Skipped) != 1 || undone.Skipped[0].ID != "b" || undone.Skipped[0].Reason == "" {
		t.Errorf("undone: %+v", undone)
	}
	for id, want := range map[string]string{"a": "a", "b": "Titled b", "c": "c"} {
		if v, _ := lib.Get(id); v.Title != want {
			t.Errorf("%s after undo: %q, want %q", id, v.Title, want)
		}
	}
}

// A history.json that can't be read is reported only where the run changed
// something, as far as can be told: not for every undo of every run.
func TestUndoRunReportsOnlyItsOwnDamagedHistories(t *testing.T) {
	lib := scanned(t, writeMetas(t, map[string]string{"a": "2001-01-01", "b": "2002-01-01", "c": "2003-01-01"}), Options{})
	for id, run := range map[string]string{"a": "run_1", "b": "run_1", "c": "run_2"} {
		if _, err := lib.EditMeta(id, ByAI("qwen2.5vl:7b", []string{run}), func(m *Meta) error {
			m.Title, m.TitleModel = "Titled "+id, "qwen2.5vl:7b"
			return nil
		}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"b", "c"} {
		v, _ := lib.Get(id)
		path := filepath.Join(v.Dir(), HistoryFile)
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, b[:len(b)-8], 0o644); err != nil { // a copy cut short
			t.Fatal(err)
		}
	}

	undone := lib.UndoRun("run_1", someone)
	if undone.Restored != 1 || len(undone.Skipped) != 1 || undone.Skipped[0].ID != "b" {
		t.Errorf("undone: %+v", undone)
	}
}
