package ui

import (
	"context"
	"errors"
	"time"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// searchTimeout bounds one manager's search so a slow CLI cannot hold the
// whole search open indefinitely. Other managers stream in as they finish.
const searchTimeout = 30 * time.Second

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
// gen ties the result to the load that produced it; zero is accepted as an
// unversioned result.
type InstalledMsg struct {
	Packages []pkgmgr.Package
	Errs     []error
	gen      int
}

// SearchResultsMsg carries the merged result of every manager's Search call.
// Progressive searches use SearchManagerMsg instead.
type SearchResultsMsg struct {
	Query    string
	Packages []pkgmgr.Package
	Errs     []error
	gen      int
}

// SearchManagerMsg reports one manager's contribution to a progressive search.
type SearchManagerMsg struct {
	Manager  string
	Query    string
	Packages []pkgmgr.Package
	Err      error
	gen      int
}

// UpdatesMsg carries the merged result of every manager's Updates call.
type UpdatesMsg struct {
	Packages []pkgmgr.Package
	Errs     []error
	gen      int
}

// BulkOutcome reports one manager's bulk upgrade result.
type BulkOutcome struct {
	Manager   string
	Err       error
	Skipped   bool
	Cancelled bool
}

// BulkDoneMsg reports the result of a bulk upgrade across every manager.
type BulkDoneMsg struct {
	Outcomes []BulkOutcome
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

// loadInstalledCmd queries every manager in parallel with per-manager
// timeouts in pkgmgr.InstalledAll. gen identifies the load generation so a
// superseded or cancelled result can be ignored.
func loadInstalledCmd(ctx context.Context, managers []pkgmgr.Manager, gen int) tea.Cmd {
	return func() tea.Msg {
		pkgs, errs := pkgmgr.InstalledAll(ctx, managers)
		return InstalledMsg{Packages: pkgs, Errs: errs, gen: gen}
	}
}

// searchManagerCmd queries one manager and reports its result independently.
func searchManagerCmd(ctx context.Context, manager pkgmgr.Manager, query string, gen int) tea.Cmd {
	return searchManagerCmdWithTimeout(ctx, manager, query, gen, searchTimeout)
}

// searchManagerCmdWithTimeout is searchManagerCmd with an injectable timeout
// for tests.
func searchManagerCmdWithTimeout(ctx context.Context, manager pkgmgr.Manager, query string, gen int, timeout time.Duration) tea.Cmd {
	return func() tea.Msg {
		probeCtx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		pkgs, err := manager.Search(probeCtx, query)
		if err != nil {
			err = &pkgmgr.ManagerError{Manager: manager.Name(), Err: err}
		}
		return SearchManagerMsg{
			Manager:  manager.Name(),
			Query:    query,
			Packages: pkgs,
			Err:      err,
			gen:      gen,
		}
	}
}

// loadUpdatesCmd queries every manager in parallel for packages with a newer
// version.
func loadUpdatesCmd(ctx context.Context, managers []pkgmgr.Manager, gen int) tea.Cmd {
	return func() tea.Msg {
		pkgs, errs := pkgmgr.UpdatesAll(ctx, managers)
		return UpdatesMsg{Packages: pkgs, Errs: errs, gen: gen}
	}
}

// bulkUpgradeCmd runs UpgradeAll on every manager that supports it, one after
// another. A failing manager is recorded and the next manager still runs, but
// cancellation stops the loop before the next manager starts and records the
// remaining managers as cancelled.
func bulkUpgradeCmd(ctx context.Context, program *tea.Program, managers []pkgmgr.Manager) tea.Cmd {
	return func() tea.Msg {
		msg := BulkDoneMsg{Outcomes: make([]BulkOutcome, 0, len(managers))}

		recordCancelled := func(remaining []pkgmgr.Manager) {
			for _, manager := range remaining {
				msg.Outcomes = append(msg.Outcomes, BulkOutcome{
					Manager:   manager.Name(),
					Cancelled: true,
				})
			}
		}

		for i, manager := range managers {
			if ctx.Err() != nil {
				recordCancelled(managers[i:])
				break
			}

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

			outcome := BulkOutcome{
				Manager: manager.Name(),
				Err:     err,
			}
			if err != nil && (errors.Is(err, context.Canceled) || ctx.Err() != nil) {
				outcome.Cancelled = true
			}
			msg.Outcomes = append(msg.Outcomes, outcome)

			if ctx.Err() != nil {
				recordCancelled(managers[i+1:])
				break
			}
		}

		return msg
	}
}
