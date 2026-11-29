// Package main is the winpack entry point.
package main

import (
	"fmt"
	"os"
	"os/exec"

	tea "charm.land/bubbletea/v2"
)

type model struct {
	managers []string
	err      error
}

type detectionMsg struct {
	found []string
	err   error
}

func detectManagers() tea.Msg {
	candidates := []string{"winget", "choco", "scoop"}
	var found []string

	for _, name := range candidates {
		if _, err := exec.LookPath(name); err == nil {
			found = append(found, name)
		}
	}

	return detectionMsg{found: found, err: nil}
}

func (m model) Init() tea.Cmd {
	return detectManagers
}

func (m model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyPressMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			return m, tea.Quit
		}

	case detectionMsg:
		m.managers = msg.found
		m.err = msg.err
		return m, nil
	}

	return m, nil
}

func (m model) View() tea.View {
	var content string

	if m.err != nil {
		content = fmt.Sprintf("Error detecting package managers: %v\n", m.err)
	} else if len(m.managers) == 0 {
		content = "No package manager found"
	} else {
		content = "Package managers found:\n"

		for _, mgr := range m.managers {
			content += fmt.Sprintf("%s\n", mgr)
		}
	}

	content += "\nPress q to quit."
	return tea.NewView(content)
}

func main() {
	p := tea.NewProgram(model{})
	if _, err := p.Run(); err != nil {
		fmt.Printf("there is an error: %v\n", err)
		os.Exit(1)
	}
}
