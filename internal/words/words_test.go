package words

import "testing"

func TestHas(t *testing.T) {
	for _, c := range []struct {
		text, phrase string
		want         bool
	}{
		{"christmas, 2002", "christmas", true},
		{"merry christmas!", "christmas", true},
		{"christmas 2002", "christmas 2002", true},
		{"christmases", "christmas", false},
		{"a christmassy day", "christmas", false},
		{"xchristmas christmas", "christmas", true},
		{"cumpleanos de maya", "maya", true},
		{"anything", "", false},
	} {
		if got := Has(c.text, c.phrase); got != c.want {
			t.Errorf("Has(%q, %q) = %v", c.text, c.phrase, got)
		}
	}
}
