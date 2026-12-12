package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

type GeminiProvider struct {
	apiKey string
	model  string
}

func NewGeminiProvider(apiKey string, model string) *GeminiProvider {
	if model == "" {
		model = "gemini-2.5-flash"
	}
	return &GeminiProvider{
		apiKey: apiKey,
		model:  model,
	}
}

func (p *GeminiProvider) Name() string {
	return "Gemini"
}

func (p *GeminiProvider) GenerateSummary(ctx context.Context, repo string, commands []string, problem string, fix string) (SummaryResult, error) {
	var result SummaryResult
	err := p.generateJSON(ctx, BuildSummaryPrompt(repo, commands, problem, fix), &result)
	return result, err
}

func (p *GeminiProvider) DescribeCommands(ctx context.Context, commands []string) ([]string, error) {
	return describeCommands(ctx, commands, p.generateJSON)
}

func (p *GeminiProvider) SearchTerms(ctx context.Context, question string) ([]string, error) {
	var result struct {
		Terms []string `json:"terms"`
	}
	err := p.generateJSON(ctx, searchPrompt(question), &result)
	return result.Terms, err
}

func (p *GeminiProvider) generateJSON(ctx context.Context, prompt string, result any) error {
	if p.apiKey == "" {
		return fmt.Errorf("Gemini API key is not configured")
	}

	url := fmt.Sprintf("https://generativelanguage.googleapis.com/v1beta/models/%s:generateContent", p.model)

	payload := map[string]interface{}{
		"contents": []interface{}{
			map[string]interface{}{
				"parts": []interface{}{
					map[string]interface{}{
						"text": prompt,
					},
				},
			},
		},
		"generationConfig": map[string]interface{}{
			"responseMimeType": "application/json",
		},
	}

	if _, ok := result.(*SummaryResult); ok {
		payload["generationConfig"].(map[string]interface{})["responseSchema"] = map[string]interface{}{
			"type": "OBJECT",
			"properties": map[string]interface{}{
				"title":   map[string]interface{}{"type": "STRING"},
				"summary": map[string]interface{}{"type": "STRING"},
			},
			"required": []string{"title", "summary"},
		}
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("x-goog-api-key", p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	bodyReader := io.LimitReader(resp.Body, maxResponseBytes)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(bodyReader)
		return fmt.Errorf("Gemini API error (status %d): %s", resp.StatusCode, string(body))
	}

	var response struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
	}

	if err := json.NewDecoder(bodyReader).Decode(&response); err != nil {
		return err
	}

	if len(response.Candidates) == 0 || len(response.Candidates[0].Content.Parts) == 0 {
		return fmt.Errorf("Gemini API returned empty response candidates")
	}

	if err := json.Unmarshal([]byte(response.Candidates[0].Content.Parts[0].Text), result); err != nil {
		return fmt.Errorf("failed to parse JSON from Gemini: %w", err)
	}

	return nil
}
