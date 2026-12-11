package library

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"time"

	"mitube/internal/atomicfile"
	"mitube/internal/randid"
	"mitube/internal/usererr"
)

// Author is who changes a video's details.
type Author struct {
	Kind string `json:"kind"` // person | ai | mitube
	// The person who made the change or, for an AI's, who accepted it.
	Account string   `json:"account,omitempty"` // their account ID
	Name    string   `json:"name,omitempty"`    // their name at the time
	Model   string   `json:"model,omitempty"`   // the AI model
	Runs    []string `json:"runs,omitempty"`    // the task runs the change was made for
}

func ByPerson(account, name string) Author {
	return Author{Kind: "person", Account: account, Name: name}
}

func ByAI(model string, runs []string) Author { return Author{Kind: "ai", Model: model, Runs: runs} }

// AcceptedBy is the AI's change as a person accepted it, on review.
func (a Author) AcceptedBy(person Author) Author {
	a.Account, a.Name = person.Account, person.Name
	return a
}

// everyField says a made the changes to every field.
func (a Author) everyField(string) Author { return a }

// ByMiTube is for what MiTube changes by itself in a video it had read
// before: a date the camera recorded, a made-up title made up again, the
// people whose faces were named.
func ByMiTube() Author { return Author{Kind: "mitube"} }

// Change is one detail of a video changed. Old and New are that field as
// meta.json writes it, with the keys that say where it came from: a
// title's autoTitle and titleModel, a description's descriptionModel, a
// date's dateGuessed. Old is nil for the details a video was added with.
type Change struct {
	ID    string    `json:"id"`
	At    time.Time `json:"at"`
	By    Author    `json:"by"`
	Field string    `json:"field"`
	Old   Value     `json:"old,omitempty"`
	New   Value     `json:"new"`
	Lines int       `json:"lines,omitempty"` // of the subtitles, the lines fixed by hand
}

// Value is a field's keys in meta.json, and what they hold.
type Value map[string]json.RawMessage

func (v Value) equal(w Value) bool { return maps.EqualFunc(v, w, sameJSON) }

func sameJSON(a, b json.RawMessage) bool {
	var x, y any
	return json.Unmarshal(a, &x) == nil && json.Unmarshal(b, &y) == nil && reflect.DeepEqual(x, y)
}

// field is a detail history.json follows: its keys in meta.json, its own
// first, and how that one is written when empty, as meta.json leaves it out.
type field struct {
	keys  []string
	empty json.RawMessage
	what  string // in messages
}

var fields = []field{
	{[]string{"title", "autoTitle", "titleModel"}, json.RawMessage(`""`), "The title"},
	{[]string{"description", "descriptionModel"}, json.RawMessage(`""`), "The description"},
	{[]string{"date", "dateGuessed"}, json.RawMessage(`""`), "The date"},
	{[]string{"tags"}, json.RawMessage(`[]`), "The tags"},
	{[]string{"people"}, json.RawMessage(`[]`), "The people in it"},
	{[]string{"authors"}, json.RawMessage(`[]`), "The people who filmed it"},
	{[]string{"downloadable"}, json.RawMessage(`false`), "The download setting"},
}

// subtitlesField is the subtitles' file, which history.json lists when
// someone fixes lines of them. It isn't among fields, as it can't be put
// back: the old file is gone.
var subtitlesField = field{[]string{"subtitles", "subtitlesEdited"}, json.RawMessage(`""`), "The subtitles"}

func (f field) name() string { return f.keys[0] }

func fieldNamed(name string) (field, bool) {
	i := slices.IndexFunc(fields, func(f field) bool { return f.name() == name })
	if i < 0 {
		return field{}, false
	}
	return fields[i], true
}

func (f field) value(keys map[string]json.RawMessage) Value {
	v := Value{f.name(): f.empty}
	for _, k := range f.keys {
		if raw, ok := keys[k]; ok {
			v[k] = raw
		}
	}
	return v
}

// metaKeys is m as meta.json writes it, by key.
func metaKeys(m Meta) (map[string]json.RawMessage, error) {
	b, err := json.Marshal(m)
	if err != nil {
		return nil, err
	}
	var keys map[string]json.RawMessage
	return keys, json.Unmarshal(b, &keys)
}

// changesBetween are the details that differ between before and after,
// each made by who by says changed that field.
func changesBetween(before, after Meta, by func(field string) Author) ([]Change, error) {
	then, err := metaKeys(before)
	if err != nil {
		return nil, err
	}
	now, err := metaKeys(after)
	if err != nil {
		return nil, err
	}
	at := time.Now().UTC().Truncate(time.Second)
	var out []Change
	for _, f := range fields {
		if old, changed := f.value(then), f.value(now); !old.equal(changed) {
			out = append(out, Change{ID: randid.New("h_"), At: at, By: by(f.name()), Field: f.name(), Old: old, New: changed})
		}
	}
	return out, nil
}

// subtitlesFixed records someone fixing lines of the subtitles.
func subtitlesFixed(by Author, lines int) recorder {
	return func(was, now Meta) ([]Change, error) {
		before, err := metaKeys(was)
		if err != nil {
			return nil, err
		}
		after, err := metaKeys(now)
		if err != nil {
			return nil, err
		}
		return []Change{{ID: randid.New("h_"), At: time.Now().UTC().Truncate(time.Second), By: by, Field: subtitlesField.name(),
			Old: subtitlesField.value(before), New: subtitlesField.value(after), Lines: lines}}, nil
	}
}

// historyLength keeps a video's history small: the oldest changes go past it.
const historyLength = 200

// historyFile is history.json: a video's changes, oldest first.
type historyFile struct {
	Changes []Change `json:"changes"`
}

func readHistory(dir string) ([]Change, error) {
	b, err := os.ReadFile(filepath.Join(dir, HistoryFile))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return parseHistory(b)
}

func parseHistory(b []byte) ([]Change, error) {
	var h historyFile
	if err := json.Unmarshal(b, &h); err != nil {
		return nil, usererr.Error(fmt.Sprintf("This video's %s can't be read (%v). Mend it or move it away, then try again.", HistoryFile, err))
	}
	return h.Changes, nil
}

// historyWith is dir's history.json with cs added.
func historyWith(dir string, cs []Change) (atomicfile.File, error) {
	all, err := readHistory(dir)
	if err != nil {
		return atomicfile.File{}, err
	}
	all = append(all, cs...)
	b, err := atomicfile.JSON(historyFile{all[max(0, len(all)-historyLength):]})
	return atomicfile.File{Path: filepath.Join(dir, HistoryFile), Data: b, Perm: 0o644}, err
}

// recordAdded starts a new video's history with the details someone gave
// it, as far as they were kept: the camera's date may have made theirs
// exact.
func recordAdded(dir string, given Details, m Meta, by Author) error {
	var typed Meta
	given.apply(&typed)
	cs, err := changesBetween(Meta{}, typed, by.everyField)
	if err != nil {
		return err
	}
	kept, err := metaKeys(m)
	if err != nil {
		return err
	}
	cs = slices.DeleteFunc(cs, func(c Change) bool { f, _ := fieldNamed(c.Field); return !f.value(kept).equal(c.New) })
	if len(cs) == 0 {
		return nil
	}
	for i := range cs {
		cs[i].Old = nil
	}
	return atomicfile.WriteJSON(filepath.Join(dir, HistoryFile), historyFile{cs}, 0o644)
}

// Entry is a change as a video's history shows it.
type Entry struct {
	Change
	Restorable bool `json:"restorable"` // its field is still as it left it
}

// History is the video's changes, newest first.
func (l *Library) History(id string) ([]Entry, error) {
	v, ok := l.Find(id)
	if !ok {
		return nil, ErrNotFound
	}
	all, err := readHistory(v.dir)
	if err != nil {
		return nil, err
	}
	keys, err := metaKeys(v.Meta)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(all))
	for _, c := range slices.Backward(all) {
		f, known := fieldNamed(c.Field)
		out = append(out, Entry{Change: c, Restorable: known && c.Old != nil && f.value(keys).equal(c.New)})
	}
	return out, nil
}
