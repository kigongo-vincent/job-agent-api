package cvparse

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ledongthuc/pdf"
	"go.laravel.com/httpclient"

	"app/models"
	"app/support/ai"
)

// OpenAI parses CVs with any OpenAI-compatible chat API: Groq, OpenRouter,
// Together, a local Ollama and others. Those APIs read text only, so a PDF's
// text is extracted first, which loses some layout.
type OpenAI struct {
	BaseURL string
	APIKey  string
	Model   string
	Price   *ai.Price
}

type chatResponse struct {
	Model   string `json:"model"`
	Choices []struct {
		FinishReason string `json:"finish_reason"`
		Message      struct {
			Content string `json:"content"`
			Refusal string `json:"refusal"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int64 `json:"prompt_tokens"`
		CompletionTokens int64 `json:"completion_tokens"`
	} `json:"usage"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

// maxAnswer leaves room for a long CV. Providers fall back to a much lower
// limit when none is sent (3,072 on Groq), and a model's reasoning counts too.
const maxAnswer = 8000

func (o *OpenAI) chat(ctx context.Context, body map[string]any) (chatResponse, ai.Usage, error) {
	if _, set := body["max_tokens"]; !set {
		body["max_tokens"] = maxAnswer
	}
	if strings.Contains(o.Model, "gpt-oss") {
		body["reasoning_effort"] = "low"
	}
	req := httpclient.AcceptJSON().JSON(body).Timeout(2 * time.Minute)
	if o.APIKey != "" {
		req = req.Token(o.APIKey)
	}
	res, err := req.Post(ctx, strings.TrimRight(o.BaseURL, "/")+"/chat/completions")
	if err != nil {
		return chatResponse{}, ai.Usage{}, err
	}
	if wait, ok := shortWait(res); ok {
		select {
		case <-ctx.Done():
			return chatResponse{}, ai.Usage{}, ctx.Err()
		case <-time.After(wait):
		}
		if res, err = req.Post(ctx, strings.TrimRight(o.BaseURL, "/")+"/chat/completions"); err != nil {
			return chatResponse{}, ai.Usage{}, err
		}
	}
	out, err := res.JSON[chatResponse]()
	if res.Failed() {
		if err == nil && out.Error != nil && out.Error.Message != "" {
			return out, ai.Usage{}, fmt.Errorf("status %d: %s", res.Status, out.Error.Message)
		}
		return out, ai.Usage{}, fmt.Errorf("status %d", res.Status)
	}
	if err != nil {
		return out, ai.Usage{}, err
	}
	usage := ai.Usage{Model: cmp.Or(out.Model, o.Model), Input: out.Usage.PromptTokens, Output: out.Usage.CompletionTokens, Price: o.Price}
	if len(out.Choices) == 0 {
		return out, usage, errors.New("the answer had no choices")
	}

	return out, usage, nil
}

// shortWait is how long a busy provider asks to be left alone, when that's soon
// enough to wait for. Free plans count tokens by the minute.
func shortWait(res *httpclient.Response) (time.Duration, bool) {
	if res.Status != http.StatusTooManyRequests {
		return 0, false
	}
	seconds, err := strconv.ParseFloat(res.Header.Get("Retry-After"), 64)
	if err != nil || seconds < 0 || seconds > 25 {
		return 0, false
	}

	return time.Duration(seconds*float64(time.Second)) + 200*time.Millisecond, true
}

func (o *OpenAI) Parse(ctx context.Context, doc Document) (models.Resume, ai.Usage, error) {
	text := doc.Text
	if doc.PDF != nil {
		var err error
		if text, err = pdfText(doc.PDF); err != nil {
			return models.Resume{}, ai.Usage{}, err
		}
	}
	shape, _ := json.Marshal(schema)
	out, usage, err := o.chat(ctx, map[string]any{
		"model": o.Model,
		"messages": []map[string]string{
			{"role": "system", "content": instructions + "\n\nAnswer with one JSON object that matches this JSON Schema, and nothing else:\n" + string(shape)},
			{"role": "user", "content": "Extract this CV.\n\n<cv>\n" + text + "\n</cv>"},
		},
		"response_format": map[string]string{"type": "json_object"},
		"temperature":     0,
	})
	if err != nil {
		return models.Resume{}, usage, fmt.Errorf("cvparse: %s: %w", o.Model, err)
	}
	choice := out.Choices[0]
	switch {
	case choice.Message.Refusal != "":
		return models.Resume{}, usage, errors.New("cvparse: the model declined to read the CV")
	case choice.FinishReason == "length":
		return models.Resume{}, usage, errors.New("cvparse: the model's answer was cut off")
	}
	var p parsed
	content := strings.TrimSpace(choice.Message.Content)
	content = strings.TrimSuffix(strings.TrimPrefix(strings.TrimPrefix(content, "```json"), "```"), "```")
	if err := json.Unmarshal([]byte(content), &p); err != nil {
		return models.Resume{}, usage, fmt.Errorf("cvparse: reading the model's answer: %w", err)
	}

	return p.resume(), usage, nil
}

// Ping makes the smallest call that proves the link, key and model work.
func (o *OpenAI) Ping(ctx context.Context) (ai.Usage, error) {
	_, usage, err := o.chat(ctx, map[string]any{
		"model":      o.Model,
		"messages":   []map[string]string{{"role": "user", "content": "Reply with the word OK."}},
		"max_tokens": 16,
	})

	return usage, err
}

func pdfText(data []byte) (string, error) {
	r, err := pdf.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", fmt.Errorf("cvparse: opening the PDF: %w", err)
	}
	if text := pdfRows(r); text != "" {
		return text, nil
	}
	plain, err := r.GetPlainText()
	if err != nil {
		return "", fmt.Errorf("cvparse: reading the PDF: %w", err)
	}
	text, err := io.ReadAll(plain)
	if err != nil {
		return "", fmt.Errorf("cvparse: reading the PDF: %w", err)
	}
	if strings.TrimSpace(string(text)) == "" {
		return "", ErrEmpty
	}

	return string(text), nil
}

// pdfRows reads the text line by line as it appears on the page, keeping names,
// numbers and table rows whole; GetPlainText breaks them wherever the PDF
// changes spacing. It returns "" when any page can't be read this way.
func pdfRows(r *pdf.Reader) string {
	var text strings.Builder
	for i := range r.NumPage() {
		page := r.Page(i + 1)
		if page.V.IsNull() {
			continue
		}
		rows, err := page.GetTextByRow()
		if err != nil {
			return ""
		}
		for _, row := range rows {
			for _, word := range row.Content {
				text.WriteString(word.S)
			}
			text.WriteByte('\n')
		}
	}

	return strings.TrimSpace(text.String())
}

// Write answers a writing task in plain text.
func (o *OpenAI) Write(ctx context.Context, system, prompt string) (string, ai.Usage, error) {
	out, usage, err := o.chat(ctx, map[string]any{
		"model":    o.Model,
		"messages": []map[string]string{{"role": "system", "content": system}, {"role": "user", "content": prompt}},
	})
	if err != nil {
		return "", usage, fmt.Errorf("%s: %w", o.Model, err)
	}
	if out.Choices[0].FinishReason == "length" {
		return "", usage, errors.New("the model's answer was cut off")
	}

	return strings.TrimSpace(out.Choices[0].Message.Content), usage, nil
}
