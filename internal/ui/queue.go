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

// enqueue starts op immediately when the queue is idle, otherwise it appends
// and returns nil. Operations always run one at a time.
func (m *Model) enqueue(op pkgmgr.Op) tea.Cmd {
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

// applyOpDone records the result and starts the next queued operation.
func (m *Model) applyOpDone(msg OpDoneMsg) tea.Cmd {
	m.running = false
	m.cancel = nil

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

	return m.startNext()
}
