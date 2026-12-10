package suggest

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"mitube/internal/faces"
	"mitube/internal/library"
)

func TestTidyTitle(t *testing.T) {
	if got := tidyTitle("  \"Maya blows\nout   the candles\" "); got != "Maya blows out the candles" {
		t.Errorf("got %q", got)
	}
	if got := tidyTitle(strings.Repeat("é", 500)); len([]rune(got)) != library.MaxTitle {
		t.Errorf("a long title is %d letters", len([]rune(got)))
	}
}

// A title MiTube made up from a folder's name still tells the model
// something; one an AI wrote would only be repeated.
func TestFactsShowMadeUpTitles(t *testing.T) {
	folder := library.Video{Meta: library.Meta{Title: "Sports day at school", AutoTitle: true, Date: "2004-06-01"}}
	if f := facts(folder, "en", nil, nil); !strings.Contains(f, "Sports day at school") {
		t.Errorf("made-up title missing:\n%s", f)
	}
	ai := library.Video{Meta: library.Meta{Title: "Kids racing in the sun", AutoTitle: true, TitleModel: "some-model", Date: "2004-06-01"}}
	if f := facts(ai, "en", nil, nil); strings.Contains(f, "Kids racing") {
		t.Errorf("an AI's title was sent back:\n%s", f)
	}
}

func TestFactsLeaveOutAnAIsDescription(t *testing.T) {
	theirs := library.Video{Meta: library.Meta{Description: "Ana wins the sack race.", Date: "2004-06-01"}}
	if f := facts(theirs, "en", nil, nil); !strings.Contains(f, "- Its description: Ana wins the sack race.\n") {
		t.Errorf("someone's description missing:\n%s", f)
	}
	ai := library.Video{Meta: library.Meta{Description: "Kids race in the sun.", DescriptionModel: "some-model", Date: "2004-06-01"}}
	if f := facts(ai, "en", nil, nil); strings.Contains(f, "Kids race") {
		t.Errorf("an AI's description was sent back:\n%s", f)
	}
}

func TestFactsSayWhoIsInItAndHowMuch(t *testing.T) {
	v := library.Video{Path: "1996/1996-12-25_christmas", Meta: library.Meta{Video: "Christmas 96.mp4", Date: "1996-12-25",
		Duration: 600, People: []string{"Ben", "Clara", "ana"}, Authors: []string{"Dad"}}}
	s := &Service{birthdays: func() map[string]string { return map[string]string{"Ana": "1990-06-15", "Clara": "2001-01-01"} }}
	seen := []faces.Likeness{{Name: "Ana", Seconds: 400}, {Name: "Ben", Seconds: 30}}
	f := facts(v, "en", s.people(v, seen), []string{"Opening presents", "Lunch at grandma's"})
	for _, want := range []string{
		"- Its file: 1996/1996-12-25_christmas/Christmas 96.mp4\n",
		// Clara was born later: no age, and no harm.
		"- People in it: Ana, 6 years old, on screen most of the time; Ben, on screen briefly; Clara\n",
		"- Filmed by: Dad\n",
		"- Other videos from the same day: Opening presents; Lunch at grandma's\n",
	} {
		if !strings.Contains(f, want) {
			t.Errorf("missing %q in:\n%s", want, f)
		}
	}
}

// A date that is only the file's age (copied in 2020) says nothing of how
// old anyone was, nor what else was filmed with it.
func TestGuessedDateGivesNoAges(t *testing.T) {
	v := library.Video{Meta: library.Meta{Date: "2020-05-03", DateGuessed: true, People: []string{"Ana"}}}
	s := &Service{birthdays: func() map[string]string { return map[string]string{"Ana": "1990-06-01"} }}
	if p := s.people(v, nil); p[0].age != "" {
		t.Errorf("Ana is %s years old by a guessed date", p[0].age)
	}
	if got := s.sameDay(v); got != nil {
		t.Errorf("same day as a guessed date: %v", got)
	}
}

// Tapes copied on a phone clip's day share its date only by their files.
func TestSameDayLeavesOutGuessedDates(t *testing.T) {
	root := t.TempDir()
	for id, meta := range map[string]string{
		"clip":  `"title":"Beach","date":"2020-05-03"`,
		"other": `"title":"Lunch","date":"2020-05-03"`,
		"tape":  `"title":"Tape wedding","date":"2020-05-03","dateGuessed":true`,
	} {
		os.MkdirAll(filepath.Join(root, id), 0o755)
		os.WriteFile(filepath.Join(root, id, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(root, id, library.MetaFile),
			[]byte(`{`+meta+`,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib, err := library.Open(root, library.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Wait)
	lib.Scan()
	clip, _ := lib.Get("clip")
	if got := (&Service{lib: lib}).sameDay(clip); fmt.Sprint(got) != "[Lunch]" {
		t.Errorf("same day: %v", got)
	}
}

// A long video's talk is cut down evenly, so its end still counts.
func TestTranscriptSpreadsOverTheVideo(t *testing.T) {
	var cues []library.Cue
	for i := range 1000 {
		cues = append(cues, library.Cue{Start: float64(i * 6), End: float64(i*6 + 5), Text: fmt.Sprintf("line %d", i)})
	}
	got := transcript(cues, 2000)
	lines := strings.Split(got, "\n")
	if len(got) > 2000 || !strings.HasPrefix(got, "[0:00] line 0\n") || !strings.Contains(lines[len(lines)-1], "line 9") {
		t.Errorf("%d characters, %d lines, from %q to %q", len(got), len(lines), lines[0], lines[len(lines)-1])
	}
	if !regexp.MustCompile(`(?m)^\[1:\d\d:\d\d\] line \d+$`).MatchString(got) {
		t.Errorf("times past an hour should read h:mm:ss: %q", lines[len(lines)-1])
	}
	if short := transcript(cues[:3], 2000); short != "[0:00] line 0\n[0:06] line 1\n[0:12] line 2" {
		t.Errorf("a short talk: %q", short)
	}
}
