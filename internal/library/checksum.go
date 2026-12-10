package library

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"io/fs"
	"os"
	"time"

	"mitube/internal/jobs"
	"mitube/internal/lowpriority"
	"mitube/internal/usererr"
)

// Checksum is the fingerprint of a video's original file. `sha256sum`
// prints the same, so a backup can be checked without MiTube.
type Checksum struct {
	SHA256 string `json:"sha256"` // lowercase hex
	Size   int64  `json:"size"`   // of the file, in bytes
	Taken  string `json:"taken"`  // RFC 3339, when the file was read
}

func (v Video) Fingerprinted() bool { return v.Checksum.SHA256 != "" }

func checksumFrom(h hash.Hash, size int64) Checksum {
	return Checksum{SHA256: hex.EncodeToString(h.Sum(nil)), Size: size, Taken: time.Now().UTC().Format(time.RFC3339)}
}

// day is when it was taken, for people: "3 May 2026".
func (c Checksum) day() string {
	t, err := time.Parse(time.RFC3339, c.Taken)
	if err != nil {
		return c.Taken
	}
	return t.Local().Format("2 January 2006")
}

// fingerprintNewFor: videos added this recently get a checksum without
// being asked, after a restart too. Older ones wait for an admin's task:
// reading a whole library takes hours.
const fingerprintNewFor = 7 * 24 * time.Hour

// fingerprintIfNew: a failed one waits for a retry, or each scan would
// read it again.
func (l *Library) fingerprintIfNew(id string, m Meta) {
	added, err := time.Parse(time.RFC3339, m.Added)
	if err != nil || time.Since(added) > fingerprintNewFor || m.Checksum.SHA256 != "" || m.Decision == Hidden || m.Decision == Imported {
		return
	}
	queueUnlessFailed(l.checksums, id, jobs.PriorityUpkeep)
}

// AcceptFile forgets the checksum of a file replaced on purpose, and
// queues a new one: a big file takes minutes to read. A missing file's is
// kept: it tells whether a copy restored from a backup is the right one.
func (l *Library) AcceptFile(id string) error {
	v, ok := l.Find(id)
	if !ok {
		return ErrNotFound
	}
	if _, err := os.Stat(v.VideoFile()); errors.Is(err, fs.ErrNotExist) {
		return errNothingToAccept
	}
	if _, err := l.UpdateMeta(id, func(m *Meta) error { m.Checksum = Checksum{}; return nil }); err != nil {
		return err
	}
	l.checksums.AddAt(id, jobs.PriorityWaiting)
	return nil
}

// ChecksumStatus is nil unless the video's file was read, or queued to
// be, since MiTube started.
func (l *Library) ChecksumStatus(id string) *jobs.Status { return l.checksums.Status(id) }

// checksumJob reads the original and compares it with its checksum, or
// takes one if it has none: a new video, or a file just accepted. It
// writes nothing else.
func (l *Library) checksumJob(id string) (any, error) {
	v, ok := l.Find(id)
	if !ok {
		return nil, nil
	}
	sum, err := l.readChecksum(id, v.VideoFile())
	if err != nil {
		return nil, readFailure(err)
	}
	// Compared with the checksum as it is now, which an accept may have
	// cleared during the reading.
	_, err = l.UpdateMeta(id, func(m *Meta) error {
		switch {
		case m.Checksum.SHA256 == "":
			m.Checksum = sum
		case m.Checksum.SHA256 != sum.SHA256:
			return changedSince(m.Checksum)
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) { // removed meanwhile
		return nil, nil
	}
	return nil, err
}

// readChecksum reads the whole file below MiTube's own priority, so the
// videos people watch come first.
func (l *Library) readChecksum(id, file string) (sum Checksum, err error) {
	lowpriority.Run(func() {
		sum, err = checksumOf(file, func(done float64) { l.checksums.Progress(id, done) })
	})
	return sum, err
}

func checksumOf(file string, progress func(done float64)) (Checksum, error) {
	f, err := os.Open(file)
	if err != nil {
		return Checksum{}, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return Checksum{}, err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(h, &readProgress{report: progress, size: fi.Size()}), f)
	if err != nil {
		return Checksum{}, err
	}
	return checksumFrom(h, n), nil
}

// readProgress reports how much of a file is read, every percent.
type readProgress struct {
	report           func(done float64)
	size, read, next int64
}

func (p *readProgress) Write(b []byte) (int, error) {
	p.read += int64(len(b))
	if p.read >= p.next {
		p.report(min(1, float64(p.read)/float64(p.size)))
		p.next = p.read + p.size/100
	}
	return len(b), nil
}

var (
	errMissing         = usererr.Error("This file is missing. Restore it from a backup, or plug in the disk it's on.")
	errNothingToAccept = usererr.Error("This file is missing, so there's nothing to accept. Restore it from a backup, or plug in the disk it's on.")
)

func changedSince(c Checksum) error {
	return usererr.Error(fmt.Sprintf("This file changed since it was fingerprinted on %s. "+
		"Restore it from a backup, or accept the new file if you replaced it on purpose.", c.day()))
}

func readFailure(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return errMissing
	}
	var pathErr *fs.PathError
	if errors.As(err, &pathErr) {
		err = pathErr.Err
	}
	return usererr.Error(fmt.Sprintf("This file couldn't be read (%v). If its disk is failing, restore it from a backup.", err))
}
