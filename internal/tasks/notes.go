package tasks

import (
	"fmt"
	"strings"

	"mitube/internal/faces"
	"mitube/internal/library"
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

// inWords lists names as people say them: "Ana, Dan and Eve".
func inWords(names []string) string {
	last := len(names) - 1
	if last == 0 {
		return names[0]
	}
	return strings.Join(names[:last], ", ") + " and " + names[last]
}
