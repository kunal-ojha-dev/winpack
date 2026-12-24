package ui

import (
	"context"
	"errors"
	"fmt"
	"io"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// ConfirmMsg asks the model to show the confirmation overlay for op.
type ConfirmMsg struct {
	Op pkgmgr.Op
}

// OpDoneMsg reports that one queued operation finished.
type OpDoneMsg struct {
	Op  pkgmgr.Op
	Err error
}

// elevationStatus is shown when a write needs administrator rights. Task 19
// replaces the placeholder with the elevated PowerShell helper.
const elevationStatus = "requires administrator (elevation arrives in Phase 5)   press e to elevate"

// enqueue starts op immediately when the queue is idle, otherwise it appends
// and returns nil. Operations always run one at a time. Operations that need
// administrator rights are parked until Phase 5 instead of being executed.
func (m *Model) enqueue(op pkgmgr.Op) tea.Cmd {
	if op.NeedsAdmin {
		m.pendingAdmin = &op
		if !m.running {
			m.status = elevationStatus
		}
		return nil
	}

	m.queue = append(m.queue, op)
	if m.running {
		return nil
	}
	return m.startNext()
}

// startNext pops the next operation and returns its command.
func (m *Model) startNext() tea.Cmd {
	if m.running || len(m.queue) == 0 {
		return nil
	}

	op := m.queue[0]
	m.queue = m.queue[1:]

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.status = op.Command()

	return opCmd(ctx, m.program, op)
}

// opCmd runs one operation and streams its output as LineMsg values.
func opCmd(ctx context.Context, program *tea.Program, op pkgmgr.Op) tea.Cmd {
	return func() tea.Msg {
		source := ""
		if op.Manager != nil {
			source = op.Manager.Name()
		}
		writer := &lineWriter{source: source}
		if program != nil {
			writer.send = program.Send
		}

		err := runOp(ctx, op, writer)
		writer.Flush()

		return OpDoneMsg{Op: op, Err: err}
	}
}

// runOp dispatches to the manager's write method. The operation's Args are
// used for display and, later, for the elevated helper; execution goes through
// the manager so it can wrap errors and stream output consistently.
func runOp(ctx context.Context, op pkgmgr.Op, out io.Writer) error {
	if op.Manager == nil {
		return fmt.Errorf("operation has no manager")
	}

	switch op.Kind {
	case pkgmgr.OpInstall:
		return op.Manager.Install(ctx, op.Package, out)
	case pkgmgr.OpUninstall:
		return op.Manager.Uninstall(ctx, op.Package, out)
	case pkgmgr.OpUpgrade:
		return op.Manager.Upgrade(ctx, op.Package, out)
	default:
		return fmt.Errorf("unknown operation %d", op.Kind)
	}
}

// applyOpDone records the result, refreshes installed packages, and starts
// the next queued operation. Refreshing even after a cancellation matters:
// a half-finished write can still change what is installed.
func (m *Model) applyOpDone(msg OpDoneMsg) tea.Cmd {
	m.running = false
	m.cancel = nil

	needsElevation := errors.Is(msg.Err, pkgmgr.ErrNeedsElevation)
	if needsElevation {
		op := msg.Op
		m.pendingAdmin = &op
		m.err = nil
		m.status = elevationStatus
	} else {
		switch {
		case msg.Err == nil:
			m.status = msg.Op.Kind.String() + " complete"
			m.err = nil
		case errors.Is(msg.Err, context.Canceled):
			m.status = "cancelled: " + msg.Op.Kind.String()
			m.err = nil
		default:
			m.err = msg.Err
			m.status = msg.Op.Kind.String() + " failed"
		}
	}

	var refresh tea.Cmd
	if len(m.managers) > 0 && !needsElevation {
		if m.tab == TabUpdates {
			refresh = m.startUpdates()
		} else {
			m.updatesLoaded = false
			refresh = m.startInstalled()
		}
	}
	next := m.startNext()
	if m.pendingAdmin != nil && !m.running && next == nil {
		m.status = elevationStatus
	}

	switch {
	case refresh == nil:
		return next
	case next == nil:
		return refresh
	default:
		return tea.Batch(refresh, next)
	}
}

// applyBulkDone records every manager's bulk upgrade outcome, opens the
// summary overlay, refreshes the active list, and starts the next queued op.
func (m *Model) applyBulkDone(msg BulkDoneMsg) tea.Cmd {
	m.running = false
	m.cancel = nil
	m.summary = msg.Outcomes
	m.showSummary = true
	m.status = bulkStatus(msg.Outcomes)

	var refresh tea.Cmd
	if len(m.managers) > 0 {
		if m.tab == TabUpdates {
			refresh = m.startUpdates()
		} else {
			m.updatesLoaded = false
			refresh = m.startInstalled()
		}
	}
	next := m.startNext()

	switch {
	case refresh == nil:
		return next
	case next == nil:
		return refresh
	default:
		return tea.Batch(refresh, next)
	}
}

// bulkStatus summarizes a bulk upgrade in one line.
func bulkStatus(outcomes []BulkOutcome) string {
	upgraded, failed := 0, 0
	for _, outcome := range outcomes {
		switch {
		case outcome.Skipped:
			continue
		case outcome.Err != nil:
			failed++
		default:
			upgraded++
		}
	}

	switch {
	case failed > 0:
		return fmt.Sprintf("bulk upgrade finished: %d failed", failed)
	case upgraded == 0:
		return "no manager supports bulk upgrade"
	default:
		return "bulk upgrade complete"
	}
}

// startBulkUpgrade starts U across every manager that supports BulkUpgrader.
func (m Model) startBulkUpgrade() (tea.Model, tea.Cmd) {
	if len(m.managers) == 0 {
		m.status = "no package managers detected"
		return m, nil
	}
	if m.running {
		m.status = "operation in progress"
		return m, nil
	}

	hasBulk := false
	for _, manager := range m.managers {
		if _, ok := manager.(pkgmgr.BulkUpgrader); ok {
			hasBulk = true
			break
		}
	}
	if !hasBulk {
		m.status = "no manager supports bulk upgrade"
		return m, nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	m.cancel = cancel
	m.running = true
	m.status = "upgrading all packages."

	return m, bulkUpgradeCmd(ctx, m.program, m.managers)
}

// handleOpKey turns i, x, or u into a confirmation overlay for the selected
// package.
func (m Model) handleOpKey(key string) (tea.Model, tea.Cmd) {
	var kind pkgmgr.OpKind
	switch key {
	case "i":
		if m.tab == TabUpdates {
			m.status = "install is available from Installed or Search"
			return m, nil
		}
		kind = pkgmgr.OpInstall
	case "x":
		kind = pkgmgr.OpUninstall
	case "u":
		kind = pkgmgr.OpUpgrade
	default:
		return m, nil
	}

	pkg, ok := m.selected()
	if !ok {
		m.status = "select a package first"
		return m, nil
	}
	if kind != pkgmgr.OpInstall && !pkg.Installed {
		m.status = "select an installed package"
		return m, nil
	}

	op, ok := m.opFor(kind)
	if !ok {
		m.status = "no manager can run " + kind.String() + " for " + pkg.Name
		return m, nil
	}

	m.openConfirm(op)
	return m, nil
}

// opFor builds the operation for the selected package using its manager's
// argument builder.
func (m Model) opFor(kind pkgmgr.OpKind) (pkgmgr.Op, bool) {
	pkg, ok := m.selected()
	if !ok {
		return pkgmgr.Op{}, false
	}

	manager := m.managerFor(pkg.Source)
	if manager == nil {
		return pkgmgr.Op{}, false
	}

	builder, ok := manager.(pkgmgr.ArgBuilder)
	if !ok {
		return pkgmgr.Op{}, false
	}

	args, needsAdmin := builder.ArgsFor(kind, pkg)
	if len(args) == 0 {
		return pkgmgr.Op{}, false
	}

	return pkgmgr.Op{
		Kind:       kind,
		Manager:    manager,
		Package:    pkg,
		Args:       args,
		NeedsAdmin: needsAdmin,
	}, true
}

// managerFor finds the detected manager that owns source.
func (m Model) managerFor(source string) pkgmgr.Manager {
	for _, manager := range m.managers {
		if manager.Name() == source {
			return manager
		}
	}
	return nil
}
