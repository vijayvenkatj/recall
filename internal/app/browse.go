package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/list"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/vijayvenkatj/recall/internal/repository"
)

type browseItem struct {
	match   string
	session repository.Session
	memory  *repository.Memory
}

func repoName(s repository.Session) string {
	if s.Repo == "" {
		return "(no repo)"
	}
	return s.Repo
}

func stamp(ts int64) string { return time.UnixMilli(ts).Format("Jan 02, 15:04") }

func (i browseItem) Title() string {
	if i.memory == nil {
		return repoName(i.session)
	}
	if t := strings.TrimSpace(i.memory.Title.String); t != "" {
		return t
	}
	return "Untitled memory"
}

func (i browseItem) Description() string {
	if i.match != "" {
		return strings.Join(strings.Fields(i.match), " ") + "\n" + repoName(i.session) + " · " + stamp(i.session.EndTs)
	}
	if i.memory == nil {
		return fmt.Sprintf("%s · %d commands", stamp(i.session.EndTs), i.session.CommandCount)
	}
	summary := i.memory.Summary
	if strings.HasPrefix(summary, "Problem:\n") {
		if _, fix, ok := strings.Cut(summary, "\n\nFix:\n"); ok {
			summary = fix
		}
	}
	return strings.Join(strings.Fields(summary), " ") + "\n" + repoName(i.session) + " · " + stamp(i.memory.CreatedAt)
}

func (i browseItem) FilterValue() string {
	value := i.match + " " + i.Title() + " " + repoName(i.session) + " " + time.UnixMilli(i.session.EndTs).Format("2006-01-02")
	if i.memory != nil {
		value += " " + i.memory.Summary
	}
	return value
}

func commandCount(shown int, total int64) string {
	if int64(shown) < total {
		return fmt.Sprintf("Latest %d of %d commands", shown, total)
	}
	return fmt.Sprintf("%d commands", shown)
}

func transcript(cmds []repository.Command, width int) string {
	lines := make([]string, 0, len(cmds))
	for j := len(cmds) - 1; j >= 0; j-- {
		c := cmds[j]
		mark := "·"
		if c.ExitCode.Valid {
			mark = "✓"
			if c.ExitCode.Int64 != 0 {
				mark = fmt.Sprintf("✗ %d", c.ExitCode.Int64)
			}
		}
		line := fmt.Sprintf("%s  %s  %s", time.UnixMilli(c.Timestamp).Format("15:04"), mark, c.Command)
		lines = append(lines, lipgloss.NewStyle().Width(max(1, width)).Render(line))
	}
	return strings.Join(lines, "\n")
}

type browser struct {
	app           *App
	ctx           context.Context
	list          list.Model
	view          viewport.Model
	detail        *browseItem
	commands      []repository.Command
	loadErr       error
	editor        *saveEditor
	draftSession  string
	problem, fix  string
	pickLimit     int
	width, height int
	notice        string
}

func (app *App) browse(ctx context.Context, title string, items []list.Item, pickLimit int) error {
	delegate := list.NewDefaultDelegate()
	if items[0].(browseItem).memory != nil || items[0].(browseItem).match != "" {
		delegate.SetHeight(3)
	}
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.Foreground(accent).BorderForeground(accent)
	delegate.Styles.SelectedDesc = delegate.Styles.SelectedDesc.Foreground(accent).BorderForeground(accent)
	marker := lipgloss.Border{Left: "›"}
	delegate.Styles.SelectedTitle = delegate.Styles.SelectedTitle.BorderStyle(marker)
	l := list.New(items, delegate, 0, 0)
	l.Title = title
	l.Styles.Title = TitleStyle
	l.SetShowHelp(false)
	l.FilterInput.Prompt = "Filter › "
	m := &browser{app: app, ctx: ctx, list: l, view: viewport.New(0, 0), pickLimit: pickLimit}
	_, err := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion()).Run()
	if err == nil && m.notice != "" {
		fmt.Println(m.notice)
	}
	return err
}

func (m *browser) Init() tea.Cmd { return nil }

func (m *browser) openEditor(i browseItem, cmds []repository.Command) tea.Cmd {
	if m.draftSession != i.session.ID {
		m.problem, m.fix = "", ""
	}
	m.draftSession = i.session.ID
	m.editor = newEditor(i.session, cmds, m.problem, m.fix)
	m.editor.resize(m.width, m.height)
	return m.editor.problem.Focus()
}

func (m *browser) refresh() {
	i := m.detail
	if i == nil {
		return
	}
	period := stamp(i.session.StartTs) + " – " + stamp(i.session.EndTs)
	if i.memory != nil {
		period = repoName(i.session) + " · " + stamp(i.memory.CreatedAt)
	}
	body := TitleStyle.Render(i.Title()) + "\n" + SubtleStyle.Render(period)
	if i.memory != nil {
		body += "\n\n" + i.memory.Summary
	}
	if i.match != "" {
		body += "\n\nMatching command\n" + i.match
	}
	if m.loadErr != nil {
		body += "\n\nCould not load commands: " + m.loadErr.Error()
	} else {
		body += "\n\n" + SubtleStyle.Render(commandCount(len(m.commands), i.session.CommandCount)) + "\n" + transcript(m.commands, m.view.Width)
	}
	m.view.SetContent(lipgloss.NewStyle().Width(m.view.Width).Render(body))
}

func (m *browser) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	if size, ok := msg.(tea.WindowSizeMsg); ok {
		m.width = max(1, size.Width-4)
		m.height = max(1, size.Height-2)
		m.list.SetSize(m.width, max(1, m.height-2))
		m.view.Width = m.width
		m.view.Height = max(1, m.height-2)
		m.refresh()
		if m.editor != nil {
			m.editor.resize(m.width, m.height)
		}
	}
	if m.editor != nil {
		return m, m.updateEditor(msg)
	}
	if k, ok := msg.(tea.KeyMsg); ok {
		key := k.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}
		if m.detail == nil && key == "enter" && m.list.SelectedItem() == nil {
			return m, nil
		}
		if m.detail != nil {
			switch key {
			case "esc", "backspace":
				m.detail = nil
				m.notice = ""
				return m, nil
			case "q":
				return m, tea.Quit
			case "s":
				if m.detail.memory == nil && m.loadErr == nil {
					return m, m.openEditor(*m.detail, m.commands[:min(len(m.commands), 10)])
				}
			}
		} else if !m.list.SettingFilter() && key == "enter" {
			i, ok := m.list.SelectedItem().(browseItem)
			if !ok {
				return m, nil
			}
			limit := m.pickLimit
			if limit == 0 {
				limit = 500
			}
			m.commands, m.loadErr = m.app.Store.Commands.ListBySession(m.ctx, i.session.ID, repository.Page{Limit: int64(limit)})
			if m.pickLimit > 0 && m.loadErr == nil {
				return m, m.openEditor(i, m.commands)
			}
			m.detail = &i
			m.refresh()
			m.view.GotoTop()
			return m, nil
		}
	}
	var cmd tea.Cmd
	if m.detail == nil {
		m.list, cmd = m.list.Update(msg)
	} else {
		m.view, cmd = m.view.Update(msg)
	}
	return m, cmd
}

func (m *browser) View() string {
	if m.editor != nil {
		return screen.Render(m.editor.view())
	}
	body := m.list.View()
	help := "↑↓ select   Enter open   / filter these results   q quit"
	if m.list.SettingFilter() {
		help = "Enter apply   Esc clear filter"
	}
	if m.list.FilterState() != list.Unfiltered && m.list.SelectedItem() == nil {
		help = fmt.Sprintf("No matches for %q · Esc clear filter", m.list.FilterValue())
	}
	if m.detail != nil {
		body = m.view.View()
		help = "↑↓ scroll   Esc back   q quit"
		if m.detail.memory == nil && m.loadErr == nil {
			help = "↑↓ scroll   s save session   Esc back   q quit"
		}
		if m.notice != "" {
			help = m.notice + "\n" + help
		}
	}
	return screen.Render(body + "\n" + SubtleStyle.Render(help))
}
