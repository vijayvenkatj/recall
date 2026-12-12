package app

import (
	"context"
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/list"
	"github.com/vijayvenkatj/recall/internal/repository"
)

func sessionItems(sessions []repository.Session) []list.Item {
	items := make([]list.Item, 0, len(sessions))
	for _, s := range sessions {
		items = append(items, browseItem{session: s})
	}
	return items
}

func (app *App) History(ctx context.Context, query string, limit int) error {
	query = strings.TrimSpace(query)
	title := "Recent sessions"
	var sessions []repository.Session
	var err error
	if query == "" {
		sessions, err = app.Store.Sessions.ListRecent(ctx, repository.Page{Limit: int64(limit)})
	} else {
		title = fmt.Sprintf("Sessions matching %q", query)
		sessions, err = app.Store.Sessions.SearchByCommand(ctx, query, int64(limit))
	}
	if err != nil {
		return fmt.Errorf("load history: %w", err)
	}
	if len(sessions) == 0 {
		if query == "" {
			fmt.Println("No sessions yet. Run recall install to set up capture, then start a new shell.")
		} else {
			fmt.Printf("No sessions containing %q.\n", query)
		}
		return nil
	}
	return app.browse(ctx, title, sessionItems(sessions), 0)
}
