package ai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
)

// Ask sends instructions, a question and pictures (JPEGs) to a vision
// language model through POST {endpoint}/chat/completions, the API that
// OpenAI, Ollama, LM Studio, vLLM and LocalAI all speak, and returns its
// answer.
func (e Endpoint) Ask(ctx context.Context, instructions, question string, images [][]byte) (string, error) {
	content := []map[string]any{{"type": "text", "text": question}}
	for _, img := range images {
		content = append(content, map[string]any{"type": "image_url", "image_url": map[string]string{
			"url": "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(img),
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
	if err := e.post(ctx, "/chat/completions", "application/json", bytes.NewReader(body), &r); err != nil {
		return "", err
	}
	if len(r.Choices) == 0 {
		return "", fmt.Errorf("%s gave no answer", e.Host())
	}
	return r.Choices[0].Message.Content, nil
}

// JSONIn decodes the first JSON object in a model's answer into out:
// models like to wrap it in ```json fences or a sentence.
func JSONIn(answer string, out any) error {
	start, end := strings.Index(answer, "{"), strings.LastIndex(answer, "}")
	if start < 0 || end < start {
		return fmt.Errorf("the model didn't answer in JSON: %.200q", answer)
	}
	return json.Unmarshal([]byte(answer[start:end+1]), out)
}
