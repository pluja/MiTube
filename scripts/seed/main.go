// Seed builds a demo MiTube for trying the UI by hand. It writes through
// MiTube's own packages, so the result is exactly what the app would write.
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
	"mitube/scripts/must"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"mitube/internal/ai"
	"mitube/internal/atomicfile"
	"mitube/internal/auth"
	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/people"
	"mitube/internal/picsearch"
	"mitube/internal/playlists"
	"mitube/internal/randid"
	"mitube/internal/social"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/tasks"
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
		must.Ok(os.RemoveAll(d))
	}

	log.Print("making sample clips (needs ffmpeg)…")
	must.Run("scripts/make-sample-library.sh", *libDir)
	extraClips()
	creteTrip()
	phoneDump()
	cameraRoll()
	cameraNamedClip()

	// The server makes web copies when it starts.
	lib := must.Get(library.Open(*libDir, library.Options{Sources: *srcDir, Data: *dataDir}))
	must.Ok(lib.Scan())
	lib.Wait()

	st := must.Get(auth.Open(*dataDir))
	alex, _ := must.Get2(st.Setup(st.SetupToken(), "Alex", password))
	join := func(name string) *auth.User {
		tok, _ := must.Get2(st.CreateInvite(alex, auth.Family, ""))
		u, _ := must.Get2(st.Join(tok, name, password))
		return u
	}
	maya, leo, grandma := join("Maya"), join("Leo"), join("Grandma")

	ppl := must.Get(people.Open(lib.Root))
	profile := func(name, bio, birthday, color string, u *auth.User) {
		must.Get(ppl.SetProfile(name, people.Profile{Bio: bio, Birthday: birthday}, alex))
		must.Get(ppl.SetPhoto(name, bytes.NewReader(photo(color)), alex))
		if u != nil {
			must.Get(ppl.Link(name, u.ID, u.Name, alex))
		}
	}
	profile("Maya", "Loves dinosaurs, cartwheels and sandcastles.", "2021-05-05", "0xffb36b", maya)
	profile("Leo", "Collects rocks. Will not leave the water.", "2023-02-11", "0x6bb8ff", leo)
	profile("Grandma", "Bakes the cookies. Knows every song.", "1952-09-30", "0x9be37a", grandma)

	pls := must.Get(playlists.Open(lib.Root))
	must.Get(pls.Create(playlists.Edit{Title: "Summer memories", Description: "Beaches, picnics and long evenings.", Visibility: playlists.Family,
		Videos: []string{"2026-08-02_crete-beach-day", "2025-06-21_summer-solstice-picnic", "2024-07-20_lake-weekend"}}, alex.ID, alex.Name))
	must.Get(pls.Create(playlists.Edit{Title: "Leo's favourites", Visibility: playlists.Private,
		Videos: []string{"2025-02-09_snow-day", "2024-09-01_leo-first-day-of-school"}}, leo.ID, leo.Name))

	soc := social.NewStore()
	comment := func(videoID string, u *auth.User, text string, ago time.Duration) {
		v, _ := lib.Get(videoID)
		must.Get(soc.Update(v.Dir(), func(d *social.Data) error {
			d.Comments = append(d.Comments, social.Comment{ID: randid.New("c_"), AuthorID: u.ID, Author: u.Name, Text: text, Created: time.Now().Add(-ago).UTC()})
			d.Likes = append(d.Likes, social.Like{UserID: u.ID, Name: u.Name, At: time.Now().Add(-ago).UTC()})
			d.Views += 3
			return nil
		}))
	}
	comment("2026-08-02_crete-beach-day", grandma, "So lovely! Look at Leo at 0:12 😂", 48*time.Hour)
	comment("2026-08-02_crete-beach-day", maya, "That's me building the sandcastle!", 5*time.Hour)
	comment("2025-12-24_christmas-eve", grandma, "Best paper hats yet.", 300*time.Hour)
	comment("2026-03-14_maya-first-bike-ride", leo, "I want a bike too", 2*time.Hour)

	// Two saves on the edit page, so its History has something in it.
	crete, _ := lib.Get("2026-08-02_crete-beach-day")
	edit := library.Details{Title: "Our first day at the beach in Crete", Description: crete.Description, Date: crete.Date,
		Tags: crete.Tags, People: crete.People, Authors: crete.Authors}
	must.Get(lib.SetDetails(crete.ID, edit, library.ByPerson(alex.ID, alex.Name)))
	edit.Description = "Sand everywhere, a jellyfish scare, and Leo refusing to leave the water.\n\n0:00 Arrival\n0:08 Swimming\n0:16 Ice cream"
	edit.Downloadable = true
	must.Get(lib.SetDetails(crete.ID, edit, library.ByPerson(alex.ID, alex.Name)))

	guestTok, _ := must.Get2(st.CreateGuestLink(alex, auth.NewGuestLink{VideoID: "2025-12-24_christmas-eve", Label: "Aunt Sue",
		Pin: "123456", TTL: 30 * 24 * time.Hour}))

	waiting := must.Get(suggest.OpenWaiting(filepath.Join(*dataDir, "suggestions.json")))
	suggestionsToReview(lib, waiting, library.ByPerson(maya.ID, maya.Name))

	runTasks(lib, waiting, tasks.Admin{ID: alex.ID, Name: alex.Name})

	if *bulk > 0 {
		bulkCopies(lib, *bulk)
	}

	fmt.Printf(`
Seeded %s, %s and %s.

  make dev-seed            then open the address Vite prints
  Inbox (admin):           a phone dump to split, 4 videos from "Camera roll" to review, possible duplicates,
                           4 AI suggestions to review (no AI service needed)
  Tasks (admin):           finished runs in History
  Accounts:                Alex (admin), Maya, Leo, Grandma: password %q
  Guest link (PIN 123456): /g/%s

`, *libDir, *dataDir, *srcDir, password, guestTok)
}

// An iPhone-style HEVC/HDR clip exercises web copies; the other is filmed
// "on this day".
func extraClips() {
	clip := func(folder, file string, meta string, args ...string) {
		dir := filepath.Join(*libDir, folder[:4], folder)
		must.Ok(os.MkdirAll(dir, 0o755))
		must.Run("ffmpeg", append(append([]string{"-v", "error", "-y"}, args...), filepath.Join(dir, file))...)
		must.Ok(os.WriteFile(filepath.Join(dir, "meta.json"), []byte(meta), 0o644))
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

// A few days around the beach day, so they group into an event.
func creteTrip() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	for i, c := range []struct{ folder, title string }{
		{"2026-08-01_arrival", "Arrival at the hotel"}, {"2026-08-03_boat-trip", "Boat trip to Balos"},
		{"2026-08-04_old-harbour", "Old harbour at night"},
	} {
		dir := filepath.Join(*libDir, "2026", c.folder)
		must.Ok(os.MkdirAll(dir, 0o755))
		must.Ok(os.Link(clips[i%len(clips)], filepath.Join(dir, "video.mp4")))
		must.Ok(os.WriteFile(filepath.Join(dir, "meta.json"), []byte(`{"title":"`+c.title+`","date":"`+c.folder[:10]+
			`","place":"Chaniá, Greece","people":["Maya","Leo"],"tags":["holiday","greece"],"video":"video.mp4"}`), 0o644))
	}
}

// Several clips in one folder, like a copied phone backup, to be split.
func phoneDump() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	dir := filepath.Join(*libDir, "Phone dump")
	must.Ok(os.MkdirAll(dir, 0o755))
	for i, c := range clips[:3] {
		must.Ok(os.Link(c, filepath.Join(dir, fmt.Sprintf("VID_%d.mp4", i+1))))
	}
}

// Laid out the way a phone backup is; its videos wait for review.
func cameraRoll() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	for i, name := range []string{"2025/07/VID_20250714_101500.mp4", "2025/08/VID_20250802_183000.mp4", "Edits/2025-12-31 New Year.mp4", "Edits/Summer recap.mp4"} {
		dest := filepath.Join(*srcDir, "Camera roll", name)
		must.Ok(os.MkdirAll(filepath.Dir(dest), 0o755))
		must.Ok(os.Link(clips[(i+3)%len(clips)], dest))
	}
}

// A clip named as the camera named it, so MiTube makes its title up.
func cameraNamedClip() {
	clips, _ := filepath.Glob(filepath.Join(*libDir, "*", "*", "*.mp4"))
	dir := filepath.Join(*libDir, "2024", "IMG_3307")
	must.Ok(os.MkdirAll(dir, 0o755))
	must.Ok(os.Link(clips[0], filepath.Join(dir, "IMG_3307.mp4")))
}

// Suggestions as a titles task leaves them for review in the Inbox. by
// writes a description for one video meanwhile, so its review shows that.
func suggestionsToReview(lib *library.Library, waiting *suggest.Waiting, by library.Author) {
	offer := func(id string, sug suggest.Suggestion) {
		v, ok := lib.Get(id)
		if !ok {
			log.Fatalf("no video %s to suggest a title for", id)
		}
		must.Ok(waiting.Offer(v, sug, "qwen2.5vl:7b", nil))
	}
	offer("IMG_3307", suggest.Suggestion{Title: "Jumping into the leaf pile", Tags: []string{"autumn", "garden"},
		Description: "Leo runs at the big pile of leaves and disappears into it. Maya throws an armful after him."})
	offer("2024-07-20_lake-weekend", suggest.Suggestion{Title: "Jumping off the jetty", Tags: []string{"lake", "swimming"},
		Description: "Everyone takes a turn jumping off the wooden jetty into the lake."})
	offer("2023-05-05_maya-turns-five", suggest.Suggestion{Title: "Maya's 5th birthday cake", Tags: []string{"birthday", "cake"},
		Description: "Maya blows out five candles while everyone sings."})
	offer("2026-08-03_boat-trip", suggest.Suggestion{Title: "Boat trip to Balos", Tags: []string{"boat", "sea"},
		Description: "Turquoise water all the way to the lagoon."})
	boat, _ := lib.Get("2026-08-03_boat-trip")
	must.Get(lib.SetDetails(boat.ID, library.Details{Title: boat.Title, Description: "Dolphins on the way back!", Date: boat.Date,
		Tags: boat.Tags, People: boat.People, Authors: boat.Authors}, by))
}

// Runs tasks the way the Tasks page does, so its History has something to
// show. The fingerprints find the clips the Crete trip and the camera roll
// share with the rest: the Inbox's possible duplicates.
func runTasks(lib *library.Library, waiting *suggest.Waiting, by tasks.Admin) {
	m := must.Get(tasks.Open(filepath.Join(*dataDir, "tasks.json")))
	m.Start(tasks.Services{Library: lib, Subtitles: subtitles.New(lib, ai.Endpoint{}, nil),
		Suggest: suggest.New(lib, ai.Endpoint{}, "en", nil, nil, waiting), Faces: faces.New(lib, ai.Endpoint{}, nil),
		Pictures: picsearch.Off(lib), Rescan: lib.Scan, OnChange: func() {}})
	onlyMissing := false
	for _, req := range []tasks.Request{
		{Kind: "library.storyboards", Scope: tasks.Scope{Type: "person", Value: "Leo"}, OnlyMissing: &onlyMissing},
		{Kind: "library.fingerprint", Scope: tasks.Scope{Type: "all"}},
	} {
		must.Get(m.Begin(req, by))
		for deadline := time.Now().Add(2 * time.Minute); len(m.Live().Runs) > 0; time.Sleep(100 * time.Millisecond) {
			if time.Now().After(deadline) {
				log.Fatalf("the task %s never finished", req.Kind)
			}
		}
	}
	must.Ok(m.Close())
}

// Hard links, so the copies play but take almost no disk space.
func bulkCopies(lib *library.Library, n int) {
	srcs, _ := lib.List(library.Query{})
	tags := []string{"holiday", "birthday", "school", "summer", "winter", "daily", "park", "trip"}
	names := []string{"Maya", "Leo", "Grandma", "Grandpa", "Aunt Sue", "Uncle Tom", "Ana", "Ben"}
	for i := range n {
		src := srcs[i%len(srcs)]
		date := time.Date(2005+i%22, time.Month(1+i%12), 1+i%28, 0, 0, 0, 0, time.UTC).Format(time.DateOnly)
		dir := filepath.Join(lib.Root, date[:4], fmt.Sprintf("%s_bulk-%d", date, i))
		must.Ok(os.MkdirAll(dir, 0o755))
		must.Ok(os.Link(src.VideoFile(), filepath.Join(dir, src.Video)))
		if src.Thumb != "" {
			os.Link(src.ThumbFile(), filepath.Join(dir, library.ThumbFile))
		}
		m := src.Meta
		// Not fingerprinted: copies of a few clips would fill the Inbox's duplicates.
		m.Title, m.Date, m.Description, m.Web, m.Checksum = fmt.Sprintf("Bulk clip %d", i), date, "", "", library.Checksum{}
		m.Tags = []string{tags[i%len(tags)], tags[(i/3)%len(tags)]}
		m.People = []string{names[i%len(names)], names[(i/5)%len(names)]}
		must.Ok(atomicfile.WriteJSON(filepath.Join(dir, library.MetaFile), m, 0o644))
	}
	log.Printf("added %d bulk videos", n)
}

func photo(color string) []byte {
	out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi",
		"-i", "gradients=size=400x400:c0="+color+":c1=0x5a3d8a:seed=3", "-frames:v", "1", "-f", "image2pipe", "-c:v", "mjpeg", "-").Output()
	must.Ok(err)
	return out
}
