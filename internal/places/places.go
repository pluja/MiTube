// Package places names where a video was filmed from the GPS position
// phones record, without any online service: a town of over 15,000
// people, from GeoNames (geonames.org, CC BY 4.0). Rebuild the
// list with `go run ./scripts/geonames`.
package places

import (
	"bufio"
	"bytes"
	"compress/gzip"
	_ "embed"
	"math"
	"regexp"
	"strconv"
	"strings"
	"sync"
)

//go:embed places.tsv.gz
var data []byte

type town struct {
	name, country string
	lat, lon      float64
	people        int // thousands
}

var (
	load  sync.Once
	towns []town
)

const (
	maxKm = 50 // further than this from any town, say nothing rather than mislead
	// A town several times bigger and at most townKm further away than the
	// nearest one wins: a clip filmed in Funchal is in "Funchal", not in the
	// parish next door, but Sitges stays Sitges.
	townKm    = 5
	townTimes = 3
)

// Near returns "Town, Country", or "" if no town is within maxKm.
func Near(lat, lon float64) string {
	load.Do(func() {
		gz, err := gzip.NewReader(bytes.NewReader(data))
		if err != nil {
			panic(err) // embedded at build time
		}
		sc := bufio.NewScanner(gz)
		for sc.Scan() {
			f := strings.Split(sc.Text(), "\t")
			la, _ := strconv.ParseFloat(f[1], 64)
			lo, _ := strconv.ParseFloat(f[2], 64)
			people, _ := strconv.Atoi(f[4])
			towns = append(towns, town{f[0], f[3], la, lo, people})
		}
	})
	km := make([]float64, len(towns))
	nearest := -1
	for i, t := range towns {
		km[i] = distanceKm(lat, lon, t.lat, t.lon)
		if nearest < 0 || km[i] < km[nearest] {
			nearest = i
		}
	}
	if nearest < 0 || km[nearest] > maxKm {
		return ""
	}
	best := nearest
	for i, t := range towns {
		if km[i] <= km[nearest]+townKm && t.people >= townTimes*towns[nearest].people && t.people > towns[best].people {
			best = i
		}
	}
	if t := towns[best]; t.country != "" {
		return t.name + ", " + t.country
	}
	return towns[best].name
}

// distanceKm is accurate enough for "which town is closest".
func distanceKm(lat1, lon1, lat2, lon2 float64) float64 {
	const r = 6371
	x := (lon2 - lon1) * math.Cos((lat1+lat2)/2*math.Pi/180)
	y := lat2 - lat1
	return math.Hypot(x, y) * math.Pi / 180 * r
}

var iso6709 = regexp.MustCompile(`^([+-]\d+(?:\.\d+)?)([+-]\d+(?:\.\d+)?)`)

// ParseISO6709 reads a position as cameras store it, e.g.
// "+35.5138+024.0180+012.345/".
func ParseISO6709(s string) (lat, lon float64, ok bool) {
	m := iso6709.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return 0, 0, false
	}
	lat, err1 := strconv.ParseFloat(m[1], 64)
	lon, err2 := strconv.ParseFloat(m[2], 64)
	if err1 != nil || err2 != nil || math.Abs(lat) > 90 || math.Abs(lon) > 180 || lat == 0 && lon == 0 {
		return 0, 0, false
	}
	return lat, lon, true
}
