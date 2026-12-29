package ui

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

func testPress(t *testing.T, m Model, msg tea.Msg) (Model, tea.Cmd) {
	t.Helper()

	updated, cmd := m.Update(msg)
	got, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want ui.Model", updated)
	}
	return got, cmd
}

func ctrlKey(code rune) tea.KeyPressMsg {
	return tea.KeyPressMsg{Code: code, Mod: tea.ModCtrl}
}

func TestCtrlCIsIgnoredEverywhere(t *testing.T) {
	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: fakeManager{name: "winget"},
		Package: pkgmgr.Package{ID: "Git.Git", Name: "Git", Source: "winget"},
		Args:    []string{"install", "--id", "Git.Git"},
	}

	states := []struct {
		name  string
		build func(t *testing.T) Model
		check func(t *testing.T, before, after Model)
	}{
		{
			name: "installed table",
			build: func(t *testing.T) Model {
				return workspaceReadyModel(t, 100, 30)
			},
			check: func(t *testing.T, before, after Model) {
				if after.tab != before.tab {
					t.Fatalf("ctrl+c changed tab from %v to %v", before.tab, after.tab)
				}
			},
		},
		{
			name: "search input",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m, _ = testPress(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
				m.search.SetValue("git")
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.search.Focused() {
					t.Fatal("ctrl+c blurred the search input")
				}
				if got := after.search.Value(); got != "git" {
					t.Fatalf("ctrl+c changed the search query to %q", got)
				}
			},
		},
		{
			name: "filter input",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m, _ = testPress(t, m, tea.KeyPressMsg{Code: '/', Text: "/"})
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.filterEditing {
					t.Fatal("ctrl+c stopped filter editing")
				}
			},
		},
		{
			name: "help",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m.showHelp = true
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.showHelp {
					t.Fatal("ctrl+c closed help")
				}
			},
		},
		{
			name: "summary",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m.summary = []BulkOutcome{{Manager: "winget"}}
				m.showSummary = true
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.showSummary {
					t.Fatal("ctrl+c closed the summary")
				}
			},
		},
		{
			name: "operation confirm",
			build: func(t *testing.T) Model {
				return apply(t, workspaceReadyModel(t, 100, 30), ConfirmMsg{Op: op})
			},
			check: func(t *testing.T, _, after Model) {
				if after.confirm == nil {
					t.Fatal("ctrl+c dismissed the operation confirm")
				}
			},
		},
		{
			name: "bulk confirm",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m.bulkConfirm = true
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.bulkConfirm {
					t.Fatal("ctrl+c dismissed the upgrade-all confirm")
				}
			},
		},
		{
			name: "exit confirm",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m.confirmExit = true
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.confirmExit {
					t.Fatal("ctrl+c dismissed the exit confirm")
				}
			},
		},
		{
			name: "exiting",
			build: func(t *testing.T) Model {
				m := workspaceReadyModel(t, 100, 30)
				m.exiting = true
				return m
			},
			check: func(t *testing.T, _, after Model) {
				if !after.exiting {
					t.Fatal("ctrl+c changed the exiting state")
				}
			},
		},
	}

	for _, tc := range states {
		t.Run(tc.name, func(t *testing.T) {
			before := tc.build(t)
			after, cmd := testPress(t, before, ctrlKey('c'))
			if cmd != nil {
				t.Fatalf("ctrl+c returned a command, want ignored")
			}
			tc.check(t, before, after)
		})
	}
}

func TestPlainQDoesNotQuit(t *testing.T) {
	m := workspaceReadyModel(t, 100, 30)
	after, cmd := testPress(t, m, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil {
		t.Fatalf("q returned a command, want no quit")
	}
	if after.tab != m.tab {
		t.Fatalf("q changed tab from %v to %v", m.tab, after.tab)
	}

	search := workspaceReadyModel(t, 100, 30)
	search, _ = testPress(t, search, tea.KeyPressMsg{Code: tea.KeyTab})
	search, _ = testPress(t, search, tea.KeyPressMsg{Code: 'q', Text: "q"})
	// The text input returns a cursor blink command; what matters is that the
	// key was typed into the input rather than quitting.
	if got := search.search.Value(); got != "q" {
		t.Fatalf("q in the search input should be typed, got %q", got)
	}

	summary := workspaceReadyModel(t, 100, 30)
	summary.summary = []BulkOutcome{{Manager: "winget"}}
	summary.showSummary = true
	summary, cmd = testPress(t, summary, tea.KeyPressMsg{Code: 'q', Text: "q"})
	if cmd != nil || summary.showSummary {
		t.Fatal("q should still close the summary")
	}
}

func TestCtrlQQuitOnlyAndConfirmDismissRestoresUnderlyingState(t *testing.T) {
	op := pkgmgr.Op{
		Kind:    pkgmgr.OpInstall,
		Manager: fakeManager{name: "winget"},
		Package: pkgmgr.Package{ID: "Git.Git", Name: "Git", Source: "winget"},
		Args:    []string{"install", "--id", "Git.Git"},
	}

	builders := []struct {
		name  string
		build func() Model
		check func(t *testing.T, m Model)
	}{
		{
			name: "operation confirm",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.confirm = &op
				return m
			},
			check: func(t *testing.T, m Model) {
				if m.confirm == nil {
					t.Fatal("dismissing exit lost the pending operation confirm")
				}
			},
		},
		{
			name: "bulk confirm",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.bulkConfirm = true
				return m
			},
			check: func(t *testing.T, m Model) {
				if !m.bulkConfirm {
					t.Fatal("dismissing exit lost the upgrade-all confirm")
				}
			},
		},
		{
			name: "summary",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.summary = []BulkOutcome{{Manager: "winget"}}
				m.showSummary = true
				return m
			},
			check: func(t *testing.T, m Model) {
				if !m.showSummary {
					t.Fatal("dismissing exit lost the summary")
				}
			},
		},
		{
			name: "help",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.showHelp = true
				return m
			},
			check: func(t *testing.T, m Model) {
				if !m.showHelp {
					t.Fatal("dismissing exit lost help")
				}
			},
		},
		{
			name: "search focus",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.tab = TabSearch
				m.refreshTable()
				m.applyFocus()
				m.search.SetValue("git")
				return m
			},
			check: func(t *testing.T, m Model) {
				if !m.search.Focused() {
					t.Fatal("dismissing exit lost search focus")
				}
				if got := m.search.Value(); got != "git" {
					t.Fatalf("dismissing exit changed the search query to %q", got)
				}
			},
		},
		{
			name: "filter editing",
			build: func() Model {
				m := workspaceReadyModel(t, 100, 30)
				m.filterEditing = true
				m.filterInput.Focus()
				m.filterInput.SetValue("gi")
				return m
			},
			check: func(t *testing.T, m Model) {
				if !m.filterEditing {
					t.Fatal("dismissing exit lost filter editing")
				}
				if got := m.filterInput.Value(); got != "gi" {
					t.Fatalf("dismissing exit changed the filter to %q", got)
				}
			},
		},
	}

	for _, tc := range builders {
		t.Run(tc.name, func(t *testing.T) {
			for _, dismiss := range []tea.KeyPressMsg{
				{Code: tea.KeyEscape},
				{Code: 'n', Text: "n"},
			} {
				m := tc.build()
				m, cmd := testPress(t, m, ctrlKey('q'))
				if cmd != nil {
					t.Fatal("ctrl+q should open confirmation, not quit immediately")
				}
				if !m.confirmExit {
					t.Fatal("ctrl+q did not open the exit confirmation")
				}
				plain := stripANSI(m.View().Content)
				for _, want := range []string{"Quit winpack?", "y / enter quit", "esc / n cancel"} {
					if !strings.Contains(plain, want) {
						t.Fatalf("exit modal missing %q:\n%s", want, plain)
					}
				}
				tc.check(t, m)

				m, cmd = testPress(t, m, dismiss)
				if cmd != nil {
					t.Fatal("dismissing exit confirmation should not return a command")
				}
				if m.confirmExit {
					t.Fatalf("%q did not dismiss the exit confirmation", dismiss.String())
				}
				tc.check(t, m)
			}
		})
	}
}

func TestExitConfirmWarnsAboutActiveWork(t *testing.T) {
	idle := workspaceReadyModel(t, 100, 30)
	idle, _ = testPress(t, idle, ctrlKey('q'))
	plain := stripANSI(idle.View().Content)
	for _, unwanted := range []string{"Work is still running", "queued operation", "elevated Chocolatey"} {
		if strings.Contains(strings.ToLower(plain), strings.ToLower(unwanted)) {
			t.Fatalf("idle exit modal should not warn about active work (%q):\n%s", unwanted, plain)
		}
	}

	m := workspaceReadyModel(t, 100, 30)
	m.running = true
	m.loading = true
	m.searching = map[string]struct{}{"winget": {}}
	m.elevatedActive = true
	m.queue = []pkgmgr.Op{{Kind: pkgmgr.OpInstall}, {Kind: pkgmgr.OpUninstall}}

	m, _ = testPress(t, m, ctrlKey('q'))
	plain = stripANSI(m.View().Content)
	for _, want := range []string{
		"Quit winpack?",
		"cancelled",
		"2 queued",
		"elevated Chocolatey",
		"UAC",
		"y / enter quit",
		"esc / n cancel",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("active exit modal missing %q:\n%s", want, plain)
		}
	}

	// Accepting switches to a non-dismissible cancelling state.
	m, cmd := testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil || !m.exiting {
		t.Fatal("y should confirm exit and wait for tracked work")
	}
	plain = stripANSI(m.View().Content)
	for _, want := range []string{"Cancelling work", "Waiting for"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("cancelling modal missing %q:\n%s", want, plain)
		}
	}
	for _, key := range []tea.KeyPressMsg{
		{Code: tea.KeyEscape},
		{Code: 'n', Text: "n"},
		{Code: 'y', Text: "y"},
		{Code: tea.KeyEnter},
		ctrlKey('q'),
	} {
		next, keyCmd := testPress(t, m, key)
		if keyCmd != nil || !next.exiting {
			t.Fatalf("%q should be ignored while cancelling", key.String())
		}
	}
}

func TestConfirmedExitCancelsWaitsThenBlanksAndQuits(t *testing.T) {
	b := newBlockingManager("fake")
	m := New()
	m.managers = []pkgmgr.Manager{b}

	opCmd := m.enqueue(opFor(b, pkgmgr.OpInstall, "git"))
	if opCmd == nil {
		t.Fatal("operation did not start")
	}
	opDone := runCmd(opCmd)
	if got := waitStarted(t, b); got != "install:git" {
		t.Fatalf("unexpected operation: %q", got)
	}

	m, cmd := testPress(t, m, ctrlKey('q'))
	if cmd != nil || !m.confirmExit {
		t.Fatal("ctrl+q should open exit confirmation without quitting")
	}
	m, waitCmd := testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if waitCmd == nil || !m.exiting {
		t.Fatal("confirming exit should start waiting for tracked work")
	}

	// The blocking manager honours context cancellation, so the tracked op
	// stops and the wait command completes.
	shutdownMsg := waitDone(t, runCmd(waitCmd))
	if _, ok := shutdownMsg.(shutdownReadyMsg); !ok {
		t.Fatalf("wait returned %T, want shutdownReadyMsg", shutdownMsg)
	}

	opMsg := waitDone(t, opDone)
	done, ok := opMsg.(OpDoneMsg)
	if !ok {
		t.Fatalf("operation returned %T, want OpDoneMsg", opMsg)
	}
	if !errors.Is(done.Err, context.Canceled) {
		t.Fatalf("exit should cancel the running operation, got %v", done.Err)
	}

	m, cmd = testPress(t, m, shutdownMsg)
	if !m.screenBlank {
		t.Fatal("shutdownReadyMsg should blank the view before clearing")
	}
	if got := m.View().Content; got != "" {
		t.Fatalf("blank view = %q, want empty", got)
	}
	if cmd == nil {
		t.Fatal("shutdownReadyMsg should clear the screen and quit")
	}

	// Late operation completion during shutdown must not refresh or start work.
	m, after := testPress(t, m, done)
	if after != nil {
		t.Fatal("late OpDoneMsg during shutdown must not start a refresh or next op")
	}
	if m.loading {
		t.Fatal("late OpDoneMsg during shutdown must not start a load")
	}
}

// stubbornManager ignores context cancellation until the test releases it, to
// verify confirmed exit waits for work to actually stop rather than a timeout.
type stubbornManager struct {
	name    string
	started chan string
	release chan struct{}
	calls   atomic.Int32
}

func newStubbornManager(name string) *stubbornManager {
	return &stubbornManager{
		name:    name,
		started: make(chan string, 4),
		release: make(chan struct{}),
	}
}

func (s *stubbornManager) Name() string { return s.name }
func (*stubbornManager) Detect(context.Context) (pkgmgr.Info, error) {
	return pkgmgr.Info{}, nil
}
func (*stubbornManager) Installed(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*stubbornManager) Search(context.Context, string) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (*stubbornManager) Updates(context.Context) ([]pkgmgr.Package, error) {
	return nil, nil
}
func (s *stubbornManager) Install(_ context.Context, pkg pkgmgr.Package, _ io.Writer) error {
	s.calls.Add(1)
	s.started <- "install:" + pkg.ID
	<-s.release
	return nil
}
func (*stubbornManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (*stubbornManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}

func TestConfirmedExitWaitsForStubbornWorkAndDiscardsQueue(t *testing.T) {
	s := newStubbornManager("stubborn")
	m := New()
	m.managers = []pkgmgr.Manager{s}

	first := m.enqueue(opFor(s, pkgmgr.OpInstall, "one"))
	if first == nil {
		t.Fatal("first op did not start")
	}
	firstDone := runCmd(first)
	select {
	case got := <-s.started:
		if got != "install:one" {
			t.Fatalf("unexpected op: %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("first op did not start")
	}
	if queued := m.enqueue(opFor(s, pkgmgr.OpInstall, "two")); queued != nil {
		t.Fatal("second op should be queued")
	}

	m, _ = testPress(t, m, ctrlKey('q'))
	if plain := stripANSI(m.View().Content); !strings.Contains(plain, "1 queued") {
		t.Fatalf("exit modal should mention the queued operation:\n%s", plain)
	}
	m, waitCmd := testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if len(m.queue) != 0 {
		t.Fatalf("confirming exit should discard the queue, got %d", len(m.queue))
	}

	waitCh := runCmd(waitCmd)
	select {
	case msg := <-waitCh:
		t.Fatalf("exit quit before stubborn work stopped: %T", msg)
	case <-time.After(100 * time.Millisecond):
	}

	close(s.release)
	msg := waitDone(t, waitCh)
	if _, ok := msg.(shutdownReadyMsg); !ok {
		t.Fatalf("wait returned %T, want shutdownReadyMsg", msg)
	}

	opMsg := waitDone(t, firstDone)
	m, next := testPress(t, m, opMsg)
	if next != nil {
		t.Fatal("finishing the cancelled op must not start the discarded queue")
	}
	if s.calls.Load() != 1 {
		t.Fatalf("discarded queue op ran: calls = %d", s.calls.Load())
	}
	if m.running || len(m.queue) != 0 {
		t.Fatalf("shutdown left running=%v queue=%d", m.running, len(m.queue))
	}
}

func TestEnableBootClearHidesInitialViewUntilReady(t *testing.T) {
	m := New()
	m.EnableBootClear()
	if got := m.View().Content; got != "" {
		t.Fatalf("initial boot view = %q, want empty before clear", got)
	}
	m = apply(t, m, bootReadyMsg{})
	if m.View().Content == "" {
		t.Fatal("bootReadyMsg should reveal the workspace")
	}

	got := clearScreenCmd()()
	if got != tea.ClearScreen() {
		t.Fatalf("clearScreenCmd returned %T, want tea.ClearScreen()", got)
	}
}

func TestShutdownIsIdempotentAndSealsUnexecutedCommands(t *testing.T) {
	b := newBlockingManager("fake")
	m := New()
	m.managers = []pkgmgr.Manager{b}

	done := runCmd(m.enqueue(opFor(b, pkgmgr.OpInstall, "git")))
	if got := waitStarted(t, b); got != "install:git" {
		t.Fatalf("unexpected op: %q", got)
	}

	finished := make(chan struct{})
	go func() {
		m.Shutdown()
		m.Shutdown()
		close(finished)
	}()

	msg := waitDone(t, done)
	if doneMsg, ok := msg.(OpDoneMsg); !ok || !errors.Is(doneMsg.Err, context.Canceled) {
		t.Fatalf("Shutdown should cancel tracked work, got %#v", msg)
	}
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown did not return after active work stopped")
	}

	// A command registered but never started must not block Shutdown after Run
	// returns, and must not run once shutdown has sealed the tracker.
	unused := New()
	var ran atomic.Bool
	unstarted := unused.trackCmd(func() tea.Msg {
		ran.Store(true)
		return nil
	})
	if unstarted == nil {
		t.Fatal("trackCmd returned nil")
	}
	sealed := make(chan struct{})
	go func() {
		unused.Shutdown()
		close(sealed)
	}()
	select {
	case <-sealed:
	case <-time.After(2 * time.Second):
		t.Fatal("Shutdown blocked on registered but unexecuted work")
	}
	if msg := unstarted(); msg != nil || ran.Load() {
		t.Fatalf("sealed command ran: msg=%T ran=%v", msg, ran.Load())
	}
}

func TestLateLoadMessagesAfterShutdownAreIgnored(t *testing.T) {
	m := New()
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})
	m.tab = TabSearch
	m, _ = testPress(t, m, shutdownReadyMsg{})
	if !m.screenBlank {
		t.Fatal("shutdownReadyMsg should blank the view")
	}

	m = apply(t, m, SearchManagerMsg{
		Manager:  "winget",
		Query:    "git",
		Packages: []pkgmgr.Package{{Name: "Git", ID: "Git.Git", Source: "winget"}},
	})
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{Name: "Git", Source: "winget"}}})
	m = apply(t, m, UpdatesMsg{Packages: []pkgmgr.Package{{Name: "Git", Source: "winget", Outdated: true}}})

	if len(m.results) != 0 || len(m.packages) != 0 || len(m.updates) != 0 {
		t.Fatalf("late load messages mutated shutdown model: results=%d packages=%d updates=%d",
			len(m.results), len(m.packages), len(m.updates))
	}
	if m.searched || m.updatesLoaded {
		t.Fatalf("late load messages changed flags: searched=%v updatesLoaded=%v", m.searched, m.updatesLoaded)
	}
	if len(m.activeErrors()) != 0 {
		t.Fatalf("late load messages set errors: %v", m.activeErrors())
	}
}

func TestConfirmedExitSkipsRegisteredButUnexecutedCommands(t *testing.T) {
	m := New()
	var ran atomic.Bool
	unstarted := m.trackCmd(func() tea.Msg {
		ran.Store(true)
		return nil
	})
	if unstarted == nil {
		t.Fatal("trackCmd returned nil")
	}

	// Confirming exit cancels work and waits; a command registered but not yet
	// started must be discarded so the wait can complete.
	m, _ = testPress(t, m, ctrlKey('q'))
	_, waitCmd := testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if waitCmd == nil {
		t.Fatal("confirming exit should wait for tracked work")
	}
	// Bubble Tea may execute an already-returned command while exit is being
	// confirmed; it must be discarded and release the pending count.
	if msg := unstarted(); msg != nil || ran.Load() {
		t.Fatalf("command ran after exit began: msg=%T ran=%v", msg, ran.Load())
	}
	waitDone(t, runCmd(waitCmd))
}

// bulkFuncManager runs a test-supplied UpgradeAll body.
type bulkFuncManager struct {
	*bulkManager
	run func(context.Context) error
}

func (b *bulkFuncManager) UpgradeAll(ctx context.Context, _ io.Writer) error {
	b.calls.Add(1)
	return b.run(ctx)
}

func TestBulkUpgradeStopsBetweenManagersOnCancel(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	first := &bulkFuncManager{
		bulkManager: &bulkManager{name: "one"},
		run: func(context.Context) error {
			cancel()
			return context.Canceled
		},
	}
	second := &bulkManager{name: "two"}

	msg, ok := bulkUpgradeCmd(ctx, nil, []pkgmgr.Manager{first, second})().(BulkDoneMsg)
	if !ok {
		t.Fatal("want BulkDoneMsg")
	}
	if second.calls.Load() != 0 {
		t.Fatalf("second manager ran after cancellation: calls = %d", second.calls.Load())
	}
	if len(msg.Outcomes) != 2 {
		t.Fatalf("want 2 outcomes, got %+v", msg.Outcomes)
	}
	if !msg.Outcomes[0].Cancelled || !msg.Outcomes[1].Cancelled {
		t.Fatalf("cancelled outcomes not marked: %+v", msg.Outcomes)
	}
}

// gatedBulkManager blocks until its context is cancelled.
type gatedBulkManager struct {
	*bulkManager
	started chan struct{}
}

func (g *gatedBulkManager) UpgradeAll(ctx context.Context, _ io.Writer) error {
	g.calls.Add(1)
	g.started <- struct{}{}
	<-ctx.Done()
	return ctx.Err()
}

func TestEscCancelsBulkUpgradeAndSummaryShowsCancelled(t *testing.T) {
	first := &gatedBulkManager{
		bulkManager: &bulkManager{name: "one"},
		started:     make(chan struct{}, 1),
	}
	second := &bulkManager{name: "two"}

	m := New()
	m.managers = []pkgmgr.Manager{first, second}
	m, cmd := testPress(t, m, tea.KeyPressMsg{Code: 'U', Text: "U"})
	if cmd != nil || !m.bulkConfirm {
		t.Fatal("U should open the upgrade-all confirmation first")
	}
	m, cmd = testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
	if cmd == nil || !m.running {
		t.Fatal("confirming upgrade-all should start the bulk upgrade")
	}
	done := runCmd(cmd)
	select {
	case <-first.started:
	case <-time.After(2 * time.Second):
		t.Fatal("bulk upgrade did not start")
	}

	m, escCmd := testPress(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if escCmd != nil {
		t.Fatal("esc returned an unexpected command")
	}
	msg := waitDone(t, done)
	m = apply(t, m, msg)
	if second.calls.Load() != 0 {
		t.Fatalf("second manager ran after esc: calls = %d", second.calls.Load())
	}
	if !m.showSummary {
		t.Fatal("cancelled bulk upgrade should show the summary")
	}
	plain := stripANSI(m.View().Content)
	for _, want := range []string{"one: cancelled", "two: cancelled"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("summary missing %q:\n%s", want, plain)
		}
	}
}

func TestConfirmedExitCancelsTrackedLoadsAndSearches(t *testing.T) {
	cases := []struct {
		name  string
		start func(m *Model) tea.Cmd
	}{
		{name: "search", start: func(m *Model) tea.Cmd { return m.startSearch("git") }},
		{name: "installed", start: func(m *Model) tea.Cmd { return m.startInstalled() }},
		{name: "updates", start: func(m *Model) tea.Cmd { return m.startUpdates() }},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			started := make(chan struct{}, 1)
			m := New()
			m.managers = []pkgmgr.Manager{searchBlockingManager{
				name:    "fake",
				started: started,
			}}

			cmd := tc.start(&m)
			if cmd == nil {
				t.Fatal("start returned nil")
			}
			// Execute the batch so the tracked manager command starts.
			msg := cmd()
			batch, ok := msg.(tea.BatchMsg)
			if !ok {
				t.Fatalf("batch command returned %T, want tea.BatchMsg", msg)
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
			select {
			case <-started:
			case <-time.After(2 * time.Second):
				t.Fatal("manager call did not start")
			}

			m, _ = testPress(t, m, ctrlKey('q'))
			m, waitCmd := testPress(t, m, tea.KeyPressMsg{Code: 'y', Text: "y"})
			if waitCmd == nil {
				t.Fatal("confirming exit should wait for tracked work")
			}
			msg = waitDone(t, runCmd(waitCmd))
			if _, ok := msg.(shutdownReadyMsg); !ok {
				t.Fatalf("wait returned %T, want shutdownReadyMsg", msg)
			}
			allStopped := make(chan struct{})
			go func() {
				wg.Wait()
				close(allStopped)
			}()
			select {
			case <-allStopped:
			case <-time.After(2 * time.Second):
				t.Fatal("batch commands did not stop after confirmed exit")
			}
		})
	}
}

// searchBlockingManager blocks Search, Installed, and Updates until its
// context is cancelled.
type searchBlockingManager struct {
	name    string
	started chan struct{}
}

func (s searchBlockingManager) Name() string { return s.name }
func (searchBlockingManager) Detect(context.Context) (pkgmgr.Info, error) {
	return pkgmgr.Info{}, nil
}
func (s searchBlockingManager) Installed(ctx context.Context) ([]pkgmgr.Package, error) {
	return s.block(ctx)
}
func (s searchBlockingManager) Search(ctx context.Context, _ string) ([]pkgmgr.Package, error) {
	return s.block(ctx)
}
func (s searchBlockingManager) block(ctx context.Context) ([]pkgmgr.Package, error) {
	select {
	case s.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	return nil, ctx.Err()
}
func (s searchBlockingManager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	return s.block(ctx)
}
func (searchBlockingManager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (searchBlockingManager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
func (searchBlockingManager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return nil
}
