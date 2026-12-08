package suggest

import (
	"strings"
	"testing"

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
	if f := facts(folder, "en"); !strings.Contains(f, "Sports day at school") {
		t.Errorf("made-up title missing:\n%s", f)
	}
	ai := library.Video{Meta: library.Meta{Title: "Kids racing in the sun", AutoTitle: true, TitleModel: "some-model", Date: "2004-06-01"}}
	if f := facts(ai, "en"); strings.Contains(f, "Kids racing") {
		t.Errorf("an AI's title was sent back:\n%s", f)
	}
}
