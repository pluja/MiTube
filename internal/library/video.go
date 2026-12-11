package library

import (
	"path/filepath"

	"mitube/internal/jobs"
)

// Meta is exactly what is stored in meta.json. Keep it boring and stable:
// it must remain readable decades from now without this app.
type Meta struct {
	Title            string   `json:"title"`
	AutoTitle        bool     `json:"autoTitle,omitempty"`  // made up by MiTube, which may still improve it
	TitleModel       string   `json:"titleModel,omitempty"` // the AI model that wrote the title
	Description      string   `json:"description,omitempty"`
	DescriptionModel string   `json:"descriptionModel,omitempty"` // the AI model that wrote the description
	Date             string   `json:"date"`                       // YYYY-MM-DD, when it was filmed
	DateGuessed      bool     `json:"dateGuessed,omitempty"`      // Date is only the file's age
	Tags             []string `json:"tags,omitempty"`
	People           []string `json:"people,omitempty"`  // who is in it
	Authors          []string `json:"authors,omitempty"` // who filmed or edited it
	// Downloadable lets family members download the original (admins always can).
	Downloadable bool    `json:"downloadable,omitempty"`
	Video        string  `json:"video"` // file name inside the folder
	Duration     float64 `json:"duration,omitempty"`
	Width        int     `json:"width,omitempty"`
	Height       int     `json:"height,omitempty"`
	VideoCodec   string  `json:"videoCodec,omitempty"`
	AudioCodec   string  `json:"audioCodec,omitempty"`
	Web          string  `json:"web,omitempty"`       // browser-friendly copy, if one was made
	Lite         string  `json:"lite,omitempty"`      // smaller copy for slow connections, if one was made
	Subtitles    string  `json:"subtitles,omitempty"` // WebVTT file, e.g. "video.es.vtt"
	// Someone fixed lines of the subtitles by hand: redoing many videos' subtitles leaves these be.
	SubtitlesEdited bool   `json:"subtitlesEdited,omitempty"`
	Added           string `json:"added,omitempty"` // RFC 3339, when it entered the library
	// Recorded by the camera, if it did.
	Camera   string `json:"camera,omitempty"`   // "Apple iPhone 15 Pro"
	Place    string `json:"place,omitempty"`    // town filmed in: "Chaniá, Greece"
	Location string `json:"location,omitempty"` // GPS position, ISO 6709
	Probed   int    `json:"probed,omitempty"`   // MiTube's file-reading version (re-read when it learns more)
	// Checksum of the original, to tell when the file changes.
	Checksum Checksum `json:"checksum,omitzero"`
	// Source videos only: the source's name, and the admin's decision:
	// "" (none yet), published, hidden or imported.
	Source   string `json:"source,omitempty"`
	Decision string `json:"decision,omitempty"`
}

type Video struct {
	ID   string `json:"id"`   // folder name, unique across the library
	Path string `json:"path"` // folder path relative to the library root
	Meta
	Size  int64  `json:"size"`
	Thumb string `json:"thumb,omitempty"` // URL, empty if no thumbnail yet
	// Storyboard: URL of the frames the seek bar shows, empty until made.
	Storyboard string `json:"storyboard,omitempty"`
	// Transcode is nil unless a web copy is queued, in progress or failed.
	Transcode *jobs.Status `json:"transcode,omitempty"`
	Captions  bool         `json:"captions,omitempty"` // the subtitles have words in them
	SeenAt    *float64     `json:"seenAt,omitempty"`   // in search results: the second a video found by its pictures shows it
	SaidAt    *float64     `json:"saidAt,omitempty"`   // in search results: the second a video found by what's said in it says it
	search    searchText
	dir       string // the video's folder; for source videos, its folder in data/sources
	file      string // source videos: the video file, outside the library
	// When each line of search[inSpeech] starts, in seconds.
	spokenAt []float64
}

func (v *Video) Dir() string { return v.dir }

func (v *Video) VideoFile() string {
	if v.file != "" {
		return v.file
	}
	return filepath.Join(v.dir, v.Video)
}
func (v *Video) ThumbFile() string { return filepath.Join(v.dir, ThumbFile) }

func (v *Video) StoryboardFile() string { return filepath.Join(v.dir, StoryboardFile) }

func (v *Video) LiteFile() string { return filepath.Join(v.dir, v.Lite) }

func (v *Video) PlayFile() string {
	if v.Web != "" {
		return filepath.Join(v.dir, v.Web)
	}
	return v.VideoFile()
}

func (m Meta) filmed() string {
	if m.DateGuessed {
		return ""
	}
	return m.Date
}
