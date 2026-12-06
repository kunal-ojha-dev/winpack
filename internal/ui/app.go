// Package ui renders the winpack terminal interface.
package ui

import (
	"context"
	"errors"
	"strings"

	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"winpack/internal/runner"
)

// LineMsg is one line of command output.
type LineMsg struct {
	Source string
	Text   string
}

// DoneMsg reports that a command finished.
type DoneMsg struct {
	Source string
	Err    error
}

// Model is the root Bubble Tea model.
type Model struct {
	program *tea.Program
	log     viewport.Model
	lines   []string
	status  string
	err     error
	cancel  context.CancelFunc
	running bool
}

// New returns the initial model.
func New() Model {
	return Model{
		log:    viewport.New(viewport.WithWidth(80), viewport.WithHeight(10)),
		status: "press v to run winget --version",
	}
}

// Attach connects the model to its program so streaming commands can send
// messages. Call it before Program.Run.
func (m *Model) Attach(program *tea.Program) {
	m.program = program
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case LineMsg:
		m.appendLine(msg.Text)
		return m, nil

	case DoneMsg:
		m.finish(msg)
		return m, nil
	}

	return m, nil
}

// View implements tea.Model.
func (m Model) View() tea.View {
	var b strings.Builder

	b.WriteString("winpack\n")
	b.WriteString(m.log.View())
	b.WriteString("\n")

	if m.err != nil {
		b.WriteString("error: " + m.err.Error() + "\n")
	}
	b.WriteString(m.status)
	b.WriteString("\nv run   esc cancel   q quit")

	return tea.NewView(b.String())
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "q", "ctrl+c":
		return m, tea.Quit

	case "v":
		if m.running {
			return m, nil
		}
		ctx, cancel := context.WithCancel(context.Background())
		m.cancel = cancel
		m.running = true
		m.err = nil
		m.status = "running: winget --version"
		return m, streamCmd(ctx, m.program, runner.Spec{
			Name: "winget",
			Args: []string{"--version"},
		}, "winget")

	case "esc":
		if m.cancel != nil {
			m.cancel()
			m.status = "cancelling"
		}
	}

	return m, nil
}

func (m *Model) resize(width, height int) {
	w := width
	if w < 1 {
		w = 1
	}
	h := height - 4
	if h < 1 {
		h = 1
	}
	m.log.SetWidth(w)
	m.log.SetHeight(h)
}

func (m *Model) finish(msg DoneMsg) {
	m.running = false
	m.cancel = nil

	switch {
	case msg.Err == nil:
		m.status = "done: " + msg.Source
	case errors.Is(msg.Err, context.Canceled):
		m.status = "cancelled: " + msg.Source
	default:
		m.err = msg.Err
		m.status = msg.Source + " failed"
	}
}
