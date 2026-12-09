package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Part is a piece of a question: some text, or a JPEG.
type Part struct {
	Text  string
	Image []byte
}

// Ask uses POST {endpoint}/chat/completions, which OpenAI, Ollama, LM Studio,
// vLLM and LocalAI all speak.
func (e Endpoint) Ask(ctx context.Context, instructions string, question []Part) (string, error) {
	var content []map[string]any
	for _, p := range question {
		if p.Image == nil {
			content = append(content, map[string]any{"type": "text", "text": p.Text})
			continue
		}
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{
			"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(p.Image),
		}})
	}
	body, _ := json.Marshal(map[string]any{
		"model": e.Model,
		"messages": []map[string]any{
			{"role": "system", "content": instructions},
			{"role": "user", "content": content},
		},
		"temperature": 0.4,
	})
	var r struct {
		Choices []struct {
			Message struct{ Content string }
		}
	}
	if err := e.Post(ctx, "/chat/completions", "application/json", bytes.NewReader(body), &r); err != nil {
		return "", err
	}
	if len(r.Choices) == 0 {
		return "", fmt.Errorf("%s gave no answer", e.Host())
	}
	return r.Choices[0].Message.Content, nil
}

// JSONIn takes the first JSON object in the answer: models like to wrap it
// in ```json fences or a sentence.
func JSONIn(answer string, out any) error {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return fmt.Errorf("the model didn't answer in JSON: %.200q", answer)
	}
	return json.Unmarshal([]byte(answer[start:end+1]), out)
}
