package library

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"testing/iotest"

	"mitube/internal/jobs"
)

// writeVideo makes a video folder MiTube hasn't seen yet: no meta.json.
func writeVideo(t *testing.T, dir string, content []byte) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "video.mp4"), content, 0o644); err != nil {
		t.Fatal(err)
	}
}

func sumOf(content []byte) string {
	sum := sha256.Sum256(content)
	return hex.EncodeToString(sum[:])
}

func scanned(t *testing.T, root string, opt Options) *Library {
	t.Helper()
	lib := openLib(t, root, opt)
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	return lib
}

// check reads the video's file again now, as the check task does.
func check(lib *Library, id string) *jobs.Status {
	q := lib.Jobs().Queue(ChecksumQueue)
	q.AddAt(id, jobs.PriorityWaiting)
	q.Wait()
	return q.Status(id)
}

func TestNewVideosGetAChecksum(t *testing.T) {
	root := t.TempDir()
	content := []byte("a picnic, or so the file says")
	writeVideo(t, filepath.Join(root, "2026", "2026-05-03_picnic"), content)
	old := filepath.Join(root, "2001-01-01_old")
	writeVideo(t, old, content)
	os.WriteFile(filepath.Join(old, MetaFile), []byte(`{"title":"Old","date":"2001-01-01","video":"video.mp4"}`), 0o644)
	lib := scanned(t, root, Options{})

	v, _ := lib.Get("2026-05-03_picnic")
	if v.Checksum.SHA256 != sumOf(content) || v.Checksum.Size != int64(len(content)) || v.Checksum.Taken == "" {
		t.Errorf("new video's checksum: %+v", v.Checksum)
	}
	if meta, _ := os.ReadFile(filepath.Join(v.Dir(), MetaFile)); !strings.Contains(string(meta), `"sha256": "`+sumOf(content)+`"`) {
		t.Errorf("meta.json: %s", meta)
	}
	if v, _ := lib.Get("2001-01-01_old"); v.Fingerprinted() {
		t.Error("a video that was there before waits for the task")
	}
}

func TestChecksumWritesAreNotEdits(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2001-01-01_old")
	writeVideo(t, dir, []byte("an old film"))
	os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"Old","date":"2001-01-01","video":"video.mp4","added":"2020-01-01T10:00:00Z"}`), 0o644)
	lib := scanned(t, root, Options{})
	before, _ := lib.Get("2001-01-01_old")

	if st := check(lib, "2001-01-01_old"); st.State != "done" {
		t.Fatalf("fingerprinting: %+v", st)
	}
	after, _ := lib.Get("2001-01-01_old")
	if !after.Fingerprinted() {
		t.Fatal("no checksum taken")
	}
	after.Checksum = Checksum{}
	if !reflect.DeepEqual(before.Meta, after.Meta) {
		t.Errorf("taking a checksum changed more:\n%+v\n%+v", before.Meta, after.Meta)
	}
}

func TestCheckFindsChangedAndMissingFiles(t *testing.T) {
	root := t.TempDir()
	ids := []string{"2026-05-03_picnic", "2026-05-04_zoo", "2026-05-05_park"}
	for _, id := range ids {
		writeVideo(t, filepath.Join(root, id), []byte("the "+id+" video"))
	}
	lib := scanned(t, root, Options{})
	metaOf := func(id string) []byte {
		b, err := os.ReadFile(filepath.Join(root, id, MetaFile))
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	before := map[string][]byte{}
	for _, id := range ids {
		before[id] = metaOf(id)
	}
	picnic, _ := lib.Get("2026-05-03_picnic")
	file := filepath.Join(root, "2026-05-03_picnic", "video.mp4")
	changed, _ := os.ReadFile(file)
	changed[0] ^= 1
	os.WriteFile(file, changed, 0o644)
	os.Remove(filepath.Join(root, "2026-05-04_zoo", "video.mp4"))

	want := "This file changed since it was fingerprinted on " + picnic.Checksum.day() +
		". Restore it from a backup, or accept the new file if you replaced it on purpose."
	if st := check(lib, "2026-05-03_picnic"); st.State != "failed" || st.Error != want {
		t.Errorf("a changed byte: %+v", st)
	}
	if st := check(lib, "2026-05-04_zoo"); st.State != "failed" || st.Error != "This file is missing. Restore it from a backup, or plug in the disk it's on." {
		t.Errorf("a missing file: %+v", st)
	}
	if st := check(lib, "2026-05-05_park"); st.State != "done" {
		t.Errorf("an unchanged file: %+v", st)
	}
	for _, id := range ids {
		if !bytes.Equal(metaOf(id), before[id]) {
			t.Errorf("checking %s changed its meta.json", id)
		}
	}

	if err := lib.AcceptFile("2026-05-03_picnic"); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if v, _ := lib.Get("2026-05-03_picnic"); v.Checksum.SHA256 != sumOf(changed) {
		t.Errorf("accepted file's checksum: %+v", v.Checksum)
	}
	if st := check(lib, "2026-05-03_picnic"); st.State != "done" {
		t.Errorf("the accepted file: %+v", st)
	}
}

func TestAcceptingAMissingFileKeepsItsFingerprint(t *testing.T) {
	root := t.TempDir()
	content := []byte("the zoo video")
	writeVideo(t, filepath.Join(root, "2026-05-04_zoo"), content)
	lib := scanned(t, root, Options{})
	os.Remove(filepath.Join(root, "2026-05-04_zoo", "video.mp4"))

	err := lib.AcceptFile("2026-05-04_zoo")
	if want := "This file is missing, so there's nothing to accept. Restore it from a backup, or plug in the disk it's on."; err == nil || err.Error() != want {
		t.Errorf("accepting a missing file: %v", err)
	}
	if v, _ := lib.Get("2026-05-04_zoo"); v.Checksum.SHA256 != sumOf(content) {
		t.Errorf("its fingerprint: %+v", v.Checksum)
	}
}

func TestChecksumDay(t *testing.T) {
	if got := (Checksum{Taken: "2026-05-03T12:00:00Z"}).day(); got != "3 May 2026" {
		t.Errorf("day: %q", got)
	}
}

func TestUploadsAreFingerprintedOnTheWay(t *testing.T) {
	src := filepath.Join(t.TempDir(), "clip.mp4")
	makeClip(t, src, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	data, _ := os.ReadFile(src)
	half := int64(len(data) / 2)
	root := t.TempDir()
	lib := openLib(t, root, Options{})

	u, _ := lib.StartUpload("clip.mp4", int64(len(data)))
	lost := errors.New("connection lost")
	got, err := lib.UploadChunk(u.ID, 0, io.MultiReader(bytes.NewReader(data[:1000]), iotest.ErrReader(lost)))
	if !errors.Is(err, lost) || got.Offset != 1000 {
		t.Fatalf("a chunk cut short: %v, offset %d", err, got.Offset)
	}
	if _, err := lib.UploadChunk(u.ID, 1000, bytes.NewReader(data[1000:])); err != nil {
		t.Fatal(err)
	}
	v, err := lib.FinishUpload(u.ID, Details{Title: "Picnic"}, true, someone)
	if err != nil {
		t.Fatal(err)
	}
	if v.Checksum.SHA256 != sumOf(data) || v.Checksum.Size != int64(len(data)) {
		t.Errorf("upload's checksum: %+v", v.Checksum)
	}
	lib.Wait()
	if st := lib.ChecksumStatus(v.ID); st != nil {
		t.Errorf("the uploaded file was read again: %+v", st)
	}

	// A restart loses the checksum of what came before: the whole file is
	// read once it's there.
	u2, _ := lib.StartUpload("clip.mp4", int64(len(data)))
	lib.UploadChunk(u2.ID, 0, bytes.NewReader(data[:half]))
	restarted := openLib(t, root, Options{})
	if _, err := restarted.UploadChunk(u2.ID, half, bytes.NewReader(data[half:])); err != nil {
		t.Fatal(err)
	}
	v2, err := restarted.FinishUpload(u2.ID, Details{Title: "Picnic again"}, true, someone)
	if err != nil {
		t.Fatal(err)
	}
	if v2.Fingerprinted() {
		t.Errorf("a checksum of half the file: %+v", v2.Checksum)
	}
	restarted.Wait()
	if v2, _ = restarted.Get(v2.ID); v2.Checksum.SHA256 != sumOf(data) {
		t.Errorf("checksum read after a restart: %+v", v2.Checksum)
	}
}

func TestImportKeepsTheChecksum(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{"a.mp4", "b.mp4"} {
		os.MkdirAll(filepath.Join(sources, "NAS"), 0o755)
		makeClip(t, filepath.Join(sources, "NAS", f), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	}
	lib := scanned(t, root, Options{Sources: sources, Data: data})
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 2 || !waiting[0].Fingerprinted() || !waiting[1].Fingerprinted() {
		t.Fatalf("new source videos: %+v", waiting)
	}
	byName := map[string]Video{}
	for _, v := range waiting {
		byName[filepath.Base(v.Video)] = v
	}

	copied, err := lib.Import(byName["a.mp4"].ID)
	if err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if copied.Checksum.SHA256 != byName["a.mp4"].Checksum.SHA256 || lib.ChecksumStatus(copied.ID) != nil {
		t.Errorf("the copy's checksum: %+v, read again: %+v", copied.Checksum, lib.ChecksumStatus(copied.ID))
	}

	file := filepath.Join(sources, "NAS", "b.mp4")
	b, _ := os.ReadFile(file)
	b[len(b)/2] ^= 1
	os.WriteFile(file, b, 0o644)
	if _, err := lib.Import(byName["b.mp4"].ID); err == nil || !strings.HasPrefix(err.Error(), "This file changed since it was fingerprinted on") {
		t.Errorf("importing a changed file: %v", err)
	}
	if _, total := lib.List(Query{}); total != 1 {
		t.Errorf("videos after a refused import: %d", total)
	}
}
