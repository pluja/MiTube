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
