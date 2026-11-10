package ai

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestTranscribeDropsInventedText(t *testing.T) {
	for _, c := range []struct {
		name, answer string
		want         int
	}{
		{"music heard as Japanese thanks", `{"language":"ja","segments":[
			{"start":0,"end":5,"text":"ありがとうございました。","avg_logprob":-0.85},
			{"start":5,"end":9,"text":"バイバイ","avg_logprob":-0.9}]}`, 0},
		{"music symbols and credits", `{"language":"en","segments":[
			{"start":0,"end":3,"text":"♪ ♪","avg_logprob":-0.3},
			{"start":3,"end":5,"text":"you","avg_logprob":-0.3},
			{"start":3,"end":5,"text":"*music* [Applause]","avg_logprob":-0.3},
			{"start":5,"end":8,"text":"© BF-WATCH TV 2021","avg_logprob":-0.3},
			{"start":8,"end":12,"text":"Happy birthday to you.","avg_logprob":-0.3}]}`, 1},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte(c.answer)) }))
		audio := filepath.Join(t.TempDir(), "a.ogg")
		os.WriteFile(audio, []byte("x"), 0o644)
		got, err := Endpoint{URL: srv.URL, Model: "m"}.Transcribe(context.Background(), audio, "")
		srv.Close()
		if err != nil || len(got.Segments) != c.want {
			t.Errorf("%s: %d segments %+v (%v), want %d", c.name, len(got.Segments), got.Segments, err, c.want)
		}
	}
}
