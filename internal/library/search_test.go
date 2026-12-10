package library

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"mitube/internal/words"
)

// searchLibrary makes a library of fake videos by folder name, and the
// subtitles of those with something said in them.
func searchLibrary(t *testing.T, videos map[string]Meta, said map[string]string) *Library {
	t.Helper()
	root := t.TempDir()
	for id, m := range videos {
		dir := filepath.Join(root, id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		if text, ok := said[id]; ok {
			m.Subtitles = "video.en.vtt"
			os.WriteFile(filepath.Join(dir, m.Subtitles), webVTT([]Cue{{Start: 0, End: 2, Text: text}}), 0o644)
		}
		m.Video, m.Duration, m.VideoCodec, m.Probed = "video.mp4", 1, "h264", 99
		b, _ := json.Marshal(m)
		os.WriteFile(filepath.Join(dir, MetaFile), b, 0o644)
	}
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	return lib
}

func found(lib *Library, q Query) string {
	items, _ := lib.List(q)
	return strings.Join(ids(items), " ")
}

func TestSearchFindsWordsNotParts(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{
		"sea":      {Title: "Un dia al mar", Date: "2020-07-01"},
		"marta":    {Title: "Marta's first steps", Date: "2021-03-01"},
		"sunbathe": {Title: "Tomar el sol", Date: "2022-08-01"},
		"cake":     {Title: "Cumple", Date: "2019-01-01", People: []string{"José Luis"}},
		"party":    {Title: "L'aniversari de l'Àlex", Date: "2018-05-02"},
	}, nil)
	for q, want := range map[string]string{
		"mar":          "sea marta", // the word before a word's start, though newer
		"Mart":         "marta",
		"arta":         "",
		"marta":        "marta",
		"jose":         "cake",
		"JOSÉ luis":    "cake",
		"aniversari":   "party",
		"alex":         "party",
		"l'aniversari": "party",
		"mar sol":      "",
		"tomar, sol!":  "sunbathe",
	} {
		if got := found(lib, Query{Q: q}); got != want {
			t.Errorf("search %q: %q, want %q", q, got, want)
		}
	}
}

func TestSearchRanksWhereAndHowItMatches(t *testing.T) {
	// The newer, the less telling, so the order can't come from the dates.
	lib := searchLibrary(t, map[string]Meta{
		"title":       {Title: "Picnic by the river", Date: "2001-06-01"},
		"tag":         {Title: "Saturday", Date: "2002-06-01", Tags: []string{"picnic"}},
		"title-start": {Title: "Picnicking", Date: "2003-06-01"},
		"description": {Title: "Sunday", Date: "2004-06-01", Description: "A picnic with the cousins"},
		"speech":      {Title: "Lunch", Date: "2005-06-01"},
		"elsewhere":   {Title: "Snow", Date: "2006-01-01"},
	}, map[string]string{"speech": "Who brought the picnic basket?", "elsewhere": "So cold!"})
	for q, want := range map[string]string{
		"picnic":         "title tag title-start description speech",
		"picnic river":   "title",
		"picnic cousins": "description",
		"basket picnic":  "speech",
		"picnic snow":    "",
	} {
		if got := found(lib, Query{Q: q}); got != want {
			t.Errorf("search %q: %q, want %q", q, got, want)
		}
	}
	// By date on request, or with nothing to match.
	for _, c := range []struct {
		q     Query
		order string
	}{
		{Query{Q: "picnic", Order: Newest}, "speech description title-start tag title"},
		{Query{Q: "picnic", Order: Oldest}, "title tag title-start description speech"},
		{Query{}, "elsewhere speech description title-start tag title"},
		{Query{Order: Newest}, "elsewhere speech description title-start tag title"},
		{Query{Order: Oldest}, "title tag title-start description speech elsewhere"},
		{Query{Q: "picnic", Offset: 1, Limit: 2}, "tag title-start"},
	} {
		if got := found(lib, c.q); got != c.order {
			t.Errorf("%+v: %q, want %q", c.q, got, c.order)
		}
	}
}

func TestSearchFollowsEdits(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{"kite": {Title: "Picnic", Date: "2010-04-03"}}, nil)
	if _, err := lib.SetDetails("kite", Details{Title: "Flying a kite", Date: "2010-04-03", People: []string{"Bruno"}}, someone); err != nil {
		t.Fatal(err)
	}
	if _, err := lib.SetSubtitles("kite", "en", []Cue{{Start: 0, End: 1, Text: "Higher, higher!"}}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"picnic": "", "kite": "kite", "bruno": "kite", "higher": "kite"} {
		if got := found(lib, Query{Q: q}); got != want {
			t.Errorf("search %q after editing: %q, want %q", q, got, want)
		}
	}
}

var (
	benchNames   = strings.Fields("Maya Leo Marta Pau Núria José Inés Hugo Clara Àlex Jordi Lucía Biel Ona Teo")
	benchPlaces  = []string{"Sitges, Spain", "Chaniá, Greece", "Funchal, Portugal", "Lyon, France", "Nantes, France", ""}
	benchCameras = []string{"Apple iPhone 15 Pro", "Sony", "GoPro", "Canon", ""}
	benchWords   = strings.Fields("mar playa casa jardín fiesta cumpleaños tarta regalos nieve montaña río paseo bici " +
		"coche abuela abuelo primos colegio verano invierno otoño primavera excursión barca piscina perro gato " +
		"canción baile cena comida desayuno tomar marcar marina amar llegar salir correr saltar reír dormir " +
		"l'aniversari d'estiu festa platja muntanya beach garden birthday cake presents snow mountain river walk " +
		"school summer winter holiday boat pool dog cat song dance dinner lunch breakfast")
)

func benchPick(r *rand.Rand, from []string, n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = from[r.IntN(len(from))]
	}
	return out
}

// benchLibrary: n invented videos, half with a description and half with
// a few minutes of speech.
func benchLibrary(b *testing.B, n int) *Library {
	lib, err := Open(b.TempDir(), Options{})
	if err != nil {
		b.Fatal(err)
	}
	r := rand.New(rand.NewPCG(1, 2))
	var before, after runtime.MemStats
	runtime.GC()
	runtime.ReadMemStats(&before)
	for i := range n {
		v := &Video{ID: fmt.Sprintf("video-%05d", i), Meta: Meta{
			Title:   strings.Join(benchPick(r, slices.Concat(benchWords, benchNames), 2+r.IntN(3)), " "),
			Date:    fmt.Sprintf("%d-%02d-%02d", 1985+r.IntN(42), 1+r.IntN(12), 1+r.IntN(28)),
			People:  benchPick(r, benchNames, r.IntN(4)),
			Tags:    benchPick(r, benchWords, r.IntN(3)),
			Authors: benchPick(r, benchNames, r.IntN(2)),
			Place:   benchPlaces[r.IntN(len(benchPlaces))],
			Camera:  benchCameras[r.IntN(len(benchCameras))],
		}}
		if r.IntN(2) == 0 {
			v.Description = strings.Join(benchPick(r, benchWords, 10+r.IntN(20)), " ")
		}
		speech := ""
		if r.IntN(2) == 0 {
			speech = strings.Join(benchPick(r, slices.Concat(benchWords, benchNames), 200+r.IntN(300)), " ")
		}
		v.indexDetails()
		v.search[inSpeech] = words.NewText(speech)
		lib.videos = append(lib.videos, v)
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	b.Logf("index: %d bytes a video", (after.HeapAlloc-before.HeapAlloc)/uint64(n))
	sortVideos(lib.videos)
	return lib
}

func BenchmarkSearch(b *testing.B) {
	lib := benchLibrary(b, 20000)
	for _, q := range []string{"mar", "maya playa", "navidad 1999", "a"} {
		b.Run(q, func(b *testing.B) {
			total := 0
			for b.Loop() {
				_, total = lib.List(Query{Q: q, Limit: 60})
			}
			b.ReportMetric(float64(total), "hits")
		})
	}
}
