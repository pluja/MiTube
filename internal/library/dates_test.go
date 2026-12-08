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
		" 1987-12 ":             "1987-12",
		"1980":                  "1980",
		"1975-1982":             "1975/1982",
		"1975 – 1982":           "1975/1982",
		"1975 - 1982":           "1975/1982",
		"1975/1982":             "1975/1982",
		"1980s":                 "1980/1989",
		"1980's":                "1980/1989",
		"1987-12-24/1987-12-26": "1987-12-24/1987-12-26",
		"1980/1980":             "1980",
		"1931-05-17":            "1931-05-17", // people may write dates cameras can't have
		"1982-1975":             "",           // ends before it starts
		"1987-13":               "",
		"1987-02-30":            "",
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
		{"1975-1982 Pool with friends movie.mp4", "1975", "1975/1982"},
		{"1980 Beach day.mp4", "1980", "1980"},
		{"1987-12-25 Christmas lunch at aunt's house.mp4", "1987", "1987-12-25"},
		{"1989-1990 Carnaval parade clip.mp4", "1989", "1989/1990"},
		{"1987-12 Christmas.mp4", "", "1987-12"},
		{"1980s cartoons.mp4", "", "1980/1989"},
		{"1980_beach.mp4", "", "1980"},
		{"Christmas 1987.mp4", "", "1987"},
		{"Trip (1975-1982).mp4", "", "1975/1982"},
		{"Beach day.mp4", "1980", "1980"},                 // the year folder
		{"Beach day.mp4", "Summer 1980", "2015-06-01"},    // a folder only counts when it is just a date
		{"IMG_1987.MOV", "", "2015-06-01"},                // a camera's counter, not a year
		{"MVI 1987.MOV", "", "1987"},                      // …unless it stands alone
		{"1931-05-17 Wedding.mp4", "", "1931-05-17"},      // before cameras had clocks
		{"Room 2200 tour.mp4", "", "2015-06-01"},          // not a year
		{"VID_20250714_101500.mp4", "1980", "2025-07-14"}, // the name beats the folder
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
		{"1987-07-14", "1987", true},
		{"1987-07-14", "1987-07", true},
		{"1987-07-14", "1987-08", false},
		{"1980-03-01", "1975/1982", true},
		{"2015-06-01", "1980", false},       // the day a film was digitized
		{"1987-07-14", "1987-07-14", false}, // already exact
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
		"beach":     "1980",
		"christmas": "1987-12",
		"pool":      "1975/1982",
		"party-1":   "1987-12-24",
		"party-2":   "1987-12-25",
		"party-3":   "1987-12-26",
		"new-year":  "1988-01-01",
	})
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}

	all, _ := lib.List(Query{})
	if got := fmt.Sprint(ids(all)); got != "[new-year party-3 party-2 party-1 christmas beach pool]" {
		t.Errorf("newest first, by first possible day: %s", got)
	}
	if got := fmt.Sprint(lib.Facets(Query{}).Years); got != "[{1988 1} {1987 4} {1980 1} {1975 1}]" {
		t.Errorf("years: %s", got)
	}
	if items, _ := lib.List(Query{Year: "1975"}); fmt.Sprint(ids(items)) != "[pool]" {
		t.Errorf("1975: %v", ids(items))
	}
	if items, _ := lib.List(Query{From: "1980-01-01", To: "1989-12-31"}); len(items) != 6 {
		t.Errorf("1980s: %v, want all but the pool, filed under 1975", ids(items))
	}
	// A search names a time: all of a vague date must fit in it.
	for q, want := range map[string]string{
		"1980":      "[beach]",
		"1987":      "[party-3 party-2 party-1 christmas]",
		"christmas": "[christmas new-year party-3 party-2 party-1]", // its title first; the season runs to 6 January
		"new year":  "[new-year]",                                   // not "beach", which starts on 1 January
	} {
		if items, _ := lib.List(Query{Q: q}); fmt.Sprint(ids(items)) != want {
			t.Errorf("search %q: %v, want %s", q, ids(items), want)
		}
	}
	if items, exact := lib.OnThisDay("2026-01-01"); !exact || fmt.Sprint(ids(items)) != "[new-year]" {
		t.Errorf("on this day: %v (exact %v)", ids(items), exact)
	}
	events := lib.Events()
	if len(events) != 1 || events[0].ID != "1987-12-24_1988-01-01" && events[0].ID != "1987-12-24_1987-12-26" {
		t.Errorf("events: %+v", events)
	}
	for _, e := range events {
		if e.Count != 3 && e.Count != 4 {
			t.Errorf("event %s has %d videos: the vague ones must stay out", e.ID, e.Count)
		}
	}
	related := lib.Related(all[slices.IndexFunc(all, func(v Video) bool { return v.ID == "beach" })], 2)
	if fmt.Sprint(ids(related)) != "[pool christmas]" {
		t.Errorf("related to 1980: %v", ids(related))
	}
}

func TestEditingAVagueDate(t *testing.T) {
	root := writeMetas(t, map[string]string{"pool": "2015-06-01"})
	os.WriteFile(filepath.Join(root, "pool", MetaFile), []byte(`{"title":"Pool","date":"2015-06-01","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	lib := openLib(t, root, Options{})
	lib.Scan()
	d := Details{Title: "Pool", Date: "1975 - 1982"}
	if _, err := lib.SetDetails("pool", d); err != nil {
		t.Fatal(err)
	}
	var m Meta
	b, _ := os.ReadFile(filepath.Join(root, "pool", MetaFile))
	if err := json.Unmarshal(b, &m); err != nil || m.Date != "1975/1982" || m.DateGuessed {
		t.Errorf("meta.json after the edit: date %q, guessed %v (%v)", m.Date, m.DateGuessed, err)
	}
	if _, err := lib.SetDetails("pool", Details{Title: "Pool", Date: "some time ago"}); err == nil {
		t.Error("an unreadable date was saved")
	}
}

// A year folder of digitized films: their files are from 2015, and one
// "camera" date is the day it was digitized, another the real one.
func TestSplittingAYearFolder(t *testing.T) {
	root := t.TempDir()
	year := filepath.Join(root, "1987")
	os.MkdirAll(year, 0o755)
	digitized := time.Date(2015, 6, 1, 0, 0, 0, 0, time.UTC)
	for name, camera := range map[string]string{
		"1987-12-25 Christmas lunch.mp4": "",
		"1987 Newborn baby.mp4":          "1987-07-14T10:00:00Z", // inside 1987: makes it exact
		"1987 Community meeting.mp4":     "2015-06-01T10:00:00Z", // the digitizer's clock
		"1987-1990 Factory party.mp4":    "",
		"Grandma and her flowers.mp4":    "", // only the folder knows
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
	if n, err := lib.Split("1987"); err != nil || n != 5 {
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
		"Christmas lunch":         "1987-12-25",
		"Newborn baby":            "1987-07-14",
		"Community meeting":       "1987",
		"Factory party":           "1987/1990",
		"Grandma and her flowers": "1987",
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("dates:\n got %v\nwant %v", got, want)
	}
	if _, err := os.Stat(filepath.Join(year, "1987-1990_factory-party")); err != nil {
		t.Errorf("a span's folder is named with a dash: %v", err)
	}
}

// meta.json written before MiTube read months, years and year folders keeps
// the file's age, marked as guessed: the names date it on the next start.
func TestGuessedDatesAreReadAgainFromNames(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	old := `{"title":"Old","date":"2026-12-07","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	edited := `{"title":"Edited","date":"2001-05-05","video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	uploaded := `{"title":"Beach","date":"2024-03-10","dateGuessed":true,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`
	for dir, meta := range map[string]string{"1998/1998-02 Carnival": old, "1998/Edited by hand": edited, "2024/2024-03-10_beach": uploaded} {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		os.WriteFile(filepath.Join(root, dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(root, dir, MetaFile), []byte(meta), 0o644)
	}
	rel := filepath.Join("1998", "1998-02 Carnival day.mp4")
	os.MkdirAll(filepath.Join(sources, "Videos", "1998"), 0o755)
	os.WriteFile(filepath.Join(sources, "Videos", rel), []byte("x"), 0o644)
	sidecar := filepath.Join(data, "sources", sourceID("Videos", rel))
	os.MkdirAll(sidecar, 0o755)
	os.WriteFile(filepath.Join(sidecar, MetaFile), []byte(`{"title":"Carnival day","date":"2026-12-07","dateGuessed":true,"duration":1,"videoCodec":"h264","probed":99}`), 0o644)

	lib := openLib(t, root, Options{Sources: sources, Data: data})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	var m Meta
	b, _ := os.ReadFile(filepath.Join(root, "2024/2024-03-10_beach", MetaFile))
	json.Unmarshal(b, &m)
	if m.Date != "2024-03-10" || !m.DateGuessed {
		t.Errorf("an upload's folder, named after its guessed date, made it sure: %s (guessed %v)", m.Date, m.DateGuessed)
	}
	for dir, want := range map[string]string{
		filepath.Join(root, "1998/1998-02 Carnival"): "1998-02",
		filepath.Join(root, "1998/Edited by hand"):   "2001-05-05", // a person's date stays
		sidecar: "1998-02",
	} {
		var m Meta
		b, _ := os.ReadFile(filepath.Join(dir, MetaFile))
		json.Unmarshal(b, &m)
		if m.Date != want || m.DateGuessed {
			t.Errorf("%s: meta.json says %s (guessed %v), want %s", dir, m.Date, m.DateGuessed, want)
		}
	}
}
