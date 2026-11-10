// Demo builds a MiTube of real, freely licensed footage (Prelinger home
// movies, Wikimedia Commons clips with speech) with made-up but plausible
// details. Downloads are cached in demo/cache.
//
//	go run ./scripts/demo        # → demo/library, demo/data, demo/sources
package main

import (
	"crypto/md5"
	"crypto/sha1"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"mitube/internal/auth"
	"mitube/internal/library"
)

const password = "mitube-demo"

var dir = flag.String("dir", "demo", "folder to create (library, data, sources and the download cache)")

type clip struct {
	src        source
	from, secs int      // the part to keep, in seconds
	to         string   // path inside the demo folder
	meta       string   // meta.json written next to it, as a person would; "" for none
	tags       []string // what the camera wrote into the file, as ffmpeg key=value pairs
	modified   string   // the file's modification date, YYYY-MM-DD; "" for the filming date
}

type source struct{ url, credit string }

func archive(item, file, title string) source {
	return source{"https://archive.org/download/" + item + "/" + file,
		fmt.Sprintf("[%s](https://archive.org/details/%s), Prelinger Archives, public domain", title, item)}
}

// Commons stores files under the MD5 of their name; linking there directly
// saves a rate-limited redirect.
func commons(file, licence string) source {
	name := strings.ReplaceAll(file, " ", "_")
	sum := md5.Sum([]byte(name))
	h := hex.EncodeToString(sum[:])
	return source{"https://upload.wikimedia.org/wikipedia/commons/" + h[:1] + "/" + h[:2] + "/" + url.PathEscape(name),
		fmt.Sprintf("[%s](https://commons.wikimedia.org/wiki/File:%s), Wikimedia Commons, %s", strings.TrimSuffix(file, ".webm"), url.PathEscape(file), licence)}
}

func iphone(model, when, iso6709 string) []string {
	return []string{"com.apple.quicktime.make=Apple", "com.apple.quicktime.model=" + model,
		"com.apple.quicktime.creationdate=" + when, "com.apple.quicktime.location.ISO6709=" + iso6709}
}

func android(maker, model, when, iso6709 string) []string {
	t, _ := time.Parse("2006-01-02T15:04:05-0700", when)
	return []string{"com.android.manufacturer=" + maker, "com.android.model=" + model,
		"creation_time=" + t.UTC().Format(time.RFC3339), "location=" + iso6709}
}

func camera(make, model, when, iso6709 string) []string {
	t, _ := time.Parse("2006-01-02T15:04:05-0700", when)
	tags := []string{"make=" + make, "model=" + model, "creation_time=" + t.UTC().Format(time.RFC3339)}
	if iso6709 != "" {
		tags = append(tags, "location="+iso6709)
	}
	return tags
}

func gopro(when string) []string {
	t, _ := time.Parse("2006-01-02T15:04:05-0700", when)
	return []string{"creation_time=" + t.UTC().Format(time.RFC3339), "s:v:handler_name=GoPro AVC  "}
}

var (
	christmas  = archive("HMChristmasEaster98542", "98542.mp4", "Home Movie: Christmas, Easter, Family")
	birthday   = archive("HMthBirthdayParty97356", "97356.mp4", "Home Movie: 80th Birthday Party")
	florida    = archive("98954_hm_florida_1958", "98954.mp4", "Home Movie: Florida 1958")
	halloween  = archive("97355_hm_back_yard_and_halloween_parade", "97355.mp4", "Home Movie: Back Yard and Halloween Parade")
	passover   = archive("97084_hm_brooklyn_family_and_passover_seders", "97084.mp4", "Home Movie: Brooklyn Family and Passover Seders")
	honeymoon  = archive("98959_hm_honeymoon", "98959.mp4", "Home Movie: Honeymoon")
	lakeMead   = archive("HMBirthdayandLakeM97445", "97445.mp4", "Home Movie: Birthday and Lake Mead")
	picnic     = archive("HMChesterPennsylvan11656", "11656.mp4", "Home Movie: Chester, Pennsylvania Family, Picnic")
	yellowston = archive("97152_hm_yellowstone_park", "97152.mp4", "Home Movie: Yellowstone Park")
	japan      = archive("HMJapanHongKongT98636", "98636.mp4", "Home Movie: Japan, Hong Kong, Thailand, Norway")
	newHouse   = archive("97210_hm_home_vacations_to_buffalo_maine", "97210.mp4", "Home Movie: Home, Vacations to Buffalo & Maine")

	madeira   = commons("Madeira 2018 - Tommy auf Reisen -1.webm", "CC BY 3.0")
	portoSnt  = commons("Urlaub - Porto Santo 2018 - Madeira - Portugal.webm", "CC BY 3.0")
	espatlla  = commons("Espatlla de porc al forn recepta de Nadal.webm", "CC BY 3.0")
	pastina   = commons("Pastina in Brodo di Pollo, Ricetta Tradizionale Facile e Nutriente- 6vWP-K9dYo.webm", "CC BY 4.0")
	lunaPark  = commons("Luna Park Cais 8, Funchal, Madeira - Natal 2023 - 20231216 221125.webm", "CC BY-SA 4.0")
	santJoan  = commons("Revetlla de Sant Joan 2021.webm", "CC BY 3.0")
	russenrad = commons(`Video des "Russenrads" in München.webm`, "CC BY-SA 4.0")
	maracay   = commons("Birthday party family in northern Maracay, Venezuela.webm", "CC BY 4.0")
	bivouac1  = commons("20140216 Peuple Loup - Bivouac en Vercors - Le matériel.webm", "CC BY-SA 4.0")
	bivouac2  = commons("20140217 Peuple Loup - Bivouac en Vercors - Le camp de base.webm", "CC BY-SA 4.0")
	bivouac3  = commons("20140217 Peuple Loup - Bivouac en Vercors - Le sac à vadrouilles.webm", "CC BY-SA 4.0")
	marche    = commons("Balade au marché de noel 2022 à Saint-Étienne.webm", "CC BY-SA 4.0")
	cordoba   = commons("Procesión Semana Santa Córdoba.webm", "CC BY-SA 2.5")
	mascleta  = commons("Mascletá - Las Fallas de Valencia 2017.webm", "CC0")
	sanJuan   = commons("Noche de San Juan (Tarragona).webm", "CC0")
	montana   = commons("Easter Evening - Boulder Valley Montana.webm", "CC BY 3.0")
)

var clips = []clip{
	// Grandpa's films, digitized and catalogued by hand.
	{src: christmas, from: 0, secs: 90, to: "library/1931/1931-12-20_first-snow/video.mp4",
		meta: `{"title":"First snow at the old house","date":"1931-12-20","tags":["winter","home"],"people":["Dorothy"]}`},
	{src: christmas, from: 100, secs: 130, to: "library/1931/1931-12-25_christmas-at-the-old-house/video.mp4",
		meta: `{"title":"Christmas at the old house","description":"Dorothy's new doll, the tree, and Great-grandpa Walter by the fire.","date":"1931-12-25","tags":["christmas","family"],"people":["Dorothy","Walter"]}`},
	{src: christmas, from: 270, secs: 140, to: "library/1932/1932-03-27_easter-in-the-garden/video.mp4",
		meta: `{"title":"Easter in the garden","description":"The bunnies were a surprise from the neighbours.","date":"1932-03-27","tags":["easter","garden"],"people":["Dorothy"]}`},
	{src: honeymoon, from: 80, secs: 140, to: "library/1940/1940-09-14_honeymoon-in-the-mountains/video.mp4",
		meta: `{"title":"Honeymoon in the mountains","description":"Waterfalls, a dam, and a very long drive.","date":"1940-09-14","tags":["honeymoon","trip"],"people":["Dorothy","Frank"]}`},
	{src: passover, from: 260, secs: 160, to: "library/1950/1950-04-01_seder-at-aunt-ruths/video.mp4",
		meta: `{"title":"Seder at Aunt Ruth's","date":"1950-04-01","place":"Brooklyn, United States","tags":["passover","family"],"people":["Ruth","Frank"]}`},
	{src: passover, from: 500, secs: 160, to: "library/1950/1950-04-02_boardwalk/video.mp4",
		meta: `{"title":"On the boardwalk","date":"1950-04-02","place":"Brooklyn, United States","tags":["beach"],"people":["Ruth"]}`},
	{src: halloween, from: 40, secs: 90, to: "library/1952/1952-05-18_susans-new-dress/video.mp4",
		meta: `{"title":"Susan's new dress","date":"1952-05-18","tags":["spring"],"people":["Susan"]}`},
	{src: halloween, from: 600, secs: 68, to: "library/1952/1952-10-31_halloween-parade/video.mp4",
		meta: `{"title":"Halloween parade","date":"1952-10-31","tags":["halloween"],"people":["Susan"]}`},
	{src: birthday, from: 0, secs: 180, to: "library/1954/1954-06-12_mabels-80th-birthday/video.mp4",
		meta: `{"title":"Mabel's 80th birthday","description":"The whole family came. Aunt Ruth brought the cake.","date":"1954-06-12","tags":["birthday","family"],"people":["Mabel","Ruth","Frank"]}`},
	{src: florida, from: 200, secs: 70, to: "library/1958/1958-03-08_arrival-in-miami-beach/video.mp4",
		meta: `{"title":"Arrival in Miami Beach","date":"1958-03-08","place":"Miami Beach, United States","tags":["trip","florida"],"people":["Frank","Dorothy"]}`},
	{src: florida, from: 255, secs: 90, to: "library/1958/1958-03-09_first-swim/video.mp4",
		meta: `{"title":"First swim of the year","date":"1958-03-09","place":"Miami Beach, United States","tags":["trip","florida","beach"],"people":["Frank"]}`},
	{src: florida, from: 500, secs: 130, to: "library/1958/1958-03-10_seaquarium/video.mp4",
		meta: `{"title":"Dolphins at the Seaquarium","date":"1958-03-10","place":"Miami, United States","tags":["trip","florida"],"people":["Frank","Dorothy"]}`},
	{src: picnic, from: 60, secs: 140, to: "library/1959/1959-07-04_church-picnic/video.mp4",
		meta: `{"title":"Church picnic","date":"1959-07-04","place":"Chester, United States","tags":["summer","picnic"],"people":["Susan","Frank"]}`},
	{src: newHouse, from: 260, secs: 120, to: "library/1962/1962-05-20_the-new-house/video.mp4",
		meta: `{"title":"The new house","description":"Tulips, the new car, and everyone on the patio.","date":"1962-05-20","tags":["home"],"people":["Susan","Dorothy","Frank"]}`},

	// More reels, digitized but not looked at yet: no dates, no names.
	{src: yellowston, from: 420, secs: 150, to: "sources/Digitized films/Box 2/reel_07.mp4", modified: "2019-03-02"},
	{src: yellowston, from: 640, secs: 180, to: "sources/Digitized films/Box 2/reel_08.mp4", modified: "2019-03-02"},
	{src: lakeMead, from: 280, secs: 150, to: "sources/Digitized films/Box 2/reel_11.mp4", modified: "2019-03-02"},
	{src: japan, from: 0, secs: 200, to: "sources/Digitized films/Box 3/reel_14.mp4", modified: "2019-03-09"},
	{src: japan, from: 255, secs: 80, to: "sources/Digitized films/Box 3/reel_15.mp4", modified: "2019-03-09"},

	// A trip copied off an iPhone into one folder: the Inbox offers to split it.
	{src: madeira, from: 60, secs: 90, to: "library/Madeira 2018/IMG_0412.MOV", tags: iphone("iPhone 8", "2018-05-12T11:02:10+0100", "+32.6496-016.9086/")},
	{src: madeira, from: 400, secs: 90, to: "library/Madeira 2018/IMG_0418.MOV", tags: iphone("iPhone 8", "2018-05-13T16:40:00+0100", "+32.7400-017.0000/")},
	{src: madeira, from: 900, secs: 90, to: "library/Madeira 2018/IMG_0431.MOV", tags: iphone("iPhone 8", "2018-05-14T10:15:00+0100", "+32.6669-016.9241/")},
	{src: portoSnt, from: 20, secs: 90, to: "library/Madeira 2018/IMG_0440.MOV", tags: iphone("iPhone 8", "2018-05-15T13:30:00+0100", "+33.0617-016.3361/")},

	// Folders someone named, but no meta.json: MiTube titles them.
	{src: bivouac1, from: 10, secs: 90, to: "library/2014/2014-02-16 Bivouac Vercors/GOPR0142.MP4", tags: gopro("2014-02-16T10:20:00+0100")},
	{src: bivouac2, from: 10, secs: 90, to: "library/2014/2014-02-17 Vercors camp de base/GOPR0150.MP4", tags: gopro("2014-02-17T09:05:00+0100")},
	{src: bivouac3, from: 10, secs: 90, to: "library/2014/2014-02-17 Vercors sac/GOPR0151.MP4", tags: gopro("2014-02-17T15:45:00+0100")},
	{src: cordoba, from: 30, secs: 90, to: "library/2013/Semana Santa Córdoba/MVI_0123.MOV",
		tags: camera("Canon", "Canon PowerShot SX260 HS", "2013-03-28T21:40:00+0100", "+37.8790-004.7790/")},
	{src: mascleta, from: 60, secs: 90, to: "library/2017/Falles/VID_20170319_140012.mp4",
		tags: android("samsung", "SM-G930F", "2017-03-19T14:00:12+0100", "+39.4699-000.3763/")},
	{src: marche, from: 30, secs: 90, to: "library/2022/Marché de Noël/VID_20221203_164500.mp4",
		tags: android("Google", "Pixel 6", "2022-12-03T16:45:00+0100", "+45.4397+004.3872/")},
	{src: montana, from: 0, secs: 90, to: "library/2015/2015-04-05/video.mp4"},

	// The family's phones, backed up as they are. Videos wait in the Inbox.
	{src: espatlla, from: 20, secs: 120, to: "sources/Phone/DCIM/Camera/PXL_20231224_183012.mp4",
		tags: android("Google", "Pixel 7", "2023-12-24T18:30:12+0100", "+41.3874+002.1686/")},
	{src: pastina, from: 10, secs: 120, to: "sources/Phone/DCIM/Camera/20240114_131500.mp4",
		tags: android("samsung", "SM-S911B", "2024-01-14T13:15:00+0100", "+44.4949+011.3426/")},
	{src: lunaPark, from: 0, secs: 24, to: "sources/Phone/DCIM/Camera/PXL_20231216_221125.mp4",
		tags: android("Google", "Pixel 7", "2023-12-16T22:11:25+0000", "+32.6447-016.9128/")},
	{src: santJoan, from: 0, secs: 40, to: "sources/Phone/WhatsApp/Media/WhatsApp Video/VID-20210623-WA0004.mp4"},
	{src: russenrad, from: 0, secs: 64, to: "sources/Phone/WhatsApp/Media/WhatsApp Video/VID-20190925-WA0012.mp4"},
	{src: maracay, from: 0, secs: 41, to: "sources/Phone/WhatsApp/Media/WhatsApp Video/VID-20190312-WA0007.mp4"},
	{src: sanJuan, from: 120, secs: 90, to: "sources/Phone/DCIM/Camera/IMG_2231.MOV",
		tags: iphone("iPhone 11", "2019-06-23T23:40:00+0200", "+41.1150+001.2580/")},
}

// private reads demo/clips.json, clips that may be used for testing but
// not shared, such as other people's YouTube videos:
//
//	[{"url": "https://www.youtube.com/watch?v=…", "credit": "…", "from": 150, "secs": 120,
//	  "to": "sources/Camcorder/MAH00412.MP4", "tags": ["make=Sony", "creation_time=2005-12-25T10:00:00Z"]}]
func private() []clip {
	b, err := os.ReadFile(filepath.Join(*dir, "clips.json"))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	must(err)
	var list []struct {
		URL, Credit, To, Meta, Modified string
		From, Secs                      int
		Tags                            []string
	}
	must(json.Unmarshal(b, &list))
	out := make([]clip, len(list))
	for i, c := range list {
		out[i] = clip{src: source{c.URL, c.Credit}, from: c.From, secs: c.Secs, to: c.To, meta: c.Meta, tags: c.Tags, modified: c.Modified}
	}
	return out
}

func main() {
	flag.Parse()
	// Only ever wipe a demo folder, never a real library.
	if !strings.Contains(filepath.ToSlash(*dir), "demo") {
		log.Fatalf("refusing to use %s: the demo folder must have \"demo\" in its path", *dir)
	}
	for _, d := range []string{"library", "data", "sources"} {
		must(os.RemoveAll(filepath.Join(*dir, d)))
	}
	cache := filepath.Join(*dir, "cache")
	must(os.MkdirAll(cache, 0o755))

	all := slices.Concat(clips, private())
	var credits []string
	for i, c := range all {
		part := filepath.Join(cache, c.key()+".mp4")
		if _, err := os.Stat(part); err != nil {
			log.Printf("[%d/%d] downloading %ds of %s", i+1, len(all), c.secs, c.src.url)
			download(c, part)
		}
		c.place(part)
		if !slices.Contains(credits, c.src.credit) {
			credits = append(credits, c.src.credit)
		}
	}
	must(os.WriteFile(filepath.Join(*dir, "CREDITS.md"), []byte("# Where the demo videos come from\n\n- "+strings.Join(credits, "\n- ")+"\n"), 0o644))

	lib := get(library.Open(filepath.Join(*dir, "library"), library.Options{Sources: filepath.Join(*dir, "sources"), Data: filepath.Join(*dir, "data")}))
	must(lib.Scan())
	lib.Wait()
	st := get(auth.Open(filepath.Join(*dir, "data")))
	niri, _ := get2(st.Setup(st.SetupToken(), "Niri", password))
	tok, _ := get2(st.CreateInvite(niri, auth.Family, ""))
	get2(st.Join(tok, "Grandma", password))

	fmt.Printf(`
Built %s: %d videos, credits in %s.

  make dev-demo        then sign in as Niri (admin) or Grandma, password %q
  Inbox:               a Madeira trip to split, phone and digitized-film sources to review

`, *dir, len(all), filepath.Join(*dir, "CREDITS.md"), password)
}

func (c clip) key() string {
	h := sha1.Sum(fmt.Appendf(nil, "%s|%d|%d", c.src.url, c.from, c.secs))
	return hex.EncodeToString(h[:8])
}

func download(c clip, out string) {
	src := out + ".src"
	defer os.Remove(src)
	for try := 1; ; try++ {
		get, skip := fetch, c.from
		if strings.Contains(c.src.url, "youtube.com/") {
			get, skip = youtube, min(c.from, lead)
		}
		err := get(c.src.url, c.from, c.secs, src)
		if err == nil {
			tmp := out + ".part.mp4"
			err = exec.Command("ffmpeg", "-v", "error", "-y", "-ss", fmt.Sprint(skip), "-i", src, "-t", fmt.Sprint(c.secs),
				"-map", "0:v:0", "-map", "0:a:0?", "-vf", "scale=-2:'min(720,ih)'", "-c:v", "libx264", "-preset", "veryfast", "-crf", "27", "-pix_fmt", "yuv420p",
				"-c:a", "aac", "-b:a", "96k", "-ac", "2", "-write_tmcd", "0", "-movflags", "+faststart", tmp).Run()
			if err == nil && duration(tmp) < float64(c.secs)-1 {
				err = fmt.Errorf("only %.0f s came out", duration(tmp))
			}
			if err == nil {
				must(os.Rename(tmp, out))
				return
			}
			os.Remove(tmp)
		}
		if try == 3 {
			log.Fatalf("couldn't download %s (%d s from %d s): %v", c.src.url, c.secs, c.from, err)
		}
		log.Printf("%v; trying again in %d s", err, 30*try)
		time.Sleep(time.Duration(30*try) * time.Second)
	}
}

// yt-dlp starts a section's picture at the next keyframe, up to ~10 s after
// its sound, so youtube fetches from lead seconds earlier.
const lead = 15

func youtube(url string, from, secs int, out string) error {
	cmd := exec.Command("yt-dlp", "-q", "--no-warnings", "--no-progress", "-f", "bv*[height<=720]+ba/b[height<=720]",
		"--merge-output-format", "mkv", "--download-sections", fmt.Sprintf("*%d-%d", max(0, from-lead), from+secs+5), "-o", out, url)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		return err
	}
	return os.Rename(out+".mkv", out)
}

// Wikimedia rejects ffmpeg's burst of range requests when it seeks over
// HTTP. fetch makes a few sequential ones instead, into a sparse file: the
// file's ends (headers, index) and the stretch around the clip, estimated
// from the average bitrate.
func fetch(url string, from, secs int, out string) error {
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	const ends = 4 << 20
	size, err := getRange(url, f, 0, ends)
	if err != nil {
		return err
	}
	if err := f.Truncate(size); err != nil {
		return err
	}
	if size > ends {
		if _, err := getRange(url, f, max(ends, size-ends), size); err != nil {
			return err
		}
	}
	d := duration(out)
	if d == 0 {
		return fmt.Errorf("can't tell how long %s is", url)
	}
	at := func(sec float64) int64 { return min(size, max(0, int64(float64(size)*sec/d))) }
	a, b := at(float64(from)-30), at(float64(from+secs)+30)
	margin := (b - a) / 4 // bitrates vary
	_, err = getRange(url, f, max(0, a-margin), min(size, b+margin))
	return err
}

func getRange(url string, f *os.File, from, to int64) (size int64, err error) {
	for try := 1; ; try++ {
		time.Sleep(3 * time.Second)
		req, _ := http.NewRequest("GET", url, nil)
		req.Header.Set("User-Agent", "MiTube-demo-script/1.0")
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-%d", from, to-1))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			return 0, err
		}
		if wait, _ := strconv.Atoi(resp.Header.Get("Retry-After")); resp.StatusCode == http.StatusTooManyRequests && wait > 0 && try < 4 {
			resp.Body.Close()
			log.Printf("rate-limited; waiting %d s as asked", wait)
			time.Sleep(time.Duration(wait) * time.Second)
			continue
		}
		return save(resp, f, from)
	}
}

func save(resp *http.Response, f *os.File, at int64) (size int64, err error) {
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusPartialContent {
		return 0, fmt.Errorf("%s: %s", resp.Request.URL, resp.Status)
	}
	_, total, _ := strings.Cut(resp.Header.Get("Content-Range"), "/")
	if size, err = strconv.ParseInt(total, 10, 64); err != nil {
		return 0, fmt.Errorf("%s: no size in %q", resp.Request.URL, resp.Header.Get("Content-Range"))
	}
	_, err = io.Copy(io.NewOffsetWriter(f, at), resp.Body)
	return size, err
}

func duration(file string) float64 {
	out, _ := exec.Command("ffprobe", "-v", "error", "-show_entries", "format=duration", "-of", "csv=p=0", file).Output()
	d, _ := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
	return d
}

func (c clip) place(part string) {
	dest := filepath.Join(*dir, c.to)
	must(os.MkdirAll(filepath.Dir(dest), 0o755))
	args := []string{"-v", "error", "-y", "-i", part, "-map", "0:v:0", "-map", "0:a:0?", "-c", "copy", "-map_metadata", "-1", "-movflags", "use_metadata_tags"}
	for _, t := range c.tags {
		k, v, _ := strings.Cut(t, "=")
		if s, ok := strings.CutPrefix(k, "s:v:"); ok {
			args = append(args, "-metadata:s:v", s+"="+v)
		} else {
			args = append(args, "-metadata", k+"="+v)
		}
	}
	run("ffmpeg", append(args, dest)...)
	if c.meta != "" {
		meta := strings.TrimSuffix(c.meta, "}") + `,"video":"` + filepath.Base(dest) + `"}`
		must(os.WriteFile(filepath.Join(filepath.Dir(dest), library.MetaFile), []byte(meta), 0o644))
	}
	if day := c.date(); day != "" {
		t, _ := time.ParseInLocation(time.DateOnly, day, time.Local)
		t = t.Add(12 * time.Hour)
		must(os.Chtimes(dest, t, t))
	}
}

// Phones keep the filming time as the file's date; digitized films get
// the day they were scanned.
func (c clip) date() string {
	if c.modified != "" {
		return c.modified
	}
	for _, t := range c.tags {
		for _, k := range []string{"com.apple.quicktime.creationdate=", "creation_time="} {
			if v, ok := strings.CutPrefix(t, k); ok {
				return v[:10]
			}
		}
	}
	return ""
}

func run(name string, args ...string) {
	cmd := exec.Command(name, args...)
	cmd.Stderr = os.Stderr
	must(cmd.Run())
}

func must(err error) {
	if err != nil {
		log.Fatal(err)
	}
}

func get[T any](v T, err error) T {
	must(err)
	return v
}

func get2[A, B any](a A, b B, err error) (A, B) {
	must(err)
	return a, b
}
