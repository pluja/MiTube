// Seed builds a demo MiTube (library + data) for trying the UI by hand:
// sample clips, a phone dump to split, a read-only source with videos to
// review, family accounts, profiles with photos, playlists, comments, likes
// and a guest link. It uses MiTube's
// own packages, so the result is exactly what the app would have written.
//
//	go run ./scripts/seed                 # → seed/library, seed/data, seed/sources
//	go run ./scripts/seed -bulk 20000     # plus 20,000 extra videos (hard links, ~no disk)
//
// Then: make dev-seed. Every account's password is "mitube-demo".
package main

import (
	"bytes"
	"flag"
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/auth"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/playlists"
	"mitube/internal/social"
)

const password = "mitube-demo"

var (
	libDir  = flag.String("library", "seed/library", "library folder to create")
	dataDir = flag.String("data", "seed/data", "data folder to create")
	srcDir  = flag.String("sources", "seed/sources", "sources folder to create")
	bulk    = flag.Int("bulk", 0, "extra videos to add for testing large libraries")
)

func main() {
	flag.Parse()
	for _, d := range []string{*libDir, *dataDir, *srcDir} {
		// Only ever wipe seed folders, never a real library.
		if !strings.Contains(filepath.ToSlash(d), "seed") {
			log.Fatalf("refusing to replace %s: seed folders must have \"seed\" in their path", d)
		}
		must(os.RemoveAll(d))
	}

	log.Print("making sample clips (needs ffmpeg)…")
	run("scripts/make-sample-library.sh", *libDir)
	extraClips()
	creteTrip()
	phoneDump()
	cameraRoll()

	// The server makes web copies when it starts.
	lib := get(library.Open(*libDir, library.Options{Sources: *srcDir, Data: *dataDir}))
	must(lib.Scan())
	lib.Wait()

	st := get(auth.Open(*dataDir))
	niri, _ := get2(st.Setup(st.SetupToken(), "Niri", password))
	join := func(name string) *auth.User {
		tok, _ := get2(st.CreateInvite(niri, auth.Family, ""))
		u, _ := get2(st.Join(tok, name, password))
		return u
	}
	maya, leo, grandma := join("Maya"), join("Leo"), join("Grandma")

	ppl := get(people.Open(lib.Root))
	profile := func(name, bio, birthday, color string, u *auth.User) {
		get(ppl.SetProfile(name, people.Profile{Bio: bio, Birthday: birthday}, niri))
		get(ppl.SetPhoto(name, bytes.NewReader(photo(color)), niri))
		if u != nil {
			get(ppl.Link(name, u.ID, u.Name, niri))
		}
	}
	profile("Maya", "Loves dinosaurs, cartwheels and sandcastles.", "2021-05-05", "0xffb36b", maya)
	profile("Leo", "Collects rocks. Will not leave the water.", "2023-02-11", "0x6bb8ff", leo)
	profile("Grandma", "Bakes the cookies. Knows every song.", "1952-09-30", "0x9be37a", grandma)

	pls := get(playlists.Open(lib.Root))
	get(pls.Create(playlists.Edit{Title: "Summer memories", Description: "Beaches, picnics and long evenings.", Visibility: playlists.Family,
		Videos: []string{"2026-08-02_crete-beach-day", "2025-06-21_summer-solstice-picnic", "2024-07-20_lake-weekend"}}, niri.ID, niri.Name))
	get(pls.Create(playlists.Edit{Title: "Leo's favourites", Visibility: playlists.Private,
		Videos: []string{"2025-02-09_snow-day", "2024-09-01_leo-first-day-of-school"}}, leo.ID, leo.Name))

	soc := social.NewStore()
	comment := func(videoID string, u *auth.User, text string, ago time.Duration) {
		v, _ := lib.Get(videoID)
		get(soc.Update(v.Dir(), func(d *social.Data) error {
			d.Comments = append(d.Comments, social.Comment{ID: social.NewID(), AuthorID: u.ID, Author: u.Name, Text: text, Created: time.Now().Add(-ago).UTC()})
			d.Likes = append(d.Likes, social.Like{UserID: u.ID, Name: u.Name, At: time.Now().Add(-ago).UTC()})
			d.Views += 3
			return nil
		}))
	}
	comment("2026-08-02_crete-beach-day", grandma, "So lovely! Look at Leo at 0:12 😂", 48*time.Hour)
	comment("2026-08-02_crete-beach-day", maya, "That's me building the sandcastle!", 5*time.Hour)
	comment("2025-12-24_christmas-eve", grandma, "Best paper hats yet.", 300*time.Hour)
	comment("2026-03-14_maya-first-bike-ride", leo, "I want a bike too", 2*time.Hour)

	// Chapters and a downloadable video.
	get(lib.UpdateMeta("2026-08-02_crete-beach-day", func(m *library.Meta) error {
		m.Description = "Sand everywhere, a jellyfish scare, and Leo refusing to leave the water.\n\n0:00 Arrival\n0:08 Swimming\n0:16 Ice cream"
		m.Downloadable = true
		return nil
	}))

	guestTok, _ := get2(st.CreateGuestLink(niri, auth.NewGuestLink{VideoID: "2025-12-24_christmas-eve", Label: "Aunt Sue",
		Pin: "123456", TTL: 30 * 24 * time.Hour}))

	if *bulk > 0 {
		bulkCopies(lib, *bulk)
	}

	fmt.Printf(`
Seeded %s, %s and %s.

  make dev-seed            then open the address Vite prints
  Inbox (admin):           a phone dump to split, 4 videos from "Camera roll" to review
  Accounts:                Niri (admin), Maya, Leo, Grandma: password %q
  Guest link (PIN 123456): /g/%s

`, *libDir, *dataDir, *srcDir, password, guestTok)
}

// extraClips adds what the sample library lacks: an iPhone-style HEVC/HDR
// clip (shows the web-copy conversion) and one filmed "on this day".
func extraClips() {
	clip := func(folder, file string, meta string, args ...string) {
		dir := filepath.Join(*libDir, folder[:4], folder)
		must(os.MkdirAll(dir, 0o755))
		run("ffmpeg", append(append([]string{"-v", "error", "-y"}, args...), filepath.Join(dir, file))...)
		must(os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o644))
	}
	clip("2025-06-01_sandcastle-contest", "IMG_4821.MOV",
		`{"title":"Sandcastle contest","description":"Maya built a moat. Leo built a second moat.","date":"2025-06-01","tags":["summer","beach"],"people":["Maya","Leo"],"video":"IMG_4821.MOV"}`,
		"-f", "lavfi", "-i", "testsrc2=size=1920x1080:rate=30:duration=8", "-f", "lavfi", "-i", "sine=duration=8",
		"-c:v", "libx265", "-pix_fmt", "yuv420p10le", "-x265-params", "log-level=error:colorprim=bt2020:transfer=arib-std-b67:colormatrix=bt2020nc",
		"-tag:v", "hvc1", "-c:a", "aac", "-shortest",
		// What an iPhone records: maker, model, local time and GPS (Sitges).
		"-movflags", "use_metadata_tags", "-metadata", "com.apple.quicktime.make=Apple",
		"-metadata", "com.apple.quicktime.model=iPhone 15 Pro",
		"-metadata", "com.apple.quicktime.creationdate=2025-06-01T17:20:00+0200",
		"-metadata", "com.apple.quicktime.location.ISO6709=+41.2370+001.8059+004.000/")
	today := time.Now()
	day := fmt.Sprintf("%d-%s", today.Year()-3, today.Format("01-02"))
	clip(day+"_pancake-morning", "video.mp4",
		`{"title":"Pancake morning","description":"Flipped one onto the ceiling.","date":"`+day+`","tags":["daily"],"people":["Leo","Grandma"],"video":"video.mp4"}`,
		"-f", "lavfi", "-i", "mandelbrot=size=1280x720:rate=25", "-f", "lavfi", "-i", "sine=frequency=520:duration=10",
		"-t", "10", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac", "-shortest")
}

// creteTrip adds a few days in Crete around the beach day, so there's an
// event to see (Events in the sidebar).
func creteTrip() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	for i, c := range []struct{ folder, title string }{
		{"2026-08-01_arrival", "Arrival at the hotel"}, {"2026-08-03_boat-trip", "Boat trip to Balos"},
		{"2026-08-04_old-harbour", "Old harbour at night"},
	} {
		dir := filepath.Join(*libDir, "2026", c.folder)
		must(os.MkdirAll(dir, 0o755))
		must(os.Link(clips[i%len(clips)], filepath.Join(dir, "video.mp4")))
		must(os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"`+c.title+`","date":"`+c.folder[:10]+
			`","place":"Chaniá, Greece","people":["Maya","Leo"],"tags":["holiday","greece"],"video":"video.mp4"}`), 0o644))
	}
}

// phoneDump copies a few clips into one folder, as a copied phone backup
// would be. MiTube lists it in the admin's Inbox, to be split.
func phoneDump() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	dir := filepath.Join(*libDir, "Phone dump")
	must(os.MkdirAll(dir, 0o755))
	for i, c := range clips[:3] {
		must(os.Link(c, filepath.Join(dir, fmt.Sprintf("VID_%d.mp4", i+1))))
	}
}

// cameraRoll fills a read-only source, "Camera roll", laid out the way a
// phone backup is. Its videos wait in the Inbox for review.
func cameraRoll() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	for i, name := range []string{"2025/07/VID_20250714_101500.mp4", "2025/08/VID_20250802_183000.mp4", "Edits/2025-12-31 New Year.mp4", "Edits/Summer recap.mp4"} {
		dest := filepath.Join(*srcDir, "Camera roll", name)
		must(os.MkdirAll(filepath.Dir(dest), 0o755))
		must(os.Link(clips[(i+3)%len(clips)], dest))
	}
}

// bulkCopies adds n videos as hard links to the sample clips (and their
// thumbnails), so they play but take almost no disk space.
func bulkCopies(lib *library.Library, n int) {
	srcs, _ := lib.List(library.Query{})
	tags := []string{"holiday", "birthday", "school", "summer", "winter", "daily", "park", "trip"}
	names := []string{"Maya", "Leo", "Grandma", "Grandpa", "Aunt Sue", "Uncle Tom", "Ana", "Ben"}
	for i := range n {
		src := srcs[i%len(srcs)]
		date := time.Date(2005+i%22, time.Month(1+i%12), 1+i%28, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		dir := filepath.Join(lib.Root, date[:4], fmt.Sprintf("%s_bulk-%d", date, i))
		must(os.MkdirAll(dir, 0o755))
		must(os.Link(src.VideoFile(), filepath.Join(dir, src.Video)))
		if src.Thumb != "" {
			os.Link(src.ThumbFile(), filepath.Join(dir, library.ThumbFile))
		}
		m := src.Meta
		m.Title, m.Date, m.Description, m.Web = fmt.Sprintf("Bulk clip %d", i), date, "", ""
		m.Tags = []string{tags[i%len(tags)], tags[(i/3)%len(tags)]}
		m.People = []string{names[i%len(names)], names[(i/5)%len(names)]}
		must(atomicfile.WriteJSON(filepath.Join(dir, library.MetaFile), m, 0o644))
	}
	log.Printf("added %d bulk videos", n)
}

// photo renders a small gradient JPEG to use as a profile picture.
func photo(color string) []byte {
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "gradients=size=400x400:c0="+color+":c1=0x5a3d8a:seed=3", "-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "-").Output()
	must(err)
	return out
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
