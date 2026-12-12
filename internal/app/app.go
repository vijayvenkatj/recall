package app

import (
	"github.com/charmbracelet/lipgloss"
	"github.com/vijayvenkatj/recall/internal/config"
	"github.com/vijayvenkatj/recall/internal/llm"
	"github.com/vijayvenkatj/recall/internal/repository"
)

type App struct {
	Config      config.Config
	Store       repository.Store
	LLMProvider llm.Provider
}

var (
	accent        = lipgloss.AdaptiveColor{Light: "#5845A8", Dark: "#BFADFF"}
	SelectedStyle = lipgloss.NewStyle().Bold(true).Foreground(accent)
	TitleStyle    = SelectedStyle
	SubtleStyle   = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{Light: "#565963", Dark: "#ABB0BC"})
	screen        = lipgloss.NewStyle().Margin(1, 2)
)

func New(config config.Config, store repository.Store) *App {
	llmClient, _ := llm.NewClient(config.LLMProvider, config.LLMAPIKey, config.LLMModel, config.LLMEndpoint)
	return &App{
		Config:      config,
		Store:       store,
		LLMProvider: llmClient,
	}
}
