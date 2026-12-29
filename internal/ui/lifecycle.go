package ui

import (
	"context"
	"sync"

	tea "charm.land/bubbletea/v2"
)

// bootReadyMsg reveals the workspace after the boot clear command has been
// handled by the renderer.
type bootReadyMsg struct{}

// shutdownReadyMsg reports that every tracked command has stopped, so the
// model can clear the visible screen and quit.
type shutdownReadyMsg struct{}

// lifecycle owns the root context for all I/O commands and tracks how many
// commands are registered/running so confirmed exit can cancel and wait for
// them without a timeout. It is shared by pointer because Model.Update uses a
// value receiver and returns copies.
type lifecycle struct {
	mu      sync.Mutex
	cond    *sync.Cond
	ctx     context.Context
	cancel  context.CancelFunc
	pending int
	active  int
	closing bool
	sealed  bool
}

func newLifecycle() *lifecycle {
	ctx, cancel := context.WithCancel(context.Background())
	l := &lifecycle{ctx: ctx, cancel: cancel}
	l.cond = sync.NewCond(&l.mu)
	return l
}

// context returns the root context every manager command derives from.
func (l *lifecycle) context() context.Context {
	return l.ctx
}

// track registers cmd as pending before it is returned to Bubble Tea. The
// returned wrapper marks it active while running and notifies waiters when it
// finishes. Commands registered after confirmed exit or fallback shutdown are
// rejected; unexecuted commands registered before either begins are skipped so
// cancellation cannot start new work and confirmed exit can finish waiting.
func (l *lifecycle) track(cmd tea.Cmd) tea.Cmd {
	if cmd == nil || l == nil {
		return cmd
	}

	l.mu.Lock()
	if l.closing || l.sealed {
		l.mu.Unlock()
		return nil
	}
	l.pending++
	l.mu.Unlock()

	return func() tea.Msg {
		l.mu.Lock()
		if l.closing || l.sealed {
			if l.pending > 0 {
				l.pending--
			}
			l.cond.Broadcast()
			l.mu.Unlock()
			return nil
		}
		l.active++
		l.mu.Unlock()

		defer func() {
			l.mu.Lock()
			l.active--
			if l.pending > 0 {
				l.pending--
			}
			l.cond.Broadcast()
			l.mu.Unlock()
		}()

		return cmd()
	}
}

// beginClose prevents new tracked commands from starting and cancels the root
// context, which covers detection, loads, searches, single operations, and
// bulk upgrades. Existing tracked commands are still awaited via wait.
func (l *lifecycle) beginClose() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closing = true
	l.mu.Unlock()
	l.cancel()
}

// wait blocks until every registered command has finished.
func (l *lifecycle) wait() {
	if l == nil {
		return
	}
	l.mu.Lock()
	for l.pending > 0 {
		l.cond.Wait()
	}
	l.mu.Unlock()
}

// hasPending reports whether any tracked command is registered or running.
func (l *lifecycle) hasPending() bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.pending > 0
}

// shutdown is the fallback used after Program.Run returns for any reason. It
// cancels the root context, prevents unexecuted wrappers from starting, and
// waits for commands already active. It is idempotent.
func (l *lifecycle) shutdown() {
	if l == nil {
		return
	}
	l.mu.Lock()
	l.closing = true
	l.sealed = true
	l.mu.Unlock()
	l.cancel()

	l.mu.Lock()
	for l.active > 0 {
		l.cond.Wait()
	}
	l.mu.Unlock()
}

// workContext returns the root context for the model's manager commands.
func (m Model) workContext() context.Context {
	if m.lifecycle == nil {
		return context.Background()
	}
	return m.lifecycle.context()
}

// trackCmd registers a command with the shared lifecycle tracker.
func (m Model) trackCmd(cmd tea.Cmd) tea.Cmd {
	if m.lifecycle == nil {
		return cmd
	}
	return m.lifecycle.track(cmd)
}

// hasTrackedWork reports whether tracked commands are still pending.
func (m Model) hasTrackedWork() bool {
	if m.lifecycle == nil {
		return false
	}
	return m.lifecycle.hasPending()
}

// EnableBootClear makes Init erase the visible terminal before the workspace is
// rendered. Scrollback is preserved because the program stays in inline mode.
func (m *Model) EnableBootClear() {
	m.bootClear = true
	m.booting = true
}

// Shutdown cancels tracked work and waits for active commands to stop. Main
// calls it after Program.Run returns for any reason, including errors; it is
// safe to call more than once.
func (m Model) Shutdown() {
	if m.lifecycle != nil {
		m.lifecycle.shutdown()
	}
}

// clearScreenCmd returns a Cmd that asks the renderer to clear the visible
// screen on the next update.
func clearScreenCmd() tea.Cmd {
	return func() tea.Msg {
		return tea.ClearScreen()
	}
}

// waitForWorkCmd blocks in its command goroutine until every tracked command
// has finished, then reports shutdownReadyMsg.
func waitForWorkCmd(l *lifecycle) tea.Cmd {
	return func() tea.Msg {
		l.wait()
		return shutdownReadyMsg{}
	}
}

// startExit enters the non-dismissible cancelling state, discards the queue,
// cancels all tracked work through the root context, and waits for it to stop.
func (m *Model) startExit() tea.Cmd {
	if m.exiting {
		return nil
	}
	m.exiting = true
	m.confirmExit = false
	m.queue = nil
	m.status = "cancelling work…"
	if m.lifecycle != nil {
		m.lifecycle.beginClose()
	}
	return waitForWorkCmd(m.lifecycle)
}
