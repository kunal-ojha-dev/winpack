// Package main is the winpack entry point.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/choco"
	"winpack/internal/pkgmgr/scoop"
	"winpack/internal/pkgmgr/winget"
	"winpack/internal/ui"
)

func main() {
	pkgmgr.Register(winget.New)
	pkgmgr.Register(choco.New)
	pkgmgr.Register(scoop.New)

	m := ui.New()
	p := tea.NewProgram(&m)
	m.Attach(p)

	if _, err := p.Run(); err != nil {
		fmt.Printf("winpack: %v\n", err)
		os.Exit(1)
	}
}
