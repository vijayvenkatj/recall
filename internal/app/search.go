package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/vijayvenkatj/recall/internal/repository"
)

func (app *App) Search(ctx context.Context, query string, ask bool) error {
	query = strings.TrimSpace(query)
	if err := app.Sync(ctx); err != nil {
		return fmt.Errorf("sync before search: %w", err)
	}
	if query != "" {
		var terms []string
		if ask {
			if app.LLMProvider == nil {
				return fmt.Errorf("--ask requires Ollama, Gemini, or DeepSeek; omit it for local question search")
			}
			searchCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			var err error
			terms, err = app.LLMProvider.SearchTerms(searchCtx, query)
			cancel()
			if err != nil {
				fmt.Fprintln(os.Stderr, "Recall could not expand the question. Searching locally.")
			}
		}
		hits, err := app.Store.Search(ctx, query, terms, 20)
		if err != nil {
			return fmt.Errorf("search history: %w", err)
		}
		if len(hits) == 0 {
			fmt.Printf("No saved memories or commands matched %q.\n", query)
			return nil
		}
		items := make([]list.Item, 0, len(hits))
		for _, hit := range hits {
			items = append(items, browseItem{session: hit.Session, memory: hit.Memory, match: hit.Command})
		}
		return app.browse(ctx, fmt.Sprintf("Results for %q", query), items, 0)
	}
	if ask {
		return fmt.Errorf("provide a question after --ask")
	}
	rows, err := app.Store.Memories.List(ctx, repository.Page{Limit: 20})
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		fmt.Println("No saved memories yet. Ask a question to search captured commands.")
		return nil
	}
	items := make([]list.Item, 0, len(rows))
	for i := range rows {
		items = append(items, browseItem{session: rows[i].Session, memory: &rows[i].Memory})
	}
	return app.browse(ctx, "Recent memories", items, 0)
}
