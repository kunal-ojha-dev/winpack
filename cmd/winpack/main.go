// Package main is the winpack entry point.
package main

import (
	"flag"
	"fmt"
	"io"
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
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

// run executes winpack with args and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("winpack", flag.ContinueOnError)
	flags.SetOutput(stderr)
	showVersion := flags.Bool("version", false, "print the version and exit")
	if err := flags.Parse(args); err != nil {
		return 2
	}
	if *showVersion {
		fmt.Fprintln(stdout, versionString())
		return 0
	}

	pkgmgr.Register(winget.New)
	pkgmgr.Register(choco.New)
	pkgmgr.Register(scoop.New)
	pkgmgr.Register(store.New)

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(stderr, "winpack: config: %v\n", err)
	}
	if cfg.Warning != "" {
		fmt.Fprintf(stderr, "winpack: %s\n", cfg.Warning)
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
		fmt.Fprintf(stderr, "winpack: %v\n", err)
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
		fmt.Fprintf(stderr, "winpack: save config: %v\n", err)
	}

	if runErr != nil {
		fmt.Fprintf(stdout, "winpack: %v\n", runErr)
		return 1
	}
	return 0
}
