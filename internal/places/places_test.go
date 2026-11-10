package places

import "testing"

func TestNear(t *testing.T) {
	for _, c := range []struct {
		pos, want string
	}{
		{"+35.5138+024.0180+012.345/", "Chaniá, Greece"},
		{"+41.3874+002.1686/", "Barcelona, Spain"},
		{"-33.8688+151.2093/", "Sydney, Australia"},
		{"+00.0000+000.0000/", ""}, // "no fix", not a place in the ocean
		{"+40.0000-030.0000/", ""}, // mid-Atlantic: no town nearby
	} {
		got := ""
		if lat, lon, ok := ParseISO6709(c.pos); ok {
			got = Near(lat, lon)
		}
		if got != c.want {
			t.Errorf("%s: got %q, want %q", c.pos, got, c.want)
		}
	}
}
