package people

import (
	"testing"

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
