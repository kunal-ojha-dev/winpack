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
	m.EnableBootClear()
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

	p := tea.NewProgram(&m, tea.WithFilter(ignoreInterrupt))
	m.Attach(p)
	final, runErr := p.Run()

	// Run may return for reasons other than the confirmed ctrl+q flow (for
	// example a panic, kill, or terminal error). Cancel and wait for tracked
	// work before closing the log file or saving settings.
	m.Shutdown()

	if logger != nil {
		if err := logger.Close(); err != nil {
			fmt.Fprintf(stderr, "winpack: close log: %v\n", err)
		}
	}

	settings := settingsToSave(final, &m)
	cfg.LastTab = settings.Tab
	cfg.SortKey = settings.SortKey
	cfg.Filter = settings.Filter
	cfg.ShowHelp = settings.ShowHelp
	if err := config.Save(cfg); err != nil {
		fmt.Fprintf(stderr, "winpack: save config: %v\n", err)
	}

	if runErr != nil {
		fmt.Fprintf(stderr, "winpack: %v\n", runErr)
		return 1
	}
	return 0
}

// ignoreInterrupt drops Bubble Tea's OS interrupt messages so ctrl+c cannot
// bypass exit confirmation. The only quit path is ctrl+q followed by confirm.
func ignoreInterrupt(_ tea.Model, msg tea.Msg) tea.Msg {
	if _, ok := msg.(tea.InterruptMsg); ok {
		return nil
	}
	return msg
}

// settingsToSave returns the preferences owned by the final model Bubble Tea
// returned from Run. Model.Update has a value receiver, so the startup *Model
// pointer still holds only the initial preferences after Run.
func settingsToSave(final tea.Model, fallback *ui.Model) ui.Settings {
	switch m := final.(type) {
	case ui.Model:
		return m.Settings()
	case *ui.Model:
		if m != nil {
			return m.Settings()
		}
	}
	return fallback.Settings()
}
