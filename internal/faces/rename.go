package faces

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
	"mitube/internal/usererr"
)

// Mentions says whether a face is named name or was said not to be them,
// or whether MiTube put name in a video's people for its faces: in any
// video, shown or not, whose faces.json can be read.
func (s *Service) Mentions(name string) bool {
	s.sync()
	if s.indexMentions(name) {
		return true
	}
	return slices.ContainsFunc(s.unindexed(), func(v library.Video) bool {
		f, _, err := readFaces(v.Dir())
		return err == nil && f.mentions(name)
	})
}

func (s *Service) indexMentions(name string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, iv := range s.idx.videos {
		if iv.file.mentions(name) {
			return true
		}
	}
	return false
}

// unindexed lists the videos whose faces.json the index doesn't hold:
// those not shown, and those whose file couldn't be read.
func (s *Service) unindexed() []library.Video {
	s.mu.Lock()
	var out []library.Video
	for _, iv := range s.idx.videos {
		if iv.unreadable {
			out = append(out, iv.v)
		}
	}
	s.mu.Unlock()
	return append(out, s.lib.HeldVideos()...)
}

// renaming is a video's faces.json with a person renamed, made and written
// without the lock.
type renaming struct {
	iv     *indexed
	id     string // iv's: what's in iv changes under the lock
	edits  int    // iv's when planned
	dir    string
	people []string // the video's when planned
	file   File
}

// RenamePerson gives the faces named from, and those said not to be from,
// the name to instead, in every video, shown or not: one person had two
// names. The people in each video's meta.json are the library's to rename,
// after this and only in the videos not answered: until then they tell
// which names someone typed (see renamedAdded). The faces.json files are
// written without the lock, as one person can be in hundreds of videos; a
// video decided about or scanned meanwhile is renamed again under it. It
// answers the videos whose faces keep the old name, and why; run again, it
// renames what's left.
func (s *Service) RenamePerson(from, to string) (failed map[string]error) {
	s.sync()
	failed = renameUnindexed(s.unindexed(), from, to)
	planned := s.planRename(from, to)
	saved, err := saveRenamed(planned, from, to)
	for _, p := range planned[saved:] {
		failed[p.id] = err
	}
	maps.Copy(failed, s.commitRename(planned[:saved], from, to))
	return failed
}

// renameUnindexed renames the person in the faces.json files the index
// doesn't hold, so has nothing to change with. One that can't be read is
// unfinished if renaming may have changed it.
func renameUnindexed(videos []library.Video, from, to string) map[string]error {
	failed := map[string]error{}
	for _, v := range videos {
		f, text, err := readFaces(v.Dir())
		switch {
		case err != nil:
			if mayHave(text, from) || hasName(v.People, from) && mayHave(text, to) {
				failed[v.ID] = err
			}
		case f.renames(from, to, v.People):
			f.rename(from, to, v.People)
			if err := atomicfile.WriteJSON(filepath.Join(v.Dir(), library.FacesFile), f, 0o644); err != nil {
				failed[v.ID] = err
			}
		}
	}
	return failed
}

// readFaces reads the faces.json in dir: none is an empty File. One that
// can't be read is err, with its text if that could be read.
func readFaces(dir string) (f File, text []byte, err error) {
	text, err = os.ReadFile(filepath.Join(dir, library.FacesFile))
	if errors.Is(err, os.ErrNotExist) {
		return File{}, nil, nil
	}
	if err != nil {
		return File{}, nil, unrenamableError(err)
	}
	if err := json.Unmarshal(text, &f); err != nil {
		return File{}, text, unrenamableError(err)
	}
	return f, text, nil
}

// mayHave: the text of a faces.json that can't be read may have name, as
// a name in quotes, whatever its case. Without its text, it may have any.
func mayHave(text []byte, name string) bool {
	if text == nil {
		return true
	}
	quoted, _ := json.Marshal(name) // as faces.json writes it, with < > & escaped
	text = bytes.ToLower(text)
	return bytes.Contains(text, bytes.ToLower(quoted)) || bytes.Contains(text, []byte(`"`+strings.ToLower(name)+`"`))
}

func unrenamableError(err error) error {
	return usererr.Error(fmt.Sprintf("This video's %s can't be read (%v): mend it, then try again.", library.FacesFile, err))
}

// saveRenamed renames the planned faces.json files and writes them, and
// says how many are in place.
func saveRenamed(planned []renaming, from, to string) (int, error) {
	files := make([]atomicfile.File, len(planned))
	for i := range planned {
		p := &planned[i]
		p.file.rename(from, to, p.people)
		b, err := atomicfile.JSON(p.file)
		if err != nil {
			return 0, err
		}
		files[i] = atomicfile.File{Path: filepath.Join(p.dir, library.FacesFile), Data: b, Perm: 0o644}
	}
	return atomicfile.WriteAll(files)
}

// commitRename renames in the index the faces of the videos saved renamed,
// and answers those it couldn't save again.
func (s *Service) commitRename(saved []renaming, from, to string) (failed map[string]error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	failed = map[string]error{}
	had := map[*indexed]map[string]string{}
	var named []*entry
	for _, p := range saved {
		iv := s.idx.videos[p.id]
		if iv == nil || iv.unreadable {
			continue // gone meanwhile, or its faces.json can't be read any more
		}
		// What was saved may lack a decision taken meanwhile, or a decision
		// or scan may have written over it: saved again as the index has
		// it, even if the decision took the name off.
		people := p.people
		if iv != p.iv || iv.edits != p.edits {
			people = iv.v.People
			if err := saveRenamedNow(iv, from, to); err != nil {
				failed[iv.v.ID] = err
				continue
			}
		}
		had[iv] = iv.names()
		named = append(named, s.idx.rename(iv, from, to, people)...)
	}
	s.idx.forget(from)
	s.idx.offer(to, named)
	for iv, names := range had {
		s.idx.replaceOpen(iv, names)
	}
	return failed
}

// planRename copies the faces.json of each video the rename changes.
func (s *Service) planRename(from, to string) []renaming {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []renaming
	for _, iv := range s.idx.videos {
		if !iv.file.renames(from, to, iv.v.People) {
			continue
		}
		// Decisions change the lists in place, so the copy read without
		// the lock has lists of its own.
		file := iv.file
		file.Faces = slices.Clone(iv.file.Faces)
		for i := range file.Faces {
			file.Faces[i].Not = slices.Clone(file.Faces[i].Not)
		}
		file.Added = slices.Clone(iv.file.Added)
		out = append(out, renaming{iv: iv, id: iv.v.ID, edits: iv.edits, dir: iv.v.Dir(), people: iv.v.People, file: file})
	}
	return out
}

// saveRenamedNow saves the video's faces as they are now, renamed. Caller
// holds s.mu.
func saveRenamedNow(iv *indexed, from, to string) error {
	file := iv.file
	file.Faces = slices.Clone(iv.file.Faces)
	file.rename(from, to, iv.v.People)
	return atomicfile.WriteJSON(filepath.Join(iv.v.Dir(), library.FacesFile), file, 0o644)
}

// rename does to the video's faces in the index what File.rename did to
// its faces.json, and answers the faces now named to.
func (x *index) rename(iv *indexed, from, to string, people []string) (named []*entry) {
	for _, e := range iv.entries {
		next := *e.face
		next.rename(from, to)
		if sameDecisions(e.face, &next) {
			continue
		}
		x.remove(e)
		e.face.Person, e.face.Not = next.Person, next.Not
		x.insert(e)
		if e.face.Person != "" && fold(e.face.Person) == fold(to) {
			named = append(named, e)
		}
	}
	iv.file.Added = renamedAdded(iv.file.Added, people, from, to)
	iv.edits++
	return named
}

func (f File) mentions(name string) bool {
	return hasName(f.Added, name) || slices.ContainsFunc(f.Faces, func(face Face) bool {
		return fold(face.Person) == fold(name) || hasName(face.Not, name)
	})
}

// renames: renaming from to changes the file of a video with people. One
// that doesn't mention from may still say MiTube added to, while from was
// typed (see renamedAdded).
func (f File) renames(from, to string, people []string) bool {
	return f.mentions(from) || hasName(people, from) && hasName(f.Added, to)
}

// rename gives to wherever the file has from. people are the video's,
// before the library renames them.
func (f *File) rename(from, to string, people []string) {
	for i := range f.Faces {
		f.Faces[i].rename(from, to)
	}
	f.Added = renamedAdded(f.Added, people, from, to)
}

// renamedAdded is added, the names MiTube put in the video's people, with
// from renamed to. If someone typed either name into the people, the one
// name they become is theirs too: never MiTube's to take off.
func renamedAdded(added, people []string, from, to string) []string {
	typed := func(name string) bool { return hasName(people, name) && !hasName(added, name) }
	if !typed(from) && !typed(to) {
		return library.RenamedIn(added, from, to)
	}
	return slices.DeleteFunc(slices.Clone(added), func(name string) bool {
		return fold(name) == fold(from) || fold(name) == fold(to)
	})
}

// rename gives the face to wherever it has from. A face named to isn't
// also not them, which merging two names can make it.
func (f *Face) rename(from, to string) {
	if fold(f.Person) == fold(from) {
		f.Person = to
	}
	f.Not = library.RenamedIn(f.Not, from, to)
	if f.Person != "" {
		f.Not = slices.DeleteFunc(f.Not, func(n string) bool { return fold(n) == fold(f.Person) })
	}
}
