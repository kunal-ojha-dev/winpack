package ui

import (
	"context"
	"fmt"
	"sort"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// Tab identifies the active top-level view.
type Tab int

const (
	// TabInstalled lists packages installed by every manager.
	TabInstalled Tab = iota
	// TabSearch shows results for the current query.
	TabSearch
	// TabUpdates lists packages with a newer version available.
	TabUpdates
)

// ManagersMsg reports the package managers found during startup detection.
type ManagersMsg struct {
	Detected []pkgmgr.Detected
	Errs     []error
}

// InstalledMsg carries the merged result of every manager's Installed call.
type InstalledMsg struct {
	Packages []pkgmgr.Package
	Errs     []error
}

// SearchResultsMsg carries the merged result of every manager's Search call.
type SearchResultsMsg struct {
	Query    string
	Packages []pkgmgr.Package
	Errs     []error
}

// UpdatesMsg carries the merged result of every manager's Updates call.
type UpdatesMsg struct {
	Packages []pkgmgr.Package
	Errs     []error
}

// BulkOutcome reports one manager's bulk upgrade result.
type BulkOutcome struct {
	Manager string
	Err     error
	Skipped bool
}

// BulkDoneMsg reports the result of a bulk upgrade across every manager.
type BulkDoneMsg struct {
	Outcomes []BulkOutcome
}

// label returns the tab's display name.
func (t Tab) label() string {
	switch t {
	case TabSearch:
		return "Search"
	case TabUpdates:
		return "Updates"
	default:
		return "Installed"
	}
}

// next returns the tab after t, wrapping around at the end.
func (t Tab) next() Tab {
	return (t + 1) % 3
}

// detectCmd probes every registered manager without blocking the UI.
func detectCmd(ctx context.Context) tea.Cmd {
	return func() tea.Msg {
		detected, errs := pkgmgr.Available(ctx)
		return ManagersMsg{Detected: detected, Errs: errs}
	}
}

// loadInstalledCmd queries each manager in turn. v1 runs them sequentially so
// a slow manager cannot multiply its effect on startup; Task 26 parallelizes.
func loadInstalledCmd(ctx context.Context, managers []pkgmgr.Manager) tea.Cmd {
	return func() tea.Msg {
		msg := InstalledMsg{Packages: make([]pkgmgr.Package, 0)}
		for _, manager := range managers {
			pkgs, err := manager.Installed(ctx)
			if err != nil {
				msg.Errs = append(msg.Errs, fmt.Errorf("%s: %w", manager.Name(), err))
				continue
			}
			msg.Packages = append(msg.Packages, pkgs...)
		}
		msg.Packages = sortPackages(msg.Packages)
		return msg
	}
}

// searchCmd queries each manager for query.
func searchCmd(ctx context.Context, managers []pkgmgr.Manager, query string) tea.Cmd {
	return func() tea.Msg {
		msg := SearchResultsMsg{Query: query, Packages: make([]pkgmgr.Package, 0)}
		for _, manager := range managers {
			pkgs, err := manager.Search(ctx, query)
			if err != nil {
				msg.Errs = append(msg.Errs, fmt.Errorf("%s: %w", manager.Name(), err))
				continue
			}
			msg.Packages = append(msg.Packages, pkgs...)
		}
		msg.Packages = sortPackages(msg.Packages)
		return msg
	}
}

// loadUpdatesCmd queries each manager for packages with a newer version.
func loadUpdatesCmd(ctx context.Context, managers []pkgmgr.Manager) tea.Cmd {
	return func() tea.Msg {
		msg := UpdatesMsg{Packages: make([]pkgmgr.Package, 0)}
		for _, manager := range managers {
			pkgs, err := manager.Updates(ctx)
			if err != nil {
				msg.Errs = append(msg.Errs, fmt.Errorf("%s: %w", manager.Name(), err))
				continue
			}
			msg.Packages = append(msg.Packages, pkgs...)
		}
		msg.Packages = sortPackages(msg.Packages)
		return msg
	}
}

// bulkUpgradeCmd runs UpgradeAll on every manager that supports it, one after
// another. A failing manager is recorded and the next manager still runs.
func bulkUpgradeCmd(ctx context.Context, program *tea.Program, managers []pkgmgr.Manager) tea.Cmd {
	return func() tea.Msg {
		msg := BulkDoneMsg{Outcomes: make([]BulkOutcome, 0, len(managers))}

		for _, manager := range managers {
			bulk, ok := manager.(pkgmgr.BulkUpgrader)
			if !ok {
				msg.Outcomes = append(msg.Outcomes, BulkOutcome{
					Manager: manager.Name(),
					Skipped: true,
				})
				continue
			}

			writer := &lineWriter{source: manager.Name()}
			if program != nil {
				writer.send = program.Send
			}

			err := bulk.UpgradeAll(ctx, writer)
			writer.Flush()

			msg.Outcomes = append(msg.Outcomes, BulkOutcome{
				Manager: manager.Name(),
				Err:     err,
			})
		}

		return msg
	}
}

// sortPackages orders rows by display name, then by manager and id so the
// merged table is deterministic.
func sortPackages(pkgs []pkgmgr.Package) []pkgmgr.Package {
	sort.SliceStable(pkgs, func(i, j int) bool {
		if pkgs[i].Name != pkgs[j].Name {
			return pkgs[i].Name < pkgs[j].Name
		}
		if pkgs[i].Source != pkgs[j].Source {
			return pkgs[i].Source < pkgs[j].Source
		}
		return pkgs[i].ID < pkgs[j].ID
	})
	return pkgs
}
