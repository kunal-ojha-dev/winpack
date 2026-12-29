package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// failingSearchManager lets a test tag returned rows so stale and fresh load
// results can be told apart.
type taggedManager struct {
	name      string
	installed []pkgmgr.Package
	search    []pkgmgr.Package
	err       error
	queries   *[]string
}

func (m taggedManager) Name() string { return m.name }
func (taggedManager) Detect(context.Context) (pkgmgr.Info, error) {
	return pkgmgr.Info{}, nil
}
func (m taggedManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return m.installed, m.err
}
func (m taggedManager) Search(_ context.Context, query string) ([]pkgmgr.Package, error) {
	if m.queries != nil {
		*m.queries = append(*m.queries, query)
	}
	return m.search, m.err
}
func (taggedManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }
func (taggedManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (taggedManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (taggedManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}

func TestFailedRefreshKeepsPreviousRows(t *testing.T) {
	errBoom := errors.New("boom")

	t.Run("installed", func(t *testing.T) {
		m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
		m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget", Installed: true,
		}}})

		// Shape produced by pkgmgr.InstalledAll when every manager fails:
		// non-nil empty package slice plus errors.
		cmd := loadInstalledCmd(context.Background(), []pkgmgr.Manager{
			taggedManager{name: "winget", err: errBoom},
		}, 0)
		msg, ok := cmd().(InstalledMsg)
		if !ok {
			t.Fatalf("want InstalledMsg, got %T", cmd())
		}
		if msg.Packages == nil {
			t.Fatal("test setup: loader should return a non-nil empty slice")
		}
		m = apply(t, m, msg)

		if len(m.packages) != 1 || m.packages[0].Name != "Git" {
			t.Fatalf("failed refresh dropped previous rows: %+v", m.packages)
		}
		view := m.View().Content
		if !strings.Contains(view, "Git") || !strings.Contains(view, "boom") {
			t.Fatalf("view should keep rows and show the error:\n%s", view)
		}
		if got := m.state(); got != StateReady {
			t.Fatalf("state = %v, want StateReady with rows kept", got)
		}
	})

	t.Run("search", func(t *testing.T) {
		m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
		m = apply(t, m, SearchResultsMsg{Query: "git", Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Source: "winget",
		}}})

		m = apply(t, m, SearchResultsMsg{
			Query:    "git",
			Packages: []pkgmgr.Package{},
			Errs:     []error{errBoom},
		})

		if len(m.results) != 1 || m.results[0].Name != "Git" {
			t.Fatalf("failed search refresh dropped previous results: %+v", m.results)
		}
	})

	t.Run("updates", func(t *testing.T) {
		m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})
		m = apply(t, m, UpdatesMsg{Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
			Source: "winget", Installed: true, Outdated: true,
		}}})

		m = apply(t, m, UpdatesMsg{
			Packages: []pkgmgr.Package{},
			Errs:     []error{errBoom},
		})

		if len(m.updates) != 1 || m.updates[0].Name != "Git" {
			t.Fatalf("failed updates refresh dropped previous updates: %+v", m.updates)
		}
	})
}

func TestCancelledLoadIgnoresLateResult(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name: "Git", ID: "Git.Git", Source: "winget", Installed: true,
	}}})

	ctx, gen := m.beginLoad(TabInstalled, "loading installed packages…")
	if ctx.Err() != nil {
		t.Fatal("fresh load context should be live")
	}
	oldCmd := loadInstalledCmd(ctx, []pkgmgr.Manager{
		taggedManager{name: "winget", err: context.Canceled},
	}, gen)

	// User cancels with esc before the old goroutine posts its message.
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.loading {
		t.Fatal("esc should stop the loading indicator")
	}
	if ctx.Err() == nil {
		t.Fatal("esc should cancel the in-flight load context")
	}

	// The late result must not clear newer state or surface a cancellation
	// error as a failure.
	m = apply(t, m, oldCmd())
	if len(m.activeErrors()) != 0 {
		t.Fatalf("late cancelled result set errors: %v", m.activeErrors())
	}
	if strings.Contains(m.status, "failed") {
		t.Fatalf("late cancelled result changed status to %q", m.status)
	}
	if len(m.packages) != 1 {
		t.Fatalf("late cancelled result dropped rows: %+v", m.packages)
	}
	if m.loading {
		t.Fatal("late result should not flip a non-loading model back to loading")
	}
}

func TestStaleLoadDoesNotOverwriteNewerLoad(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}

	ctxOld, genOld := m.beginLoad(TabInstalled, "loading old")
	oldCmd := loadInstalledCmd(ctxOld, []pkgmgr.Manager{
		taggedManager{name: "winget", installed: []pkgmgr.Package{{
			Name: "Old", ID: "old", Source: "winget", Installed: true,
		}}},
	}, genOld)

	ctxNew, genNew := m.beginLoad(TabInstalled, "loading new")
	newCmd := loadInstalledCmd(ctxNew, []pkgmgr.Manager{
		taggedManager{name: "winget", installed: []pkgmgr.Package{{
			Name: "New", ID: "new", Source: "winget", Installed: true,
		}}},
	}, genNew)

	if ctxOld.Err() == nil {
		t.Fatal("starting a newer load should cancel the older one")
	}

	// Older result arrives first; it must be ignored while the newer load is
	// still in flight.
	m = apply(t, m, oldCmd())
	if len(m.packages) != 0 {
		t.Fatalf("stale load overwrote rows: %+v", m.packages)
	}
	if !m.loading {
		t.Fatal("stale load cleared the current loading indicator")
	}

	m = apply(t, m, newCmd())
	if len(m.packages) != 1 || m.packages[0].Name != "New" {
		t.Fatalf("fresh load result was not applied: %+v", m.packages)
	}
	if m.loading {
		t.Fatal("fresh load should finish loading")
	}
}

func TestSearchFocusedEscExitsEditing(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	if m.tab != TabSearch || !m.search.Focused() {
		t.Fatal("tab should focus the search input")
	}
	m.lastQuery = "git"
	m.search.SetValue("gith")

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.search.Focused() {
		t.Fatal("esc should blur the focused search input")
	}
	if !m.table.Focused() {
		t.Fatal("esc should return focus to the results table")
	}
	if got := m.search.Value(); got != "git" {
		t.Fatalf("esc should restore the last committed query, got %q", got)
	}
}

func TestOpDoneOnSearchTabRerunsLastQuery(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{taggedManager{name: "winget"}}
	m = apply(t, m, SearchResultsMsg{Query: "git", Packages: []pkgmgr.Package{{
		Name: "Git", ID: "Git.Git", Source: "winget",
	}}})
	m.tab = TabSearch
	m.refreshTable()

	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: m.managers[0],
		Package: pkgmgr.Package{ID: "Git.Git", Source: "winget"},
	}
	updated, cmd := m.Update(OpDoneMsg{Op: op})
	m = updated.(Model)

	if cmd == nil || !m.loading {
		t.Fatal("finished operation should refresh the search results")
	}
	if !strings.Contains(m.status, "searching for git") {
		t.Fatalf("refresh should re-run the last query, status = %q", m.status)
	}
}

func TestViewFitsTerminalHeightAcrossStates(t *testing.T) {
	baseReady := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
			Source: "winget", Installed: true, Outdated: true,
		}}})
		return m
	}

	views := []struct {
		name string
		make func() Model
	}{
		{"ready", baseReady},
		{"loading", func() Model {
			base := baseReady()
			_, _ = base.beginLoad(TabInstalled, "loading")
			return base
		}},
		{"error", func() Model {
			m := baseReady()
			m.setTabErrors(TabInstalled, []error{errors.New("boom"), errors.New("kaboom")})
			return m
		}},
		{"confirm", func() Model {
			m := baseReady()
			return apply(t, m, ConfirmMsg{Op: pkgmgr.Op{
				Kind:         pkgmgr.OpInstall,
				Manager:      m.managers[0],
				Package:      pkgmgr.Package{ID: "Git.Git", Source: "winget"},
				Args:         []string{"install", "--id", "Git.Git", "-e"},
				UseElevation: true,
			}})
		}},
		{"summary", func() Model {
			m := baseReady()
			m.summary = []BulkOutcome{
				{Manager: "winget"},
				{Manager: "choco", Err: errors.New("boom")},
				{Manager: "scoop", Skipped: true},
			}
			m.showSummary = true
			return m
		}},
		{"help", func() Model {
			m := baseReady()
			m = apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
			return m
		}},
		{"exit confirm", func() Model {
			m := baseReady()
			m.confirmExit = true
			return m
		}},
		{"exiting", func() Model {
			m := baseReady()
			m.exiting = true
			return m
		}},
		{"bulk confirm", func() Model {
			m := baseReady()
			m.bulkConfirm = true
			return m
		}},
		{"search", func() Model {
			m := baseReady()
			m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
			m.search.SetValue("git")
			return m
		}},
		{"filter", func() Model {
			m := baseReady()
			m = apply(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
			return m
		}},
	}

	for _, view := range views {
		for _, size := range []struct{ w, h int }{
			{40, 5},
			{40, 8},
			{80, 16},
			{100, 24},
			{120, 50},
		} {
			m := view.make()
			m = apply(t, m, tea.WindowSizeMsg{Width: size.w, Height: size.h})
			rendered := m.View().Content
			if rendered == "" {
				t.Fatalf("%s view at %dx%d is empty", view.name, size.w, size.h)
			}
			lines := strings.Count(rendered, "\n") + 1
			if lines > size.h {
				t.Fatalf("%s view at %dx%d rendered %d lines, want <= %d:\n%s",
					view.name, size.w, size.h, lines, size.h, rendered)
			}
		}
	}
}

func TestWorkspaceLayoutBudgetsChromeStrips(t *testing.T) {
	m := layoutTestModel()

	plain := m.workspaceLayout()
	if plain.Breakpoint != BreakpointMedium {
		t.Fatalf("default 80x24 breakpoint = %v, want medium", plain.Breakpoint)
	}
	if plain.Command != (Rect{}) || plain.Notice != (Rect{}) {
		t.Fatalf("plain workspace should have no strips: command=%+v notice=%+v", plain.Command, plain.Notice)
	}
	if plain.Table.Height+plain.Activity.Height != 21 {
		t.Fatalf("plain body = %d, want 21", plain.Table.Height+plain.Activity.Height)
	}

	m.tab = TabSearch
	search := m.workspaceLayout()
	assertRect(t, "search command strip", search.Command, Rect{0, 2, 80, 1})
	if search.Table.Height+search.Activity.Height != plain.Table.Height+plain.Activity.Height-1 {
		t.Fatalf("search strip not budgeted: plain=%d search=%d",
			plain.Table.Height+plain.Activity.Height, search.Table.Height+search.Activity.Height)
	}

	m.filterQuery = "git"
	filtered := m.workspaceLayout()
	assertRect(t, "shared command strip", filtered.Command, search.Command)
	if filtered.Table.Height+filtered.Activity.Height != search.Table.Height+search.Activity.Height {
		t.Fatalf("filter reused the command strip but changed the body: search=%d filter=%d",
			search.Table.Height+search.Activity.Height, filtered.Table.Height+filtered.Activity.Height)
	}

	m.setTabErrors(TabSearch, []error{errors.New("boom")})
	noticed := m.workspaceLayout()
	assertRect(t, "notice strip", noticed.Notice, Rect{0, 3, 80, 1})
	if noticed.Table.Height+noticed.Activity.Height != filtered.Table.Height+filtered.Activity.Height-1 {
		t.Fatalf("notice strip not budgeted: filtered=%d noticed=%d",
			filtered.Table.Height+filtered.Activity.Height, noticed.Table.Height+noticed.Activity.Height)
	}
}
