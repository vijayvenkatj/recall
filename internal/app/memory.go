package app

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/bubbles/textarea"
	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/google/uuid"
	"github.com/vijayvenkatj/recall/internal/llm"
	"github.com/vijayvenkatj/recall/internal/repository"
)

type saveEditor struct {
	session                    repository.Session
	commands                   []repository.Command
	problem, fix               textarea.Model
	transcriptView             viewport.Model
	height                     int
	editingFix, review, saving bool
	cancel                     context.CancelFunc
	request                    string
	message                    string
}

func newEditor(session repository.Session, commands []repository.Command, problem, fix string) *saveEditor {
	field := func(hint, value string) textarea.Model {
		t := textarea.New()
		t.CharLimit = 1000
		t.ShowLineNumbers = false
		t.Prompt = "│ "
		t.Placeholder = hint
		t.SetValue(value)
		t.FocusedStyle.CursorLine = lipgloss.NewStyle()
		return t
	}
	return &saveEditor{
		session:        session,
		commands:       commands,
		problem:        field("What went wrong?", problem),
		fix:            field("What resolved it?", fix),
		transcriptView: viewport.New(0, 0),
	}
}

func (e *saveEditor) resize(w, h int) {
	e.height = h
	e.problem.SetWidth(w)
	e.fix.SetWidth(w)
	fieldHeight := max(1, min(4, (h-9)/2))
	e.problem.SetHeight(fieldHeight)
	e.fix.SetHeight(fieldHeight)
	e.transcriptView.Width = w
	e.transcriptView.Height = max(1, h-5)
	e.transcriptView.SetContent(transcript(e.commands, w))
}

func (e *saveEditor) view() string {
	heading := TitleStyle.Render("Save memory") + " · " + repoName(e.session)
	count := commandCount(len(e.commands), e.session.CommandCount)
	if e.review {
		return heading + "\n" + SubtleStyle.Render(count) + "\n\n" + e.transcriptView.View() + "\n" + SubtleStyle.Render("↑↓ scroll   Esc return to notes")
	}
	if e.saving {
		status := "Saving memory…"
		if e.cancel != nil {
			status = "Summarizing notes…   Esc cancel and edit"
		}
		return heading + "\n\n" + status
	}
	contextLine := SubtleStyle.Render(count + " · Ctrl+T review")
	if e.height >= 21 {
		preview := transcript(e.commands[:min(3, len(e.commands))], e.transcriptView.Width)
		lines := strings.Split(preview, "\n")
		contextLine += "\n" + strings.Join(lines[max(0, len(lines)-3):], "\n")
	}
	problem, fix := "Problem", "Fix"
	if e.editingFix {
		fix = SelectedStyle.Render("› Fix")
	} else {
		problem = SelectedStyle.Render("› Problem")
	}
	footer := "Tab switch field   Ctrl+S save   Esc back"
	if e.message != "" {
		footer = e.message + "\n" + footer
	}
	return heading + "\n" + contextLine + "\n\n" + problem + "\n" + e.problem.View() + "\n" + fix + "\n" + e.fix.View() + "\n" + SubtleStyle.Render(footer)
}

type summaryMsg struct {
	request string
	result  llm.SummaryResult
	err     error
}
type savedMsg struct {
	title    string
	fallback bool
	err      error
}

func (m *browser) persist(title, summary string, fallback bool) tea.Cmd {
	sessionID := m.editor.session.ID
	return func() tea.Msg {
		_, err := m.app.Store.Memories.Upsert(m.ctx, repository.CreateMemoryParams{ID: uuid.NewString(), SessionID: sessionID, Title: &title, Summary: summary, CreatedAt: time.Now().UnixMilli()})
		return savedMsg{title, fallback, err}
	}
}

func (m *browser) manualSave(fallback bool) tea.Cmd {
	problem := strings.TrimSpace(m.editor.problem.Value())
	fix := strings.TrimSpace(m.editor.fix.Value())
	title, _, _ := strings.Cut(problem, "\n")
	return m.persist(title, "Problem:\n"+problem+"\n\nFix:\n"+fix, fallback)
}

func (m *browser) startSave() tea.Cmd {
	e := m.editor
	problem, fix := strings.TrimSpace(e.problem.Value()), strings.TrimSpace(e.fix.Value())
	if problem == "" || fix == "" {
		e.message = "Fill in both fields to save."
		return nil
	}
	e.saving = true
	e.message = ""
	if m.app.LLMProvider == nil {
		return m.manualSave(false)
	}
	ctx, cancel := context.WithTimeout(m.ctx, 30*time.Second)
	id := uuid.NewString()
	e.request = id
	e.cancel = cancel
	return func() tea.Msg {
		defer cancel()
		commands := make([]string, len(e.commands))
		for i, c := range e.commands {
			commands[len(commands)-1-i] = c.Command
		}
		result, err := m.app.LLMProvider.GenerateSummary(ctx, e.session.Repo, commands, problem, fix)
		return summaryMsg{id, result, err}
	}
}

func (m *browser) updateEditor(msg tea.Msg) tea.Cmd {
	e := m.editor
	switch msg := msg.(type) {
	case summaryMsg:
		if e.request != msg.request {
			return nil
		}
		e.cancel = nil
		e.request = ""
		if msg.err != nil {
			return m.manualSave(true)
		}
		return m.persist(msg.result.Title, msg.result.Summary, false)
	case savedMsg:
		if msg.err != nil {
			e.saving = false
			e.message = "Save failed: " + msg.err.Error()
			return nil
		}
		m.notice = fmt.Sprintf("Saved memory %q.", msg.title)
		if msg.fallback {
			m.notice = "Saved your notes. Automatic summary was unavailable."
		}
		m.editor = nil
		m.draftSession = ""
		if m.pickLimit > 0 {
			return tea.Quit
		}
		return nil
	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			if e.cancel != nil {
				e.cancel()
			}
			return tea.Quit
		}
		if e.saving {
			if key == "esc" && e.cancel != nil {
				e.cancel()
				e.cancel = nil
				e.saving = false
				e.request = ""
			}
			return nil
		}
		if e.review && (key == "esc" || key == "ctrl+t") {
			e.review = false
			return nil
		}
		if !e.review {
			switch key {
			case "esc":
				m.problem, m.fix = e.problem.Value(), e.fix.Value()
				m.editor = nil
				return nil
			case "ctrl+t":
				e.review = true
				return nil
			case "ctrl+s":
				return m.startSave()
			case "tab", "shift+tab":
				e.editingFix = !e.editingFix
				if e.editingFix {
					e.problem.Blur()
					return e.fix.Focus()
				}
				e.fix.Blur()
				return e.problem.Focus()
			}
		}
	}
	var cmd tea.Cmd
	if e.review {
		e.transcriptView, cmd = e.transcriptView.Update(msg)
	} else if e.editingFix {
		e.fix, cmd = e.fix.Update(msg)
	} else {
		e.problem, cmd = e.problem.Update(msg)
	}
	return cmd
}

func (app *App) SaveMemory(ctx context.Context, numSessions, numCommands int) error {
	sessions, err := app.Store.Sessions.ListRecent(ctx, repository.Page{Limit: int64(numSessions)})
	if err != nil {
		return err
	}
	if len(sessions) == 0 {
		fmt.Println("No recent sessions to save.")
		return nil
	}
	if numCommands <= 0 {
		numCommands = 10
	}
	return app.browse(ctx, "Choose a session to save", sessionItems(sessions), numCommands)
}
