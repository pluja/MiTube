package tasks

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"mitube/internal/calendar"
	"mitube/internal/faces"
	"mitube/internal/library"
	"mitube/internal/picsearch"
	"mitube/internal/subtitles"
	"mitube/internal/suggest"
	"mitube/internal/usererr"
)

// Kind is a task in the catalog, as the Tasks page shows it.
type Kind struct {
	ID          string   `json:"id"`
	Group       string   `json:"group"` // Library | Faces | Subtitles | Titles | Search
	Title       string   `json:"title"`
	Description string   `json:"description"`
	Available   bool     `json:"available"`
	Unavailable string   `json:"unavailable,omitempty"` // why not
	Skipping    string   `json:"skipping,omitempty"`    // which videos it skips: "whose subtitles were fixed by hand"
	Scopes      []string `json:"scopes"`                // all | year | person | source; none: it isn't about videos
	OnlyMissing string   `json:"onlyMissing"`           // choice | always | never
	// The choice in words, where "only missing" would say it wrong.
	OnlyMissingTitle string   `json:"onlyMissingTitle,omitempty"`
	Options          []Option `json:"options"`
	SendsTo          string   `json:"sendsTo,omitempty"` // the host the videos' pictures or sound go to
}

type Option struct {
	ID      string   `json:"id"`
	Title   string   `json:"title"`
	Choices []Choice `json:"choices"` // the first is the default
}

type Choice struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

const (
	missingChoice = "choice"
	missingAlways = "always"
	missingNever  = "never"
)

var everyScope = []string{"all", "year", "person", "source"}

type kind struct {
	Kind
	queue    string       // where its items go
	direct   func() error // done at once instead, with no videos
	byLength bool         // its work takes longer the longer the video
	byAudio  bool         // the service it uses charges by the length of the sound
	// needs picks the videos it's for.
	needs func(onlyMissing bool) func(library.Video) bool
	// skips: of the others the options pick, those it can't do yet or leaves
	// be, which its estimate counts.
	skips   func(library.Video) bool
	add     func(id, run string, o Options) error
	options func(Options) (Options, error) // checks them; nil: it takes none
	note    func(result any) string        // what the admin should know of an item done, from what its work gave
	// narrow picks among the videos needs picks, by the run's options;
	// nil: the options don't change which.
	narrow func(Options) func(library.Video) bool
}

func (k *kind) narrowBy(o Options) func(library.Video) bool {
	if k.narrow == nil {
		return func(library.Video) bool { return true }
	}
	return k.narrow(o)
}

// noteOn is what the admin should know of an item done; empty for nothing.
func (k *kind) noteOn(result any) string {
	if k.note == nil {
		return ""
	}
	return k.note(result)
}

// catalog: services are set.
func (m *Manager) catalog() []*kind {
	lib, subs, titles, recognition := m.svc.Library, m.svc.Subtitles, m.svc.Suggest, m.svc.Faces
	noCopies := unless(lib.MakesCopies(), "Making copies is turned off (MITUBE_TRANSCODE=off).")
	noSubtitles := unless(subs.Enabled(), "No transcription service is set up.")
	noTitles := unless(titles.Enabled(), "No AI model is set up.")
	noFaces := unless(recognition.Enabled(), "No face recognition service is set up.")
	return []*kind{
		{Kind: Kind{ID: "library.rescan", Group: "Library", Title: "Look for new files",
			Description: "Read the library and sources folders again now, for videos added, moved or removed outside MiTube.",
			Available:   true, OnlyMissing: missingNever},
			direct: m.svc.Rescan},
		{Kind: noCopies(Kind{ID: "library.web", Group: "Library", Title: "Make web copies",
			Description: "Copies that play in every browser, for videos whose original doesn't (iPhone HEVC, .mov, .mkv).",
			Scopes:      everyScope, OnlyMissing: missingChoice}),
			queue: library.WebCopyQueue, byLength: true, add: m.addTo(library.WebCopyQueue),
			needs: missing(library.Video.NeedsWebCopy, func(v library.Video) bool { return v.Web != "" })},
		{Kind: noCopies(Kind{ID: "library.small", Group: "Library", Title: "Make small copies",
			Description: "720p copies of bigger videos, for slow connections.",
			Scopes:      everyScope, OnlyMissing: missingChoice}),
			queue: library.SmallCopyQueue, byLength: true, add: m.addTo(library.SmallCopyQueue),
			needs: missing(library.Video.WorthSmallCopy, func(v library.Video) bool { return v.Lite != "" })},
		{Kind: Kind{ID: "library.storyboards", Group: "Library", Title: "Make seek previews",
			Description: "The frames the seek bar shows while you look for a moment.",
			Available:   true, Scopes: everyScope, OnlyMissing: missingChoice},
			queue: library.StoryboardQueue, byLength: true, add: m.addTo(library.StoryboardQueue),
			needs: missing(func(v library.Video) bool { return v.Duration > 0 }, func(v library.Video) bool { return v.Storyboard != "" })},
		{Kind: Kind{ID: "library.thumbnails", Group: "Library", Title: "Make missing thumbnails",
			Description: "A picture for videos that have none. Thumbnails already there, chosen or not, are never replaced.",
			Available:   true, Scopes: everyScope, OnlyMissing: missingAlways},
			queue: library.ProbeQueue, add: m.addTo(library.ProbeQueue),
			needs: always(func(v library.Video) bool { return v.Thumb == "" })},
		{Kind: Kind{ID: "library.fingerprint", Group: "Library", Title: "Fingerprint originals",
			Description: "Read each original file and note its fingerprint (a SHA-256 checksum), so a check can tell later if the file changed or was damaged. New videos get one on their own.",
			Available:   true, Scopes: everyScope, OnlyMissing: missingAlways},
			queue: library.ChecksumQueue, byLength: true, add: m.addTo(library.ChecksumQueue),
			needs: always(notFingerprinted)},
		{Kind: Kind{ID: "library.check", Group: "Library", Title: "Check files for damage",
			Description: "Read each original file again and compare it with its fingerprint. Files that changed or are missing are listed; nothing is changed. Videos without a fingerprint are skipped.",
			Available:   true, Scopes: everyScope, OnlyMissing: missingNever},
			queue: library.ChecksumQueue, byLength: true, add: m.addTo(library.ChecksumQueue),
			needs: always(library.Video.Fingerprinted), skips: notFingerprinted},
		{Kind: noFaces(Kind{ID: "faces.scan", Group: "Faces", Title: "Find faces",
			Description: "Look for faces in the videos not looked at yet, and again in those it failed on.",
			Scopes:      everyScope, OnlyMissing: missingAlways, SendsTo: recognition.Host()}),
			queue: faces.QueueName, byLength: true, add: m.addTo(faces.QueueName),
			needs: among(recognition.Unscanned)},
		{Kind: noFaces(Kind{ID: "faces.rescan", Group: "Faces", Title: "Scan faces again",
			Description: "Look for faces again in videos already scanned, to see who is on screen when. Names carry over to the same faces; a named face that isn't found again is kept as it was, and listed here.",
			Scopes:      everyScope, OnlyMissing: missingChoice, OnlyMissingTitle: "Only older scans, without on-screen times",
			SendsTo: recognition.Host()}),
			queue: faces.QueueName, byLength: true, add: m.addTo(faces.QueueName),
			needs: listed(recognition.Scanned, recognition.ScannedWithoutSpans), note: keptFacesNote},
		{Kind: noSubtitles(Kind{ID: "subtitles.make", Group: "Subtitles", Title: "Make subtitles",
			Description: "Write down what's said in videos with sound that have no subtitles yet.",
			Scopes:      everyScope, OnlyMissing: missingAlways, Options: []Option{languageOption(subs)}, SendsTo: subs.Host()}),
			queue: subtitles.QueueName, byLength: true, byAudio: true,
			add:   func(id, run string, o Options) error { return subs.RequestForRun(id, o.Language, run) },
			needs: among(subs.Missing), options: languageOf(subs)},
		{Kind: noSubtitles(Kind{ID: "subtitles.redo", Group: "Subtitles", Title: "Redo subtitles",
			Description: "Make again the subtitles of videos that have them, cleaned as MiTube cleans them now. The old ones stay until the new ones are made. Subtitles someone fixed by hand stay as they are: redo those on the video's edit page.",
			Scopes:      everyScope, OnlyMissing: missingNever, Options: []Option{whichSubtitlesOption(), languageOption(subs)}, SendsTo: subs.Host(),
			Skipping: "whose subtitles were fixed by hand"}),
			queue: subtitles.QueueName, byLength: true, byAudio: true,
			add:   func(id, run string, o Options) error { return subs.RequestForRun(id, o.Language, run) },
			needs: always(redoable), skips: fixedByHand, narrow: whichSubtitles, options: redoOptions(subs), note: redoneSubtitlesNote},
		{Kind: noTitles(Kind{ID: "titles.untitled", Group: "Titles", Title: "Suggest titles and descriptions",
			Description: "Have the AI write a title for videos whose title MiTube made up from a file name or date, and a description for those with none. What someone wrote stays as it is, and so does a suggestion waiting in the Inbox.",
			Scopes:      everyScope, OnlyMissing: missingAlways, Options: []Option{titleModeOption()}, SendsTo: titles.Host()}),
			queue: suggest.ApplyQueue, add: m.addTitles, options: titleMode,
			needs: among(titles.Unwritten), skips: titles.Reviewing},
		{Kind: noTitles(Kind{ID: "titles.redo", Group: "Titles", Title: "Redo AI titles and descriptions",
			Description: "Have the AI write again the titles and descriptions it wrote that nobody has changed since.",
			Scopes:      everyScope, OnlyMissing: missingNever, Options: []Option{titleModeOption()}, SendsTo: titles.Host()}),
			queue: suggest.ApplyQueue, add: m.addTitles, options: titleMode,
			needs: among(titles.AIWritten)},
		{Kind: unless(m.svc.Pictures.Enabled(), m.svc.Pictures.Unavailable())(Kind{
			ID: "search.pictures", Group: "Search", Title: "Index pictures",
			Description: "Look at frames of each video, so that searching for what's in them finds it: the sea, a red bus, snow, in any language. New videos are indexed by themselves.",
			Scopes:      everyScope, OnlyMissing: missingChoice, SendsTo: m.svc.Pictures.Host()}),
			queue: picsearch.QueueName, byLength: true, add: m.addTo(picsearch.QueueName),
			needs: missing(picsearch.Indexable, m.svc.Pictures.Indexed)},
	}
}

func unless(ok bool, why string) func(Kind) Kind {
	return func(k Kind) Kind {
		k.Available = ok
		if !ok {
			k.Unavailable, k.SendsTo = why, ""
		}
		return k
	}
}

func (m *Manager) addTo(queue string) func(id, run string, _ Options) error {
	q := m.jobs.Queue(queue)
	if q == nil {
		panic(fmt.Sprintf("tasks: the library has no queue named %q", queue))
	}
	return func(id, run string, _ Options) error {
		q.AddForRun(id, run)
		return nil
	}
}

// missing: for videos it applies to; with onlyMissing, only those without
// what it makes.
func missing(applies, has func(library.Video) bool) func(bool) func(library.Video) bool {
	return func(onlyMissing bool) func(library.Video) bool {
		return func(v library.Video) bool { return applies(v) && (!onlyMissing || !has(v)) }
	}
}

func always(needs func(library.Video) bool) func(bool) func(library.Video) bool {
	return func(bool) func(library.Video) bool { return needs }
}

func notFingerprinted(v library.Video) bool { return !v.Fingerprinted() }

// among: for the videos a service lists, as it lists them when asked.
func among(list func() []string) func(bool) func(library.Video) bool {
	return func(bool) func(library.Video) bool {
		ids := map[string]bool{}
		for _, id := range list() {
			ids[id] = true
		}
		return func(v library.Video) bool { return ids[v.ID] }
	}
}

// listed: for the videos all lists or, with onlyMissing, those outdated
// lists.
func listed(all, outdated func() []string) func(bool) func(library.Video) bool {
	return func(onlyMissing bool) func(library.Video) bool {
		if onlyMissing {
			return among(outdated)(onlyMissing)
		}
		return among(all)(onlyMissing)
	}
}

func languageOption(subs *subtitles.Service) Option {
	o := Option{ID: "language", Title: "Language", Choices: []Choice{{"", "Find out which"}}}
	for _, lang := range subs.Languages() {
		o.Choices = append(o.Choices, Choice{lang, languageName(lang)})
	}
	return o
}

func languageOf(subs *subtitles.Service) func(Options) (Options, error) {
	return func(o Options) (Options, error) {
		if o.Language != "" && !slices.Contains(subs.Languages(), o.Language) {
			return Options{}, usererr.Error("Pick one of the languages offered.")
		}
		return Options{Language: o.Language}, nil
	}
}

func languageName(code string) string { return cmp.Or(calendar.LanguageNames[code], code) }

func (m *Manager) kind(id string) *kind {
	for _, k := range m.kinds {
		if k.ID == id {
			return k
		}
	}
	return nil
}

func (m *Manager) Catalog() []Kind {
	out := make([]Kind, len(m.kinds))
	for i, k := range m.kinds {
		out[i] = k.Kind
		out[i].Scopes, out[i].Options = nonNil(k.Scopes), nonNil(k.Options)
	}
	return out
}

func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// Scope says which videos a run is for.
type Scope struct {
	Type  string `json:"type"`            // all | year | person | source
	Value string `json:"value,omitempty"` // "1996", a person's name, a source's name
}

func (s Scope) query() library.Query {
	switch s.Type {
	case "year":
		return library.Query{Year: s.Value}
	case "person":
		return library.Query{Person: s.Value}
	case "source":
		return library.Query{Source: s.Value}
	}
	return library.Query{}
}

func (s Scope) label() string {
	if s.Type == "all" {
		return "All videos"
	}
	return s.Value
}

func (k *kind) scope(s Scope) (Scope, error) {
	if !slices.Contains(k.Scopes, s.Type) {
		return Scope{}, usererr.Error("Pick which videos to run it on.")
	}
	s.Value = strings.TrimSpace(s.Value)
	switch {
	case s.Type == "all":
		s.Value = ""
	case s.Type == "year" && (len(s.Value) != 4 || strings.Trim(s.Value, "0123456789") != ""):
		return Scope{}, usererr.Error("Pick a year, like 1996.")
	case s.Value == "":
		return Scope{}, usererr.Error(fmt.Sprintf("Pick a %s.", s.Type))
	}
	return s, nil
}

// Options tune a run; the catalog says which a kind takes.
type Options struct {
	Language string `json:"language,omitempty"` // subtitles: the videos' language; empty lets the service tell
	Which    string `json:"which,omitempty"`    // subtitles to redo: older | all
	Mode     string `json:"mode,omitempty"`     // AI titles: review | apply
}

// Request asks for a run, or for an estimate of one.
type Request struct {
	Kind        string  `json:"kind"`
	Scope       Scope   `json:"scope"`
	OnlyMissing *bool   `json:"onlyMissing"` // for kinds where it's a choice; unset means only missing
	Options     Options `json:"options"`
}

// selection is what a request comes to.
type selection struct {
	kind        *kind
	scope       Scope
	onlyMissing bool
	options     Options
	ids         []string
	length      float64 // of the videos together, in seconds
	skipped     int
}

func (m *Manager) choose(req Request) (selection, error) {
	k := m.kind(req.Kind)
	switch {
	case k == nil:
		return selection{}, usererr.Error("Pick a task.")
	case !k.Available:
		return selection{}, usererr.Error(k.Unavailable)
	case k.direct != nil:
		return selection{kind: k}, nil
	}
	sel := selection{kind: k}
	var err error
	if sel.scope, err = k.scope(req.Scope); err != nil {
		return selection{}, err
	}
	if k.options != nil {
		if sel.options, err = k.options(req.Options); err != nil {
			return selection{}, err
		}
	}
	switch k.OnlyMissing {
	case missingChoice:
		sel.onlyMissing = req.OnlyMissing == nil || *req.OnlyMissing
	case missingAlways:
		sel.onlyMissing = true
	}
	needs, narrowed := k.needs(sel.onlyMissing), k.narrowBy(sel.options)
	all, _ := m.svc.Library.List(sel.scope.query())
	for _, v := range all {
		switch {
		case needs(v) && narrowed(v):
			sel.ids = append(sel.ids, v.ID)
			sel.length += v.Duration
		case k.skips != nil && k.skips(v) && narrowed(v):
			sel.skipped++
		}
	}
	return sel, nil
}

func (sel selection) title() string {
	parts := []string{sel.kind.Title}
	if sel.kind.direct == nil {
		parts = append(parts, sel.scope.label())
	}
	switch k := sel.kind; {
	case k.OnlyMissing != missingChoice:
	case k.OnlyMissingTitle == "" && !sel.onlyMissing:
		parts = append(parts, "remaking existing ones")
	case k.OnlyMissingTitle != "" && sel.onlyMissing:
		parts = append(parts, k.OnlyMissingTitle)
	}
	if sel.options.Which == olderSubtitles {
		parts = append(parts, "made before "+cleanerDay())
	}
	if how := titleModeWords[suggest.Mode(sel.options.Mode)]; how != "" {
		parts = append(parts, how)
	}
	if sel.options.Language != "" {
		parts = append(parts, languageName(sel.options.Language))
	}
	return strings.Join(parts, " · ")
}

// Estimate is what a run would do.
type Estimate struct {
	Videos       int    `json:"videos"`
	Seconds      int    `json:"seconds"`                // guessed from past work; 0 until some was timed
	AudioSeconds int    `json:"audioSeconds,omitempty"` // for services that charge by it
	SendsTo      string `json:"sendsTo,omitempty"`
	Skipped      int    `json:"skipped,omitempty"` // videos it can't do yet or leaves be, as its description says why
}

func (m *Manager) Estimate(req Request) (Estimate, error) {
	sel, err := m.choose(req)
	if err != nil || sel.kind.direct != nil {
		return Estimate{}, err
	}
	e := Estimate{Videos: len(sel.ids), SendsTo: sel.kind.SendsTo, Skipped: sel.skipped}
	if sel.kind.byAudio {
		e.AudioSeconds = int(sel.length)
	}
	m.mu.Lock()
	var rate Rate
	if r := m.state.Measured[sel.kind.queue]; r != nil {
		rate = *r
	}
	m.mu.Unlock()
	if sel.kind.byLength {
		e.Seconds = rate.perLength(sel.length)
	} else {
		e.Seconds = rate.perVideo(len(sel.ids))
	}
	return e, nil
}
