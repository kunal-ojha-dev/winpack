// Package ui renders the winpack terminal interface.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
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
	program   *tea.Program
	lifecycle *lifecycle
	log       viewport.Model
	lines     []string
	status    string
	err       error
	cancel    context.CancelFunc
	running   bool
	// elevatedActive reports whether the running op may be driving an elevated
	// Chocolatey helper, so exit confirmation mentions UAC cancellation.
	elevatedActive bool

	managers      []pkgmgr.Manager
	catalog       []string
	managerInfo   map[string]pkgmgr.Info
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
	loadCancel     context.CancelFunc
	loadGen        int
	loadTab        Tab
	packages       []pkgmgr.Package
	results        []pkgmgr.Package
	updates        []pkgmgr.Package
	loadErrs       [3][]error
	errorLog       [3][]string
	installedStale bool
	updatesLoaded  bool
	searched       bool
	lastQuery      string
	searching      map[string]struct{}
	searchErrs     []error

	queue       []pkgmgr.Op
	confirm     *pkgmgr.Op
	bulkConfirm bool
	confirmExit bool
	exiting     bool
	summary     []BulkOutcome
	showSummary bool
	showHelp    bool

	// bootClear/booting hide the initial rendered view until the boot clear
	// message is handled; screenBlank hides the view once exit work has stopped
	// and the final clear+quit sequence runs.
	bootClear   bool
	booting     bool
	screenBlank bool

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
		lifecycle:      newLifecycle(),
		log:            viewport.New(viewport.WithWidth(80), viewport.WithHeight(4)),
		status:         "starting…",
		table:          newTable(),
		search:         newSearch(),
		filterInput:    newFilter(),
		spinner:        spinner.New(spinner.WithSpinner(spinner.Dot), spinner.WithStyle(spinnerStyle())),
		keys:           DefaultKeyMap(),
		help:           help.New(),
		catalog:        managerCatalog(pkgmgr.All()),
		managerInfo:    make(map[string]pkgmgr.Info),
		installedStale: true,
		width:          80,
		height:         24,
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
	detect := m.trackCmd(detectCmd(m.workContext()))
	if m.bootClear {
		return tea.Sequence(clearScreenCmd(), func() tea.Msg { return bootReadyMsg{} }, detect)
	}
	return detect
}

// Update implements tea.Model.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case bootReadyMsg:
		m.booting = false
		return m, nil

	case shutdownReadyMsg:
		m.screenBlank = true
		return m, tea.Sequence(clearScreenCmd(), tea.Quit)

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

	case SearchManagerMsg:
		m.applySearchManager(msg)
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
		m.sizeCommandInputs()
		var cmd tea.Cmd
		m.search, cmd = m.search.Update(msg)
		return m, cmd
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// View implements tea.Model. It is pure: it only reads model state and
// composes an exact-size workspace for the terminal. When a modal is open the
// workspace is rendered first and dimmed beneath the opaque modal.
func (m Model) View() tea.View {
	if m.screenBlank || m.booting {
		return tea.NewView("")
	}

	width := max(m.width, 1)
	height := max(m.height, 1)

	lay := computeLayout(width, height, m.hasCommandStrip(), m.hasNoticeStrip())
	var rows []string
	if lay.Breakpoint == BreakpointCompact {
		rows = m.renderCompact(lay)
	} else {
		rows = m.renderStandard(lay)
	}
	workspace := fitRows(rows, lay.Width, lay.Height)

	if modal, ok := m.modalBlock(width); ok {
		return tea.NewView(compositeModal(workspace, modal, width, height))
	}
	return tea.NewView(workspace)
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
	pressed := msg.String()
	// ctrl+c is ignored everywhere, including inputs and modal overlays, so a
	// stray interrupt cannot bypass exit confirmation or cancel a UAC prompt.
	if pressed == "ctrl+c" {
		return m, nil
	}
	// ctrl+q always opens exit confirmation without mutating the underlying
	// screen, focus, or modal state.
	if pressed == "ctrl+q" {
		if m.exiting || m.screenBlank || m.confirmExit {
			return m, nil
		}
		m.confirmExit = true
		return m, nil
	}
	if m.exiting || m.screenBlank {
		return m, nil
	}
	if m.confirmExit {
		switch pressed {
		case "y", "enter":
			m.confirmExit = false
			return m, m.startExit()
		case "esc", "n":
			m.confirmExit = false
			return m, nil
		}
		return m, nil
	}

	if m.confirm != nil {
		switch pressed {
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

	if m.bulkConfirm {
		switch pressed {
		case "y", "enter":
			m.bulkConfirm = false
			return m, m.beginBulkUpgrade()
		case "esc", "n":
			m.bulkConfirm = false
			m.status = "upgrade all cancelled"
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
			m.search.Blur()
			m.table.Focus()
			m.refreshTable()
			return m, nil
		case "esc":
			m.filterEditing = false
			m.filterInput.Blur()
			m.search.Blur()
			m.table.Focus()
			m.filterInput.SetValue(m.filterQuery)
			m.refreshTable()
			return m, nil
		}

		m.sizeCommandInputs()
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

		if load := m.autoLoadForTab(); load != nil {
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
	}

	if m.tab == TabSearch {
		if !m.search.Focused() {
			if key.Matches(msg, m.keys.Help) {
				return m.toggleHelp()
			}
			switch msg.String() {
			case "enter":
				m.table.Blur()
				m.search.CursorEnd()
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

		m.sizeCommandInputs()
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

	// Enter on Installed/Updates reopens a committed filter for editing.
	if msg.String() == "enter" && m.filterQuery != "" {
		return m.startFilter()
	}

	var cmd tea.Cmd
	m.table, cmd = m.table.Update(msg)
	return m, cmd
}

// refresh reloads the active tab, or re-runs detection when no manager exists.
func (m Model) refresh() (tea.Model, tea.Cmd) {
	if m.exiting || m.screenBlank {
		return m, nil
	}
	if len(m.managers) == 0 {
		m.detected = false
		m.status = "probing for package managers…"
		return m, m.trackCmd(detectCmd(m.workContext()))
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
	if m.exiting || m.screenBlank {
		return m, nil
	}
	m.detected = true
	m.loading = false
	m.managers = m.managers[:0]
	m.managerInfo = make(map[string]pkgmgr.Info, len(msg.Detected))
	for _, detected := range msg.Detected {
		name := detected.Manager.Name()
		m.managers = append(m.managers, detected.Manager)
		m.managerInfo[name] = detected.Info
		if !containsString(m.catalog, name) {
			m.catalog = append(m.catalog, name)
		}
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

	m.installedStale = true
	m.updatesLoaded = false
	m.applyFocus()
	if m.tab == TabUpdates {
		cmd := m.startUpdates()
		return m, cmd
	}
	cmd := m.startInstalled()
	return m, cmd
}

// autoLoadForTab starts a load when the active tab needs data and is not
// already the tab currently loading. beginLoad cancels any other tab's load.
func (m *Model) autoLoadForTab() tea.Cmd {
	if m.exiting || m.screenBlank || len(m.managers) == 0 || (m.loading && m.loadTab == m.tab) {
		return nil
	}
	switch m.tab {
	case TabInstalled:
		if m.installedStale {
			return m.startInstalled()
		}
	case TabUpdates:
		if !m.updatesLoaded {
			return m.startUpdates()
		}
	}
	return nil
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
	if m.exiting || m.screenBlank {
		return nil
	}
	ctx, gen := m.beginLoad(TabInstalled, "loading installed packages…")
	return tea.Batch(m.spinner.Tick, m.trackCmd(loadInstalledCmd(ctx, m.managers, gen)))
}

func (m *Model) startSearch(query string) tea.Cmd {
	if m.exiting || m.screenBlank {
		return nil
	}
	if len(m.managers) == 0 {
		if m.loadCancel != nil {
			m.loadCancel()
			m.loadCancel = nil
		}
		m.loadGen++
		m.loading = false
		m.searching = nil
		m.lastQuery = query
		m.searched = true
		m.results = nil
		m.searchErrs = nil
		m.setTabErrors(TabSearch, nil)
		m.refreshTable()
		m.status = "no package managers detected"
		return nil
	}
	ctx, gen := m.beginLoad(TabSearch, "searching for "+query+"…")
	m.lastQuery = query
	m.searched = false
	m.results = nil
	m.searchErrs = nil
	m.searching = make(map[string]struct{}, len(m.managers))
	cmds := make([]tea.Cmd, 0, len(m.managers)+1)
	cmds = append(cmds, m.spinner.Tick)
	for _, manager := range m.managers {
		m.searching[manager.Name()] = struct{}{}
		cmds = append(cmds, m.trackCmd(searchManagerCmd(ctx, manager, query, gen)))
	}
	return tea.Batch(cmds...)
}

func (m *Model) startUpdates() tea.Cmd {
	if m.exiting || m.screenBlank {
		return nil
	}
	ctx, gen := m.beginLoad(TabUpdates, "checking for updates…")
	return tea.Batch(m.spinner.Tick, m.trackCmd(loadUpdatesCmd(ctx, m.managers, gen)))
}

// beginLoad replaces any in-flight load and returns its cancellable context
// and generation token. The tab's previous errors are dropped so a retry does
// not render stale warnings while the new load runs.
func (m *Model) beginLoad(tab Tab, status string) (context.Context, int) {
	if m.loadCancel != nil {
		m.loadCancel()
	}
	// Any new load supersedes a streaming search; its pending manager map must
	// not survive as phantom active work.
	m.searching = nil
	m.clearTabErrors(tab)
	m.loadGen++
	gen := m.loadGen
	ctx, cancel := context.WithCancel(m.workContext())
	m.loadCancel = cancel
	m.loadTab = tab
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
	m.searching = nil
	return true
}

// isStaleLoad reports whether a result belongs to a superseded or cancelled
// load. Generation zero is accepted for directly constructed messages.
func (m Model) isStaleLoad(gen int) bool {
	return gen != 0 && gen != m.loadGen
}

// failedManagers extracts the sources named by ManagerError values in errs.
// unknown reports whether any error could not be attributed to a manager.
func failedManagers(errs []error) (map[string]struct{}, bool) {
	failed := make(map[string]struct{}, len(errs))
	unknown := false
	for _, err := range errs {
		var managerErr *pkgmgr.ManagerError
		if errors.As(err, &managerErr) && managerErr.Manager != "" {
			failed[managerErr.Manager] = struct{}{}
			continue
		}
		unknown = true
	}
	return failed, unknown
}

// mergeRows combines fresh rows from successful managers with previous rows
// from failed managers. A load with no errors replaces rows completely; an
// unattributed error conservatively keeps any previous row the fresh result
// did not replace.
func mergeRows(previous, fresh []pkgmgr.Package, errs []error) []pkgmgr.Package {
	if len(errs) == 0 {
		return fresh
	}
	failed, unknown := failedManagers(errs)
	rows := make([]pkgmgr.Package, 0, len(fresh)+len(previous))
	seen := make(map[string]struct{}, len(fresh)+len(previous))
	for _, pkg := range fresh {
		key := pkg.Key()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		rows = append(rows, pkg)
	}
	for _, pkg := range previous {
		_, failedSource := failed[pkg.Source]
		if !failedSource && !unknown {
			continue
		}
		key := pkg.Key()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		rows = append(rows, pkg)
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Source != rows[j].Source {
			return rows[i].Source < rows[j].Source
		}
		if rows[i].Name != rows[j].Name {
			return rows[i].Name < rows[j].Name
		}
		if rows[i].ID != rows[j].ID {
			return rows[i].ID < rows[j].ID
		}
		if rows[i].Version != rows[j].Version {
			return rows[i].Version < rows[j].Version
		}
		return rows[i].Latest < rows[j].Latest
	})
	return rows
}

func (m *Model) applyInstalled(msg InstalledMsg) {
	if m.exiting || m.screenBlank || m.isStaleLoad(msg.gen) {
		return
	}
	m.finishLoad(TabInstalled, msg.Errs, "some managers failed")
	if msg.Packages != nil {
		m.packages = mergeRows(m.packages, msg.Packages, msg.Errs)
	}
	m.refreshTable()
	if len(msg.Errs) == 0 {
		m.installedStale = false
		m.status = fmt.Sprintf("%d packages installed", len(m.packages))
	} else {
		m.installedStale = true
	}
}

func (m *Model) applySearch(msg SearchResultsMsg) {
	if m.exiting || m.screenBlank || m.isStaleLoad(msg.gen) {
		return
	}
	m.searching = nil
	m.searchErrs = nil
	m.finishLoad(TabSearch, msg.Errs, "some managers failed")
	m.searched = true
	m.lastQuery = msg.Query
	if msg.Packages != nil {
		m.results = mergeRows(m.results, msg.Packages, msg.Errs)
	}
	m.refreshTable()
	if len(msg.Errs) == 0 {
		m.status = fmt.Sprintf("%d results for %q", len(m.results), msg.Query)
	}
}

// applySearchManager merges one manager's search result as soon as it arrives
// and finishes the load only after every manager has reported.
func (m *Model) applySearchManager(msg SearchManagerMsg) {
	if m.exiting || m.screenBlank || m.isStaleLoad(msg.gen) {
		return
	}
	delete(m.searching, msg.Manager)
	if len(msg.Packages) > 0 {
		m.results = appendUniquePackages(m.results, msg.Packages)
	}
	if msg.Err != nil {
		m.searchErrs = append(m.searchErrs, msg.Err)
	}
	m.setTabErrors(TabSearch, m.searchErrs)
	m.refreshTable()

	if len(m.searching) > 0 {
		pending := make([]string, 0, len(m.searching))
		for name := range m.searching {
			pending = append(pending, name)
		}
		sort.Strings(pending)
		m.status = fmt.Sprintf("searching for %s… (%s)", msg.Query, strings.Join(pending, ", "))
		return
	}

	m.finishLoad(TabSearch, m.searchErrs, "some managers failed")
	m.searched = true
	m.lastQuery = msg.Query
	if len(m.searchErrs) == 0 {
		m.status = fmt.Sprintf("%d results for %q", len(m.results), msg.Query)
	}
}

// appendUniquePackages appends rows whose key is not already present.
func appendUniquePackages(dst, add []pkgmgr.Package) []pkgmgr.Package {
	seen := make(map[string]struct{}, len(dst)+len(add))
	for _, pkg := range dst {
		seen[pkg.Key()] = struct{}{}
	}
	for _, pkg := range add {
		key := pkg.Key()
		if _, dup := seen[key]; dup {
			continue
		}
		seen[key] = struct{}{}
		dst = append(dst, pkg)
	}
	return dst
}

func (m *Model) applyUpdates(msg UpdatesMsg) {
	if m.exiting || m.screenBlank || m.isStaleLoad(msg.gen) {
		return
	}
	m.finishLoad(TabUpdates, msg.Errs, "some managers failed")
	if msg.Packages != nil {
		filtered := make([]pkgmgr.Package, 0, len(msg.Packages))
		for _, pkg := range msg.Packages {
			if pkg.Outdated {
				filtered = append(filtered, pkg)
			}
		}
		m.updates = mergeRows(m.updates, filtered, msg.Errs)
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
	for _, err := range errs {
		text := err.Error()
		m.errorLog[tab] = append(m.errorLog[tab], text)
		m.appendLine(text)
	}
	if len(errs) > 0 {
		m.status = failureStatus
	}
}

// sizeCommandInputs keeps the stored search and filter widgets wide enough
// for the terminal even while their command strip is hidden. The render path
// uses a copy of each widget, so sizing only during render would leave the
// stored scroll offsets stuck at an old width.
func (m *Model) sizeCommandInputs() {
	width := max(m.width-4, 1)
	m.search.SetWidth(width)
	m.filterInput.SetWidth(width)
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

	m.sizeCommandInputs()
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
