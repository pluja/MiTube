// Package ai talks to optional AI services over OpenAI-compatible HTTP
// APIs: speech-to-text for subtitles, and a vision language model for
// suggested titles. Each can be local (whisper.cpp, speaches, Ollama, LM
// Studio, vLLM…) or a cloud service; MiTube itself bundles no models.
package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// Endpoint is one OpenAI-compatible service: its base URL (e.g.
// "http://whisper:8000/v1"), API key (optional for local ones) and model.
type Endpoint struct {
	URL, Key, Model string
}

func (e Endpoint) Enabled() bool { return e.URL != "" }

// Host names where requests go, so the UI can say where data is sent.
func (e Endpoint) Host() string {
	host := strings.TrimPrefix(strings.TrimPrefix(e.URL, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")
	return host
}

// url is the base URL plus path, unless the base already ends with it.
func (e Endpoint) url(path string) string {
	base := strings.TrimRight(e.URL, "/")
	if strings.HasSuffix(base, path) {
		return base
	}
	return base + path
}

// client: models can take minutes on a CPU, so be patient.
var client = &http.Client{Timeout: 30 * time.Minute}

// post sends a request and decodes a JSON answer into out.
func (e Endpoint) post(ctx context.Context, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.url(path), body)
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", contentType)
	if e.Key != "" {
		req.Header.Set("Authorization", "Bearer "+e.Key)
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Host(), err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(io.LimitReader(res.Body, 32<<20))
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s: %s", e.Host(), res.Status, bytes.TrimSpace(b[:min(len(b), 300)]))
	}
	if err := json.Unmarshal(b, out); err != nil {
		return fmt.Errorf("%s: unexpected answer: %w", e.Host(), err)
	}
	return nil
}
