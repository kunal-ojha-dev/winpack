package ui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func installedWithRows(t *testing.T, managers []pkgmgr.Manager, rows ...pkgmgr.Package) Model {
	t.Helper()
	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
	m.managers = managers
	return apply(t, m, InstalledMsg{Packages: rows})
}

func findPackage(rows []pkgmgr.Package, source, id string) (pkgmgr.Package, bool) {
	for _, row := range rows {
		if row.Source == source && row.ID == id {
			return row, true
		}
	}
	return pkgmgr.Package{}, false
}

func TestPartialFailureKeepsRowsForFailedManager(t *testing.T) {
	oldGit := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true,
	}
	oldArke := pkgmgr.Package{
		Name: "arke", ID: "arke", Version: "1.0.0", Source: "scoop", Installed: true,
	}
	freshArke := pkgmgr.Package{
		Name: "arke", ID: "arke", Version: "2.0.0", Source: "scoop", Installed: true,
	}
	freshGit := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.56.1", Source: "winget", Installed: true,
	}

	t.Run("winget fails and scoop succeeds", func(t *testing.T) {
		managers := []pkgmgr.Manager{
			taggedManager{name: "winget", err: errors.New("exit status 0x8a150001")},
			taggedManager{name: "scoop", installed: []pkgmgr.Package{freshArke}},
		}
		m := installedWithRows(t, managers, oldGit, oldArke)

		msg, ok := loadInstalledCmd(context.Background(), managers, 0)().(InstalledMsg)
		if !ok {
			t.Fatal("want InstalledMsg")
		}
		m = apply(t, m, msg)

		if len(m.packages) != 2 {
			t.Fatalf("want old winget row plus fresh scoop row, got %+v", m.packages)
		}
		git, ok := findPackage(m.packages, "winget", "Git.Git")
		if !ok || git.Version != "2.55.0" {
			t.Fatalf("failed manager's previous row should survive, got %+v", m.packages)
		}
		arke, ok := findPackage(m.packages, "scoop", "arke")
		if !ok || arke.Version != "2.0.0" {
			t.Fatalf("successful manager's fresh row should replace the old one, got %+v", m.packages)
		}
		if !m.installedStale {
			t.Fatal("partial failure should keep installed stale so revisiting retries")
		}
		if got := m.state(); got != StateReady {
			t.Fatalf("state = %v, want StateReady with rows kept", got)
		}
	})

	t.Run("scoop fails and winget succeeds", func(t *testing.T) {
		managers := []pkgmgr.Manager{
			taggedManager{name: "winget", installed: []pkgmgr.Package{freshGit}},
			taggedManager{name: "scoop", err: errors.New("scoop: boom")},
		}
		m := installedWithRows(t, managers, oldGit, oldArke)

		msg, ok := loadInstalledCmd(context.Background(), managers, 0)().(InstalledMsg)
		if !ok {
			t.Fatal("want InstalledMsg")
		}
		m = apply(t, m, msg)

		if len(m.packages) != 2 {
			t.Fatalf("want fresh winget row plus old scoop row, got %+v", m.packages)
		}
		git, ok := findPackage(m.packages, "winget", "Git.Git")
		if !ok || git.Version != "2.56.1" {
			t.Fatalf("successful manager's fresh row should replace the old one, got %+v", m.packages)
		}
		arke, ok := findPackage(m.packages, "scoop", "arke")
		if !ok || arke.Version != "1.0.0" {
			t.Fatalf("failed manager's previous row should survive, got %+v", m.packages)
		}
	})

	t.Run("all managers succeed empty clears rows", func(t *testing.T) {
		managers := []pkgmgr.Manager{
			taggedManager{name: "winget"},
			taggedManager{name: "scoop"},
		}
		m := installedWithRows(t, managers, oldGit, oldArke)

		msg, ok := loadInstalledCmd(context.Background(), managers, 0)().(InstalledMsg)
		if !ok {
			t.Fatal("want InstalledMsg")
		}
		if msg.Packages == nil {
			t.Fatal("test setup: loader should return a non-nil empty slice")
		}
		m = apply(t, m, msg)

		if len(m.packages) != 0 {
			t.Fatalf("successful empty load should clear rows, got %+v", m.packages)
		}
		if m.installedStale {
			t.Fatal("successful load should clear installed stale")
		}
	})

	t.Run("unattributed error keeps previous rows", func(t *testing.T) {
		m := installedWithRows(t, nil, oldGit, oldArke)

		m = apply(t, m, InstalledMsg{
			Packages: []pkgmgr.Package{freshGit},
			Errs:     []error{errors.New("unattributed")},
		})

		if len(m.packages) != 2 {
			t.Fatalf("unattributed error should conservatively keep previous rows, got %+v", m.packages)
		}
		if git, ok := findPackage(m.packages, "winget", "Git.Git"); !ok || git.Version != "2.56.1" {
			t.Fatalf("fresh rows should still replace matching old rows, got %+v", m.packages)
		}
		if arke, ok := findPackage(m.packages, "scoop", "arke"); !ok || arke.Version != "1.0.0" {
			t.Fatalf("previous unattributed rows should survive, got %+v", m.packages)
		}
	})
}

func TestPartialFailureKeepsUpdateRowsAndStreamsSuccessfulSearchRows(t *testing.T) {
	oldWinget := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true, Outdated: true,
	}
	oldScoop := pkgmgr.Package{
		Name: "arke", ID: "arke", Version: "1.0.0", Source: "scoop", Installed: true, Outdated: true,
	}
	freshWinget := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.56.1", Source: "winget", Installed: true, Outdated: true,
	}
	scoopErr := &pkgmgr.ManagerError{Manager: "scoop", Err: errors.New("boom")}

	t.Run("search", func(t *testing.T) {
		m := New()
		m.managers = []pkgmgr.Manager{
			taggedManager{name: "winget"},
			taggedManager{name: "scoop"},
		}
		m.tab = TabSearch
		m.results = []pkgmgr.Package{oldWinget, oldScoop}
		_ = m.startSearch("git")
		gen := m.loadGen

		m = apply(t, m, SearchManagerMsg{
			Manager:  "winget",
			Query:    "git",
			Packages: []pkgmgr.Package{freshWinget},
			gen:      gen,
		})
		m = apply(t, m, SearchManagerMsg{
			Manager: "scoop",
			Query:   "git",
			Err:     scoopErr,
			gen:     gen,
		})

		if len(m.results) != 1 {
			t.Fatalf("want only the fresh winget result, got %+v", m.results)
		}
		if git, ok := findPackage(m.results, "winget", "Git.Git"); !ok || git.Version != "2.56.1" {
			t.Fatalf("fresh winget row not applied: %+v", m.results)
		}
		if _, ok := findPackage(m.results, "scoop", "arke"); ok {
			t.Fatalf("new search kept an old row for a failed manager: %+v", m.results)
		}
		if len(m.activeErrors()) != 1 || !strings.Contains(m.activeErrors()[0].Error(), "scoop") {
			t.Fatalf("scoop failure was not recorded: %v", m.activeErrors())
		}
	})

	t.Run("updates", func(t *testing.T) {
		m := apply(t, New(), UpdatesMsg{Packages: []pkgmgr.Package{oldWinget, oldScoop}})
		m = apply(t, m, UpdatesMsg{
			Packages: []pkgmgr.Package{freshWinget},
			Errs:     []error{scoopErr},
		})

		if len(m.updates) != 2 {
			t.Fatalf("want fresh winget update and old scoop update, got %+v", m.updates)
		}
		if git, ok := findPackage(m.updates, "winget", "Git.Git"); !ok || git.Version != "2.56.1" {
			t.Fatalf("fresh winget update not applied: %+v", m.updates)
		}
		if arke, ok := findPackage(m.updates, "scoop", "arke"); !ok || arke.Version != "1.0.0" {
			t.Fatalf("old scoop update should survive: %+v", m.updates)
		}
	})
}

func TestWriteOnUpdatesReloadsInstalledWhenTabbedTo(t *testing.T) {
	row := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
		Source: "winget", Installed: true, Outdated: true,
	}
	manager := taggedManager{name: "winget"}
	m := installedWithRows(t, []pkgmgr.Manager{manager}, row)
	m.tab = TabUpdates
	m.updatesLoaded = true
	m.loading = false
	op := pkgmgr.Op{Kind: pkgmgr.OpUpgrade, Manager: manager, Package: row}

	updated, cmd := m.Update(OpDoneMsg{Op: op})
	m = updated.(Model)
	if cmd == nil || !m.loading {
		t.Fatal("finished update should refresh the active Updates tab")
	}
	if m.loadTab != TabUpdates {
		t.Fatalf("active load tab = %v, want Updates", m.loadTab)
	}
	if !m.installedStale {
		t.Fatal("any write should mark installed packages stale")
	}

	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if m.tab != TabInstalled {
		t.Fatalf("tab = %v, want Installed", m.tab)
	}
	if cmd == nil {
		t.Fatal("tabbing to stale Installed should start a reload")
	}
	if !m.loading || m.loadTab != TabInstalled {
		t.Fatalf("load tab = %v loading=%v, want Installed", m.loadTab, m.loading)
	}
	if !strings.HasPrefix(m.status, "loading installed packages") {
		t.Fatalf("unexpected status: %q", m.status)
	}

	fresh := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.56.1", Source: "winget", Installed: true,
	}
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{fresh}})
	if m.installedStale {
		t.Fatal("successful installed load should clear stale")
	}
}

func TestInstallOnSearchMarksInstalledForReload(t *testing.T) {
	row := pkgmgr.Package{
		Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true,
	}
	manager := taggedManager{name: "winget"}
	m := installedWithRows(t, []pkgmgr.Manager{manager}, row)
	m.tab = TabSearch
	m.lastQuery = "git"
	m.results = []pkgmgr.Package{{Name: "Git", ID: "Git.Git", Source: "winget"}}
	op := pkgmgr.Op{Kind: pkgmgr.OpInstall, Manager: manager, Package: row}

	updated, cmd := m.Update(OpDoneMsg{Op: op})
	m = updated.(Model)
	if cmd == nil || m.loadTab != TabSearch {
		t.Fatal("finished install on Search should re-run the last query")
	}
	if !m.installedStale {
		t.Fatal("install on Search should mark installed packages stale")
	}

	m.updatesLoaded = true
	updated, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if m.tab != TabUpdates {
		t.Fatalf("tab = %v, want Updates", m.tab)
	}
	updated, cmd = m.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m = updated.(Model)
	if m.tab != TabInstalled {
		t.Fatalf("tab = %v, want Installed", m.tab)
	}
	if cmd == nil || !m.loading || m.loadTab != TabInstalled {
		t.Fatalf("tabbing to Installed after a search install should load it (loading=%v tab=%v)",
			m.loading, m.loadTab)
	}
}

func TestTabSwitchStartsLoadAndCancelsOtherTabLoad(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
	ctx, _ := m.beginLoad(TabInstalled, "loading installed packages…")

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab}) // Installed -> Search
	if m.tab != TabSearch {
		t.Fatalf("tab = %v, want Search", m.tab)
	}
	if ctx.Err() != nil {
		t.Fatal("switching to Search should leave the installed load running")
	}

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab}) // Search -> Updates
	if m.tab != TabUpdates {
		t.Fatalf("tab = %v, want Updates", m.tab)
	}
	if ctx.Err() == nil {
		t.Fatal("switching to Updates should cancel the other tab's in-flight load")
	}
	if !m.loading || m.loadTab != TabUpdates {
		t.Fatalf("load tab = %v loading=%v, want Updates", m.loadTab, m.loading)
	}
	if !strings.HasPrefix(m.status, "checking for updates") {
		t.Fatalf("unexpected status: %q", m.status)
	}
}
