package llm

import (
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

var httpClient = &http.Client{Timeout: 60 * time.Second}

const maxResponseBytes = 1 << 20

func NewClient(provider string, apiKey string, model string, endpoint string) (Provider, error) {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "deepseek":
		if apiKey == "" {
			apiKey = os.Getenv("DEEPSEEK_API_KEY")
		}
		return NewDeepSeekProvider(apiKey, model, endpoint), nil
	case "gemini":
		return NewGeminiProvider(apiKey, model), nil
	case "ollama":
		return NewOllamaProvider(endpoint, model), nil
	case "":
		return nil, nil
	default:
		fmt.Fprintf(os.Stderr, "recall: unknown LLM provider %q; suggestions disabled\n", provider)
		return nil, nil
	}
}
