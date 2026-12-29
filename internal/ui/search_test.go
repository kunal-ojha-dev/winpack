package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestResizeSizesHiddenSearchAndFilterInputs(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	want := m.width - 4

	if got := m.search.Width(); got != want {
		t.Fatalf("search input width after resize on Installed = %d, want %d", got, want)
	}
	if got := m.filterInput.Width(); got != want {
		t.Fatalf("filter input width after resize = %d, want %d", got, want)
	}
}

func TestSearchInputKeepsFullQueryAfterTabSwitch(t *testing.T) {
	m := workspaceReadyModel(t, 80, 24)
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	const query = "this-is-a-long-search-query"
	for _, r := range query {
		m = apply(t, m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}

	lay := m.workspaceLayout()
	lines := strings.Split(stripANSI(m.View().Content), "\n")
	if !strings.Contains(lines[lay.Command.Y], query) {
		t.Fatalf("search input clipped after switching tabs:\n%s", lines[lay.Command.Y])
	}
}

// delayedSearchManager returns its rows only after delay or context cancellation.
type delayedSearchManager struct {
	name  string
	delay time.Duration
	pkgs  []pkgmgr.Package
	err   error
}

func (m delayedSearchManager) Name() string { return m.name }
func (delayedSearchManager) Detect(context.Context) (pkgmgr.Info, error) {
	return pkgmgr.Info{}, nil
}
func (delayedSearchManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (m delayedSearchManager) Search(ctx context.Context, _ string) ([]pkgmgr.Package, error) {
	select {
	case <-time.After(m.delay):
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return m.pkgs, m.err
}
func (delayedSearchManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }
func (delayedSearchManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (delayedSearchManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (delayedSearchManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}

func TestSearchStreamsPerManagerResults(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{
		delayedSearchManager{name: "winget"},
		delayedSearchManager{name: "choco"},
	}
	m.tab = TabSearch
	m.lastQuery = "git"
	cmd := m.startSearch("git")
	if cmd == nil {
		t.Fatal("startSearch returned no command")
	}
	gen := m.loadGen

	m = apply(t, m, SearchManagerMsg{
		Manager:  "winget",
		Query:    "git",
		Packages: []pkgmgr.Package{{Name: "Git", ID: "Git.Git", Source: "winget"}},
		gen:      gen,
	})
	if len(m.results) != 1 || m.results[0].Source != "winget" {
		t.Fatalf("winget result was not shown immediately: %+v", m.results)
	}
	if !m.loading {
		t.Fatal("search should keep loading while choco is still running")
	}
	if _, pending := m.searching["choco"]; !pending {
		t.Fatalf("choco should remain marked searching, got %v", m.searching)
	}
	if strings.Contains(m.status, "results for") {
		t.Fatalf("status prematurely finished: %q", m.status)
	}

	m = apply(t, m, SearchManagerMsg{
		Manager: "choco",
		Query:   "git",
		Err:     &pkgmgr.ManagerError{Manager: "choco", Err: errors.New("boom")},
		gen:     gen,
	})
	if m.loading {
		t.Fatal("search should finish once every manager returns")
	}
	if len(m.results) != 1 {
		t.Fatalf("partial failure dropped winget rows: %+v", m.results)
	}
	if len(m.activeErrors()) != 1 || !strings.Contains(m.activeErrors()[0].Error(), "choco") {
		t.Fatalf("choco failure was not recorded: %v", m.activeErrors())
	}
	if !m.searched {
		t.Fatal("finished search should set searched")
	}
}

func TestSearchManagerStreamingDedupsAndKeepsEveryFailure(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{
		delayedSearchManager{name: "winget"},
		delayedSearchManager{name: "choco"},
		delayedSearchManager{name: "scoop"},
	}
	m.tab = TabSearch
	_ = m.startSearch("git")
	gen := m.loadGen
	git := pkgmgr.Package{Name: "Git", ID: "Git.Git", Source: "winget"}

	m = apply(t, m, SearchManagerMsg{
		Manager:  "winget",
		Query:    "git",
		Packages: []pkgmgr.Package{git, git},
		gen:      gen,
	})
	m = apply(t, m, SearchManagerMsg{
		Manager: "choco",
		Query:   "git",
		Err:     &pkgmgr.ManagerError{Manager: "choco", Err: errors.New("choco boom")},
		gen:     gen,
	})
	m = apply(t, m, SearchManagerMsg{
		Manager: "scoop",
		Query:   "git",
		Err:     &pkgmgr.ManagerError{Manager: "scoop", Err: errors.New("scoop boom")},
		gen:     gen,
	})

	if len(m.results) != 1 {
		t.Fatalf("streaming search should deduplicate rows, got %+v", m.results)
	}
	if m.loading || len(m.searching) != 0 {
		t.Fatalf("streaming search should finish after all managers: loading=%v searching=%v", m.loading, m.searching)
	}
	if len(m.activeErrors()) != 2 {
		t.Fatalf("want both manager failures, got %v", m.activeErrors())
	}
	if !m.searched || m.lastQuery != "git" {
		t.Fatalf("finished search state = searched:%v query:%q", m.searched, m.lastQuery)
	}
}

func TestStaleSearchManagerResultIsIgnored(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{delayedSearchManager{name: "winget"}}
	m.tab = TabSearch
	_ = m.startSearch("git")
	gen := m.loadGen
	_ = m.startSearch("vlc")

	m = apply(t, m, SearchManagerMsg{
		Manager:  "winget",
		Query:    "git",
		Packages: []pkgmgr.Package{{Name: "Git", Source: "winget"}},
		gen:      gen,
	})
	if len(m.results) != 0 {
		t.Fatalf("stale manager result leaked into new search: %+v", m.results)
	}
}

func TestSearchWithNoManagersFinishesWithoutLoading(t *testing.T) {
	m := New()
	m.tab = TabSearch
	m.search.SetValue("git")

	updated, cmd := m.runSearch()
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("search with no managers should not start async work")
	}
	if m.loading {
		t.Fatal("search with no managers left the loading spinner running")
	}
	if !m.searched || m.lastQuery != "git" {
		t.Fatalf("search with no managers did not finish: searched=%v query=%q", m.searched, m.lastQuery)
	}
	if len(m.searching) != 0 {
		t.Fatalf("search with no managers left pending managers: %v", m.searching)
	}
	if m.status != "no package managers detected" {
		t.Fatalf("status = %q, want no package managers detected", m.status)
	}

	m, _ = testPress(t, m, ctrlKey('q'))
	if plain := stripANSI(m.View().Content); strings.Contains(plain, "Work is still running") {
		t.Fatalf("idle exit confirmation reported phantom active work:\n%s", plain)
	}
}

func TestCancelledSearchClearsPendingManagers(t *testing.T) {
	start := func() (Model, tea.Cmd) {
		m := New()
		m.managers = []pkgmgr.Manager{
			delayedSearchManager{name: "winget", delay: 5 * time.Second},
			delayedSearchManager{name: "choco", delay: 5 * time.Second},
		}
		m.tab = TabSearch
		m.search.SetValue("git")
		updated, cmd := m.runSearch()
		return updated.(Model), cmd
	}
	runBatch := func(t *testing.T, cmd tea.Cmd) func() {
		t.Helper()
		msg := cmd()
		batch, ok := msg.(tea.BatchMsg)
		if !ok {
			t.Fatalf("search command returned %T, want tea.BatchMsg", msg)
		}
		var wg sync.WaitGroup
		for _, sub := range batch {
			if sub == nil {
				continue
			}
			wg.Add(1)
			go func(c tea.Cmd) {
				defer wg.Done()
				_ = c()
			}(sub)
		}
		return wg.Wait
	}

	t.Run("esc cancels", func(t *testing.T) {
		m, searchCmd := start()
		if len(m.searching) != 2 {
			t.Fatalf("search should mark both managers pending: %v", m.searching)
		}
		wait := runBatch(t, searchCmd)

		m, cmd := testPress(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
		if cmd != nil {
			t.Fatal("esc should not return a command while cancelling a search")
		}
		if m.loading || len(m.searching) != 0 {
			t.Fatalf("cancelled search left loading=%v searching=%v", m.loading, m.searching)
		}
		done := make(chan struct{})
		go func() {
			wait()
			close(done)
		}()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatal("cancelled search commands did not stop")
		}

		m, _ = testPress(t, m, ctrlKey('q'))
		if plain := stripANSI(m.View().Content); strings.Contains(plain, "Work is still running") {
			t.Fatalf("cancelled search left phantom active work:\n%s", plain)
		}
	})

	t.Run("new load supersedes", func(t *testing.T) {
		m, _ := start()
		if cmd := m.startInstalled(); cmd == nil {
			t.Fatal("startInstalled returned nil")
		}
		if len(m.searching) != 0 {
			t.Fatalf("superseded search left pending managers: %v", m.searching)
		}
	})
}

func TestSearchManagerTimesOutPerManager(t *testing.T) {
	cmd := searchManagerCmdWithTimeout(context.Background(), delayedSearchManager{
		name:  "slow",
		delay: time.Second,
		pkgs:  []pkgmgr.Package{{Name: "Late", Source: "slow"}},
	}, "git", 0, 20*time.Millisecond)

	start := time.Now()
	msg, ok := cmd().(SearchManagerMsg)
	if !ok {
		t.Fatalf("want SearchManagerMsg, got %T", cmd())
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("search timeout was not enforced; elapsed %v", elapsed)
	}
	if !errors.Is(msg.Err, context.DeadlineExceeded) {
		t.Fatalf("want deadline exceeded, got %v", msg.Err)
	}
	if len(msg.Packages) != 0 {
		t.Fatalf("timed-out manager returned rows: %+v", msg.Packages)
	}
}
