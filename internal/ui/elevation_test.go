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

	"winpack/internal/elevate"
	"winpack/internal/pkgmgr"
)

type failingManager struct {
	name  string
	err   error
	calls atomic.Int32
}

func (f *failingManager) Name() string { return f.name }

func (*failingManager) Detect(context.Context) (pkgmgr.Info, error) { return pkgmgr.Info{}, nil }
func (*failingManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*failingManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*failingManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }

func (f *failingManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	f.calls.Add(1)
	return f.err
}

func (f *failingManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	f.calls.Add(1)
	return f.err
}

func (f *failingManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	f.calls.Add(1)
	return f.err
}

// adminArgManager reports that every operation needs elevation.
type adminArgManager struct {
	*blockingManager
}

func (*adminArgManager) ArgsFor(kind pkgmgr.OpKind, pkg pkgmgr.Package) ([]string, bool) {
	return []string{kind.String(), pkg.ID}, true
}

func TestAdminOpStartsWithoutPlaceholderGate(t *testing.T) {
	b := newBlockingManager("choco")
	op := opFor(b, pkgmgr.OpInstall, "git")
	op.NeedsAdmin = true
	op.UseElevation = true

	m := apply(t, New(), ConfirmMsg{Op: op})
	if view := m.View().Content; !strings.Contains(view, "administrator rights") {
		t.Fatalf("confirmation should warn about elevation:\n%s", view)
	}

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updated.(Model)
	if cmd == nil || !m.running {
		t.Fatal("an admin op should start through the elevated manager")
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

func TestOpForMarksElevation(t *testing.T) {
	b := newBlockingManager("choco")
	admin := &adminArgManager{blockingManager: b}

	m := New()
	m.managers = []pkgmgr.Manager{admin}
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name: "Git", ID: "git", Source: "choco", Installed: true,
	}}})

	op, ok := m.opFor(pkgmgr.OpInstall)
	if !ok {
		t.Fatal("opFor did not build an admin operation")
	}
	if !op.NeedsAdmin || !op.UseElevation {
		t.Fatalf("want NeedsAdmin and UseElevation, got %+v", op)
	}
}

func TestCancelledElevationSurfacesStatus(t *testing.T) {
	mgr := &failingManager{
		name: "choco",
		err:  fmt.Errorf("choco install: %w", elevate.ErrElevationCancelled),
	}
	op := pkgmgr.Op{
		Kind:         pkgmgr.OpInstall,
		Manager:      mgr,
		Package:      pkgmgr.Package{ID: "git", Name: "Git", Source: "choco"},
		Args:         []string{"install", "git", "-y", "--no-progress"},
		NeedsAdmin:   true,
		UseElevation: true,
	}

	m := apply(t, New(), ConfirmMsg{Op: op})
	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updated.(Model)
	if cmd == nil || !m.running {
		t.Fatal("accepting the confirmation should start the operation")
	}

	msg := waitDone(t, runCmd(cmd))
	if _, ok := msg.(OpDoneMsg); !ok {
		t.Fatalf("want OpDoneMsg, got %T", msg)
	}
	m = apply(t, m, msg)

	if mgr.calls.Load() != 1 {
		t.Fatalf("manager called %d times, want 1", mgr.calls.Load())
	}
	if m.status != "elevation cancelled" {
		t.Fatalf("status = %q, want elevation cancelled", m.status)
	}
	if m.err != nil {
		t.Fatalf("cancelled elevation should not set an error banner: %v", m.err)
	}
	if !strings.Contains(m.View().Content, "elevation cancelled") {
		t.Fatalf("view does not show elevation cancelled:\n%s", m.View().Content)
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

func TestNeedsElevationErrorStillHandled(t *testing.T) {
	mgr := &failingManager{name: "choco", err: pkgmgr.ErrNeedsElevation}
	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: mgr,
		Package: pkgmgr.Package{ID: "git", Source: "choco"},
	}

	m := New()
	cmd := m.enqueue(op)
	if cmd == nil {
		t.Fatal("enqueue should start the operation")
	}
	m = apply(t, m, waitDone(t, runCmd(cmd)))
	if !errors.Is(m.err, pkgmgr.ErrNeedsElevation) && m.status != "requires administrator" {
		t.Fatalf("ErrNeedsElevation not surfaced: status=%q err=%v", m.status, m.err)
	}
}
