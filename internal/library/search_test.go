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

// A search word with an apostrophe is found without the part it elides,
// as a text's is: "Maya's" finds "Maya", "l'anniversaire" "Anniversaire".
// An accent typed apart from its letter folds as one typed with it.
func TestSearchAcrossApostrophesAndAccents(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{
		"maya":   {Title: "Maya 5th birthday", Date: "2020-07-01"},
		"leo":    {Title: "Anniversaire de Léo", Date: "2021-03-01"},
		"brien":  {Title: "Barbecue at the O'Briens", Date: "2022-08-01"},
		"nuria":  {Title: "Nu\u0301ria al parc", Date: "2019-01-01"},
		"sunday": {Title: "Sunday at the park", Date: "2018-05-02"},
	}, nil)
	for q, want := range map[string]string{
		"Maya's birthday": "maya",
		"l'anniversaire":  "leo",
		"L’anniversaire":  "leo",
		"o'briens":        "brien",
		"obriens":         "brien",
		"nuria":           "nuria",
		"Núria":           "nuria",
		"Nu\u0301ria":     "nuria",
		"it's sunday":     "",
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

func TestSearchAddsPictureMatchesAfterWords(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{
		"words":     {Title: "A day by the sea", Date: "2001-06-01"},
		"both":      {Title: "Sea view", Date: "2010-06-01"},
		"beach":     {Title: "Saturday", Date: "2015-07-01"},
		"boat":      {Title: "Sunday", Date: "2016-07-01", People: []string{"Nora"}},
		"elsewhere": {Title: "Snow", Date: "2014-01-01"},
	}, nil)
	pictures := map[string]Sighting{"beach": {At: 12, Score: 0.31}, "boat": {At: 0, Score: 0.28}, "both": {At: 5, Score: 0.3}}
	for _, c := range []struct {
		q    Query
		want string
	}{
		{Query{Q: "sea", Pictures: pictures}, "both words beach boat"},
		{Query{Q: "sea", Pictures: pictures, Order: Newest}, "both words boat beach"},
		{Query{Q: "sea", Pictures: pictures, Order: Oldest}, "words both beach boat"},
		{Query{Q: "sea", Pictures: pictures, Offset: 1, Limit: 2}, "words beach"},
		{Query{Q: "sea", Pictures: pictures, Year: "2015"}, "beach"},
		{Query{Q: "sea", Pictures: pictures, Person: "nora"}, "boat"},
		{Query{Q: "sea", Pictures: pictures, From: "2015-01-01", To: "2015-12-31"}, "beach"},
		{Query{Q: "sea 2016", Pictures: pictures}, "boat"},
		{Query{Q: "sea"}, "both words"},
	} {
		if got := found(lib, c.q); got != c.want {
			t.Errorf("%+v: %q, want %q", c.q, got, c.want)
		}
	}

	items, total := lib.List(Query{Q: "sea", Pictures: pictures})
	if total != 4 || items[0].SeenAt != nil || items[2].SeenAt == nil || *items[2].SeenAt != 12 || *items[3].SeenAt != 0 {
		t.Errorf("a video found by words has no seenAt, one found by its pictures has: %d %+v", total, items)
	}
	if v, _ := lib.Get("beach"); v.SeenAt != nil {
		t.Error("seenAt leaked into the library's own copy")
	}
	years := lib.Facets(Query{Q: "sea", Pictures: pictures}).Years
	if fmt.Sprint(years) != "[{2016 1} {2015 1} {2010 1} {2001 1}]" {
		t.Errorf("facets count picture matches too: %v", years)
	}
}

// A video found by what's said in it says when: the first line saying the
// most of what its own text doesn't have.
func TestSearchSaysWhenWordsAreSaid(t *testing.T) {
	lib := searchLibrary(t, map[string]Meta{
		"picnic": {Title: "Picnic by the river", Date: "2001-06-01", People: []string{"Maya"}},
		"tree":   {Title: "The tree", Date: "2002-12-25"},
	}, nil)
	for id, cues := range map[string][]Cue{
		"picnic": {
			{Start: 1, End: 2, Text: "Who brought the basket?"},
			{Start: 5.5, End: 7, Text: "Maya, pass the basket of strawberries"},
			{Start: 9, End: 10, Text: "Strawberries!"},
			{Start: 12, End: 13, Text: "It's not Christmas yet"},
		},
		"tree": {{Start: 3, End: 4, Text: "Merry Christmas, everyone"}},
	} {
		if _, err := lib.SetSubtitles(id, "en", cues); err != nil {
			t.Fatal(err)
		}
	}
	for q, want := range map[string]string{
		"picnic":              "picnic",         // in its title
		"river basket":        "picnic@1",       // only one word said
		"basket":              "picnic@1",       // the first of two lines
		"basket strawberries": "picnic@5.5",     // the line with both
		"strawb":              "picnic@5.5",     // the start of a word, as search finds them
		"maya basket":         "picnic@1",       // Maya is in it: only the basket is said
		"Maya's basket":       "picnic@1",       // and is found without its 's
		"awberries":           "",               // inside a word
		"christmas":           "tree picnic@12", // filmed then, or only saying so
		"tree christmas":      "tree",
	} {
		items, _ := lib.List(Query{Q: q})
		var got []string
		for _, v := range items {
			if v.SeenAt != nil {
				t.Errorf("search %q: %s seen at %v", q, v.ID, *v.SeenAt)
			}
			if v.SaidAt != nil {
				got = append(got, fmt.Sprintf("%s@%v", v.ID, *v.SaidAt))
			} else {
				got = append(got, v.ID)
			}
		}
		if strings.Join(got, " ") != want {
			t.Errorf("search %q: %q, want %q", q, strings.Join(got, " "), want)
		}
	}
	if v, _ := lib.Get("picnic"); v.SaidAt != nil {
		t.Error("saidAt leaked into the library's own copy")
	}
}

func TestPictureWordsLeaveTimesOut(t *testing.T) {
	for search, want := range map[string]string{
		"the sea 2015":     "the sea",
		"Autobús, ROJO!":   "autobus rojo",
		"Christmas 2002":   "",
		"snow at nadal":    "snow at",
		"a dog":            "a dog",
		"":                 "",
		"Semana Santa mar": "mar",
	} {
		if got := PictureWords(search); got != want {
			t.Errorf("PictureWords(%q) = %q, want %q", search, got, want)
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
