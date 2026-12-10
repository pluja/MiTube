package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOccasionsAndBirthdays(t *testing.T) {
	root := t.TempDir()
	for _, m := range []struct {
		id string
		Meta
	}{
		// Christmas from the title, though the date is vague, and from the day.
		{"nadal-a", Meta{Title: "Dinar de Nadal", Date: "1996"}},
		{"nadal-b", Meta{Title: "A casa dels avis", Date: "1996-12"}},
		{"reis", Meta{Title: "Reis", Date: "1997-01-06"}},
		{"carnaval", Meta{Title: "Carnaval", Date: "1998"}}, // only one
		{"estiu", Meta{Title: "Estiu", Date: "1998"}},       // a season isn't an occasion
		// Birthdays: near the day, or named in the title.
		{"ana-party", Meta{Title: "Party at the park", Date: "1996-06-14", People: []string{"Ana"}}},
		{"ana-cake", Meta{Title: "Cumple Ana", Date: "1996-06"}},
		{"ana-later", Meta{Title: "Garden", Date: "1996-06-25", People: []string{"Ana"}}},
		{"ana-born", Meta{Title: "Hospital", Date: "1990-06-13", People: []string{"Ana"}}},
		{"ana-guessed", Meta{Title: "Copied", Date: "1997-06-12", DateGuessed: true, People: []string{"Ana"}}},
		// A trip holding Christmas's first days keeps them.
		{"trip-1", Meta{Title: "t", Date: "2001-12-17"}}, {"trip-2", Meta{Title: "t", Date: "2001-12-18"}},
		{"trip-3", Meta{Title: "t", Date: "2001-12-19"}}, {"trip-4", Meta{Title: "t", Date: "2001-12-20"}},
		{"trip-5", Meta{Title: "t", Date: "2001-12-21"}},
		// Three days around a birthday are the birthday, not a trip.
		{"biel-1", Meta{Title: "t", Date: "2003-03-09", People: []string{"biel"}}},
		{"biel-2", Meta{Title: "t", Date: "2003-03-10", People: []string{"Biel"}}},
		{"biel-3", Meta{Title: "t", Date: "2003-03-11", People: []string{"Biel"}}},
		// A birthday on Halloween is the birthday, not Halloween too.
		{"dani-1", Meta{Title: "t", Date: "2009-10-31", People: []string{"Dani"}}},
		{"dani-2", Meta{Title: "t", Date: "2009-10-31", People: []string{"Dani"}}},
		{"dani-3", Meta{Title: "t", Date: "2009-10-31", People: []string{"Dani"}}},
	} {
		dir := filepath.Join(root, m.id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		m.Video, m.Duration, m.VideoCodec, m.Probed = "video.mp4", 1, "h264", 99
		b, _ := json.Marshal(m.Meta)
		os.WriteFile(filepath.Join(dir, MetaFile), b, 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	birthdays := map[string]string{"Ana": "1990-06-12", "Biel": "2000-03-10", "Carla": "1950-01-01", "Dani": "2003-10-31"}

	var got []string
	for _, e := range lib.Events(birthdays) {
		got = append(got, fmt.Sprintf("%s (%d)", e.Title, e.Count))
	}
	want := "Dani turns 6 (3) | Biel turns 3 (3) | 17–21 December 2001 (5) | Christmas 1996 (3) | Ana turns 6 (2) | Ana is born (1)"
	if strings.Join(got, " | ") != want {
		t.Errorf("events:\n got %s\nwant %s", strings.Join(got, " | "), want)
	}

	e, ok := lib.Event("christmas-1996", birthdays)
	if !ok {
		t.Fatal("no Christmas 1996")
	}
	if items, _ := lib.List(Query{IDs: e.Videos, Order: Oldest}); fmt.Sprint(ids(items)) != "[nadal-a nadal-b reis]" {
		t.Errorf("videos of Christmas 1996: %v", ids(items))
	}
	if e, _ := lib.Event("ana-turns-6", birthdays); e.From != "1996-06-01" || e.To != "1996-06-30" {
		t.Errorf("Ana's birthday runs %s to %s, want the month its vaguest video means", e.From, e.To)
	}
}

// A day that doesn't exist, typed into a meta.json by hand, is no day: it
// mustn't join or stretch the trip beside it.
func TestTripsSkipImpossibleDays(t *testing.T) {
	root := writeMetas(t, map[string]string{
		"a": "2001-04-28", "b": "2001-04-29", "c": "2001-04-30", "typo": "2001-04-31",
		"d": "2001-03-25", "e": "2001-03-26", "f": "2001-03-27",
	})
	lib := openLib(t, root, Options{})
	lib.Scan()
	var got []string
	for _, e := range lib.Events(nil) {
		got = append(got, fmt.Sprintf("%s (%d)", e.Title, e.Count))
	}
	if want := "28–30 April 2001 (3) | 25–27 March 2001 (3)"; strings.Join(got, " | ") != want {
		t.Errorf("events:\n got %s\nwant %s", strings.Join(got, " | "), want)
	}
}

// Two trips on the same days, one on each side of a border, are two events
// with two IDs.
func TestTripsOnTheSameDays(t *testing.T) {
	root := writeMetas(t, map[string]string{
		"a1": "2024-07-14", "a2": "2024-07-14", "a3": "2024-07-14",
		"b1": "2024-07-14", "b2": "2024-07-14", "b3": "2024-07-14",
	})
	for id, place := range map[string]string{"a1": "Hendaye, France", "a2": "Hendaye, France", "a3": "Hendaye, France",
		"b1": "Irun, Spain", "b2": "Irun, Spain", "b3": "Irun, Spain"} {
		meta := filepath.Join(root, id, MetaFile)
		b, _ := os.ReadFile(meta)
		os.WriteFile(meta, []byte(strings.Replace(string(b), "{", `{"place":"`+place+`",`, 1)), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	events := lib.Events(nil)
	if len(events) != 2 || events[0].ID == events[1].ID {
		t.Fatalf("events: %+v", events)
	}
	for _, e := range events {
		if got, _ := lib.Event(e.ID, nil); got.Title != e.Title {
			t.Errorf("event %s is %q, want %q", e.ID, got.Title, e.Title)
		}
	}
}

func TestYearByYear(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "1990-06-01", "b": "1990-07-01", "c": "1992", "d": "1995-01-01"})
	for id, people := range map[string]string{"a": `"Ana","Biel","Carla"`, "b": `"Ana"`, "c": `"Ana","Biel"`, "d": `"Biel"`} {
		meta := filepath.Join(root, id, MetaFile)
		b, _ := os.ReadFile(meta)
		os.WriteFile(meta, []byte(strings.Replace(string(b), "{", `{"people":[`+people+`],`, 1)), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	// One a year, oldest first; of 1990's, the one most about Ana.
	if got := fmt.Sprint(ids(lib.YearByYear("ana"))); got != "[b c]" {
		t.Errorf("Ana year by year: %s", got)
	}
}

func TestThroughTheYearsLeavesThisYearOut(t *testing.T) {
	root := writeMetas(t, map[string]string{"last-year": "2025-12-02", "this-month": "2026-12", "before": "2024-12-10"})
	lib := openLib(t, root, Options{})
	lib.Scan()
	if name, items := lib.ThroughTheYears("2026-12-09"); name != "December" || fmt.Sprint(ids(items)) != "[last-year before]" {
		t.Errorf("%s through the years: %v", name, ids(items))
	}
}
