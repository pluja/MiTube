package people

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"mitube/internal/auth"
)

func TestLinkMovesTheAccount(t *testing.T) {
	st, _ := Open(t.TempDir())
	admin := &auth.User{ID: "u_1", Role: auth.Admin}
	st.Link("Maya", "u_2", "Maya Account", admin)
	if _, err := st.Link("Leo", "u_2", "Maya Account", admin); err != nil {
		t.Fatal(err)
	}
	if st.Get("Maya").AccountID != "" || st.Get("Leo").AccountID != "u_2" {
		t.Errorf("maya %+v, leo %+v", st.Get("Maya"), st.Get("Leo"))
	}
	// A link that can't be made leaves the account where it was.
	if _, err := st.Link("  ", "u_2", "x", admin); err == nil {
		t.Error("a blank name was accepted")
	}
	if st.Get("Leo").AccountID != "u_2" {
		t.Error("the failed link unlinked the account")
	}
}

func TestPhotosOfSimilarNamesDontShareAFile(t *testing.T) {
	st, _ := Open(t.TempDir())
	st.list = []Person{{Name: "Mary Ann", Photo: "people/mary-ann.jpg"}}
	if got := st.photoPath("Mary-Ann"); got != "people/mary-ann-2.jpg" {
		t.Errorf("another person's name: %s", got)
	}
	if got := st.photoPath("mary ann"); got != "people/mary-ann.jpg" {
		t.Errorf("the same person keeps their file: %s", got)
	}
}

func photoIn(t *testing.T, st *Store, name, rel string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(st.root, "people"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(st.root, rel), []byte(name), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRenameMovesTheProfileAndPhoto(t *testing.T) {
	st, _ := Open(t.TempDir())
	admin := &auth.User{ID: "u_1", Role: auth.Admin}
	st.list = []Person{{Name: "Grandama", Bio: "Bakes on Sundays", Birthday: "1950-03-04", Photo: "people/grandama.jpg", AccountID: "u_2", AccountName: "Rose"}}
	photoIn(t, st, "Grandama", "people/grandama.jpg")

	if _, err := st.Rename("Grandama", "Grandma Rose", &auth.User{ID: "u_2", Role: auth.Family}); err == nil {
		t.Error("a family member renamed someone, even themselves")
	}
	p, err := st.Rename("grandama", "Grandma Rose", admin)
	if err != nil {
		t.Fatal(err)
	}
	if p.Name != "Grandma Rose" || p.Bio != "Bakes on Sundays" || p.Birthday != "1950-03-04" || p.AccountID != "u_2" || p.Photo != "people/grandma-rose.jpg" {
		t.Errorf("renamed: %+v", p)
	}
	if st.Has("Grandama") || st.Get("grandma rose").Photo != "people/grandma-rose.jpg" {
		t.Errorf("profiles after renaming: %+v", st.All())
	}
	if b, err := os.ReadFile(filepath.Join(st.root, "people/grandma-rose.jpg")); err != nil || string(b) != "Grandama" {
		t.Errorf("the photo should move with its name: %q %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(st.root, "people/grandama.jpg")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the old photo is still there: %v", err)
	}
	reopened, _ := Open(st.root)
	if got := reopened.Get("Grandma Rose"); got.Bio != "Bakes on Sundays" || reopened.Has("Grandama") {
		t.Errorf("people.json after renaming: %+v", reopened.All())
	}

	// Done already, it's done: trying again changes nothing.
	if p, err := st.Rename("Grandama", "Grandma Rose", admin); err != nil || p.Photo != "people/grandma-rose.jpg" {
		t.Errorf("renaming again: %+v %v", p, err)
	}
	// Only the spelling: the same file.
	if p, err := st.Rename("Grandma Rose", "grandma rose", admin); err != nil || p.Name != "grandma rose" || p.Photo != "people/grandma-rose.jpg" || len(st.All()) != 1 {
		t.Errorf("a new spelling: %+v %v", p, err)
	}
}

func TestMergeKeepsTheOtherProfile(t *testing.T) {
	st, _ := Open(t.TempDir())
	admin := &auth.User{ID: "u_1", Role: auth.Admin}
	st.list = []Person{
		{Name: "Uncle Tom", Bio: "Plays the banjo", Photo: "people/uncle-tom.jpg"},
		{Name: "Tommy", Bio: "Typed by mistake", Birthday: "1970-07-07", Photo: "people/tommy.jpg", AccountID: "u_3", AccountName: "Tom"},
		{Name: "Leo", Photo: "people/leo.jpg"},
	}
	for _, p := range st.list {
		photoIn(t, st, p.Name, p.Photo)
	}
	p, err := st.Rename("Tommy", "Uncle Tom", admin)
	if err != nil {
		t.Fatal(err)
	}
	want := Person{Name: "Uncle Tom", Bio: "Plays the banjo", Birthday: "1970-07-07", Photo: "people/uncle-tom.jpg", AccountID: "u_3", AccountName: "Tom"}
	p.Updated = time.Time{}
	if p != want {
		t.Errorf("merged: %+v, want %+v", p, want)
	}
	if len(st.All()) != 2 || st.Has("Tommy") {
		t.Errorf("profiles after merging: %+v", st.All())
	}
	if b, _ := os.ReadFile(filepath.Join(st.root, "people/uncle-tom.jpg")); string(b) != "Uncle Tom" {
		t.Errorf("Uncle Tom's own photo should stay: %q", b)
	}
	if _, err := os.Stat(filepath.Join(st.root, "people/tommy.jpg")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("the photo no one has is still there: %v", err)
	}

	// Without a photo of his own, Leo takes the one merged into him.
	st.list[1].Photo = ""
	os.Remove(filepath.Join(st.root, "people/leo.jpg"))
	if p, err := st.Rename("Uncle Tom", "Leo", admin); err != nil || p.Photo != "people/leo.jpg" || p.Bio != "Plays the banjo" {
		t.Errorf("merged into someone without a photo: %+v %v", p, err)
	}
	if b, _ := os.ReadFile(filepath.Join(st.root, "people/leo.jpg")); string(b) != "Uncle Tom" {
		t.Errorf("Leo should have the photo merged into him: %q", b)
	}
}

// A rename that stopped after moving the photo, and couldn't move it back,
// keeps it when tried again.
func TestRenameAgainKeepsAPhotoMovedAlready(t *testing.T) {
	st, _ := Open(t.TempDir())
	admin := &auth.User{ID: "u_1", Role: auth.Admin}
	st.list = []Person{{Name: "Grandama", Photo: "people/grandama.jpg"}}
	photoIn(t, st, "Grandama", "people/grandma-rose.jpg")

	p, err := st.Rename("Grandama", "Grandma Rose", admin)
	if err != nil {
		t.Fatal(err)
	}
	if p.Photo != "people/grandma-rose.jpg" || st.Get("Grandma Rose").Photo != p.Photo {
		t.Errorf("the photo moved already: %+v", p)
	}
}

func TestFailedRenameChangesNothing(t *testing.T) {
	st, _ := Open(t.TempDir())
	admin := &auth.User{ID: "u_1", Role: auth.Admin}
	st.list = []Person{{Name: "Grandama", Photo: "people/grandama.jpg"}}
	photoIn(t, st, "Grandama", "people/grandama.jpg")
	// Something in people.json's way: it can't be replaced.
	if err := os.MkdirAll(filepath.Join(st.root, File, "in-the-way"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Rename("Grandama", "Grandma Rose", admin); err == nil {
		t.Fatal("renamed without saving people.json")
	}
	if !st.Has("Grandama") || st.Has("Grandma Rose") {
		t.Errorf("profiles after a failed rename: %+v", st.All())
	}
	if _, err := os.Stat(filepath.Join(st.root, "people/grandama.jpg")); err != nil {
		t.Errorf("the photo should be back where people.json says: %v", err)
	}
}
