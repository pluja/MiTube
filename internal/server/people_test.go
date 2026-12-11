package server

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"mitube/internal/ai"
	"mitube/internal/atomicfile"
	"mitube/internal/faces"
	"mitube/internal/library"
)

// familyVideosIn adds videos that need no probing, each with its people,
// who filmed it, and faces named as given.
func familyVideosIn(t *testing.T, root string, videos map[string]struct{ people, authors, faces []string }) {
	t.Helper()
	for id, v := range videos {
		dir := filepath.Join(root, id)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("not really a video"), 0o644)
		meta, _ := json.Marshal(map[string]any{"title": id, "date": id[:10], "video": "video.mp4", "duration": 10,
			"videoCodec": "h264", "probed": 99, "people": v.people, "authors": v.authors})
		os.WriteFile(filepath.Join(dir, library.MetaFile), meta, 0o644)
		if len(v.faces) == 0 {
			continue
		}
		f := faces.File{Version: 3, Model: "test", Scan: "s1", Added: v.faces}
		for i, name := range v.faces {
			f.Faces = append(f.Faces, faces.Face{At: float64(i), To: float64(i + 1), Seen: 4, Side: 100, Person: name})
		}
		if err := atomicfile.WriteJSON(filepath.Join(dir, library.FacesFile), f, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRenameAndMergePeople(t *testing.T) {
	type names = struct{ people, authors, faces []string }
	var root string
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		root = d.Library.Root
		familyVideosIn(t, root, map[string]names{
			"2026-02-01_garden": {people: []string{"Grandama", "Ana"}, authors: []string{"Uncle Tom"}, faces: []string{"Grandama"}},
			"2026-02-02_picnic": {people: []string{"Grandma Rose", "Grandama"}},
			"2026-02-03_beach":  {people: []string{"Ana"}, authors: []string{"grandama"}},
		})
	})
	admin, fam := adminAndFamilyOn(t, srv, st)
	rename := func(c *client, from, to string, merge bool) (int, map[string]any) {
		t.Helper()
		return c.do("POST", "/api/admin/people/"+url.PathEscape(from)+"/rename", map[string]any{"to": to, "merge": merge})
	}
	video := func(id string) map[string]any {
		t.Helper()
		_, r := fam.do("GET", "/api/videos/"+id, nil)
		return r
	}
	field := func(id, key string) string { return fmt.Sprint(video(id)["video"].(map[string]any)[key]) }
	admin.do("PUT", "/api/people/Grandama", map[string]any{"bio": "", "birthday": "1950-03-04"})
	admin.do("PUT", "/api/people/"+url.PathEscape("Grandma Rose"), map[string]any{"bio": "Loves the garden"})

	if code, _ := rename(fam, "Uncle Tom", "Uncle Thomas", false); code != 403 {
		t.Errorf("a family member renames someone: %d", code)
	}
	if code, _ := rename(newClient(t, srv.URL), "Uncle Tom", "Uncle Thomas", false); code != 401 {
		t.Errorf("renaming without signing in: %d", code)
	}
	for _, c := range []struct {
		from, to string
		code     int
	}{
		{"Uncle Tom", "  ", 400},
		{"Uncle Tom", "Uncle Tom", 400},
		{"Nobody", "Somebody", 404},
		{"Grandama", "grandma rose", 409}, // that's merging, which must be asked for
	} {
		if code, r := rename(admin, c.from, c.to, false); code != c.code {
			t.Errorf("%s to %q: %d %v, want %d", c.from, c.to, code, r, c.code)
		}
	}
	if _, r := rename(admin, "Grandama", "grandma rose", false); !strings.HasPrefix(fmt.Sprint(r["error"]), "Grandma Rose is already someone.") {
		t.Errorf("the name taken, as it's written: %v", r["error"])
	}
	if field("2026-02-01_garden", "people") != "[Grandama Ana]" {
		t.Fatalf("a refused rename changed a video: %s", field("2026-02-01_garden", "people"))
	}

	// Renaming who filmed a video.
	code, r := rename(admin, "Uncle Tom", "Uncle Thomas", false)
	if code != 200 || r["name"] != "Uncle Thomas" || r["filmed"] != 1.0 {
		t.Fatalf("rename: %d %v", code, r)
	}
	if got := field("2026-02-01_garden", "authors"); got != "[Uncle Thomas]" {
		t.Errorf("filmed by, renamed: %s", got)
	}
	_, history := admin.do("GET", "/api/admin/videos/2026-02-01_garden/history", nil)
	if last := history["changes"].([]any)[0].(map[string]any); last["field"] != "authors" || last["by"].(map[string]any)["name"] != "Alex" {
		t.Errorf("the rename should be in the video's history as the admin's: %v", last)
	}

	// A merge that stops part way says so, and trying again finishes it.
	picnic := filepath.Join(root, "2026-02-02_picnic")
	os.WriteFile(filepath.Join(picnic, library.HistoryFile), []byte("{not json"), 0o644)
	code, r = rename(admin, "Grandama", "grandma rose", true)
	if msg := fmt.Sprint(r["error"]); code != 500 || !strings.Contains(msg, "1 of 3 videos") || !strings.Contains(msg, `"2026-02-02_picnic": This video's history.json`) {
		t.Fatalf("a merge stopped part way: %d %v", code, r)
	}
	if got := field("2026-02-02_picnic", "people"); got != "[Grandma Rose Grandama]" {
		t.Errorf("the video that couldn't be saved: %s", got)
	}
	os.Remove(filepath.Join(picnic, library.HistoryFile))
	if code, r = rename(admin, "Grandama", "grandma rose", true); code != 200 || r["name"] != "Grandma Rose" {
		t.Fatalf("trying again: %d %v", code, r)
	}

	want := map[string][2]string{
		"2026-02-01_garden": {"[Grandma Rose Ana]", "[Uncle Thomas]"},
		"2026-02-02_picnic": {"[Grandma Rose]", "<nil>"}, // once
		"2026-02-03_beach":  {"[Ana]", "[Grandma Rose]"},
	}
	for id, w := range want {
		if people, authors := field(id, "people"), field(id, "authors"); people != w[0] || authors != w[1] {
			t.Errorf("%s: people %s, authors %s; want %s, %s", id, people, authors, w[0], w[1])
		}
	}
	if cast := video("2026-02-01_garden")["cast"].([]any); len(cast) != 1 || cast[0].(map[string]any)["name"] != "Grandma Rose" {
		t.Errorf("her face, merged: %v", cast)
	}
	_, rose := fam.do("GET", "/api/people/"+url.PathEscape("Grandma Rose"), nil)
	if rose["bio"] != "Loves the garden" || rose["birthday"] != "1950-03-04" || rose["videos"] != 2.0 || rose["filmed"] != 1.0 {
		t.Errorf("Grandma Rose keeps her profile and takes the birthday: %v", rose)
	}
	if code, _ := rename(admin, "Grandama", "Grandma Rose", true); code != 404 {
		t.Errorf("Grandama is gone, yet: %d", code)
	}
	res, _ := fam.c.Get(srv.URL + "/api/people")
	var everyone []map[string]any
	json.NewDecoder(res.Body).Decode(&everyone)
	res.Body.Close()
	for _, p := range everyone {
		if strings.EqualFold(fmt.Sprint(p["name"]), "Grandama") || p["name"] == "Uncle Tom" {
			t.Errorf("an old name is still listed: %v", p)
		}
	}
}

// renameIn asks admin to rename from to, merging if merge.
func renameIn(t *testing.T, admin *client, from, to string, merge bool) (int, map[string]any) {
	t.Helper()
	return admin.do("POST", "/api/admin/people/"+url.PathEscape(from)+"/rename", map[string]any{"to": to, "merge": merge})
}

func facesIn(t *testing.T, dir string) faces.File {
	t.Helper()
	var f faces.File
	b, err := os.ReadFile(filepath.Join(dir, library.FacesFile))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(b, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// A faces.json that can't be read stops the rename part way, saying which
// video's and why; mended, trying again finishes.
func TestRenameStopsAtFacesThatCantBeRead(t *testing.T) {
	var kites string
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		familyVideosIn(t, d.Library.Root, map[string]struct{ people, authors, faces []string }{
			"2026-02-01_garden": {people: []string{"Grandama"}, faces: []string{"Grandama"}},
			"2026-02-04_kites":  {people: []string{"Grandama"}},
		})
		kites = filepath.Join(d.Library.Root, "2026-02-04_kites")
		os.WriteFile(filepath.Join(kites, library.FacesFile), []byte(`{"faces":[{"person":"Grandama"`), 0o644)
	})
	admin, _ := adminAndFamilyOn(t, srv, st)

	code, r := renameIn(t, admin, "Grandama", "Grandma Rose", false)
	if msg := fmt.Sprint(r["error"]); code != 500 || !strings.Contains(msg, "their faces in 1 of the videos") ||
		!strings.Contains(msg, `"2026-02-04_kites": This video's faces.json can't be read`) {
		t.Fatalf("stopped at a faces.json that can't be read: %d %v", code, r)
	}

	mended := faces.File{Version: 3, Model: "test", Scan: "s1", Faces: []faces.Face{{Seen: 4, Side: 100, Person: "Grandama"}}}
	if err := atomicfile.WriteJSON(filepath.Join(kites, library.FacesFile), mended, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, r := renameIn(t, admin, "Grandama", "Grandma Rose", true); code != 200 {
		t.Fatalf("trying again once mended: %d %v", code, r)
	}
	if f := facesIn(t, kites); f.Faces[0].Person != "Grandma Rose" {
		t.Errorf("the mended faces.json: %+v", f)
	}
}

// A face given the old name while the rename runs doesn't keep it: the
// rename looks once more before answering, and if the name is back even
// then, says it's unfinished.
func TestRenameFinishesWhatGetsTheOldNameMeanwhile(t *testing.T) {
	for _, times := range []int{1, 100} {
		var garden, kites string
		srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
			familyVideosIn(t, d.Library.Root, map[string]struct{ people, authors, faces []string }{
				"2026-02-01_garden": {people: []string{"Grandama"}, faces: []string{"Grandama"}},
				"2026-02-04_kites":  {},
			})
			garden, kites = filepath.Join(d.Library.Root, "2026-02-01_garden"), filepath.Join(d.Library.Root, "2026-02-04_kites")
			os.WriteFile(filepath.Join(kites, library.FacesFile), []byte("{not json"), 0o644)
			has := func(dir, name string) bool {
				b, _ := os.ReadFile(filepath.Join(dir, library.FacesFile))
				return strings.Contains(string(b), name)
			}
			// The faces read birthdays each time they catch up with the
			// library, which is each time the rename looks for a name. Once
			// garden's faces are renamed, someone mends kites' faces.json,
			// naming a face the old name, up to times times.
			given := 0
			d.Faces = faces.New(d.Library, ai.Endpoint{}, func() map[string]string {
				if given < times && !has(garden, "Grandama") && !has(kites, "Grandama") {
					given++
					atomicfile.WriteJSON(filepath.Join(kites, library.FacesFile), faces.File{Version: 3, Model: "test", Scan: "s1",
						Faces: []faces.Face{{Seen: 4, Side: 100, Person: "Grandama"}}}, 0o644)
				}
				return nil
			})
		})
		admin, _ := adminAndFamilyOn(t, srv, st)

		code, r := renameIn(t, admin, "Grandama", "Grandma Rose", false)
		switch {
		case times == 1 && (code != 200 || facesIn(t, kites).Faces[0].Person != "Grandma Rose"):
			t.Errorf("named once meanwhile: %d %v; kites' faces %+v", code, r, facesIn(t, kites))
		case times > 1 && (code != 500 || !strings.Contains(fmt.Sprint(r["error"]), "stopped part way: their faces still have the old name")):
			t.Errorf("named again each time: %d %v", code, r)
		}
	}
}

// A name written several ways is taken as most videos write it, whichever
// video is looked at first.
func TestMergeTakesTheCommonestSpelling(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		familyVideosIn(t, d.Library.Root, map[string]struct{ people, authors, faces []string }{
			"2026-02-01_garden": {people: []string{"maya", "Ana"}}, // the two videos already there have "Maya"
		})
	})
	admin, _ := adminAndFamilyOn(t, srv, st)
	for range 30 {
		if _, r := renameIn(t, admin, "Ana", "MAYA", false); !strings.HasPrefix(fmt.Sprint(r["error"]), "Maya is already someone.") {
			t.Fatalf("the name taken: %v", r["error"])
		}
	}
}

// Renaming someone to their name as the address writes it makes the other
// ways it's written that; once there are none, it's their name already.
func TestRenameMakesEverySpellingOne(t *testing.T) {
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		familyVideosIn(t, d.Library.Root, map[string]struct{ people, authors, faces []string }{
			"2026-02-01_garden": {people: []string{"maya", "Ana"}}, // the two videos already there have "Maya"
		})
	})
	admin, _ := adminAndFamilyOn(t, srv, st)
	if code, r := renameIn(t, admin, "Maya", "Maya", false); code != 200 || r["videos"] != 3.0 {
		t.Fatalf("one spelling: %d %v", code, r)
	}
	if _, r := admin.do("GET", "/api/videos/2026-02-01_garden", nil); fmt.Sprint(r["video"].(map[string]any)["people"]) != "[Maya Ana]" {
		t.Errorf("the other spelling: %v", r["video"].(map[string]any)["people"])
	}
	if code, r := renameIn(t, admin, "Maya", "Maya", false); code != 400 || r["error"] != "That's their name already." {
		t.Errorf("nothing left to change: %d %v", code, r)
	}
}

// A name someone typed into a video's people, merged with one MiTube added
// for a face, either way round, stays theirs: saying the face isn't them
// mustn't take it off the video.
func TestMergeKeepsTypedNamesTyped(t *testing.T) {
	var root string
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		root = d.Library.Root
		familyVideosIn(t, root, map[string]struct{ people, authors, faces []string }{
			"2026-03-01_lake": {people: []string{"Uncle Tom", "Tommy"}, faces: []string{"Tommy"}},
			"2026-03-02_farm": {people: []string{"Tommy", "Uncle Tom"}, faces: []string{"Uncle Tom"}},
			"2026-03-03_zoo":  {people: []string{"Tommy"}, faces: []string{"Tommy"}},
		})
	})
	admin, _ := adminAndFamilyOn(t, srv, st)

	if code, r := renameIn(t, admin, "Tommy", "Uncle Tom", true); code != 200 {
		t.Fatalf("merge: %d %v", code, r)
	}
	for id, added := range map[string][]string{"2026-03-01_lake": nil, "2026-03-02_farm": nil, "2026-03-03_zoo": {"Uncle Tom"}} {
		if got := facesIn(t, filepath.Join(root, id)).Added; !slices.Equal(got, added) {
			t.Errorf("%s: the names MiTube added are %v, want %v", id, got, added)
		}
	}
}

// A merge stops at a faces.json that can't be read, even one without the
// old name, if the merge may change it; that video's people stay as they
// were, so once it's mended, trying again still tells a typed name from
// one MiTube added.
func TestMergeTriedAgainKeepsTypedNamesTyped(t *testing.T) {
	var beach string
	srv, st := setupServerWith(t, library.Options{}, func(d *Deps) {
		familyVideosIn(t, d.Library.Root, map[string]struct{ people, authors, faces []string }{
			"2026-03-04_beach": {people: []string{"Tommy", "Uncle Tom"}},
		})
		beach = filepath.Join(d.Library.Root, "2026-03-04_beach")
		os.WriteFile(filepath.Join(beach, library.FacesFile), []byte(`{"faces":[{"person":"Uncle Tom"}],"added":["Uncle Tom"]`), 0o644)
	})
	admin, _ := adminAndFamilyOn(t, srv, st)

	if code, r := renameIn(t, admin, "Tommy", "Uncle Tom", true); code != 500 {
		t.Fatalf("a faces.json that can't be read: %d %v", code, r)
	}
	if _, r := admin.do("GET", "/api/videos/2026-03-04_beach", nil); fmt.Sprint(r["video"].(map[string]any)["people"]) != "[Tommy Uncle Tom]" {
		t.Errorf("the people of the video whose faces weren't renamed: %v", r["video"].(map[string]any)["people"])
	}
	mended := faces.File{Version: 3, Model: "test", Scan: "s1", Added: []string{"Uncle Tom"}, Faces: []faces.Face{{Seen: 4, Side: 100, Person: "Uncle Tom"}}}
	if err := atomicfile.WriteJSON(filepath.Join(beach, library.FacesFile), mended, 0o644); err != nil {
		t.Fatal(err)
	}
	if code, r := renameIn(t, admin, "Tommy", "Uncle Tom", true); code != 200 {
		t.Fatalf("trying again once mended: %d %v", code, r)
	}
	if added := facesIn(t, beach).Added; len(added) != 0 {
		t.Errorf("Uncle Tom was typed, yet MiTube added him: %v", added)
	}
}
