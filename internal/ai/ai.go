// Package ai talks to optional AI services over OpenAI-compatible HTTP
// APIs, local (whisper.cpp, speaches, Ollama, LM Studio, vLLM…) or in the
// cloud; MiTube itself bundles no models.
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

// URL is the base, e.g. "http://whisper:8000/v1"; Key is optional for local
// services.
type Endpoint struct {
	URL, Key, Model string
}

func (e Endpoint) Enabled() bool { return e.URL != "" }

// Host is where data goes, without a path or a password someone put in the URL.
func (e Endpoint) Host() string {
	host := strings.TrimPrefix(strings.TrimPrefix(e.URL, "https://"), "http://")
	host, _, _ = strings.Cut(host, "/")
	if _, after, found := strings.Cut(host, "@"); found {
		host = after
	}
	return host
}

func (e Endpoint) url(path string) string {
	base := strings.TrimRight(e.URL, "/")
	if strings.HasSuffix(base, path) {
		return base
	}
	return base + path
}

// Models can take minutes on a CPU.
var client = &http.Client{Timeout: 30 * time.Minute}

// Post sends body and decodes the JSON answer into out.
func (e Endpoint) Post(ctx context.Context, path, contentType string, body io.Reader, out any) error {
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

// Check asks whether the service is up: a GET of path answered 200.
func (e Endpoint) Check(ctx context.Context, path string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, e.url(path), nil)
	if err != nil {
		return err
	}
	res, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: %w", e.Host(), err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("%s answered %s", e.Host(), res.Status)
	}
	return nil
}
