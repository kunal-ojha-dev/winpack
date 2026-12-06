// Package main is the winpack entry point.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/ui"
)

func main() {
	m := ui.New()
	p := tea.NewProgram(&m)
	m.Attach(p)

	if _, err := p.Run(); err != nil {
		fmt.Printf("winpack: %v\n", err)
		os.Exit(1)
	}
}
