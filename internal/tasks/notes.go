package tasks

import (
	"fmt"
	"strings"

	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/subtitles"
)

// keptFacesNote: a scan kept named faces it didn't find again. They may be
// among those it found, unnamed, so they're worth a look.
func keptFacesNote(result any) string {
	rescanned, _ := result.(faces.Rescanned)
	switch len(rescanned.Missed) {
	case 0:
		return ""
	case 1:
		return fmt.Sprintf("Kept %s's face from the old scan: no new face matched it.", rescanned.Missed[0].Name)
	}
	var names []string
	for _, f := range rescanned.Missed {
		if !library.ContainsFold(names, f.Name) {
			names = append(names, f.Name)
		}
	}
	return fmt.Sprintf("Kept the faces of %s from the old scan: no new face matched them.", inWords(names))
}

// redoneSubtitlesNote: someone fixed the subtitles by hand after the run
// took the video, so they stayed; or the subtitles made again had nothing
// left once the noise was dropped. Those are saved empty all the same:
// what they said before was noise too, and an empty file isn't sent to the
// service again.
func redoneSubtitlesNote(result any) string {
	made, ok := result.(subtitles.Made)
	switch {
	case !ok:
		return ""
	case made.KeptFixed:
		return "Its subtitles were fixed by hand meanwhile, so they were left as they are."
	case made.Lines == 0:
		return "Nothing clear was said, so its subtitles are now empty."
	}
	return ""
}

// inWords lists names as people say them: "Ana, Dan and Eve".
func inWords(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}
