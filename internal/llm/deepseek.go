package llm

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
)

type DeepSeekProvider struct {
	apiKey, model, endpoint string
}

func NewDeepSeekProvider(apiKey, model, endpoint string) *DeepSeekProvider {
	if model == "" {
		model = "deepseek-flash"
	}
	if endpoint == "" {
		endpoint = "https://api.deepseek.com"
	}
	return &DeepSeekProvider{apiKey: apiKey, model: model, endpoint: strings.TrimRight(endpoint, "/")}
}

func (p *DeepSeekProvider) Name() string {
	return "DeepSeek (" + p.model + ")"
}

func (p *DeepSeekProvider) GenerateSummary(ctx context.Context, repo string, commands []string, problem string, fix string) (SummaryResult, error) {
	var result SummaryResult
	err := p.generateJSON(ctx, BuildSummaryPrompt(repo, commands, problem, fix), &result)
	return result, err
}

func (p *DeepSeekProvider) DescribeCommands(ctx context.Context, commands []string) ([]string, error) {
	return describeCommands(ctx, commands, p.generateJSON)
}

func (p *DeepSeekProvider) SearchTerms(ctx context.Context, question string) ([]string, error) {
	var result struct {
		Terms []string `json:"terms"`
	}
	err := p.generateJSON(ctx, searchPrompt(question), &result)
	return result.Terms, err
}

func (p *DeepSeekProvider) generateJSON(ctx context.Context, prompt string, result any) error {
	if p.apiKey == "" {
		return fmt.Errorf("DeepSeek requires DEEPSEEK_API_KEY or llm_api_key")
	}
	url := p.endpoint + "/chat/completions"
	payload := map[string]any{
		"model":           p.model,
		"messages":        []map[string]string{{"role": "user", "content": prompt}},
		"response_format": map[string]string{"type": "json_object"},
		"thinking":        map[string]string{"type": "disabled"},
		"max_tokens":      4096,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	bodyReader := io.LimitReader(resp.Body, maxResponseBytes)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(bodyReader)
		return fmt.Errorf("DeepSeek API error (status %d): %s", resp.StatusCode, string(body))
	}

	var response struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
			FinishReason string `json:"finish_reason"`
		} `json:"choices"`
	}

	if err := json.NewDecoder(bodyReader).Decode(&response); err != nil {
		return err
	}

	if len(response.Choices) == 0 || strings.TrimSpace(response.Choices[0].Message.Content) == "" {
		return fmt.Errorf("%w: DeepSeek returned an empty completion", ErrInvalidCompletion)
	}
	if response.Choices[0].FinishReason == "length" {
		return fmt.Errorf("%w: DeepSeek response exceeded the output limit", ErrInvalidCompletion)
	}
	if err := json.Unmarshal([]byte(response.Choices[0].Message.Content), result); err != nil {
		return fmt.Errorf("%w: failed to parse DeepSeek JSON: %w", ErrInvalidCompletion, err)
	}

	return nil
}
