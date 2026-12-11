package library

import (
	"cmp"
	"slices"
	"strings"
)

// Duplicates are videos whose originals have the same checksum: the same
// file, found more than once.
type Duplicates struct {
	SHA256 string      `json:"sha256"`
	Videos []Duplicate `json:"videos"`
}

type Duplicate struct {
	ID       string `json:"id"`
	Title    string `json:"title"`
	Path     string `json:"path"`
	Size     int64  `json:"size"`
	Source   string `json:"source,omitempty"`
	Decision string `json:"decision,omitempty"` // a source video's, to put back after hiding it
	Waiting  bool   `json:"waiting,omitempty"`  // in the Inbox
	Thumb    string `json:"thumb,omitempty"`
}

// FindDuplicates looks among the videos shown and those waiting in the
// Inbox, biggest first. Hidden source videos don't count: hiding one is
// how a duplicate is dealt with. It reads no file, only the index.
func (l *Library) FindDuplicates(offset, limit int) (groups []Duplicates, total int) {
	bySum := map[string][]Duplicate{}
	add := func(v *Video, waiting bool) {
		if sum := v.Checksum.SHA256; sum != "" {
			bySum[sum] = append(bySum[sum], Duplicate{ID: v.ID, Title: v.Title, Path: v.Path, Size: v.Size,
				Source: v.Source, Decision: v.Decision, Waiting: waiting, Thumb: v.Thumb})
		}
	}
	l.mu.RLock()
	for _, v := range l.videos {
		add(v, false)
	}
	for _, v := range l.held {
		if placeOf(v, l.settings) == inInbox {
			add(v, true)
		}
	}
	l.mu.RUnlock()
	for sum, videos := range bySum {
		if len(videos) > 1 {
			slices.SortFunc(videos, func(a, b Duplicate) int { return strings.Compare(a.Path, b.Path) })
			groups = append(groups, Duplicates{SHA256: sum, Videos: videos})
		}
	}
	slices.SortFunc(groups, func(a, b Duplicates) int {
		return cmp.Or(cmp.Compare(b.Videos[0].Size, a.Videos[0].Size), strings.Compare(a.SHA256, b.SHA256))
	})
	total = len(groups)
	groups = groups[min(offset, total):]
	return groups[:min(limit, len(groups))], total
}
