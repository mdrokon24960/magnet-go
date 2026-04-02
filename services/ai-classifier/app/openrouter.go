package app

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

	"github.com/magnet/ai-classifier/domain"
	"github.com/magnet/infra/logger"
)

var (
	ErrAPIKeyNotSet = errors.New("OPENROUTER_API_KEY is required")
	ErrFailedCall   = errors.New("openrouter api call failed")
)

type OpenRouterClient struct {
	apiKey     string
	httpClient *http.Client
}

func NewOpenRouterClient(apiKey string) *OpenRouterClient {
	return &OpenRouterClient{
		apiKey: apiKey,
		httpClient: &http.Client{Timeout: 30 * time.Second},
	}
}

var promptTemplate = `
You are an AI IT Support triage agent. Analyze the following ticket string and classify it.
Output strictly JSON matching this structure and NO OTHER TEXT:
{
  "category": "Technical|Billing|General|Other",
  "priority": "low|medium|high|critical",
  "confidence": 0.0 to 1.0,
  "tags": ["array", "of", "strings"],
  "summary": "1 sentence brief summary"
}

Ticket Title: %s
Ticket Description: %s
`

// Classify uses the free OpenRouter model to obtain structured JSON triage.
func (c *OpenRouterClient) Classify(ctx context.Context, modelSlug, title, desc string) (*domain.ClassificationResult, float64, error) {
	if c.apiKey == "" {
		return nil, 0, ErrAPIKeyNotSet
	}
	start := time.Now()

	prompt := fmt.Sprintf(promptTemplate, title, desc)
	payload := map[string]any{
		"model": modelSlug,
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	}
	body, _ := json.Marshal(payload)

	req, _ := http.NewRequestWithContext(ctx, "POST", "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		log := logger.New("openrouter")
		log.Error().Str("status", resp.Status).Str("body", string(b)).Msg("api error")
		return nil, 0, ErrFailedCall
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return nil, 0, err
	}

	if len(out.Choices) == 0 {
		return nil, 0, errors.New("empty choices array")
	}

	raw := out.Choices[0].Message.Content
	// Extract JSON block robustly (model may wrap in markdown code fences)
	start2 := strings.Index(raw, "{")
	end2 := strings.LastIndex(raw, "}")
	if start2 == -1 || end2 == -1 || end2 < start2 {
		return nil, 0, errors.New("no JSON object found in model response")
	}
	raw = raw[start2 : end2+1]

	var result domain.ClassificationResult
	if err := json.Unmarshal([]byte(raw), &result); err != nil {
		return nil, 0, err
	}

	latencyMs := float64(time.Since(start).Milliseconds())
	return &result, latencyMs, nil
}

func (c *OpenRouterClient) GenerateRaw(ctx context.Context, modelSlug, system, user string) (string, float64, error) {
	if c.apiKey == "" {
		return "", 0, ErrAPIKeyNotSet
	}
	start := time.Now()

	payload := map[string]any{
		"model": modelSlug,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	body, _ := json.Marshal(payload)

	req, _ := http.NewRequestWithContext(ctx, "POST", "https://openrouter.ai/api/v1/chat/completions", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+c.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", 0, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		b, _ := io.ReadAll(resp.Body)
		log := logger.New("openrouter")
		log.Error().Str("status", resp.Status).Str("body", string(b)).Msg("api error")
		return "", 0, ErrFailedCall
	}

	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", 0, err
	}

	if len(out.Choices) == 0 {
		return "", 0, errors.New("empty choices array")
	}

	feedback := strings.TrimSpace(out.Choices[0].Message.Content)
	latencyMs := float64(time.Since(start).Milliseconds())
	return feedback, latencyMs, nil
}
