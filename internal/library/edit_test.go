package library

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

// Writing meta.json waits for the disk; the library stays readable
// meanwhile, so one edit doesn't stall every page.
func TestLibraryStaysReadableDuringAnUpdate(t *testing.T) {
	lib := openLib(t, writeMetas(t, map[string]string{"a": "2001-01-01"}), Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	done := make(chan error)
	go func() {
		_, err := lib.UpdateMeta("a", func(m *Meta) error {
			lib.List(Query{})
			m.Title = "Renamed"
			return nil
		})
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("reading the library waited for the update")
	}
	if v, _ := lib.Get("a"); v.Title != "Renamed" {
		t.Errorf("title is %q", v.Title)
	}
}

// Updates still run one at a time: none undoes another.
func TestConcurrentUpdatesAllLand(t *testing.T) {
	root := writeMetas(t, map[string]string{"a": "2001-01-01"})
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := lib.UpdateMeta("a", func(m *Meta) error { m.Tags = append(m.Tags, fmt.Sprint(i)); return nil }); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	reopened := openLib(t, root, Options{})
	if err := reopened.Scan(); err != nil {
		t.Fatal(err)
	}
	for _, l := range []*Library{lib, reopened} {
		if v, _ := l.Get("a"); len(v.Tags) != 30 {
			t.Errorf("%d of 30 tags kept", len(v.Tags))
		}
	}
}
