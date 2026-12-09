package ai

import (
	"bytes"
	"cmp"
	"context"
	"fmt"
	"io"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type Segment struct {
	Start, End float64
	Text       string
}

type Transcript struct {
	Language   string // ISO 639-1 when known ("es"), else as the service said it
	Segments   []Segment
	Confidence float64 // Whisper's average log-probability, over all it heard; 0 if not reported
}

// Whisper invents words over music and noise, and services such as NanoGPT
// don't report its no-speech probability. Its confidence tells: on real
// family videos, speech scored −0.1 to −0.6 and invented lines −0.8 to −1.8.
// Below it, a whole video is dropped, and so is each line: where people talk
// over each other, fewer lines beat made-up ones.
const minConfidence = -0.7

// Transcribe uses POST {endpoint}/audio/transcriptions, as OpenAI,
// whisper.cpp's server (with --inference-path), speaches and LocalAI accept
// it, and drops what Whisper tends to invent over silence and music. lang
// ("es") skips Whisper's guess, which only hears the first 30 seconds.
func (e Endpoint) Transcribe(ctx context.Context, audio, lang string) (Transcript, error) {
	f, err := os.Open(audio)
	if err != nil {
		return Transcript{}, err
	}
	defer f.Close()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, _ := w.CreateFormFile("file", filepath.Base(audio))
	if _, err := io.Copy(part, f); err != nil {
		return Transcript{}, err
	}
	w.WriteField("model", e.Model)
	w.WriteField("response_format", "verbose_json")
	w.WriteField("timestamp_granularities[]", "segment")
	if lang != "" {
		w.WriteField("language", lang)
	}
	w.Close()

	var r struct {
		Language string
		Text     string
		Segments []struct {
			Start, End   float64
			Text         string
			NoSpeechProb float64 `json:"no_speech_prob"`
			AvgLogprob   float64 `json:"avg_logprob"`
		}
	}
	if err := e.Post(ctx, "/audio/transcriptions", w.FormDataContentType(), &body, &r); err != nil {
		return Transcript{}, err
	}
	if len(r.Segments) == 0 && strings.TrimSpace(r.Text) != "" {
		return Transcript{}, fmt.Errorf("%s sent text without timings: it must support response_format=verbose_json (with OpenAI, use whisper-1)", e.Host())
	}
	t := Transcript{Language: languageCode(cmp.Or(r.Language, lang))}
	var heard float64
	for _, s := range r.Segments {
		t.Confidence += s.AvgLogprob * (s.End - s.Start)
		heard += s.End - s.Start
	}
	if heard > 0 {
		t.Confidence /= heard
	}
	if t.Confidence < minConfidence {
		return t, nil
	}
	for _, s := range r.Segments {
		text := strings.TrimSpace(soundNote.ReplaceAllString(s.Text, ""))
		if text == "" || s.NoSpeechProb > 0.6 || s.AvgLogprob < minConfidence || invented(text) ||
			len(t.Segments) > 0 && t.Segments[len(t.Segments)-1].Text == text { // stuck repeating itself
			continue
		}
		t.Segments = append(t.Segments, Segment{s.Start, s.End, text})
	}
	return t, nil
}

// soundNote: "*music*", "[Music]", "(applause)", which Whisper adds in the
// style of the subtitles it learned from, but which aren't anything said.
var soundNote = regexp.MustCompile(`\*[^*]*\*|\[[^\]]*\]|\([^)]*\)`)

// Lines Whisper makes up over silence or music, learned from the subtitles
// it was trained on.
func invented(text string) bool {
	t := strings.ToLower(text)
	for _, s := range []string{"amara.org", "subtítulos realizados", "subtitulado por", "subtitles by", "thanks for watching",
		"thank you for watching", "gracias por ver", "sottotitoli", "sous-titrage", "untertitel", "legendas pela",
		"please subscribe", "suscríbete", "www.", ".com", "©", "субтитры", "ご視聴", "music by", "musique de", "música de"} {
		if strings.Contains(t, s) {
			return true
		}
	}
	return strings.Trim(t, "♪~ .") == "" || strings.Trim(t, "♪~ .") == "you"
}

// OpenAI's API answers with language names ("spanish"), not codes.
func languageCode(lang string) string {
	codes := map[string]string{"english": "en", "spanish": "es", "catalan": "ca", "italian": "it", "french": "fr",
		"german": "de", "portuguese": "pt", "dutch": "nl", "greek": "el", "japanese": "ja", "chinese": "zh"}
	if c, ok := codes[strings.ToLower(lang)]; ok {
		return c
	}
	return strings.ToLower(lang)
}
