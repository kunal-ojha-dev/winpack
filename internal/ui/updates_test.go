package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

type bulkManager struct {
	name  string
	err   error
	calls atomic.Int32
}

func (b *bulkManager) Name() string { return b.name }

func (*bulkManager) Detect(context.Context) (pkgmgr.Info, error) { return pkgmgr.Info{}, nil }
func (*bulkManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*bulkManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*bulkManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }
func (*bulkManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (*bulkManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (*bulkManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}

func (b *bulkManager) UpgradeAll(_ context.Context, out io.Writer) error {
	b.calls.Add(1)
	_, _ = fmt.Fprintln(out, "upgrading "+b.name)
	return b.err
}

func TestUpdatesTabMarksOutdatedRows(t *testing.T) {
	outdated := pkgmgr.Package{
		Name: "git", ID: "git", Version: "2.45.1", Latest: "2.46.0",
		Source: "scoop", Installed: true, Outdated: true,
	}
	current := pkgmgr.Package{
		Name: "7zip", ID: "7zip", Version: "24.09",
		Source: "scoop", Installed: true,
	}

	m := apply(t, New(), InstalledMsg{Packages: []pkgmgr.Package{outdated, current}})

	rows := m.table.Rows()
	if len(rows) != 2 {
		t.Fatalf("want 2 installed rows, got %d", len(rows))
	}
	for _, row := range rows {
		marked := strings.Contains(row[3], "↑")
		switch row[0] {
		case "git":
			if !marked {
				t.Fatalf("outdated installed row is not marked: %v", row)
			}
		case "7zip":
			if marked {
				t.Fatalf("current installed row must not be marked outdated: %v", row)
			}
		}
	}

	m = apply(t, m, UpdatesMsg{Packages: []pkgmgr.Package{outdated, current}})
	m.tab = TabUpdates
	m.refreshTable()

	if len(m.updates) != 1 || m.updates[0].Name != "git" {
		t.Fatalf("updates tab should contain only outdated rows, got %+v", m.updates)
	}
	rows = m.table.Rows()
	if len(rows) != 1 {
		t.Fatalf("want 1 update row, got %d: %v", len(rows), rows)
	}
	if !strings.Contains(rows[0][3], "↑") {
		t.Fatalf("updates row is not marked outdated: %v", rows[0])
	}
	if !strings.Contains(m.View().Content, "↑") {
		t.Fatalf("view does not mark the outdated row:\n%s", m.View().Content)
	}
}

func TestBulkUpgradeContinuesAfterFailure(t *testing.T) {
	first := &bulkManager{name: "one", err: errors.New("boom")}
	second := &bulkManager{name: "two"}

	cmd := bulkUpgradeCmd(context.Background(), nil, []pkgmgr.Manager{first, second})
	msg, ok := cmd().(BulkDoneMsg)
	if !ok {
		t.Fatalf("want BulkDoneMsg, got %T", cmd())
	}

	if first.calls.Load() != 1 || second.calls.Load() != 1 {
		t.Fatalf("every manager must run once: first=%d second=%d",
			first.calls.Load(), second.calls.Load())
	}
	if len(msg.Outcomes) != 2 {
		t.Fatalf("want 2 outcomes, got %+v", msg.Outcomes)
	}
	if msg.Outcomes[0].Manager != "one" || !errors.Is(msg.Outcomes[0].Err, first.err) {
		t.Fatalf("unexpected first outcome: %+v", msg.Outcomes[0])
	}
	if msg.Outcomes[1].Manager != "two" || msg.Outcomes[1].Err != nil {
		t.Fatalf("unexpected second outcome: %+v", msg.Outcomes[1])
	}
}

func TestBulkUpgradeSummarizesResults(t *testing.T) {
	first := &bulkManager{name: "one", err: errors.New("boom")}
	second := &bulkManager{name: "two"}

	m := New()
	m.managers = []pkgmgr.Manager{first, second}

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'U', Text: "U"})
	m = updated.(Model)
	if cmd != nil || !m.bulkConfirm || m.running {
		t.Fatal("U should open the upgrade-all confirmation without starting work")
	}
	confirm := stripANSI(m.View().Content)
	for _, want := range []string{
		"Upgrade all packages", "one", "two", "unattended",
		"administrator rights (UAC)", "y / enter upgrade all", "esc / n cancel",
	} {
		if !strings.Contains(confirm, want) {
			t.Fatalf("upgrade-all confirmation missing %q:\n%s", want, confirm)
		}
	}
	if first.calls.Load() != 0 || second.calls.Load() != 0 {
		t.Fatal("opening the upgrade-all confirmation must not run upgrades")
	}

	updated, cmd = m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updated.(Model)
	if cmd == nil || !m.running || m.bulkConfirm {
		t.Fatal("confirming should start the bulk upgrade")
	}

	m = apply(t, m, cmd())
	if !m.showSummary {
		t.Fatal("bulk upgrade finish should open the summary overlay")
	}

	view := stripANSI(m.View().Content)
	for _, want := range []string{"one: failed: boom", "two: upgraded"} {
		if !strings.Contains(view, want) {
			t.Fatalf("summary overlay missing %q:\n%s", want, view)
		}
	}

	// Closing the overlay returns to the normal view without rerunning.
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEnter})
	if m.showSummary {
		t.Fatal("enter should close the summary overlay")
	}
	if first.calls.Load() != 1 || second.calls.Load() != 1 {
		t.Fatalf("closing the summary must not rerun upgrades: %d %d", first.calls.Load(), second.calls.Load())
	}
}

func TestBulkStatusIncludesEveryOutcomeCount(t *testing.T) {
	status := bulkStatus([]BulkOutcome{
		{Manager: "one", Cancelled: true},
		{Manager: "two", Err: errors.New("boom")},
		{Manager: "three"},
		{Manager: "four", Skipped: true},
	})
	for _, want := range []string{"1 cancelled", "1 failed", "1 upgraded"} {
		if !strings.Contains(status, want) {
			t.Fatalf("bulk status %q missing %q", status, want)
		}
	}
}

func TestUpgradeAllConfirmationCanBeCancelled(t *testing.T) {
	manager := &bulkManager{name: "one"}
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEscape},
		{Code: 'n', Text: "n"},
	} {
		m := New()
		m.managers = []pkgmgr.Manager{manager}
		updated, _ := m.Update(tea.KeyPressMsg{Code: 'U', Text: "U"})
		m = updated.(Model)
		if !m.bulkConfirm {
			t.Fatal("U should open the upgrade-all confirmation")
		}
		updated, cmd := m.Update(key)
		m = updated.(Model)
		if cmd != nil || m.bulkConfirm || m.running {
			t.Fatalf("%q did not cancel the upgrade-all confirmation", key.String())
		}
		if manager.calls.Load() != 0 {
			t.Fatal("cancelled upgrade-all ran the manager")
		}
	}
}
