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

type OllamaProvider struct {
	endpoint string
	model    string
}

func NewOllamaProvider(endpoint string, model string) *OllamaProvider {
	if endpoint == "" {
		endpoint = "http://localhost:11434"
	}
	endpoint = strings.TrimSuffix(endpoint, "/")

	if model == "" {
		model = "llama3"
	}
	return &OllamaProvider{
		endpoint: endpoint,
		model:    model,
	}
}

func (p *OllamaProvider) Name() string {
	return "Ollama (" + p.model + ")"
}

func (p *OllamaProvider) GenerateSummary(ctx context.Context, repo string, commands []string, problem string, fix string) (SummaryResult, error) {
	var result SummaryResult
	err := p.generateJSON(ctx, BuildSummaryPrompt(repo, commands, problem, fix), &result)
	return result, err
}

func (p *OllamaProvider) DescribeCommands(ctx context.Context, commands []string) ([]string, error) {
	return describeCommands(ctx, commands, p.generateJSON)
}

func (p *OllamaProvider) SearchTerms(ctx context.Context, question string) ([]string, error) {
	var result struct {
		Terms []string `json:"terms"`
	}
	err := p.generateJSON(ctx, searchPrompt(question), &result)
	return result.Terms, err
}

func (p *OllamaProvider) generateJSON(ctx context.Context, prompt string, result any) error {
	url := fmt.Sprintf("%s/api/generate", p.endpoint)

	payload := map[string]interface{}{
		"model":  p.model,
		"prompt": prompt,
		"format": "json",
		"stream": false,
	}

	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewBuffer(payloadBytes))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	bodyReader := io.LimitReader(resp.Body, maxResponseBytes)

	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(bodyReader)
		return fmt.Errorf("Ollama API error (status %d): %s", resp.StatusCode, string(body))
	}

	var response struct {
		Response string `json:"response"`
	}

	if err := json.NewDecoder(bodyReader).Decode(&response); err != nil {
		return err
	}

	if err := json.Unmarshal([]byte(response.Response), result); err != nil {
		return fmt.Errorf("failed to parse JSON from Ollama: %w", err)
	}

	return nil
}
