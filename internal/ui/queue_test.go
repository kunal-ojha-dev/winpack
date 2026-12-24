package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

type blockingManager struct {
	name    string
	started chan string
	release chan struct{}
	calls   atomic.Int32
}

func newBlockingManager(name string) *blockingManager {
	return &blockingManager{
		name:    name,
		started: make(chan string, 8),
		release: make(chan struct{}, 8),
	}
}

func (b *blockingManager) Name() string { return b.name }

func (*blockingManager) Detect(context.Context) (pkgmgr.Info, error) { return pkgmgr.Info{}, nil }
func (*blockingManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*blockingManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*blockingManager) Updates(context.Context) ([]pkgmgr.Package, error) { return nil, nil }

func (b *blockingManager) Install(ctx context.Context, pkg pkgmgr.Package, _ io.Writer) error {
	return b.block(ctx, "install:"+pkg.ID)
}

func (b *blockingManager) Uninstall(ctx context.Context, pkg pkgmgr.Package, _ io.Writer) error {
	return b.block(ctx, "uninstall:"+pkg.ID)
}

func (b *blockingManager) Upgrade(ctx context.Context, pkg pkgmgr.Package, _ io.Writer) error {
	return b.block(ctx, "upgrade:"+pkg.ID)
}

func (b *blockingManager) block(ctx context.Context, label string) error {
	b.calls.Add(1)
	b.started <- label

	select {
	case <-b.release:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func opFor(manager pkgmgr.Manager, kind pkgmgr.OpKind, id string) pkgmgr.Op {
	return pkgmgr.Op{
		Kind:    kind,
		Manager: manager,
		Package: pkgmgr.Package{ID: id, Name: id, Source: manager.Name()},
		Args:    []string{kind.String(), id},
	}
}

func runCmd(cmd tea.Cmd) <-chan tea.Msg {
	done := make(chan tea.Msg, 1)
	go func() { done <- cmd() }()
	return done
}

func waitStarted(t *testing.T, b *blockingManager) string {
	t.Helper()

	select {
	case got := <-b.started:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("operation did not start")
		return ""
	}
}

func waitDone(t *testing.T, done <-chan tea.Msg) tea.Msg {
	t.Helper()

	select {
	case msg := <-done:
		return msg
	case <-time.After(2 * time.Second):
		t.Fatal("operation did not finish")
		return nil
	}
}

func TestConfirmShowsExactCommand(t *testing.T) {
	b := newBlockingManager("fake")
	op := opFor(b, pkgmgr.OpInstall, "Git.Git")

	m := apply(t, New(), ConfirmMsg{Op: op})

	if m.confirm == nil {
		t.Fatal("confirmation overlay did not open")
	}
	if !strings.Contains(m.View().Content, op.Command()) {
		t.Fatalf("overlay does not show %q:\n%s", op.Command(), m.View().Content)
	}
	if b.calls.Load() != 0 {
		t.Fatal("showing the confirmation must not run the operation")
	}
}

func TestCancelConfirmRunsNothing(t *testing.T) {
	b := newBlockingManager("fake")
	m := apply(t, New(), ConfirmMsg{Op: opFor(b, pkgmgr.OpUninstall, "git")})

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})

	if m.confirm != nil {
		t.Fatal("esc did not dismiss the overlay")
	}
	if m.running || len(m.queue) != 0 {
		t.Fatalf("cancelled confirmation left work behind: running=%v queue=%d", m.running, len(m.queue))
	}
	if b.calls.Load() != 0 {
		t.Fatal("cancelled confirmation ran the operation")
	}
}

func TestConfirmAcceptStartsOperation(t *testing.T) {
	b := newBlockingManager("fake")
	m := apply(t, New(), ConfirmMsg{Op: opFor(b, pkgmgr.OpInstall, "git")})

	updated, cmd := m.Update(tea.KeyPressMsg{Code: 'y', Text: "y"})
	m = updated.(Model)

	if m.confirm != nil {
		t.Fatal("accepting should close the overlay")
	}
	if cmd == nil || !m.running {
		t.Fatal("accepting should start the operation")
	}

	done := runCmd(cmd)
	if got := waitStarted(t, b); got != "install:git" {
		t.Fatalf("unexpected operation: %q", got)
	}
	b.release <- struct{}{}
	m = apply(t, m, waitDone(t, done))
}

func TestQueueRunsOneAtATime(t *testing.T) {
	m := New()
	b := newBlockingManager("fake")

	cmd := m.enqueue(opFor(b, pkgmgr.OpInstall, "one"))
	if cmd == nil || !m.running {
		t.Fatal("the first operation should start immediately")
	}
	done := runCmd(cmd)

	if got := waitStarted(t, b); got != "install:one" {
		t.Fatalf("unexpected first operation: %q", got)
	}

	if queued := m.enqueue(opFor(b, pkgmgr.OpInstall, "two")); queued != nil {
		t.Fatal("enqueue must not start a second operation while one runs")
	}
	if len(m.queue) != 1 {
		t.Fatalf("want one queued operation, got %d", len(m.queue))
	}
	if got := b.calls.Load(); got != 1 {
		t.Fatalf("want one started operation, got %d", got)
	}

	select {
	case got := <-b.started:
		t.Fatalf("second operation started early: %q", got)
	default:
	}

	b.release <- struct{}{}
	msg := waitDone(t, done)
	updated, next := m.Update(msg)
	m = updated.(Model)
	if next == nil {
		t.Fatal("finishing the first operation should start the second")
	}

	done = runCmd(next)
	if got := waitStarted(t, b); got != "install:two" {
		t.Fatalf("unexpected second operation: %q", got)
	}
	if got := b.calls.Load(); got != 2 {
		t.Fatalf("want two started operations, got %d", got)
	}

	b.release <- struct{}{}
	m = apply(t, m, waitDone(t, done))
	if m.running || len(m.queue) != 0 {
		t.Fatalf("queue did not drain: running=%v queue=%d", m.running, len(m.queue))
	}
}

func TestEscCancelsRunningOpAndAdvancesQueue(t *testing.T) {
	m := New()
	b := newBlockingManager("fake")

	cmd := m.enqueue(opFor(b, pkgmgr.OpInstall, "one"))
	if cmd == nil {
		t.Fatal("first operation did not start")
	}
	done := runCmd(cmd)
	if got := waitStarted(t, b); got != "install:one" {
		t.Fatalf("unexpected first operation: %q", got)
	}

	if queued := m.enqueue(opFor(b, pkgmgr.OpUninstall, "two")); queued != nil {
		t.Fatal("second operation should wait")
	}

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.status != "cancelling" {
		t.Fatalf("esc should report cancellation, got %q", m.status)
	}

	msg := waitDone(t, done)
	doneMsg, ok := msg.(OpDoneMsg)
	if !ok {
		t.Fatalf("want OpDoneMsg, got %T", msg)
	}
	if !errors.Is(doneMsg.Err, context.Canceled) {
		t.Fatalf("want context.Canceled, got %v", doneMsg.Err)
	}

	updated, next := m.Update(doneMsg)
	m = updated.(Model)
	if next == nil || !m.running {
		t.Fatal("a cancelled operation must advance the queue")
	}

	done = runCmd(next)
	if got := waitStarted(t, b); got != "uninstall:two" {
		t.Fatalf("unexpected next operation: %q", got)
	}

	b.release <- struct{}{}
	m = apply(t, m, waitDone(t, done))
	if m.status != "uninstall complete" {
		t.Fatalf("unexpected final status: %q", m.status)
	}
}
