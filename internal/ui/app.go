// Package ui renders the winpack terminal interface.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/key"
	"charm.land/bubbles/v2/spinner"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	"charm.land/bubbles/v2/viewport"
	tea "charm.land/bubbletea/v2"

	"winpack/internal/pkgmgr"
)

// LineMsg is one line of command output.
type LineMsg struct {
	Source string
	Text   string
}

// DoneMsg reports that a command finished.
type DoneMsg struct {
	Source string
	Err    error
}

// Model is the root Bubble Tea model.
type Model struct {
	program *tea.Program
	log     viewport.Model
	lines   []string
	status  string
	err     error
	cancel  context.CancelFunc
	running bool

	managers      []pkgmgr.Manager
	detected      bool
	tab           Tab
	table         table.Model
	search        textinput.Model
	filterInput   textinput.Model
	filterQuery   string
	filterEditing bool
	sortKey       SortKey
	spinner       spinner.Model
	loading       bool

	// loadCancel stops the in-flight tab load; loadGen invalidates its late
	// message so cancelled or superseded loads cannot overwrite newer state.
	loadCancel    context.CancelFunc
	loadGen       int
	packages      []pkgmgr.Package
	results       []pkgmgr.Package
	updates       []pkgmgr.Package
	loadErrs      [3][]error
	updatesLoaded bool
	searched      bool
	lastQuery     string

	queue       []pkgmgr.Op
	confirm     *pkgmgr.Op
	summary     []BulkOutcome
	showSummary bool
	showHelp    bool

	keys   KeyMap
	help   help.Model
	logger io.Writer
	width  int
	height int
}

// New returns the initial model. Callers must register package managers with
// pkgmgr.Register before running the program so Init can detect them.
func New() Model {
	m := Model{
		log:         viewport.New(viewport.WithWidth(80), viewport.WithHeight(4)),
		status:      "starting…",
		table:       newTable(),
		search:      newSearch(),
		filterInput: newFilter(),
		spinner:     spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(spinnerStyle())),
		keys:        DefaultKeyMap(),
		help:        help.New(),
		width:       80,
		height:      24,
	}
	m.search.Blur()
	m.filterInput.Blur()
	m.table.Focus()
	m.help.Styles = helpStyles()
	m.help.SetWidth(80)
	return m
}

// Attach connects the model to its program so streaming commands can send
// messages. Call it before Program.Run.
func (m *Model) Attach(program *tea.Program) {
	m.program = program
}

// Init implements tea.Model.
func (m Model) Init() tea.Cmd {
	return detectCmd(context.Background())
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.resize(msg.Width, msg.Height)
		return m, nil

	case tea.KeyPressMsg:
		return m.handleKey(msg)

	case LineMsg:
		m.appendLine(msg.Text)
		return m, nil

	case DoneMsg:
		m.finish(msg)
		return m, nil

	case ManagersMsg:
		return m.applyManagers(msg)

	case InstalledMsg:
		m.applyInstalled(msg)
		return m, nil

	case SearchResultsMsg:
		m.applySearch(msg)
		return m, nil

	case UpdatesMsg:
		m.applyUpdates(msg)
		return m, nil

	case ConfirmMsg:
		m.openConfirm(msg.Op)
		return m, nil

	case OpDoneMsg:
		cmd := m.applyOpDone(msg)
		return m, cmd

	case BulkDoneMsg:
		cmd := m.applyBulkDone(msg)
		return m, cmd

	case spinner.TickMsg:
		if !m.loading {
			return m, nil
		}
		var cmd tea.Cmd
		m.spinner, cmd = m.spinner.Update(msg)
		return m, cmd
	}

	// Everything else belongs to the focused widget (cursor blink, mouse
	// events, and future table messages).
	if m.tab == TabSearch {
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// View implements tea.Model. It is pure: it only reads model state.
func (m Model) View() tea.View {
	// Recompute body heights for the current chrome so state changes that do
	// not send a WindowSizeMsg (tab switch, filter, overlay) cannot overflow.
	lay := m.workspaceLayout()
	logH := lay.ActivityContent().Height
	m.table.SetHeight(max(lay.TableContent().Height, 1))
	m.log.SetHeight(max(logH, 0))

	var b strings.Builder

	b.WriteString(m.header())
	b.WriteString("\n")
	b.WriteString(m.tabBar())
	b.WriteString("\n")

	if m.confirm != nil {
		b.WriteString(m.confirmView())
		b.WriteString("\n")
	} else if m.showSummary {
		b.WriteString(m.summaryView())
		b.WriteString("\n")
	} else if m.showHelp {
		b.WriteString(m.helpOverlay())
		b.WriteString("\n")
	} else if m.showGuidance() {
		if m.detected {
			b.WriteString(guidance)
		} else {
			b.WriteString("detecting package managers…")
		}
		b.WriteString("\n")
	} else {
		if m.tab == TabSearch {
			b.WriteString(m.search.View())
			b.WriteString("\n")
		}
		if m.filterEditing {
			b.WriteString(m.filterInput.View())
			b.WriteString("\n")
		} else if m.filterQuery != "" {
			b.WriteString("filter: " + m.filterQuery + "\n")
		}
		b.WriteString(m.body())
		b.WriteString("\n")
	}

	if notice := m.noticeView(); notice != "" {
		b.WriteString(notice)
	}

	if logH > 0 && len(m.lines) > 0 {
		b.WriteString(m.log.View())
		b.WriteString("\n")
	}

	if m.loading {
		b.WriteString(m.spinner.View())
		b.WriteString(" ")
	}
	b.WriteString(m.status)
	b.WriteString("\n")
	b.WriteString(m.statusHelp())

	content := b.String()
	if m.height > 0 {
		content = clipLines(content, m.height)
	}
	return tea.NewView(content)
}

// header renders the product name and the detected managers.
func (m Model) header() string {
	names := make([]string, 0, len(m.managers))
	for _, manager := range m.managers {
		names = append(names, manager.Name())
	}
	if len(names) == 0 {
		return "winpack"
	}
	return "winpack   " + strings.Join(names, "  ")
}

// tabBar renders the tabs with the active one bracketed.
func (m Model) tabBar() string {
	var b strings.Builder

	for _, tab := range []Tab{TabInstalled, TabSearch, TabUpdates} {
		if b.Len() > 0 {
			b.WriteString(" ")
		}
		if tab == m.tab {
			b.WriteString("[" + tab.label() + "]")
			continue
		}
		b.WriteString(" " + tab.label() + " ")
	}

	return b.String()
}

// body renders the active tab according to its explicit view state.
func (m Model) body() string {
	switch m.state() {
	case StateReady:
		return m.table.View()
	case StateLoading:
		return m.loadingMessage()
	case StateError:
		return "Failed to load packages. Press r to retry."
	default:
		return m.emptyState()
	}
}

// emptyState always names the next action.
func (m Model) emptyState() string {
	switch m.tab {
	case TabSearch:
		if m.searched {
			return fmt.Sprintf("No matches for %q. Edit the query and press enter.", m.lastQuery)
		}
		return "Type a query above, then press enter."
	case TabUpdates:
		if m.updatesLoaded {
			return "No updates found. Press r to check again."
		}
		return "Press r to check for updates."
	default:
		if m.loading {
			return "Loading installed packages…"
		}
		return "No packages found. Press r to refresh."
	}
}

// statusHelp renders the contextual status-bar hints. Normal mode uses the
// keymap's ShortHelp so the bindings never drift from the help overlay.
func (m Model) statusHelp() string {
	if m.confirm != nil {
		return "y / enter run   esc cancel"
	}
	if m.showSummary {
		return "enter / esc close"
	}
	if m.showHelp {
		return "? / esc close"
	}
	if m.filterEditing {
		return "enter apply   esc cancel"
	}
	if m.running {
		if len(m.queue) > 0 {
			return fmt.Sprintf("esc cancel running op   %d queued   ctrl+c quit", len(m.queue))
		}
		return "esc cancel running op   ctrl+c quit"
	}
	if m.tab == TabSearch && m.search.Focused() {
		return "enter search   tab switch   esc cancel   ctrl+c quit"
	}
	return m.help.ShortHelpView(m.keys.ShortHelp())
}

// showGuidance reports whether the manager-detection screen should replace
// the table.
func (m Model) showGuidance() bool {
	return len(m.managers) == 0 &&
		len(m.packages) == 0 &&
		len(m.results) == 0 &&
		len(m.updates) == 0
}

// guidance names every supported manager and how to install it. It pins
// Review Focus #1: no detected manager must still leave a usable screen.
const guidance = `No package managers detected.

Install one of these, then press r to detect again:
  winget   https://aka.ms/winget
  choco    https://chocolatey.org/install
  scoop    https://scoop.sh`

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	}

	if m.confirm != nil {
		switch msg.String() {
		case "y", "enter":
			op := *m.confirm
			m.confirm = nil
			cmd := m.enqueue(op)
			return m, cmd
		case "n", "esc":
			m.closeConfirm()
			return m, nil
		}
		return m, nil
	}

	// Any key is a new user action; a previous operation's failure notice
	// should not linger over the next screen.
	m.err = nil

	if m.showSummary {
		switch msg.String() {
		case "enter", "esc", "q":
			m.showSummary = false
			return m, nil
		}
		return m, nil
	}

	if m.filterEditing {
		switch msg.String() {
		case "enter":
			m.filterEditing = false
			m.filterQuery = strings.TrimSpace(m.filterInput.Value())
			m.filterInput.Blur()
			m.refreshTable()
			return m, nil
		case "esc":
			m.filterEditing = false
			m.filterInput.Blur()
			m.filterInput.SetValue(m.filterQuery)
			m.refreshTable()
			return m, nil
		}

		var cmd tea.Cmd
		m.filterInput, cmd = m.filterInput.Update(msg)
		m.refreshTable()
		return m, cmd
	}

	if m.showHelp {
		switch msg.String() {
		case "?", "esc", "q":
			m.showHelp = false
			return m, nil
		}
		return m, nil
	}

	// Esc leaves query editing before it can act as a global cancel.
	if m.tab == TabSearch && m.search.Focused() && msg.String() == "esc" {
		m.search.Blur()
		m.table.Focus()
		m.search.SetValue(m.lastQuery)
		m.search.CursorEnd()
		m.status = "search cancelled"
		return m, nil
	}

	switch msg.String() {
	case "tab":
		m.tab = m.tab.next()
		m.refreshTable()
		focus := m.applyFocus()

		if m.tab == TabUpdates && !m.updatesLoaded && len(m.managers) > 0 && !m.loading {
			load := m.startUpdates()
			return m, tea.Batch(focus, load)
		}
		return m, focus

	case "esc":
		opCancelled := false
		if m.cancel != nil {
			m.cancel()
			m.status = "cancelling"
			opCancelled = true
		}
		if m.cancelLoad() && !opCancelled {
			m.status = "load cancelled"
		}
		return m, nil

	case "q":
		if m.tab != TabSearch || !m.search.Focused() {
			return m, tea.Quit
		}
	}

	if m.tab == TabSearch {
		if !m.search.Focused() {
			if key.Matches(msg, m.keys.Help) {
				return m.toggleHelp()
			}
			switch msg.String() {
			case "enter":
				return m, m.search.Focus()
			case "U":
				return m.startBulkUpgrade()
			case "/":
				return m.startFilter()
			case "s":
				return m.cycleSort()
			case "i", "x", "u":
				return m.handleOpKey(msg.String())
			}

			var cmd tea.Cmd
			m.table, cmd = m.table.Update(msg)
			return m, cmd
		}

		if msg.String() == "enter" {
			return m.runSearch()
		}

		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	if key.Matches(msg, m.keys.Help) {
		return m.toggleHelp()
	}

	switch msg.String() {
	case "r":
		return m.refresh()
	case "U":
		return m.startBulkUpgrade()
	case "/":
		return m.startFilter()
	case "s":
		return m.cycleSort()
	case "i", "x", "u":
		return m.handleOpKey(msg.String())
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// refresh reloads the active tab, or re-runs detection when no manager exists.
func (m Model) refresh() (tea.Model, tea.Cmd) {
	if len(m.managers) == 0 {
		m.detected = false
		m.status = "probing for package managers…"
		return m, detectCmd(context.Background())
	}

	switch m.tab {
	case TabSearch:
		return m.runSearch()
	case TabUpdates:
		m.updatesLoaded = false
		cmd := m.startUpdates()
		return m, cmd
	default:
		cmd := m.startInstalled()
		return m, cmd
	}
}

// runSearch starts a search, or explains why it cannot when the query is
// empty. An empty query never reaches a manager.
func (m Model) runSearch() (tea.Model, tea.Cmd) {
	query := strings.TrimSpace(m.search.Value())
	if query == "" {
		m.status = "type a query first"
		return m, nil
	}
	m.lastQuery = query
	m.search.Blur()
	m.table.Focus()
	cmd := m.startSearch(query)
	return m, cmd
}

func (m Model) applyManagers(msg ManagersMsg) (tea.Model, tea.Cmd) {
	m.detected = true
	m.loading = false
	m.managers = m.managers[:0]
	for _, detected := range msg.Detected {
		m.managers = append(m.managers, detected.Manager)
	}
	m.setTabErrors(TabInstalled, msg.Errs)
	for _, err := range msg.Errs {
		m.appendLine("detect: " + err.Error())
	}
	m.refreshTable()

	if len(m.managers) == 0 {
		m.status = "no package managers detected"
		return m, nil
	}

	m.applyFocus()
	if m.tab == TabUpdates {
		cmd := m.startUpdates()
		return m, cmd
	}
	cmd := m.startInstalled()
	return m, cmd
}

func (m *Model) applyFocus() tea.Cmd {
	if m.tab == TabSearch {
		m.table.Blur()
		return m.search.Focus()
	}
	m.search.Blur()
	m.table.Focus()
	return nil
}

func (m *Model) startInstalled() tea.Cmd {
	ctx, gen := m.beginLoad(TabInstalled, "loading installed packages…")
	return tea.Batch(m.spinner.Tick, loadInstalledCmd(ctx, m.managers, gen))
}

func (m *Model) startSearch(query string) tea.Cmd {
	ctx, gen := m.beginLoad(TabSearch, "searching for "+query+"…")
	return tea.Batch(m.spinner.Tick, searchCmd(ctx, m.managers, query, gen))
}

func (m *Model) startUpdates() tea.Cmd {
	ctx, gen := m.beginLoad(TabUpdates, "checking for updates…")
	return tea.Batch(m.spinner.Tick, loadUpdatesCmd(ctx, m.managers, gen))
}

// beginLoad replaces any in-flight load and returns its cancellable context
// and generation token. The tab's previous errors are dropped so a retry does
// not render stale warnings while the new load runs.
func (m *Model) beginLoad(tab Tab, status string) (context.Context, int) {
	if m.loadCancel != nil {
		m.loadCancel()
	}
	m.clearTabErrors(tab)
	m.loadGen++
	gen := m.loadGen
	ctx, cancel := context.WithCancel(context.Background())
	m.loadCancel = cancel
	m.loading = true
	m.status = status

	return ctx, gen
}

// cancelLoad stops the in-flight load and invalidates its late message.
func (m *Model) cancelLoad() bool {
	if m.loadCancel == nil {
		return false
	}
	m.loadCancel()
	m.loadCancel = nil
	m.loadGen++
	m.loading = false
	return true
}

// isStaleLoad reports whether a result belongs to a superseded or cancelled
// load. Generation zero is accepted for directly constructed messages.
func (m Model) isStaleLoad(gen int) bool {
	return gen != 0 && gen != m.loadGen
}

// shouldReplaceRows reports whether a load result should replace the visible
// rows. A total failure (empty result plus errors) keeps the previous rows so
// a transient CLI or parser error does not blank the table.
func shouldReplaceRows(pkgs []pkgmgr.Package, errs []error) bool {
	return len(errs) == 0 || len(pkgs) > 0
}

func (m *Model) applyInstalled(msg InstalledMsg) {
	if m.isStaleLoad(msg.gen) {
		return
	}
	m.finishLoad(TabInstalled, msg.Errs, "some managers failed")
	if msg.Packages != nil && shouldReplaceRows(msg.Packages, msg.Errs) {
		m.packages = msg.Packages
	}
	m.refreshTable()
	if len(msg.Errs) == 0 {
		m.status = fmt.Sprintf("%d packages installed", len(m.packages))
	}
}

func (m *Model) applySearch(msg SearchResultsMsg) {
	if m.isStaleLoad(msg.gen) {
		return
	}
	m.finishLoad(TabSearch, msg.Errs, "some managers failed")
	m.searched = true
	m.lastQuery = msg.Query
	if msg.Packages != nil && shouldReplaceRows(msg.Packages, msg.Errs) {
		m.results = msg.Packages
	}
	m.refreshTable()
	if len(msg.Errs) == 0 {
		m.status = fmt.Sprintf("%d results for %q", len(m.results), msg.Query)
	}
}

func (m *Model) applyUpdates(msg UpdatesMsg) {
	if m.isStaleLoad(msg.gen) {
		return
	}
	m.finishLoad(TabUpdates, msg.Errs, "some managers failed")
	if msg.Packages != nil && shouldReplaceRows(msg.Packages, msg.Errs) {
		filtered := make([]pkgmgr.Package, 0, len(msg.Packages))
		for _, pkg := range msg.Packages {
			if pkg.Outdated {
				filtered = append(filtered, pkg)
			}
		}
		m.updates = filtered
	}
	if len(msg.Errs) == 0 {
		m.updatesLoaded = true
		m.status = fmt.Sprintf("%d updates available", len(m.updates))
	}
	m.refreshTable()
}

// finishLoad stops the spinner and records per-manager failures for tab
// without discarding the rows already on screen.
func (m *Model) finishLoad(tab Tab, errs []error, failureStatus string) {
	m.loading = false
	m.loadCancel = nil
	m.setTabErrors(tab, errs)
	if len(errs) > 0 {
		m.status = failureStatus
	}
}

func (m *Model) resize(width, height int) {
	m.width = width
	m.height = height

	w := width
	if w < 1 {
		w = 1
	}

	lay := m.workspaceLayout()
	tableContent := lay.TableContent()
	activityContent := lay.ActivityContent()

	logWidth := max(activityContent.Width, 1)
	m.log.SetWidth(logWidth)
	m.log.SetHeight(max(activityContent.Height, 0))

	searchWidth := max(lay.Command.Width-3, 1)
	m.search.SetWidth(searchWidth)
	m.help.SetWidth(w)

	tableWidth := max(tableContent.Width, 1)
	m.table.SetWidth(tableWidth)
	m.table.SetHeight(max(tableContent.Height, 1))
	m.table.SetColumns(tableColumns(tableWidth))
}

func (m *Model) finish(msg DoneMsg) {
	m.running = false
	m.cancel = nil
	m.err = nil

	switch {
	case msg.Err == nil:
		m.status = "done: " + msg.Source
	case errors.Is(msg.Err, context.Canceled):
		m.status = "cancelled: " + msg.Source
	default:
		m.err = msg.Err
		m.status = msg.Source + " failed"
	}
}
