package jobsearch

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"go.laravel.com/httpclient"

	"app/support/ai"
)

// Chat finds jobs with an OpenAI-compatible API that can search the web: Groq,
// with its browser search tool, or OpenRouter, with its web plugin.
type Chat struct {
	BaseURL string
	APIKey  string
	Model   string
	Price   *ai.Price
}

// ErrCutOff means the answer was longer than it was allowed to be.
var ErrCutOff = errors.New("jobsearch: the model's answer was cut off")

// ErrBusy means the provider's own limit was reached.
var ErrBusy = errors.New("jobsearch: the AI provider's limit was reached")

const (
	groq       = "api.groq.com"
	openRouter = "openrouter.ai"
)

// browsing is the Groq model that searches when the one chosen can't. Only the
// gpt-oss models have browser search.
const browsing = "openai/gpt-oss-120b"

// CanSearch reports whether the API at a link can search the web.
func CanSearch(baseURL string) bool {
	host := hostOf(baseURL)

	return host == groq || host == openRouter
}

func hostOf(link string) string {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil {
		return ""
	}

	return strings.ToLower(u.Hostname())
}

// citation is the marker browser search leaves beside what it quotes.
var citation = regexp.MustCompile(`【[^】]*】`)

func (c *Chat) Find(ctx context.Context, brief Brief) ([]Found, ai.Usage, error) {
	text, usage, err := c.search(ctx, instructions+"\n- Keep it to the 8 best postings, and give each url in full.", brief.prompt(), 4000)
	if err != nil {
		return nil, usage, err
	}
	found, err := Parse(text)

	return found, usage, err
}

// About reads up on an employer.
func (c *Chat) About(ctx context.Context, company, role string) (string, ai.Usage, error) {
	return c.search(ctx, aboutInstructions, aboutPrompt(company, role), 1500)
}

// LookUp answers what an applicant asks about.
func (c *Chat) LookUp(ctx context.Context, request string) (string, ai.Usage, error) {
	// The model's thinking counts too, so a tight limit can leave no answer.
	text, usage, err := c.search(ctx, lookUpInstructions, request, 2500)
	if !errors.Is(err, ErrCutOff) {
		return text, usage, err
	}
	text, more, err := c.search(ctx, lookUpInstructions, request, 5000)
	more.Input += usage.Input
	more.Output += usage.Output
	more.WebSearches += usage.WebSearches
	more.Model, more.Price = usage.Model, usage.Price

	return text, more, err
}

// search answers prompt from the web, in plain text.
func (c *Chat) search(ctx context.Context, system, prompt string, longest int) (string, ai.Usage, error) {
	// The answer's length counts against small plans' limits before it's written.
	body := map[string]any{
		"model":      c.Model,
		"max_tokens": longest,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt},
		},
	}
	switch hostOf(c.BaseURL) {
	case groq:
		if !strings.Contains(c.Model, "gpt-oss") {
			body["model"] = browsing
		}
		body["tools"] = []map[string]string{{"type": "browser_search"}}
		body["tool_choice"] = "required"
		body["reasoning_effort"] = "low"
	case openRouter:
		body["plugins"] = []map[string]any{{"id": "web", "max_results": 8}}
	default:
		return "", ai.Usage{}, ErrUnsupported
	}

	res, err := httpclient.AcceptJSON().JSON(body).Timeout(3*time.Minute).Token(c.APIKey).
		Post(ctx, strings.TrimRight(c.BaseURL, "/")+"/chat/completions")
	if err != nil {
		return "", ai.Usage{}, fmt.Errorf("jobsearch: %w", err)
	}
	out, err := res.JSON[struct {
		Choices []struct {
			FinishReason string `json:"finish_reason"`
			Message      struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			PromptTokens     int64 `json:"prompt_tokens"`
			CompletionTokens int64 `json:"completion_tokens"`
		} `json:"usage"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}]()
	if res.Failed() {
		reason := ""
		if err == nil && out.Error != nil {
			reason = out.Error.Message
		}
		if res.Status == http.StatusTooManyRequests || res.Status == http.StatusRequestEntityTooLarge {
			return "", ai.Usage{}, fmt.Errorf("%w: %s", ErrBusy, reason)
		}
		return "", ai.Usage{}, fmt.Errorf("jobsearch: status %d: %s", res.Status, reason)
	}
	if err != nil {
		return "", ai.Usage{}, fmt.Errorf("jobsearch: reading the answer: %w", err)
	}

	// Neither API says how many searches it ran, so count the one asked for.
	usage := ai.Usage{Model: fmt.Sprint(body["model"]), Input: out.Usage.PromptTokens, Output: out.Usage.CompletionTokens, WebSearches: 1, Price: c.Price}
	if len(out.Choices) == 0 {
		return "", usage, errors.New("jobsearch: the answer had no choices")
	}
	if out.Choices[0].FinishReason == "length" {
		return "", usage, ErrCutOff
	}

	return strings.TrimSpace(citation.ReplaceAllString(out.Choices[0].Message.Content, "")), usage, nil
}
