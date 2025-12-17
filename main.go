package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/bubbles/viewport"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

type theme struct {
	frame       lipgloss.Style
	pane        lipgloss.Style
	status      lipgloss.Style
	statusKey   lipgloss.Style
	statusValue lipgloss.Style
	title       lipgloss.Style
}

func defaultTheme() theme {
	return theme{
		frame: lipgloss.NewStyle().
			Border(lipgloss.Border{
				Top:         "-",
				Bottom:      "-",
				Left:        "|",
				Right:       "|",
				TopLeft:     "+",
				TopRight:    "+",
				BottomLeft:  "+",
				BottomRight: "+",
			}).
			BorderForeground(lipgloss.Color("#5ef0ff")).
			Padding(0, 1),
		pane: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#e6fcff")).
			Background(lipgloss.Color("#041221")),
		status: lipgloss.NewStyle().
			Background(lipgloss.Color("#0a1f35")).
			Foreground(lipgloss.Color("#9bf0ff")).
			Padding(0, 1),
		statusKey: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#6df4c2")),
		statusValue: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#f6ff8d")),
		title: lipgloss.NewStyle().
			Foreground(lipgloss.Color("#7ad7ff")).
			Bold(true),
	}
}

type model struct {
	viewport    viewport.Model
	theme       theme
	ready       bool
	sessionName string
	windowTitle string
}

func newModel() model {
	t := defaultTheme()
	vp := viewport.New(0, 0)
	vp.SetContent(strings.TrimSpace(examplePaneText()))

	return model{
		viewport:    vp,
		theme:       t,
		sessionName: "session-alpha",
		windowTitle: "main",
	}
}

func (m model) Init() tea.Cmd {
	return tea.EnterAltScreen
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "ctrl+c", "q":
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		m.ready = true
		statusHeight := 1
		frameWidth, frameHeight := m.theme.frame.GetFrameSize()
		w := msg.Width - frameWidth
		h := msg.Height - frameHeight - statusHeight
		if w < 0 {
			w = 0
		}
		if h < 0 {
			h = 0
		}
		m.viewport.Width = w
		m.viewport.Height = h
	}

	var cmd tea.Cmd
	m.viewport, cmd = m.viewport.Update(msg)
	return m, cmd
}

func (m model) View() string {
	if !m.ready {
		return "booting retro-future shell..."
	}

	status := m.renderStatus()
	pane := m.theme.pane.Render(m.viewport.View())
	body := lipgloss.JoinVertical(lipgloss.Left, pane, status)

	return m.theme.frame.Render(body)
}

func (m model) renderStatus() string {
	segments := []string{
		m.theme.statusKey.Render("session") + ":" + m.theme.statusValue.Render(m.sessionName),
		m.theme.statusKey.Render("window") + ":" + m.theme.statusValue.Render(m.windowTitle),
		m.theme.statusKey.Render("mode") + ":" + m.theme.statusValue.Render("browse"),
	}
	return m.theme.status.Render(strings.Join(segments, "  "))
}

func examplePaneText() string {
	lines := []string{
		"cliops prototype",
		"",
		"Goals (milestone 1):",
		"- Render a single pane",
		"- Show a retro-styled status line",
		"- Handle resize events",
		"- Quit with q or ctrl+c",
		"",
		"Next milestones will add layout splits, PTY-backed panes,",
		"session/window management, and configurable keybindings.",
	}
	return strings.Join(lines, "\n")
}

func main() {
	p := tea.NewProgram(newModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Println("error:", err)
	}
}
