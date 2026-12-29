package ui

import (
	"context"
	"errors"
	"io"
	"strings"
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
