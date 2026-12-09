package library

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestNormalizeDate(t *testing.T) {
	for in, want := range map[string]string{
		"2009-08-02":            "2009-08-02",
		" 1997-12 ":             "1997-12",
		"1990":                  "1990",
		"1985-1992":             "1985/1992",
		"1985 – 1992":           "1985/1992",
		"1985 - 1992":           "1985/1992",
		"1985/1992":             "1985/1992",
		"1990s":                 "1990/1999",
		"1990's":                "1990/1999",
		"1997-12-24/1997-12-26": "1997-12-24/1997-12-26",
		"1990/1990":             "1990",
		"1931-05-17":            "1931-05-17", // people may write dates cameras can't have
		"1992-1985":             "",           // ends before it starts
		"1997-13":               "",
		"1997-02-30":            "",
		"1700":                  "",
		"2999":                  "", // the future
		"last summer":           "",
		"":                      "",
	} {
		if got, _ := NormalizeDate(in); got != want {
			t.Errorf("NormalizeDate(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVagueNameDates(t *testing.T) {
	fallback := time.Date(2015, 6, 1, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct{ name, folder, want string }{
		{"1985-1992 Garden films.mp4", "1985", "1985/1992"},
		{"1990 Sledging.mp4", "1990", "1990"},
		{"1997-12-25 Christmas morning.mp4", "1997", "1997-12-25"},
		{"1999-2000 School plays.mp4", "1999", "1999/2000"},
		{"1997-12 Christmas.mp4", "", "1997-12"},
		{"1990s cartoons.mp4", "", "1990/1999"},
		{"1990_snow.mp4", "", "1990"},
		{"Christmas 1997.mp4", "", "1997"},
		{"Camping (1985-1992).mp4", "", "1985/1992"},
		{"Sledging.mp4", "1990", "1990"},                  // the year folder
		{"Sledging.mp4", "Winter 1990", "2015-06-01"},     // a folder only counts when it is just a date
		{"IMG_1997.MOV", "", "2015-06-01"},                // a camera's counter, not a year
		{"MVI 1997.MOV", "", "1997"},                      // …unless it stands alone
		{"1931-05-17 Wedding.mp4", "", "1931-05-17"},      // before cameras had clocks
		{"Room 2200 tour.mp4", "", "2015-06-01"},          // not a year
		{"VID_20250714_101500.mp4", "1990", "2025-07-14"}, // the name beats the folder
	} {
		got, guessed := nameDate([]string{c.name}, c.folder, fallback)
		if got != c.want || guessed != (c.want == "2015-06-01") {
			t.Errorf("nameDate(%q, folder %q) = %s (guessed %v), want %s", c.name, c.folder, got, guessed, c.want)
		}
	}
}

func TestWithin(t *testing.T) {
	for _, c := range []struct {
		day, date string
		want      bool
	}{
		{"1997-07-14", "1997", true},
		{"1997-07-14", "1997-07", true},
		{"1997-07-14", "1997-08", false},
		{"1990-03-01", "1985/1992", true},
		{"2015-06-01", "1990", false},       // the day a film was digitized
		{"1997-07-14", "1997-07-14", false}, // already exact
	} {
		if got := within(c.day, c.date); got != c.want {
			t.Errorf("within(%s, %s) = %v", c.day, c.date, got)
		}
	}
}

// writeMetas makes a library of fake videos from folder name → date.
func writeMetas(t *testing.T, dates map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for name, date := range dates {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"`+name+`","date":"`+date+`","video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	return root
}

func ids(items []Video) []string {
	out := []string{}
	for _, v := range items {
		out = append(out, v.ID)
	}
	return out
}

func TestVagueDatesInTheLibrary(t *testing.T) {
	root := writeMetas(t, map[string]string{
		"snow":      "1990",
		"christmas": "1997-12",
		"garden":    "1985/1992",
		"party-1":   "1997-12-24",
		"party-2":   "1997-12-25",
		"party-3":   "1997-12-26",
		"new-year":  "1998-01-01",
	})
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}

	all, _ := lib.List(Query{})
	if got := fmt.Sprint(ids(all)); got != "[new-year party-3 party-2 party-1 christmas snow garden]" {
		t.Errorf("newest first, by first possible day: %s", got)
	}
	if got := fmt.Sprint(lib.Facets(Query{}).Years); got != "[{1998 1} {1997 4} {1990 1} {1985 1}]" {
		t.Errorf("years: %s", got)
	}
	if items, _ := lib.List(Query{Year: "1985"}); fmt.Sprint(ids(items)) != "[garden]" {
		t.Errorf("1985: %v", ids(items))
	}
	if items, _ := lib.List(Query{From: "1990-01-01", To: "1999-12-31"}); len(items) != 6 {
		t.Errorf("1990s: %v, want all but the garden, filed under 1985", ids(items))
	}
	// A search names a time: all of a vague date must fit in it.
	for q, want := range map[string]string{
		"1990":      "[snow]",
		"1997":      "[party-3 party-2 party-1 christmas]",
		"christmas": "[christmas new-year party-3 party-2 party-1]", // its title first; the season runs to 6 January
		"new year":  "[new-year]",                                   // not "snow", which starts on 1 January
	} {
		if items, _ := lib.List(Query{Q: q}); fmt.Sprint(ids(items)) != want {
			t.Errorf("search %q: %v, want %s", q, ids(items), want)
		}
	}
	if items, exact := lib.OnThisDay("2026-01-01"); !exact || fmt.Sprint(ids(items)) != "[new-year]" {
		t.Errorf("on this day: %v (exact %v)", ids(items), exact)
	}
	events := lib.Events()
	if len(events) != 1 || events[0].ID != "1997-12-24_1998-01-01" && events[0].ID != "1997-12-24_1997-12-26" {
		t.Errorf("events: %+v", events)
	}
	for _, e := range events {
		if e.Count != 3 && e.Count != 4 {
			t.Errorf("event %s has %d videos: the vague ones must stay out", e.ID, e.Count)
		}
	}
	related := lib.Related(all[slices.IndexFunc(all, func(v Video) bool { return v.ID == "snow" })], 2)
	if fmt.Sprint(ids(related)) != "[garden christmas]" {
		t.Errorf("related to 1990: %v", ids(related))
	}
}

func TestEditingAVagueDate(t *testing.T) {
	root := writeMetas(t, map[string]string{"garden": "2015-06-01"})
	os.WriteFile(filepath.Join(root, "garden", MetaFile), []byte(`{"title":"Garden","date":"2015-06-01","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	lib := openLib(t, root, Options{})
	lib.Scan()
	d := Details{Title: "Garden", Date: "1985 - 1992"}
	if _, err := lib.SetDetails("garden", d); err != nil {
		t.Fatal(err)
	}
	var m Meta
	b, _ := os.ReadFile(filepath.Join(root, "garden", MetaFile))
	if err := json.Unmarshal(b, &m); err != nil || m.Date != "1985/1992" || m.DateGuessed {
		t.Errorf("meta.json after the edit: date %q, guessed %v (%v)", m.Date, m.DateGuessed, err)
	}
	if _, err := lib.SetDetails("garden", Details{Title: "Garden", Date: "some time ago"}); err == nil {
		t.Error("an unreadable date was saved")
	}
}

// A year folder of digitized films: their files are from 2015, and one
// "camera" date is the day it was digitized, another the real one.
func TestSplittingAYearFolder(t *testing.T) {
	root := t.TempDir()
	year := filepath.Join(root, "1997")
	os.MkdirAll(year, 0o755)
	digitized := time.Date(2015, 6, 1, 0, 0, 0, 0, time.UTC)
	for name, camera := range map[string]string{
		"1997-12-25 Christmas morning.mp4": "",
		"1997 First steps.mp4":             "1997-07-14T10:00:00Z", // inside 1997: makes it exact
		"1997 Choir concert.mp4":           "2015-06-01T10:00:00Z", // the digitizer's clock
		"1997-2000 Bowling nights.mp4":     "",
		"Kitchen remodel.mp4":              "", // only the folder knows
	} {
		path := filepath.Join(year, name)
		args := []string{"-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac"}
		if camera != "" {
			args = append(args, "-metadata", "creation_time="+camera)
		}
		makeClip(t, path, args...)
		os.Chtimes(path, digitized, digitized)
	}
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	if n, err := lib.Split("1997"); err != nil || n != 5 {
		t.Fatalf("split: %d, %v", n, err)
	}
	lib.Wait()
	got := map[string]string{}
	all, _ := lib.List(Query{})
	for _, v := range all {
		got[v.Title] = v.Date
		if v.DateGuessed {
			t.Errorf("%s: date marked as a guess", v.Title)
		}
	}
	want := map[string]string{
		"Christmas morning": "1997-12-25",
		"First steps":       "1997-07-14",
		"Choir concert":     "1997",
		"Bowling nights":    "1997/2000",
		"Kitchen remodel":   "1997",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("dates:\n got %v\nwant %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(year, "1997-2000_bowling-nights")); err != nil {
		t.Errorf("a span's folder is named with a dash: %v", err)
	}
}

// meta.json written before MiTube read months, years and year folders keeps
// the file's age, marked as guessed: the names date it on the next start.
func TestGuessedDatesAreReadAgainFromNames(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	old := `{"title":"Old","date":"2019-03-03","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	edited := `{"title":"Edited","date":"2001-05-05","video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	uploaded := `{"title":"Snow","date":"2024-03-10","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	for dir, meta := range map[string]string{"2008/2008-05 Spring fair": old, "2008/Edited by hand": edited, "2024/2024-03-10_snow": uploaded} {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		os.WriteFile(filepath.Join(root, dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(root, dir, MetaFile), []byte(meta), 0o644)
	}
	rel := filepath.Join("2008", "2008-05 Spring fair day.mp4")
	os.MkdirAll(filepath.Join(sources, "Videos", "2008"), 0o755)
	os.WriteFile(filepath.Join(sources, "Videos", rel), []byte("x"), 0o644)
	sidecar := filepath.Join(data, "sources", sourceID("Videos", rel))
	os.MkdirAll(sidecar, 0o755)
	os.WriteFile(filepath.Join(sidecar, MetaFile), []byte(`{"title":"Spring fair day","date":"2019-03-03","dateGuessed":true,"duration":1,"videoCodec":"h264","probed":99}`), 0o644)

	lib := openLib(t, root, Options{Sources: sources, Data: data})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	var m Meta
	b, _ := os.ReadFile(filepath.Join(root, "2024/2024-03-10_snow", MetaFile))
	json.Unmarshal(b, &m)
	if m.Date != "2024-03-10" || !m.DateGuessed {
		t.Errorf("an upload's folder, named after its guessed date, made it sure: %s (guessed %v)", m.Date, m.DateGuessed)
	}
	for dir, want := range map[string]string{
		filepath.Join(root, "2008/2008-05 Spring fair"): "2008-05",
		filepath.Join(root, "2008/Edited by hand"):      "2001-05-05", // a person's date stays
		sidecar: "2008-05",
	} {
		var m Meta
		b, _ := os.ReadFile(filepath.Join(dir, MetaFile))
		json.Unmarshal(b, &m)
		if m.Date != want || m.DateGuessed {
			t.Errorf("%s: meta.json says %s (guessed %v), want %s", dir, m.Date, m.DateGuessed, want)
		}
	}
}

func TestAge(t *testing.T) {
	for _, c := range []struct{ birthday, date, want string }{
		{"1990-06-15", "1996-06-15", "6"},
		{"1990-06-15", "1996-06-14", "5"},
		{"1990-06-15", "1996-12", "6"},
		{"1990-06-15", "1996", "5–6"},
		{"1990-06-15", "1994/1996", "3–6"},
		{"1990-06-15", "1990", "0"}, // born that year
		{"1990-06-15", "1989", ""},
		{"", "1996", ""},
		{"1990-06-15", "", ""},
	} {
		if got := Age(c.birthday, c.date); got != c.want {
			t.Errorf("Age(%s, %s) = %q, want %q", c.birthday, c.date, got, c.want)
		}
	}
}
