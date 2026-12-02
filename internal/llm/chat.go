package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"
)

const (
	// OpenRouter API endpoint
	openRouterAPIURL  = "https://openrouter.ai/api/v1/chat/completions"
	openRouterTimeout = 60 * time.Second
	defaultTimeout    = 30 * time.Second

	// Reasoning models spend completion tokens thinking before they answer,
	// so the budget must cover both the reasoning and the commit message.
	maxCompletionTokens = 2048
	maxResponseBytes    = 4 << 20
	maxRetries          = 2
)

// retryBackoff is the base delay between retries (doubles each attempt).
var retryBackoff = time.Second

// thinkBlock matches inline reasoning that some models emit in the content.
var thinkBlock = regexp.MustCompile(`(?s)<think>.*?</think>`)

// ChatClient talks to any OpenAI-format /chat/completions endpoint. OpenRouter,
// OpenAI, Ollama, LM Studio, Groq and the like differ only in URL, key and
// a few headers, so one client serves them all.
type ChatClient struct {
	name       string // shown in errors: "OpenRouter", "OpenAI-compatible API"
	apiKey     string // may be empty for local servers
	baseURL    string // the full chat completions URL
	model      string
	headers    map[string]string
	httpClient *http.Client

	useCompletionTokens bool // send max_completion_tokens instead of max_tokens
	noTemperature       bool // omit temperature
}

// OpenRouterClient is kept as the name used by existing callers and tests.
type OpenRouterClient = ChatClient

// ChatEndpoint turns an API base such as https://api.openai.com/v1 into the
// chat completions URL. A URL that already ends in /chat/completions is kept.
func ChatEndpoint(base string) string {
	base = strings.TrimRight(strings.TrimSpace(base), "/")
	if strings.HasSuffix(base, "/chat/completions") {
		return base
	}
	return base + "/chat/completions"
}

// NewOpenAIClient creates a client for any OpenAI-format API. apiKey may be
// empty for servers that need none (Ollama, LM Studio).
func NewOpenAIClient(base, apiKey, model string) (*ChatClient, error) {
	if strings.TrimSpace(base) == "" {
		return nil, fmt.Errorf("an API base URL is required")
	}
	if strings.TrimSpace(model) == "" {
		return nil, fmt.Errorf("a model name is required for an OpenAI-compatible API")
	}
	return &ChatClient{
		name:       "OpenAI-compatible API",
		apiKey:     apiKey,
		baseURL:    ChatEndpoint(base),
		model:      model,
		httpClient: &http.Client{Timeout: openRouterTimeout},
	}, nil
}

// NewOpenRouterClient creates a new OpenRouterClient with the API key from environment
func NewOpenRouterClient(model string) (*ChatClient, error) {
	apiKey := os.Getenv("OPENROUTER_API_KEY")
	if apiKey == "" {
		return nil, fmt.Errorf("OPENROUTER_API_KEY environment variable is required")
	}

	if model == "" {
		model = "nvidia/nemotron-3-ultra-550b-a55b:free" // default model
	}

	return &ChatClient{
		name:    "OpenRouter",
		apiKey:  apiKey,
		baseURL: openRouterAPIURL,
		model:   model,
		headers: map[string]string{
			"HTTP-Referer": "https://github.com/sidkhuntia/rune",
			"X-Title":      "Rune Git Commit Generator",
		},
		httpClient: &http.Client{
			Timeout: openRouterTimeout,
		},
	}, nil
}

// errUnsupportedParam marks a 400 that names a request parameter this model
// rejects, so the call can be repeated without or with a different one.
type errUnsupportedParam struct{ msg string }

func (e *errUnsupportedParam) Error() string { return e.msg }

// body renders the request. Newer OpenAI models want max_completion_tokens
// and reject a custom temperature, so those two are adapted per model.
func (c *ChatClient) body(r Request) ([]byte, error) {
	m := map[string]any{
		"model": c.model,
		"messages": []Message{
			{Role: "system", Content: SystemPrompt(r.Style)},
			{Role: "user", Content: UserPrompt(r)},
		},
	}
	if c.useCompletionTokens {
		m["max_completion_tokens"] = maxCompletionTokens
	} else {
		m["max_tokens"] = maxCompletionTokens
	}
	if !c.noTemperature {
		m["temperature"] = temperatureOr(r, 0.3)
	}
	return json.Marshal(m)
}

// GenerateCommitMessage generates a commit message based on the provided diff
func (c *ChatClient) GenerateCommitMessage(ctx context.Context, r Request) (string, error) {
	var lastErr error
	adaptations := 0
	for attempt := 0; attempt <= maxRetries; attempt++ {
		if attempt > 0 {
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(retryBackoff * time.Duration(1<<(attempt-1))):
			}
		}

		jsonBody, err := c.body(r)
		if err != nil {
			return "", fmt.Errorf("failed to marshal request: %w", err)
		}
		msg, retryable, err := c.doRequest(ctx, jsonBody)
		if err == nil {
			return msg, nil
		}
		lastErr = err

		var up *errUnsupportedParam
		if errors.As(err, &up) && adaptations < 2 {
			adaptations++
			low := strings.ToLower(up.msg)
			switch {
			case strings.Contains(low, "max_completion_tokens"):
				c.useCompletionTokens = true
			case strings.Contains(low, "temperature"):
				c.noTemperature = true
			default:
				return "", err
			}
			attempt-- // adapting is not a retry; do not spend one
			continue
		}
		if !retryable {
			break
		}
	}
	return "", lastErr
}

// doRequest performs a single API call. The bool reports whether the failure
// is transient (rate limit, upstream 5xx, network) and worth retrying.
func (c *ChatClient) doRequest(ctx context.Context, jsonBody []byte) (string, bool, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL, bytes.NewReader(jsonBody))
	if err != nil {
		return "", false, fmt.Errorf("failed to create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	if c.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+c.apiKey)
	}
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", ctx.Err() == nil, fmt.Errorf("failed to make request: %w", err)
	}
	defer func() {
		if err := resp.Body.Close(); err != nil {
			fmt.Fprintf(os.Stderr, "Warning: failed to close response body: %v\n", err)
		}
	}()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return "", true, fmt.Errorf("failed to read response: %w", err)
	}

	var response ChatCompletionResponse
	parseErr := json.Unmarshal(body, &response)

	if resp.StatusCode != http.StatusOK {
		detail := strings.TrimSpace(string(body))
		if parseErr == nil && response.Error != nil && response.Error.Message != "" {
			detail = response.Error.Message
		}
		if resp.StatusCode == http.StatusBadRequest {
			low := strings.ToLower(detail)
			if strings.Contains(low, "max_completion_tokens") || (strings.Contains(low, "temperature") && strings.Contains(low, "unsupported")) {
				return "", false, &errUnsupportedParam{msg: detail}
			}
		}
		retryable := resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500
		return "", retryable, fmt.Errorf("%s request failed with status %d: %s", c.name, resp.StatusCode, detail)
	}
	if parseErr != nil {
		return "", false, fmt.Errorf("failed to parse response: %w", parseErr)
	}

	// OpenRouter can report upstream failures with a 200 and an error object.
	if response.Error != nil {
		return "", true, fmt.Errorf("%s error: %s", c.name, response.Error.Message)
	}
	if len(response.Choices) == 0 {
		return "", true, fmt.Errorf("no choices in response")
	}

	choice := response.Choices[0]
	commitMsg := strings.TrimSpace(thinkBlock.ReplaceAllString(choice.Message.Content, ""))
	if commitMsg == "" {
		if choice.FinishReason == "length" {
			return "", false, fmt.Errorf("model hit the token limit before producing a message (reasoning models need headroom)")
		}
		return "", true, fmt.Errorf("empty commit message received")
	}

	return commitMsg, false, nil
}
