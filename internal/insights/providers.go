package insights

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

// ProviderClient abstracts structured JSON generation across local and cloud LLM providers.
type ProviderClient interface {
	Name() string
	Model() string
	CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error)
	TestConnection(ctx context.Context) (string, error)
}

type ProviderOptions struct {
	Provider   string
	Model      string
	BaseURL    string
	APIKey     string
	ACPAgentID string
	ACPCommand string
	HTTPClient *http.Client
}

// NewProviderClient constructs a ProviderClient for acp, ollama, gemini, openai, or anthropic.
func NewProviderClient(opts ProviderOptions) (ProviderClient, error) {
	p := strings.ToLower(strings.TrimSpace(opts.Provider))
	if p == "" {
		p = ProviderOllama
	}
	if p == ProviderACP {
		agent, err := ResolveACPAgent(opts.ACPAgentID, opts.ACPCommand)
		if err != nil {
			return nil, err
		}
		return NewACPClient(agent), nil
	}
	model := strings.TrimSpace(opts.Model)
	if model == "" {
		model = DefaultModelForProvider(p)
	}
	baseURL := strings.TrimRight(strings.TrimSpace(opts.BaseURL), "/")
	if baseURL == "" {
		baseURL = DefaultBaseURLForProvider(p)
	}
	client := opts.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 90 * time.Second}
	}

	switch p {
	case ProviderOllama:
		return &ollamaClient{model: model, baseURL: baseURL, http: client}, nil
	case ProviderGemini:
		if strings.TrimSpace(opts.APIKey) == "" {
			return nil, errors.New("Gemini API key is required")
		}
		return &geminiClient{model: model, baseURL: baseURL, apiKey: opts.APIKey, http: client}, nil
	case ProviderOpenAI:
		if strings.TrimSpace(opts.APIKey) == "" {
			return nil, errors.New("OpenAI API key is required")
		}
		return &openaiClient{model: model, baseURL: baseURL, apiKey: opts.APIKey, http: client}, nil
	case ProviderAnthropic:
		if strings.TrimSpace(opts.APIKey) == "" {
			return nil, errors.New("Anthropic API key is required")
		}
		return &anthropicClient{model: model, baseURL: baseURL, apiKey: opts.APIKey, http: client}, nil
	default:
		return nil, fmt.Errorf("unsupported provider %q", p)
	}
}

// ExtractJSON strips optional markdown code fences and returns the innermost JSON object or array.
func ExtractJSON(raw string) string {
	s := strings.TrimSpace(raw)
	if strings.HasPrefix(s, "```") {
		if idx := strings.Index(s, "\n"); idx != -1 {
			s = s[idx+1:]
		}
		if end := strings.LastIndex(s, "```"); end != -1 {
			s = s[:end]
		}
		s = strings.TrimSpace(s)
	}
	startObj := strings.IndexByte(s, '{')
	startArr := strings.IndexByte(s, '[')
	start := -1
	var endChar byte
	if startObj >= 0 && (startArr < 0 || startObj < startArr) {
		start = startObj
		endChar = '}'
	} else if startArr >= 0 {
		start = startArr
		endChar = ']'
	}
	if start < 0 {
		return s
	}
	end := strings.LastIndexByte(s, endChar)
	if end > start {
		return strings.TrimSpace(s[start : end+1])
	}
	return s
}

func doJSONPost(ctx context.Context, client *http.Client, endpoint string, headers map[string]string, body any) ([]byte, error) {
	payload, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(io.LimitReader(resp.Body, 4*1024*1024))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		msg := strings.TrimSpace(string(respBody))
		if len(msg) > 240 {
			msg = msg[:240] + "…"
		}
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, msg)
	}
	return respBody, nil
}

// --- 1. Local Ollama ---

type ollamaClient struct {
	model   string
	baseURL string
	http    *http.Client
}

func (c *ollamaClient) Name() string  { return ProviderOllama }
func (c *ollamaClient) Model() string { return c.model }

func (c *ollamaClient) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	body := map[string]any{
		"model":  c.model,
		"stream": false,
		"format": "json",
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	raw, err := doJSONPost(ctx, c.http, c.baseURL+"/api/chat", nil, body)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	return ExtractJSON(parsed.Message.Content), nil
}

func (c *ollamaClient) TestConnection(ctx context.Context) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/tags", nil)
	if err != nil {
		return "", err
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return "", fmt.Errorf("could not reach Ollama at %s: %w", c.baseURL, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Ollama returned HTTP %d", resp.StatusCode)
	}
	var tags struct {
		Models []struct {
			Name string `json:"name"`
		} `json:"models"`
	}
	_ = json.NewDecoder(resp.Body).Decode(&tags)
	if len(tags.Models) == 0 {
		return "Connected to Ollama (no models installed yet — run `ollama pull qwen2.5:7b`)", nil
	}
	names := make([]string, 0, min(5, len(tags.Models)))
	for i, m := range tags.Models {
		if i >= 5 {
			break
		}
		names = append(names, m.Name)
	}
	return fmt.Sprintf("Connected to Ollama · Available models: %s", strings.Join(names, ", ")), nil
}

// --- 2. Google Gemini ---

type geminiClient struct {
	model   string
	baseURL string
	apiKey  string
	http    *http.Client
}

func (c *geminiClient) Name() string  { return ProviderGemini }
func (c *geminiClient) Model() string { return c.model }

func (c *geminiClient) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	endpoint := fmt.Sprintf("%s/v1beta/models/%s:generateContent", c.baseURL, c.model)
	body := map[string]any{
		"system_instruction": map[string]any{
			"parts": []map[string]string{{"text": systemPrompt}},
		},
		"contents": []map[string]any{
			{
				"role":  "user",
				"parts": []map[string]string{{"text": userPrompt}},
			},
		},
		"generationConfig": map[string]any{
			"temperature":      0.2,
			"responseMimeType": "application/json",
		},
	}
	raw, err := doJSONPost(ctx, c.http, endpoint, map[string]string{
		"x-goog-api-key": c.apiKey,
	}, body)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
		return "", errors.New("Gemini returned empty response")
	}
	return ExtractJSON(parsed.Candidates[0].Content.Parts[0].Text), nil
}

func (c *geminiClient) TestConnection(ctx context.Context) (string, error) {
	out, err := c.CompleteJSON(ctx, "Return valid JSON only.", `Respond with {"status":"ok"}`)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", errors.New("empty response from Gemini")
	}
	return fmt.Sprintf("Connected to Gemini (%s)", c.model), nil
}

// --- 3. OpenAI / OpenAI-Compatible ---

type openaiClient struct {
	model   string
	baseURL string
	apiKey  string
	http    *http.Client
}

func (c *openaiClient) Name() string  { return ProviderOpenAI }
func (c *openaiClient) Model() string { return c.model }

func (c *openaiClient) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	endpoint := c.baseURL + "/chat/completions"
	body := map[string]any{
		"model":           c.model,
		"temperature":     0.2,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []map[string]string{
			{"role": "system", "content": systemPrompt},
			{"role": "user", "content": userPrompt},
		},
	}
	raw, err := doJSONPost(ctx, c.http, endpoint, map[string]string{
		"Authorization": "Bearer " + c.apiKey,
	}, body)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	if len(parsed.Choices) == 0 {
		return "", errors.New("OpenAI returned empty choices")
	}
	return ExtractJSON(parsed.Choices[0].Message.Content), nil
}

func (c *openaiClient) TestConnection(ctx context.Context) (string, error) {
	out, err := c.CompleteJSON(ctx, "Return valid JSON only.", `Respond with {"status":"ok"}`)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", errors.New("empty response from OpenAI")
	}
	return fmt.Sprintf("Connected to OpenAI-compatible (%s)", c.model), nil
}

// --- 4. Anthropic Claude ---

type anthropicClient struct {
	model   string
	baseURL string
	apiKey  string
	http    *http.Client
}

func (c *anthropicClient) Name() string  { return ProviderAnthropic }
func (c *anthropicClient) Model() string { return c.model }

func (c *anthropicClient) CompleteJSON(ctx context.Context, systemPrompt, userPrompt string) (string, error) {
	endpoint := c.baseURL + "/v1/messages"
	body := map[string]any{
		"model":       c.model,
		"max_tokens":  4096,
		"temperature": 0.2,
		"system":      systemPrompt,
		"messages": []map[string]string{
			{"role": "user", "content": userPrompt},
		},
	}
	raw, err := doJSONPost(ctx, c.http, endpoint, map[string]string{
		"x-api-key":         c.apiKey,
		"anthropic-version": "2023-06-01",
	}, body)
	if err != nil {
		return "", err
	}
	var parsed struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return "", err
	}
	for _, block := range parsed.Content {
		if block.Text != "" {
			return ExtractJSON(block.Text), nil
		}
	}
	return "", errors.New("Anthropic returned empty content")
}

func (c *anthropicClient) TestConnection(ctx context.Context) (string, error) {
	out, err := c.CompleteJSON(ctx, "Return valid JSON only.", `Respond with {"status":"ok"}`)
	if err != nil {
		return "", err
	}
	if out == "" {
		return "", errors.New("empty response from Anthropic")
	}
	return fmt.Sprintf("Connected to Anthropic (%s)", c.model), nil
}
