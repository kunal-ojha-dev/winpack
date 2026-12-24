// Package main is the winpack entry point.
package main

import (
	"fmt"
	"os"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/config"
	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/choco"
	"winpack/internal/pkgmgr/scoop"
	"winpack/internal/pkgmgr/store"
	"winpack/internal/pkgmgr/winget"
	"winpack/internal/ui"
)

func main() {
	pkgmgr.Register(winget.New)
	pkgmgr.Register(choco.New)
	pkgmgr.Register(scoop.New)
	pkgmgr.Register(store.New)

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "winpack: config: %v\n", err)
	}
	if cfg.Warning != "" {
		fmt.Fprintf(os.Stderr, "winpack: %s\n", cfg.Warning)
	}

	m := ui.New()
	m.ApplySettings(ui.Settings{
		Tab:      cfg.LastTab,
		SortKey:  cfg.SortKey,
		Filter:   cfg.Filter,
		ShowHelp: cfg.ShowHelp,
	})

	logger, err := ui.NewLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "winpack: %v\n", err)
	} else {
		m.SetLogger(logger)
	}

	p := tea.NewProgram(&m)
	m.Attach(p)
	_, runErr := p.Run()

	if logger != nil {
		_ = logger.Close()
	}

	settings := m.Settings()
	cfg.LastTab = settings.Tab
	cfg.SortKey = settings.SortKey
	cfg.Filter = settings.Filter
	cfg.ShowHelp = settings.ShowHelp
	if err := config.Save(cfg); err != nil {
		fmt.Fprintf(os.Stderr, "winpack: save config: %v\n", err)
	}

	if runErr != nil {
		fmt.Printf("winpack: %v\n", runErr)
		os.Exit(1)
	}
}
