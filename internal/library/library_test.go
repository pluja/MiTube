package library

import (
	"bytes"
	"errors"
	"fmt"
	"image/jpeg"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"mitube/internal/jobs"
)

func makeClip(t *testing.T, path string, extra ...string) {
	t.Helper()
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	args := []string{"-v", "error", "-y", "-f", "lavfi", "-i", "testsrc2=size=640x360:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=duration=2"}
	args = append(args, extra...)
	args = append(args, "-shortest", path)
	if out, err := exec.Command("ffmpeg", args...).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v\n%s", err, out)
	}
}

// openLib waits for background work before the test's folders are removed.
func openLib(t *testing.T, root string, opt Options) *Library {
	t.Helper()
	lib, err := Open(root, opt)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(lib.Wait)
	return lib
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(60 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(100 * time.Millisecond)
	}
}

func TestChunkedUploadAndFinish(t *testing.T) {
	src := filepath.Join(t.TempDir(), "IMG_0042.mp4")
	makeClip(t, src, "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-metadata", "creation_time=2024-05-05T10:00:00Z")
	data, _ := os.ReadFile(src)

	lib := openLib(t, t.TempDir(), Options{})
	u, err := lib.StartUpload("IMG_0042.mp4", int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	half := len(data) / 2
	if _, err := lib.UploadChunk(u.ID, 0, bytes.NewReader(data[:half])); err != nil {
		t.Fatal(err)
	}
	// A retried chunk at a stale offset is refused with the real offset.
	got, err := lib.UploadChunk(u.ID, 0, bytes.NewReader(data[:half]))
	if !errors.Is(err, ErrOffset) || got.Offset != int64(half) {
		t.Fatalf("stale chunk: err=%v offset=%d", err, got.Offset)
	}
	if _, err := lib.FinishUpload(u.ID, Details{}, true, someone); err == nil {
		t.Fatal("finishing an incomplete upload should fail")
	}
	if _, err := lib.UploadChunk(u.ID, int64(half), bytes.NewReader(data[half:])); err != nil {
		t.Fatal(err)
	}

	v, err := lib.FinishUpload(u.ID, Details{Title: "Maya's 5th birthday!", Date: "2026-01-01", Tags: []string{"#Birthday", "birthday"}}, true, someone)
	if err != nil {
		t.Fatal(err)
	}
	// The camera's date wins when the date was left on "auto".
	if v.Date != "2024-05-05" {
		t.Errorf("date = %s, want camera date 2024-05-05", v.Date)
	}
	if v.Path != "2024/2024-05-05_maya-s-5th-birthday" {
		t.Errorf("path = %s", v.Path)
	}
	if len(v.Tags) != 1 || v.Tags[0] != "birthday" {
		t.Errorf("tags = %v, want [birthday]", v.Tags)
	}
	if v.VideoCodec != "h264" || v.Duration < 1.5 {
		t.Errorf("probe data missing: %+v", v.Meta)
	}
	if _, err := os.Stat(filepath.Join(lib.Root, v.Path, "video.mp4")); err != nil {
		t.Error("video.mp4 not in folder")
	}

	u2, _ := lib.StartUpload("again.mp4", int64(len(data)))
	lib.UploadChunk(u2.ID, 0, bytes.NewReader(data))
	v2, err := lib.FinishUpload(u2.ID, Details{Title: "Maya's 5th birthday!"}, true, someone)
	if err != nil {
		t.Fatal(err)
	}
	if v2.ID != "2024-05-05_maya-s-5th-birthday-2" {
		t.Errorf("duplicate folder = %s", v2.ID)
	}

	e, err := lib.SetDetails(v.ID, Details{Title: "Maya turns five", Date: "2024-05-06",
		People: []string{"Maya", " maya "}, Authors: []string{"Dad", "Aunt  Rosa", "dad"}}, someone)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != v.ID || len(e.People) != 1 || !slices.Equal(e.Authors, []string{"Dad", "Aunt Rosa"}) {
		t.Errorf("edit: %+v", e)
	}
	if _, total := lib.List(Query{Author: "dad"}); total != 1 {
		t.Errorf("filmed by dad: %d videos", total)
	}
	if _, total := lib.List(Query{Q: "rosa"}); total != 1 {
		t.Errorf("searching an author: %d videos", total)
	}
	if got := lib.Facets(Query{}).Authors; len(got) != 2 {
		t.Errorf("author facets: %v", got)
	}
	meta, _ := os.ReadFile(filepath.Join(lib.Root, v.Path, MetaFile))
	if !strings.Contains(string(meta), "Maya turns five") {
		t.Error("meta.json not updated")
	}

	if err := lib.Trash(v.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok := lib.Get(v.ID); ok {
		t.Error("trashed video still listed")
	}
	trashed, _ := filepath.Glob(filepath.Join(lib.Root, ".trash", "*_"+v.ID, "video.mp4"))
	if len(trashed) != 1 {
		t.Error("video not found in .trash")
	}
}

func TestRejectsNonVideo(t *testing.T) {
	lib := openLib(t, t.TempDir(), Options{})
	if _, err := lib.StartUpload("notes.txt", 10); err == nil {
		t.Fatal("accepted a .txt upload")
	}
	u, _ := lib.StartUpload("fake.mp4", 5)
	lib.UploadChunk(u.ID, 0, strings.NewReader("hello"))
	if _, err := lib.FinishUpload(u.ID, Details{}, true, someone); err == nil {
		t.Fatal("accepted a fake video")
	}
	if _, err := lib.UploadStatus("../../etc/passwd"); err == nil {
		t.Fatal("path traversal in upload id")
	}
}

func TestWebCopyForHEVC(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2025-01-01_iphone")
	os.MkdirAll(dir, 0o755)
	// iPhone-style: HEVC in a .mov, tagged as HLG HDR.
	makeClip(t, filepath.Join(dir, "IMG_1234.MOV"), "-c:v", "libx265", "-pix_fmt", "yuv420p10le",
		"-x265-params", "log-level=error:colorprim=bt2020:transfer=arib-std-b67:colormatrix=bt2020nc",
		"-c:a", "aac", "-tag:v", "hvc1")
	if p, _ := probe(filepath.Join(dir, "IMG_1234.MOV")); !isHDR(p.Transfer) {
		t.Fatalf("test clip isn't tagged HDR (transfer %q)", p.Transfer)
	}

	lib := openLib(t, root, Options{Transcode: true})
	lib.Scan()
	waitFor(t, "web copy", func() bool { v, _ := lib.Get("2025-01-01_iphone"); return v.Web != "" })

	v, _ := lib.Get("2025-01-01_iphone")
	p, err := probe(v.PlayFile())
	if err != nil {
		t.Fatal(err)
	}
	if p.VideoCodec != "h264" || p.AudioCodec != "aac" {
		t.Errorf("web copy is %s/%s, want h264/aac", p.VideoCodec, p.AudioCodec)
	}
	if p.Transfer != "bt709" {
		t.Errorf("web copy transfer %q: HDR wasn't tone-mapped to SDR", p.Transfer)
	}
	if v.VideoFile() == v.PlayFile() {
		t.Error("original should be kept separately")
	}
	if _, err := os.Stat(v.ThumbFile()); err != nil {
		t.Error("no thumbnail generated for HDR video")
	}
}

// A video that couldn't be read isn't read again with each rescan; a new
// video given its folder's name is.
func TestFailedReadingWaitsUntilAsked(t *testing.T) {
	const id = "2001-01-01_broken"
	root := writeMetas(t, map[string]string{id: "2001-01-01"})
	lib := scanned(t, root, Options{})
	probes := lib.Jobs().Queue(ProbeQueue)
	if st := probes.Status(id); st == nil || st.State != "failed" {
		t.Fatalf("reading a broken video: %+v", st)
	}
	var queued atomic.Int32
	lib.Jobs().Watch(func(c jobs.Change) {
		if c.Queue == ProbeQueue && c.State == "queued" {
			queued.Add(1)
		}
	})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if n := queued.Load(); n != 0 {
		t.Errorf("read again %d times by a rescan", n)
	}

	if err := lib.Trash(id); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(root, id)
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("another"), 0o644)
	if _, err := lib.AddFolder(dir, jobs.PriorityWaiting); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if n := queued.Load(); n != 1 {
		t.Errorf("the new video was read %d times", n)
	}
}

// A widescreen PAL tape is 720×576 pixels shown as 16:9; its thumbnails
// mustn't come out squashed to 5:4.
func TestThumbnailOfWidePixels(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2001-01-01_tape")
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "video.mp4"), "-vf", "scale=720:576,setsar=64/45", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	size := func() string {
		f, err := os.Open(filepath.Join(dir, ThumbFile))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		cfg, err := jpeg.DecodeConfig(f)
		if err != nil {
			t.Fatal(err)
		}
		return fmt.Sprintf("%dx%d", cfg.Width, cfg.Height)
	}
	if got := size(); got != "1024x576" {
		t.Errorf("thumbnail %s, want 1024x576", got)
	}
	if _, err := lib.ThumbFromFrame("2001-01-01_tape", 1); err != nil {
		t.Fatal(err)
	}
	if got := size(); got != "1024x576" {
		t.Errorf("thumbnail from a frame %s, want 1024x576", got)
	}
}

// The frames the AI is shown are the shape people see too.
func TestFramesOfWidePixels(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2001-01-01_tape")
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "video.mp4"), "-vf", "scale=720:576,setsar=64/45", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	frames, err := lib.Frames("2001-01-01_tape", 2)
	if err != nil || len(frames) != 2 {
		t.Fatalf("%d frames: %v", len(frames), err)
	}
	for _, frame := range frames {
		cfg, err := jpeg.DecodeConfig(bytes.NewReader(frame.JPEG))
		if err != nil {
			t.Fatal(err)
		}
		if cfg.Width != 512 || cfg.Height != 288 {
			t.Errorf("frame at %.1fs is %dx%d, want 512x288", frame.At, cfg.Width, cfg.Height)
		}
	}
}

// A clip's sound often runs on after its picture: the AI gets the frames
// there are, rather than none.
func TestFramesWhenThePictureEndsFirst(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "2001-01-01_clip")
	os.MkdirAll(dir, 0o755)
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	if out, err := exec.Command("ffmpeg", "-v", "error", "-f", "lavfi", "-i", "testsrc2=size=320x180:rate=25:duration=2",
		"-f", "lavfi", "-i", "sine=duration=3", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		filepath.Join(dir, "video.mp4")).CombinedOutput(); err != nil {
		t.Fatalf("ffmpeg: %v %s", err, out)
	}
	lib := openLib(t, root, Options{})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	frames, err := lib.Frames("2001-01-01_clip", 6) // at 0.3, 0.78, 1.26, 1.74, 2.22 and 2.7 seconds
	if err != nil || len(frames) != 4 {
		t.Fatalf("%d frames: %v", len(frames), err)
	}
}

// Videos bigger than 720p get a small copy for slow connections; the
// original and a video that is small enough are left alone.
func TestSmallCopyForBigVideos(t *testing.T) {
	root := t.TempDir()
	for name, size := range map[string]string{"2025-01-01_big": "scale=1920:1080", "2025-01-02_small": "scale=1280:720"} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		makeClip(t, filepath.Join(dir, "video.mp4"), "-vf", size, "-c:v", "libx264", "-c:a", "aac")
	}
	lib := openLib(t, root, Options{Transcode: true})
	lib.Scan()
	waitFor(t, "small copy", func() bool { v, _ := lib.Get("2025-01-01_big"); return v.Lite != "" })
	lib.Wait()

	big, _ := lib.Get("2025-01-01_big")
	p, err := probe(big.LiteFile())
	if err != nil || p.Height != 720 || p.Width != 1280 {
		t.Errorf("small copy: %+v, %v", p, err)
	}
	if big.Web != "" || big.PlayFile() != big.VideoFile() {
		t.Error("the original plays everywhere: the small copy is only an option")
	}
	if small, _ := lib.Get("2025-01-02_small"); small.Lite != "" {
		t.Errorf("a 720p video got a small copy: %q", small.Lite)
	}

	lib2 := openLib(t, root, Options{Transcode: true})
	lib2.Scan()
	if v, _ := lib2.Get("2025-01-01_big"); v.Lite != LiteFile {
		t.Error("the small copy is forgotten after a restart")
	}
	os.Remove(big.LiteFile())
	lib2.Scan()
	lib2.Wait()
	if v, _ := lib2.Get("2025-01-01_big"); v.Lite == "" {
		t.Error("a deleted copy wasn't made again")
	} else if _, err := os.Stat(v.LiteFile()); err != nil {
		t.Error(err)
	}
}

// With copies turned off, none is made, however its work was queued.
func TestNoCopiesWhenTurnedOff(t *testing.T) {
	root := t.TempDir()
	const id = "2025-01-01_big"
	dir := filepath.Join(root, id)
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "video.mp4"), "-vf", "scale=1920:1080", "-c:v", "libx264", "-c:a", "aac")
	lib := scanned(t, root, Options{Transcode: false})
	for _, queue := range []string{WebCopyQueue, SmallCopyQueue} {
		q := lib.Jobs().Queue(queue)
		q.AddForRun(id, "run_1")
		q.Wait()
		if st := q.Status(id); st == nil || st.Error != "Making copies is turned off (MITUBE_TRANSCODE=off)." {
			t.Errorf("%s: %+v", queue, st)
		}
	}
	for _, file := range []string{WebFile, LiteFile} {
		if _, err := os.Stat(filepath.Join(dir, file)); err == nil {
			t.Errorf("%s was made", file)
		}
	}
}

// The copies MiTube makes next to a video are not videos of their own.
func TestCopiesAreNotVideos(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"clip.mov", WebFile, LiteFile, "notes.txt"} {
		os.WriteFile(filepath.Join(dir, name), nil, 0o644)
	}
	entries, _ := os.ReadDir(dir)
	if got := videoFiles(entries); !slices.Equal(got, []string{"clip.mov"}) {
		t.Errorf("video files: %v", got)
	}
}

func TestPlan(t *testing.T) {
	cases := []struct {
		m    Meta
		want string
	}{
		{Meta{Video: "a.mp4", VideoCodec: "h264", AudioCodec: "aac"}, ""},
		{Meta{Video: "a.webm", VideoCodec: "vp9", AudioCodec: "opus"}, ""},
		{Meta{Video: "a.mov", VideoCodec: "h264", AudioCodec: "aac"}, "remux"},
		{Meta{Video: "a.mov", VideoCodec: "hevc", AudioCodec: "aac"}, "encode"},
		{Meta{Video: "a.mp4", VideoCodec: "h264", AudioCodec: "pcm_s16le"}, "encode"},
		{Meta{Video: "a.avi", VideoCodec: "mpeg4", AudioCodec: "mp3"}, "encode"},
	}
	for _, c := range cases {
		if got := plan(c.m); got != c.want {
			t.Errorf("plan(%s %s/%s) = %q, want %q", c.m.Video, c.m.VideoCodec, c.m.AudioCodec, got, c.want)
		}
	}
}

func TestSlug(t *testing.T) {
	for in, want := range map[string]string{
		"Maya's 5th birthday!": "maya-s-5th-birthday",
		"  ¡Fiesta en España!": "fiesta-en-españa",
		"!!!":                  "video",
		"Χριστούγεννα 2025":    "χριστούγεννα-2025",
	} {
		if got := Slug(in); got != want {
			t.Errorf("Slug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOnThisDay(t *testing.T) {
	root := t.TempDir()
	for _, d := range []string{"2023-03-14", "2021-03-14", "2024-03-10", "2026-03-14", "2025-08-01"} {
		dir := filepath.Join(root, d+"_clip")
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"t","date":"`+d+`","video":"video.mp4","duration":1,"videoCodec":"h264"}`), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()

	items, exact := lib.OnThisDay("2026-03-14")
	if !exact || len(items) != 2 || items[0].Date != "2023-03-14" || items[1].Date != "2021-03-14" {
		t.Errorf("exact day: exact=%v items=%v", exact, dates(items))
	}
	items, exact = lib.OnThisDay("2026-03-12") // nothing on the day; within a week: 03-10 and the 03-14s
	if exact || len(items) != 3 {
		t.Errorf("near days: exact=%v items=%v", exact, dates(items))
	}
	if items, _ := lib.OnThisDay("not a date"); items != nil {
		t.Error("bad date should return nothing")
	}
}

func dates(vs []Video) (out []string) {
	for _, v := range vs {
		out = append(out, v.Date)
	}
	return out
}

func TestSplitLooseFolder(t *testing.T) {
	root := t.TempDir()
	dump := filepath.Join(root, "Phone backup")
	os.MkdirAll(dump, 0o755)
	makeClip(t, filepath.Join(dump, "IMG_0001.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-metadata", "creation_time=2019-07-14T10:00:00Z")
	makeClip(t, filepath.Join(dump, "2018-01-02 sledging.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	makeClip(t, filepath.Join(root, "dropped-in-root.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-metadata", "creation_time=2020-02-02T10:00:00Z")

	lib := openLib(t, root, Options{})
	lib.Scan()
	if _, total := lib.List(Query{}); total != 0 {
		t.Fatalf("loose videos shouldn't be shown before splitting, got %d", total)
	}
	loose := lib.Loose()
	if len(loose) != 2 || loose[0].Path != "." || loose[1].Path != "Phone backup" || loose[1].Videos != 2 {
		t.Fatalf("loose folders: %+v", loose)
	}
	if _, err := os.Stat(filepath.Join(dump, MetaFile)); err == nil {
		t.Error("a loose folder must not get a meta.json")
	}
	if _, err := lib.Split("../elsewhere"); err == nil {
		t.Error("split accepted a path that isn't a loose folder")
	}

	if n, err := lib.Split("Phone backup"); err != nil || n != 2 {
		t.Fatalf("split: n=%d err=%v", n, err)
	}
	if n, err := lib.Split("."); err != nil || n != 1 {
		t.Fatalf("split root: n=%d err=%v", n, err)
	}
	for id, path := range map[string]string{
		"2019-07-14_img-0001":        "Phone backup/2019-07-14_img-0001/IMG_0001.mp4", // camera date
		"2018-01-02_sledging":        "Phone backup/2018-01-02_sledging/2018-01-02 sledging.mp4",
		"2020-02-02_dropped-in-root": "2020/2020-02-02_dropped-in-root/dropped-in-root.mp4",
	} {
		v, ok := lib.Get(id)
		if !ok || v.Path+"/"+v.Video != path {
			t.Errorf("%s: got %q, want %q", id, v.Path+"/"+v.Video, path)
		}
	}
	lib.Scan()
	if _, total := lib.List(Query{}); total != 3 || len(lib.Loose()) != 0 {
		t.Errorf("after rescan: %d videos, loose %+v", total, lib.Loose())
	}
}

func TestRelatedPrefersNearbyAndShared(t *testing.T) {
	root := t.TempDir()
	for name, people := range map[string]string{
		"2024-07-01_base": `"Maya"`, "2024-07-03_near": `"Leo"`, "2024-06-01_month-before": `"Maya"`,
		"2020-01-01_far": `"Leo"`,
	} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"t","date":"`+name[:10]+`","people":[`+people+`],"video":"video.mp4","duration":1,"videoCodec":"h264"}`), 0o644)
	}
	lib := openLib(t, root, Options{})
	if !lib.Loading() {
		t.Error("should report loading before the first scan")
	}
	lib.Scan()
	if lib.Loading() {
		t.Error("still loading after the scan")
	}
	base, _ := lib.Get("2024-07-01_base")
	var got []string
	for _, v := range lib.Related(base, 2) {
		got = append(got, v.ID)
	}
	// 2 days away beats 30 days away with Maya in it (15 days), which beats years.
	if strings.Join(got, ",") != "2024-07-03_near,2024-06-01_month-before" {
		t.Errorf("related: %v", got)
	}
}

func TestSources(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	nas := filepath.Join(sources, "Old NAS")
	for _, f := range []string{"2019/IMG_0001.mp4", "Exports/2021-05-05 trip.mp4", ".thumbs/skip.mp4"} {
		os.MkdirAll(filepath.Dir(filepath.Join(nas, f)), 0o755)
		makeClip(t, filepath.Join(nas, f), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
			"-metadata", "creation_time=2019-07-14T10:00:00Z")
	}
	before := listFiles(t, sources)
	lib := openLib(t, root, Options{Sources: sources, Data: data})
	scan := func() {
		t.Helper()
		if err := lib.Scan(); err != nil {
			t.Fatal(err)
		}
		lib.Wait()
	}
	scan()

	// Review is the default: nothing shown, two waiting (dot folders skipped).
	waiting, n := lib.Inbox(false, 0, 10)
	if _, shown := lib.List(Query{}); shown != 0 || n != 2 {
		t.Fatalf("shown %d, waiting %d", shown, n)
	}
	byName := map[string]Video{}
	for _, v := range waiting {
		byName[filepath.Base(v.Video)] = v
	}
	img, trip := byName["IMG_0001.mp4"], byName["2021-05-05 trip.mp4"]
	if img.Date != "2019-07-14" || trip.Date != "2021-05-05" {
		t.Errorf("dates: camera %s, file name %s", img.Date, trip.Date)
	}
	if img.Source != "Old NAS" || img.Thumb == "" || img.Duration == 0 {
		t.Errorf("source video: %+v", img)
	}
	if _, ok := lib.Get(img.ID); ok {
		t.Error("a waiting video must not be reachable through Get")
	}

	if err := lib.Decide(Published, img.ID); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if v, _ := lib.Get(img.ID); v.Storyboard == "" {
		t.Error("published without a rescan, it still gets seek previews")
	}
	lib.Decide(Hidden, trip.ID)
	scan()
	if items, _ := lib.List(Query{Source: "Old NAS"}); len(items) != 1 || items[0].ID != img.ID {
		t.Errorf("after publishing: %v", items)
	}
	if _, n := lib.Inbox(true, 0, 10); n != 1 {
		t.Errorf("hidden: %d", n)
	}
	if f := lib.Facets(Query{}); len(f.Sources) != 1 || f.Sources[0].Count != 1 {
		t.Errorf("source facet: %+v", f.Sources)
	}
	if err := lib.Decide("", trip.ID, "not-a-source-video"); err != ErrNotFound {
		t.Errorf("a batch with an unknown video: %v", err)
	}
	if _, n := lib.Inbox(true, 0, 10); n != 1 {
		t.Error("a refused batch still changed a video")
	}
	lib.Decide("", trip.ID)
	if _, n := lib.Inbox(false, 0, 10); n != 1 {
		t.Errorf("un-hidden video should wait again, waiting %d", n)
	}

	lib.SetSource("Old NAS", SourceSettings{MinSeconds: 5})
	if _, n := lib.Inbox(false, 0, 10); n != 0 {
		t.Errorf("2 s clip passed a 5 s minimum")
	}
	lib.SetSource("Old NAS", SourceSettings{Auto: true, Folders: []string{"../../etc", "Exports"}})
	lib.Wait()
	if items, n := lib.List(Query{}); n != 1 || items[0].ID != trip.ID {
		t.Errorf("auto source limited to Exports: %d shown, want just the trip", n)
	}
	if src := lib.Sources(); len(src) != 1 || src[0].Folders[1] != "Exports" || src[0].Folders[0] != "etc" || src[0].Shown != 1 {
		t.Errorf("sources: %+v", src)
	}

	os.WriteFile(trip.ThumbFile(), []byte("picked"), 0o644) // what an admin chose
	os.WriteFile(trip.StoryboardFile(), []byte("frames"), 0o644)
	got, err := lib.Import(trip.ID)
	if err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	if b, _ := os.ReadFile(got.ThumbFile()); string(b) != "picked" {
		t.Errorf("the imported video's thumbnail was made again: %q", b)
	}
	if b, _ := os.ReadFile(got.StoryboardFile()); string(b) != "frames" {
		t.Error("the imported video's storyboard was made again")
	}
	if _, err := os.Stat(trip.StoryboardFile()); err == nil {
		t.Error("the storyboard was left behind in the source's folder")
	}
	if got.Source != "" || got.Path != "2021/2021-05-05_trip" || got.Thumb == "" {
		t.Errorf("imported: %+v", got)
	}
	if _, ok := lib.Get(trip.ID); ok {
		t.Error("the source video is still shown after importing")
	}
	lib.SetSource("Old NAS", SourceSettings{}) // all folders again, with review
	if items, n := lib.List(Query{}); n != 2 || items[0].ID != got.ID || items[1].ID != img.ID {
		t.Errorf("after import and rescan: %v, want the imported trip and the published clip", items)
	}
	if _, n := lib.Inbox(false, 0, 10); n != 0 {
		t.Errorf("the imported video is waiting again")
	}

	// A configured source that isn't there (unplugged disk) is reported, not forgotten.
	os.Rename(nas, filepath.Join(sources, ".unplugged"))
	scan()
	if src := lib.Sources(); len(src) != 1 || !src[0].Missing {
		t.Errorf("missing source: %+v", src)
	}
	os.Rename(filepath.Join(sources, ".unplugged"), nas)

	if after := listFiles(t, sources); strings.Join(after, "\n") != strings.Join(before, "\n") {
		t.Errorf("MiTube wrote into a source:\nbefore %v\nafter  %v", before, after)
	}
}

func listFiles(t *testing.T, dir string) (out []string) {
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			out = append(out, p)
		}
		return nil
	})
	return out
}

func TestCameraMetadata(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "IMG_0001")
	os.MkdirAll(dir, 0o755)
	// iPhone-style tags: local filming time with its zone, maker, model, GPS.
	makeClip(t, filepath.Join(dir, "IMG_0001.mov"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
		"-movflags", "use_metadata_tags",
		"-metadata", "creation_time=2019-07-14T23:30:00Z", // still the 14th in UTC…
		"-metadata", "com.apple.quicktime.creationdate=2019-07-15T01:30:00+0200", // …but filmed on the 15th
		"-metadata", "com.apple.quicktime.make=Apple", "-metadata", "com.apple.quicktime.model=iPhone 15 Pro",
		"-metadata", "com.apple.quicktime.location.ISO6709=+35.5138+024.0180+012.345/")
	lib := openLib(t, filepath.Dir(dir), Options{})
	lib.Scan()
	lib.Wait()
	v, _ := lib.Get("IMG_0001")
	if v.Date != "2019-07-15" || v.Camera != "Apple iPhone 15 Pro" || v.Place != "Chaniá, Greece" || v.Probed != probeVersion {
		t.Errorf("camera metadata: date %s, camera %q, place %q, probed %d", v.Date, v.Camera, v.Place, v.Probed)
	}
	if _, n := lib.List(Query{Q: "chania iphone"}); n != 1 {
		t.Error("search should find the place (without its accent) and the camera")
	}
}

func TestAVCHDDate(t *testing.T) {
	// MDPM block: 3 entries (date, time, maker), one 00 00 03 escape inside.
	b := append([]byte("junk"), mdpmID...)
	b = append(b, 3,
		0x18, 0x00, 0x20, 0x09, 0x04, // tz, 20 09, April
		0x19, 0x12, 0x00, 0x00, 0x03, 0x05, // 12th, 00:00:05 (escaped)
		0xe0, 0x01, 0x08, 0x00, 0x00)
	date, maker := parseMDPM(b)
	if date != "2009-04-12" || maker != "Sony" {
		t.Errorf("got %q %q", date, maker)
	}
}

func TestCameraName(t *testing.T) {
	for tags, want := range map[[2]string]string{
		{"Canon", "Canon EOS R6"}: "Canon EOS R6",
		{"samsung", "SM-G991B"}:   "samsung SM-G991B",
		{"", ""}:                  "",
	} {
		if got := cameraName(map[string]string{"make": tags[0], "model": tags[1]}); got != want {
			t.Errorf("%v: %q, want %q", tags, got, want)
		}
	}
	if got := cameraName(map[string]string{"handler_name": "\x10GoPro AVC  "}); got != "GoPro" {
		t.Errorf("GoPro: %q", got)
	}
}

func TestFilmedOnRepeatedTag(t *testing.T) {
	if got := filmedOn(map[string]string{"creation_time": "2005-12-24T19:30:00.000000Z;2005-12-24T19:30:00Z"}); got != time.Date(2005, 12, 24, 19, 30, 0, 0, time.UTC).Local().Format(time.DateOnly) {
		t.Errorf("got %q", got)
	}
}

func TestSearchByOccasion(t *testing.T) {
	root := t.TempDir()
	for name, title := range map[string]string{
		"2002-12-24_eve":       "At grandma's",
		"2003-01-02_snow":      "Snow",
		"2003-12-25_later":     "Presents",
		"2009-04-10_procesion": "Procesión",
		"1999-07-01_wrongdate": "Christmas 2002 (scanned tape)",
		"2001-10-05_leaves":    "Leaves",
		"2005-10-20_park":      "Park",
	} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"`+title+`","date":"`+name[:10]+`","video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	ids := func(q string) string {
		items, _ := lib.List(Query{Q: q})
		var out []string
		for _, v := range items {
			out = append(out, v.ID)
		}
		return strings.Join(out, " ")
	}
	// The title that says it comes first, then what was filmed then, newest first.
	if got := ids("Christmas 2002"); got != "1999-07-01_wrongdate 2003-01-02_snow 2002-12-24_eve" {
		t.Errorf("Christmas 2002: %s", got)
	}
	if got := ids("navidad"); got != "2003-12-25_later 2003-01-02_snow 2002-12-24_eve" {
		t.Errorf("navidad (no year): %s", got)
	}
	if got := ids("semana santa procesion"); got != "2009-04-10_procesion" {
		t.Errorf("semana santa procesion: %s", got)
	}
	for today, want := range map[string]string{
		"2004-12-26": "Christmas: 4",
		"2006-10-10": "October: 2", // no occasion near: the month
		"2004-04-12": ": 0",        // Holy Week and April were filmed in one year only
	} {
		if name, items := lib.ThroughTheYears(today); fmt.Sprintf("%s: %d", name, len(items)) != want {
			t.Errorf("through the years on %s: %q with %d videos, want %s", today, name, len(items), want)
		}
	}
}

func TestFacetsIgnoreTheirOwnFilter(t *testing.T) {
	root := t.TempDir()
	for name, meta := range map[string]string{
		"2020-07-01_beach": `"place":"Sitges, Spain","people":["Maya"]`,
		"2021-07-01_beach": `"place":"Sitges, Spain","people":["Leo"]`,
		"2021-12-24_eve":   `"place":"Funchal, Portugal","people":["Maya"]`,
	} {
		dir := filepath.Join(root, name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"t","date":"`+name[:10]+`",`+meta+`,"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	f := lib.Facets(Query{Place: "Sitges, Spain", Person: "Maya"})
	// Places for Maya; people in Sitges; years of Maya in Sitges.
	if fmt.Sprint(f.Places) != "[{Funchal, Portugal 1} {Sitges, Spain 1}]" || fmt.Sprint(f.People) != "[{Leo 1} {Maya 1}]" ||
		fmt.Sprint(f.Years) != "[{2020 1}]" {
		t.Errorf("places %v, people %v, years %v", f.Places, f.People, f.Years)
	}
}

func TestNameDate(t *testing.T) {
	fallback := time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC)
	for name, want := range map[string]string{
		"2025-07-14_crete-beach":                "2025-07-14",
		"VID_20250714_101500.mp4":               "2025-07-14",
		"PXL_20240101_120000123.mp4":            "2024-01-01",
		"20230812_193000.mp4":                   "2023-08-12",
		"WhatsApp Video 2022-03-04 at 10.15.00": "2022-03-04",
		"IMG_4821.MOV":                          "2026-01-02", // no date: the fallback
		"DS9100A0.MP4":                          "2026-01-02",
		"clip 20251399.mp4":                     "2026-01-02", // month 13: not a date
	} {
		if got, _ := nameDate([]string{name}, "", fallback); got != want {
			t.Errorf("nameDate(%q) = %s, want %s", name, got, want)
		}
	}
}

func TestMeaningfulNames(t *testing.T) {
	for name, want := range map[string]string{
		"2025-07-14_crete-beach-day": "Crete beach day",
		"2009 Crete holidays":        "Crete holidays",
		"Maya's 5th birthday.mov":    "Maya's 5th birthday",
		"DS9100A0.MP4":               "",
		"IMG_4821.MOV":               "",
		"VID_20250714_101500.mp4":    "",
		"PXL_20240101_120000.mp4":    "",
		"GOPR0042.MP4":               "",
		"20250714_101500.mp4":        "",
		"DCIM":                       "",
		"100APPLE":                   "",
		"Camera roll":                "",
		"2009":                       "",
		"Video 3.mp4":                "",
		"Crete final edit.mp4":       "Crete final edit",
		"Nadal a casa l'àvia":        "Nadal a casa l'àvia",
	} {
		if got := meaningful(name); got != want {
			t.Errorf("meaningful(%q) = %q, want %q", name, got, want)
		}
	}
}

func TestGeneratedTitles(t *testing.T) {
	for _, c := range []struct {
		lang, date, place, want string
	}{
		{"en", "2002-12-24", "Sitges, Spain", "Christmas Eve 2002 · Sitges"},
		{"es", "2009-04-10", "", "Semana Santa 2009"},
		{"ca", "2009-08-14", "", "14 d'agost de 2009"},
		{"de", "2009-08-14", "Chaniá, Greece", "14. August 2009 · Chaniá"},
	} {
		lib := openLib(t, t.TempDir(), Options{Language: c.lang})
		if got, auto := lib.title([]string{"DS9100A0.MP4"}, "DCIM", c.date, c.place); got != c.want || !auto {
			t.Errorf("%s %s: %q (auto %v), want %q", c.lang, c.date, got, auto, c.want)
		}
	}

	// In a library: a camera file in a named folder takes the folder's name;
	// one in a meaningless folder is titled by date once probed; an old
	// "DS9100A0" title is upgraded; an edited title is left alone.
	root := t.TempDir()
	for _, dir := range []string{"2009 Crete holidays/DS9100A0", "2010/IMG_0002", "2011/DS9100A1", "2012/DS9100A2"} {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		makeClip(t, filepath.Join(root, dir, "clip.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac",
			"-metadata", "creation_time=2010-12-24T12:00:00Z")
	}
	os.WriteFile(filepath.Join(root, "2011/DS9100A1", MetaFile), []byte(`{"title":"DS9100A1","date":"2011-05-05","video":"clip.mp4"}`), 0o644)
	os.WriteFile(filepath.Join(root, "2012/DS9100A2", MetaFile), []byte(`{"title":"Leo's first steps","date":"2012-05-05","video":"clip.mp4"}`), 0o644)
	lib := openLib(t, root, Options{})
	lib.Scan()
	lib.Wait()
	for id, want := range map[string]string{
		"DS9100A0": "Crete holidays", "IMG_0002": "Christmas Eve 2010", "DS9100A1": "5 May 2011", "DS9100A2": "Leo's first steps",
	} {
		if v, _ := lib.Get(id); v.Title != want {
			t.Errorf("%s: %q, want %q", id, v.Title, want)
		}
	}
	v, _ := lib.SetDetails("IMG_0002", Details{Title: "Presents!", Date: "2010-12-24"}, someone)
	if v.AutoTitle {
		t.Error("an edited title must not stay automatic")
	}

	// A digitized film: no date anywhere but the file's age, which isn't
	// worth a title. Once someone gives the date, it's known.
	dir := filepath.Join(root, "Box 2", "reel_07")
	os.MkdirAll(dir, 0o755)
	makeClip(t, filepath.Join(dir, "reel_07.mp4"), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	lib.Scan()
	lib.Wait()
	if v, _ := lib.Get("reel_07"); v.Title != "Reel 07" || !v.AutoTitle || !v.DateGuessed {
		t.Errorf("reel: %q (auto %v, date guessed %v), want an automatic \"Reel 07\" with a guessed date", v.Title, v.AutoTitle, v.DateGuessed)
	}
	if v, _ := lib.SetDetails("reel_07", Details{Title: "Reel 07", Date: "1941-06-14"}, someone); v.DateGuessed {
		t.Error("a date someone gave is not a guess")
	}
}

func TestEvents(t *testing.T) {
	root := t.TempDir()
	for _, c := range []struct{ name, place string }{
		{"2009-08-02_a", "Chaniá, Greece"}, {"2009-08-03_b", "Chaniá, Greece"}, {"2009-08-05_c", "Réthymno, Greece"}, // gap of 2 days: two trips…
		{"2009-08-06_d", "Réthymno, Greece"}, {"2009-08-06_e", ""}, {"2009-08-07_f", "Réthymno, Greece"},
		{"2009-12-23_g", ""}, {"2009-12-24_h", ""}, {"2009-12-25_i", ""}, // Christmas
		{"2010-03-01_j", ""}, {"2010-03-02_k", ""}, // only two: not an event
	} {
		dir := filepath.Join(root, c.name)
		os.MkdirAll(dir, 0o755)
		os.WriteFile(filepath.Join(dir, "video.mp4"), []byte("x"), 0o644)
		os.WriteFile(filepath.Join(dir, MetaFile), []byte(`{"title":"t","date":"`+c.name[:10]+`","place":"`+c.place+`","people":["Maya"],"video":"video.mp4","duration":1,"videoCodec":"h264","probed":99}`), 0o644)
	}
	lib := openLib(t, root, Options{})
	lib.Scan()
	var got []string
	for _, e := range lib.Events(nil) {
		got = append(got, fmt.Sprintf("%s (%d)", e.Title, e.Count))
	}
	want := "Christmas 2009 (3) | Réthymno · 5–7 August 2009 (4)" // the Christmas trip is Christmas
	if strings.Join(got, " | ") != want {
		t.Errorf("events:\n got %s\nwant %s", strings.Join(got, " | "), want)
	}
	e, ok := lib.Event("2009-08-05_2009-08-07", nil)
	if !ok || e.People[0] != "Maya" {
		t.Errorf("event by id: %+v", e)
	}
	if items, _ := lib.List(Query{IDs: e.Videos}); len(items) != 4 {
		t.Errorf("videos of the event: %d", len(items))
	}
}

// A source file may be called lite.mp4 or web.mp4, but in the library those
// names are MiTube's own copies, which would be written over the original.
func TestImportRenamesReservedFileNames(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	for _, f := range []string{"a/" + LiteFile, "b/" + WebFile} {
		os.MkdirAll(filepath.Dir(filepath.Join(sources, "NAS", f)), 0o755)
		makeClip(t, filepath.Join(sources, "NAS", f), "-c:v", "libx264", "-pix_fmt", "yuv420p", "-c:a", "aac")
	}
	lib := openLib(t, root, Options{Sources: sources, Data: data})
	if err := lib.Scan(); err != nil {
		t.Fatal(err)
	}
	lib.Wait()
	waiting, _ := lib.Inbox(false, 0, 10)
	if len(waiting) != 2 {
		t.Fatalf("waiting: %d, want 2", len(waiting))
	}
	for _, v := range waiting {
		got, err := lib.Import(v.ID)
		if err != nil {
			t.Fatal(err)
		}
		if name := filepath.Base(got.Video); name == LiteFile || name == WebFile {
			t.Errorf("imported %s keeps the reserved name %s", v.Video, name)
		}
	}
}

// New folders and videos are noticed without a rescan; what MiTube writes
// into a video's folder (meta.json, copies, pictures) doesn't count.
func TestFoldersChanged(t *testing.T) {
	root, data, sources := t.TempDir(), t.TempDir(), t.TempDir()
	write := func(path string) {
		t.Helper()
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	beach := filepath.Join(root, "2001", "2001-07-01_beach-day")
	write(filepath.Join(beach, "video.mp4"))
	write(filepath.Join(sources, "Old NAS", "2019", "IMG_0001.mp4"))
	lib := openLib(t, root, Options{Sources: sources, Data: data})
	check := func(want bool, after string) {
		t.Helper()
		changed, err := lib.FoldersChanged()
		if err != nil || changed != want {
			t.Errorf("after %s: changed %v (%v), want %v", after, changed, err, want)
		}
	}
	check(false, "the first look")
	check(false, "nothing")

	if err := writeMeta(beach, &Meta{Title: "Beach day", Video: "video.mp4"}); err != nil {
		t.Fatal(err)
	}
	for _, own := range []string{ThumbFile, WebFile, StoryboardFile, "video.en.vtt", ".web.mp4.tmp.mp4"} {
		write(filepath.Join(beach, own))
	}
	check(false, "MiTube's own files")

	write(filepath.Join(root, "2001", "2001-08-01_garden", "video.mp4"))
	check(true, "a new video folder")
	check(false, "nothing more")
	write(filepath.Join(beach, "second take.mov"))
	check(true, "a second video in a folder")
	write(filepath.Join(sources, "Old NAS", "2019", "IMG_0002.mp4"))
	check(true, "a new video in a source")
	if err := os.RemoveAll(filepath.Join(root, "2001", "2001-08-01_garden")); err != nil {
		t.Fatal(err)
	}
	check(true, "a folder removed")
	check(false, "nothing more")
}
