package faces

import (
	"errors"
	"log"
	"path/filepath"
	"slices"

	"mitube/internal/atomicfile"
	"mitube/internal/library"
)

// Mentions says whether a face is named name or was said not to be them,
// or whether MiTube put name in a video's people for its faces.
func (s *Service) Mentions(name string) bool {
	s.sync()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, iv := range s.idx.videos {
		if iv.file.mentions(name) {
			return true
		}
	}
	return false
}

// renaming is a video's faces.json with a person renamed, made and written
// without the lock.
type renaming struct {
	iv    *indexed
	edits int // iv's when planned
	dir   string
	file  File
}

// RenamePerson gives the faces named from, and those said not to be from,
// the name to instead: one person had two names. The people in each
// video's meta.json are the library's to rename. The faces.json files are
// written without the lock, as one person can be in hundreds of videos; a
// video decided about or scanned meanwhile is renamed again under it. Run
// again after failing part way, it renames what's left.
func (s *Service) RenamePerson(from, to string) error {
	s.sync()
	planned := s.planRename(from)
	saved, err := saveRenamed(planned, from, to)
	return errors.Join(err, s.commitRename(planned[:saved], from, to))
}

// saveRenamed renames the planned faces.json files and writes them, and
// says how many are in place.
func saveRenamed(planned []renaming, from, to string) (int, error) {
	files := make([]atomicfile.File, len(planned))
	for i := range planned {
		p := &planned[i]
		p.file.rename(from, to)
		b, err := atomicfile.JSON(p.file)
		if err != nil {
			return 0, err
		}
		files[i] = atomicfile.File{Path: filepath.Join(p.dir, library.FacesFile), Data: b, Perm: 0o644}
	}
	return atomicfile.WriteAll(files)
}

// commitRename renames in the index the faces of the videos saved renamed.
func (s *Service) commitRename(saved []renaming, from, to string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	var errs []error
	had := map[*indexed]map[string]string{}
	var named []*entry
	for _, p := range saved {
		iv := s.idx.videos[p.iv.v.ID]
		if iv == nil || iv.unreadable {
			continue // gone meanwhile, or its faces.json can't be read any more
		}
		// What was saved may lack a decision taken meanwhile, or a decision
		// or scan may have written over it.
		if iv != p.iv || iv.edits != p.edits {
			if err := saveRenamedNow(iv, from, to); err != nil {
				errs = append(errs, err)
				continue
			}
		}
		had[iv] = iv.names()
		named = append(named, s.idx.rename(iv, from, to)...)
	}
	s.idx.forget(from)
	s.idx.offer(to, named)
	for iv, names := range had {
		s.idx.replaceOpen(iv, names)
	}
	return errors.Join(errs...)
}

// planRename copies the faces.json of each video that mentions name.
func (s *Service) planRename(name string) []renaming {
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []renaming
	for _, iv := range s.idx.videos {
		if iv.unreadable {
			log.Printf("faces: %s: %s can't be read, so %s isn't renamed in it", iv.v.ID, library.FacesFile, name)
			continue
		}
		if !iv.file.mentions(name) {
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
		out = append(out, renaming{iv: iv, edits: iv.edits, dir: iv.v.Dir(), file: file})
	}
	return out
}

// saveRenamedNow saves the video's faces as they are now, renamed. Caller
// holds s.mu.
func saveRenamedNow(iv *indexed, from, to string) error {
	file := iv.file
	file.Faces = slices.Clone(iv.file.Faces)
	file.rename(from, to)
	return atomicfile.WriteJSON(filepath.Join(iv.v.Dir(), library.FacesFile), file, 0o644)
}

// rename does to the video's faces in the index what File.rename did to
// its faces.json, and answers the faces now named to.
func (x *index) rename(iv *indexed, from, to string) (named []*entry) {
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
	iv.file.Added = library.RenamedIn(iv.file.Added, from, to)
	iv.edits++
	return named
}

func (f File) mentions(name string) bool {
	return hasName(f.Added, name) || slices.ContainsFunc(f.Faces, func(face Face) bool {
		return fold(face.Person) == fold(name) || hasName(face.Not, name)
	})
}

func (f *File) rename(from, to string) {
	for i := range f.Faces {
		f.Faces[i].rename(from, to)
	}
	f.Added = library.RenamedIn(f.Added, from, to)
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
