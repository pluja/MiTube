// Package places names where a video was filmed from the GPS position
// phones record, without any online service: the nearest town of over
// 15,000 people, from GeoNames (geonames.org, CC BY 4.0). Rebuild the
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
}

var (
	load  sync.Once
	towns []town
)

// maxKm: further than this from any town, say nothing rather than mislead.
const maxKm = 50

// Near returns "Town, Country" for the town nearest to a position, or ""
// if none is within 50 km.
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
			towns = append(towns, town{f[0], f[3], la, lo})
		}
	})
	best, bestKm := -1, math.Inf(1)
	for i, t := range towns {
		if km := distanceKm(lat, lon, t.lat, t.lon); km < bestKm {
			best, bestKm = i, km
		}
	}
	if best < 0 || bestKm > maxKm {
		return ""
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
