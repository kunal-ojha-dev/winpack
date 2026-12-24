package ui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func TestAdminOpShowsElevationBanner(t *testing.T) {
	b := newBlockingManager("fake")
	op := opFor(b, pkgmgr.OpInstall, "chocolatey")
	op.NeedsAdmin = true

	m := apply(t, New(), ConfirmMsg{Op: op})
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updated.(Model)

	if cmd != nil {
		t.Fatal("an admin op must not return a command before Phase 5")
	}
	if m.running {
		t.Fatal("an admin op must not start before Phase 5")
	}
	if !strings.Contains(m.status, "requires administrator (elevation arrives in Phase 5)") {
		t.Fatalf("unexpected status: %q", m.status)
	}
	view := m.View().Content
	for _, want := range []string{
		"requires administrator (elevation arrives in Phase 5)",
		"press e to elevate",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("view missing %q:\n%s", want, view)
		}
	}
}

func TestAdminOpDoesNotStartUntilPhase5(t *testing.T) {
	b := newBlockingManager("fake")
	op := opFor(b, pkgmgr.OpUninstall, "chocolatey")
	op.NeedsAdmin = true

	m := New()
	if cmd := m.enqueue(op); cmd != nil {
		t.Fatal("enqueue must not return a command for an admin op")
	}
	if m.running || len(m.queue) != 0 {
		t.Fatalf("admin op entered the queue: running=%v queue=%d", m.running, len(m.queue))
	}

	select {
	case got := <-b.started:
		t.Fatalf("admin op reached the manager: %q", got)
	default:
	}
	if got := b.calls.Load(); got != 0 {
		t.Fatalf("manager called %d times for an admin op", got)
	}

	// Pressing e is a placeholder until Task 19: no command and no call.
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'e', Text: "e"})
	m = updated.(Model)
	if cmd != nil {
		t.Fatal("e must be a no-op placeholder until Phase 5")
	}
	if got := b.calls.Load(); got != 0 {
		t.Fatalf("pressing e started the op before Phase 5 (%d calls)", got)
	}
	if !strings.Contains(m.View().Content, "press e to elevate") {
		t.Fatalf("elevation affordance disappeared:\n%s", m.View().Content)
	}
}

func TestNonAdminOpUnaffected(t *testing.T) {
	b := newBlockingManager("fake")
	op := opFor(b, pkgmgr.OpInstall, "git")

	m := New()
	cmd := m.enqueue(op)
	if cmd == nil || !m.running {
		t.Fatal("a non-admin op should still start immediately")
	}

	done := runCmd(cmd)
	if got := waitStarted(t, b); got != "install:git" {
		t.Fatalf("unexpected operation: %q", got)
	}

	b.release <- struct{}{}
	m = apply(t, m, waitDone(t, done))
	if m.status != "install complete" {
		t.Fatalf("unexpected status: %q", m.status)
	}
}
