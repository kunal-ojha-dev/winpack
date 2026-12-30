package ui

import (
	"fmt"
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"

	"winpack/internal/pkgmgr"
)

// managerCatalog returns the unique manager names in registration order.
func managerCatalog(managers []pkgmgr.Manager) []string {
	names := make([]string, 0, len(managers))
	for _, manager := range managers {
		if name := manager.Name(); !containsString(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}

// fitLine truncates or pads one rendered line to exactly width cells.
func fitLine(line string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(line) > width {
		line = lipgloss.NewStyle().MaxWidth(width).Render(line)
	}
	if pad := width - lipgloss.Width(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return line
}

// fitRows guarantees exactly width columns by height rows. Missing rows become
// blank lines and excess rows are dropped.
func fitRows(rows []string, width, height int) string {
	out := make([]string, height)
	blank := strings.Repeat(" ", max(width, 0))
	for i := 0; i < height; i++ {
		if i < len(rows) {
			out[i] = fitLine(rows[i], width)
		} else {
			out[i] = blank
		}
	}
	return strings.Join(out, "\n")
}

func blankRows(width, height int) []string {
	blank := strings.Repeat(" ", max(width, 0))
	rows := make([]string, max(height, 0))
	for i := range rows {
		rows[i] = blank
	}
	return rows
}

func splitBlock(block string, width, height int) []string {
	lines := strings.Split(block, "\n")
	out := make([]string, max(height, 0))
	for i := range out {
		if i < len(lines) {
			out[i] = fitLine(lines[i], width)
		} else {
			out[i] = strings.Repeat(" ", max(width, 0))
		}
	}
	return out
}

type managerStatus struct {
	name     string
	detected bool
	info     pkgmgr.Info
}

// managerStatuses lists every known manager in catalog order followed by any
// detected managers that were not in the catalog.
func (m Model) managerStatuses() []managerStatus {
	order := make([]string, 0, len(m.catalog)+len(m.managers)+len(m.managerInfo))
	appendName := func(name string) {
		if name != "" && !containsString(order, name) {
			order = append(order, name)
		}
	}
	for _, name := range m.catalog {
		appendName(name)
	}
	for _, manager := range m.managers {
		appendName(manager.Name())
	}
	// Map keys are only a fallback for manually constructed models.
	for name := range m.managerInfo {
		appendName(name)
	}

	statuses := make([]managerStatus, 0, len(order))
	for _, name := range order {
		detected := false
		for _, manager := range m.managers {
			if manager.Name() == name {
				detected = true
				break
			}
		}
		info := m.managerInfo[name]
		statuses = append(statuses, managerStatus{name: name, detected: detected, info: info})
	}
	return statuses
}

func compactVersion(version string) string {
	return strings.Join(strings.Fields(version), " ")
}

func (s managerStatus) text() string {
	if !s.detected {
		return "○ " + s.name
	}
	text := "● " + s.name
	if version := compactVersion(s.info.Version); version != "" {
		text += " " + version
	}
	return text
}

func (s managerStatus) render() string {
	color := mocha.Overlay0
	if s.detected {
		color = sourceColor(s.name)
	}
	return lipgloss.NewStyle().Foreground(color).Render(s.text())
}

// headerView renders the brand and manager status chips, dropping trailing
// chips that do not fit rather than overflowing the header bar.
func (m Model) headerView(width int, compact bool) string {
	brand := lipgloss.NewStyle().
		Foreground(mocha.Lavender).
		Bold(true).
		Render("◆ winpack")

	if compact {
		label := lipgloss.NewStyle().
			Foreground(mocha.Text).
			Bold(true).
			Render(m.tabLabel(m.tab))
		line := fitLine(brand+"  "+label, width)
		return headerBarStyle().Render(line)
	}

	content := brand
	for _, status := range m.managerStatuses() {
		chip := status.render()
		if lipgloss.Width(content)+2+lipgloss.Width(chip) > width {
			break
		}
		content += "  " + chip
	}
	line := fitLine(content, width)
	return headerBarStyle().Render(line)
}

func (m Model) tabLabel(tab Tab) string {
	switch tab {
	case TabSearch:
		return "Search"
	case TabUpdates:
		return fmt.Sprintf("Updates %d", len(m.updates))
	default:
		return fmt.Sprintf("Installed %d", len(m.packages))
	}
}

func (m Model) tabBarWidth(width int) string {
	pills := make([]string, 0, 3)
	for _, tab := range []Tab{TabInstalled, TabSearch, TabUpdates} {
		pills = append(pills, tabPillStyle(tab == m.tab).Render(m.tabLabel(tab)))
	}
	line := strings.Join(pills, " ")

	remaining := width - lipgloss.Width(line) - 2
	if remaining > 0 {
		divider := lipgloss.NewStyle().Foreground(mocha.Surface1).Render(strings.Repeat("─", remaining))
		line += "  " + divider
	}
	return line
}

func (m Model) renderStandard(lay Layout) []string {
	rows := blankRows(lay.Width, lay.Height)

	if !lay.Header.Empty() {
		rows[lay.Header.Y] = m.headerView(lay.Header.Width, false)
	}
	if !lay.Tabs.Empty() {
		rows[lay.Tabs.Y] = fitLine(m.tabBarWidth(lay.Tabs.Width), lay.Tabs.Width)
	}
	if !lay.Command.Empty() {
		rows[lay.Command.Y] = fitLine(m.commandStrip(lay.Command.Width), lay.Command.Width)
	}
	if !lay.Notice.Empty() {
		rows[lay.Notice.Y] = m.noticeLine(lay.Notice.Width)
	}
	if !lay.Footer.Empty() {
		rows[lay.Footer.Y] = m.footerLine(lay.Footer.Width)
	}

	tableLines := m.paneLines(lay.Table, paneTitle(m.tab), m.tableAreaContent, m.table.Focused())
	activityLines := m.paneLines(lay.Activity, "Activity", m.activityContent, false)
	detailsLines := m.paneLines(lay.Details, "Details", func(w, _ int) string {
		return m.detailsContent(w)
	}, false)

	if lay.Details.Empty() {
		paintFullWidth(rows, lay.Table, tableLines)
		paintFullWidth(rows, lay.Activity, activityLines)
		return rows
	}

	leftWidth := lay.Details.X
	for y := lay.Details.Y; y < lay.Details.Y+lay.Details.Height && y < lay.Height; y++ {
		left := strings.Repeat(" ", max(leftWidth, 0))
		if line, ok := lineAt(tableLines, lay.Table, y); ok {
			left = fitLine(line, leftWidth)
		} else if line, ok := lineAt(activityLines, lay.Activity, y); ok {
			left = fitLine(line, leftWidth)
		}

		right := strings.Repeat(" ", max(lay.Details.Width, 0))
		if line, ok := lineAt(detailsLines, lay.Details, y); ok {
			right = fitLine(line, lay.Details.Width)
		}
		rows[y] = left + right
	}
	return rows
}

func paintFullWidth(rows []string, rect Rect, lines []string) {
	if rect.Empty() {
		return
	}
	for y := rect.Y; y < rect.Y+rect.Height && y < len(rows); y++ {
		if line, ok := lineAt(lines, rect, y); ok {
			rows[y] = fitLine(line, rect.Width)
		}
	}
}

func lineAt(lines []string, rect Rect, y int) (string, bool) {
	if rect.Empty() || y < rect.Y || y >= rect.Y+rect.Height {
		return "", false
	}
	index := y - rect.Y
	if index < 0 || index >= len(lines) {
		return "", false
	}
	return lines[index], true
}

// paneLines renders one bordered pane and splits it into an exact-size block.
// The callback receives the pane's inner content dimensions.
func (m Model) paneLines(rect Rect, title string, content func(width, height int) string, focused bool) []string {
	if rect.Empty() {
		return nil
	}
	innerWidth := max(rect.Width-2, 1)
	innerHeight := max(rect.Height-2, 0)
	block := renderPane(title, content(innerWidth, innerHeight), rect.Width, rect.Height, focused)
	return splitBlock(block, rect.Width, rect.Height)
}

func (m Model) renderCompact(lay Layout) []string {
	rows := blankRows(lay.Width, lay.Height)

	if !lay.Header.Empty() {
		rows[lay.Header.Y] = m.headerView(lay.Header.Width, true)
	}
	if !lay.Command.Empty() {
		rows[lay.Command.Y] = fitLine(m.commandStrip(lay.Command.Width), lay.Command.Width)
	}
	if !lay.Table.Empty() {
		content := m.tableAreaContent(lay.Table.Width, lay.Table.Height)
		lines := splitBlock(content, lay.Table.Width, lay.Table.Height)
		pasteCompactRows(rows, lay.Table, lines)
	}
	if !lay.Footer.Empty() {
		if len(m.activeErrors()) > 0 {
			rows[lay.Footer.Y] = m.noticeLine(lay.Footer.Width)
		} else {
			rows[lay.Footer.Y] = m.footerLine(lay.Footer.Width)
		}
	}
	return rows
}

func pasteCompactRows(rows []string, rect Rect, lines []string) {
	for i := 0; i < rect.Height; i++ {
		y := rect.Y + i
		if y < 0 || y >= len(rows) || i >= len(lines) {
			continue
		}
		rows[y] = fitLine(lines[i], rect.Width)
	}
}

func paneTitle(tab Tab) string {
	switch tab {
	case TabSearch:
		return "Search"
	case TabUpdates:
		return "Updates"
	default:
		return "Installed"
	}
}

// bodyContent explains the active state when the table has no rows.
func (m Model) bodyContent() string {
	if m.showGuidance() {
		if m.detected {
			return guidance
		}
		return "detecting package managers…"
	}
	switch m.state() {
	case StateLoading:
		return m.loadingMessage()
	case StateError:
		return "Failed to load packages. Press r to retry."
	case StateEmpty:
		return m.emptyState()
	default:
		return ""
	}
}

// tableAreaContent renders the sized table when rows exist, otherwise the
// explicit loading, empty, error, or detection guidance state.
func (m Model) tableAreaContent(width, height int) string {
	if m.state() == StateReady && !m.showGuidance() {
		tbl := m.table
		tbl.SetWidth(max(width, 1))
		tbl.SetHeight(max(height, 1))
		tbl.SetColumns(tableColumns(max(width, 1)))
		return tbl.View()
	}
	return m.bodyContent()
}

func (m Model) detailsContent(width int) string {
	width = max(width, 1)
	emptyStyle := lipgloss.NewStyle().Foreground(mocha.Overlay0)
	pkg, ok := m.selected()
	if !ok {
		text := strings.Join(wrapText("Select a package to view details.", width), "\n")
		return emptyStyle.Render(text)
	}

	var b strings.Builder
	write := func(text string, style lipgloss.Style) {
		for _, line := range wrapText(text, width) {
			b.WriteString(style.Render(line))
			b.WriteString("\n")
		}
	}

	write(displayName(pkg), lipgloss.NewStyle().Foreground(mocha.Text).Bold(true))
	if pkg.ID != "" {
		write(pkg.ID, lipgloss.NewStyle().Foreground(mocha.Subtext0))
	}
	if pkg.Source != "" {
		badge := lipgloss.NewStyle().Foreground(sourceColor(pkg.Source)).Bold(true)
		write("● "+pkg.Source, badge)
	}

	status, color := detailStatus(pkg)
	write("Status: "+status, lipgloss.NewStyle().Foreground(color).Bold(true))
	write(detailVersionLine(pkg), lipgloss.NewStyle().Foreground(mocha.Subtext1))

	if ops := m.validOps(pkg); len(ops) > 0 {
		b.WriteString("\n")
		for _, op := range ops {
			b.WriteString(lipgloss.NewStyle().Foreground(mocha.Lavender).Bold(true).Render(op.key))
			b.WriteString(" ")
			b.WriteString(lipgloss.NewStyle().Foreground(mocha.Subtext0).Render(op.desc))
			b.WriteString("\n")
		}
	}
	return strings.TrimRight(b.String(), "\n")
}

func detailStatus(pkg pkgmgr.Package) (string, color.Color) {
	switch {
	case pkg.Outdated:
		return "outdated", mocha.Peach
	case !pkg.Installed:
		return "available", mocha.Sapphire
	default:
		return "up-to-date", mocha.Green
	}
}

func detailVersionLine(pkg pkgmgr.Package) string {
	if pkg.Installed {
		line := "Installed " + orDash(pkg.Version)
		if pkg.Latest != "" {
			line += " → Latest " + pkg.Latest
		}
		return line
	}
	line := "Version " + orDash(pkg.Version)
	if pkg.Latest != "" && pkg.Latest != pkg.Version {
		line += " → Latest " + pkg.Latest
	}
	return line
}

// validOps returns only the operations that the selected tab, package state,
// and owning manager can actually perform.
func (m Model) validOps(pkg pkgmgr.Package) []hint {
	ops := make([]hint, 0, 3)
	if m.tab != TabUpdates && m.managerSupports(pkg, pkgmgr.OpInstall) {
		ops = append(ops, hint{key: "i", desc: "install"})
	}
	if pkg.Installed && m.managerSupports(pkg, pkgmgr.OpUninstall) {
		ops = append(ops, hint{key: "x", desc: "uninstall"})
	}
	if pkg.Installed && m.managerSupports(pkg, pkgmgr.OpUpgrade) {
		ops = append(ops, hint{key: "u", desc: "upgrade"})
	}
	return ops
}

func (m Model) managerSupports(pkg pkgmgr.Package, kind pkgmgr.OpKind) bool {
	manager := m.managerFor(pkg.Source)
	if manager == nil {
		return false
	}
	builder, ok := manager.(pkgmgr.ArgBuilder)
	if !ok {
		return false
	}
	args, _ := builder.ArgsFor(kind, pkg)
	return len(args) > 0
}

// activityLines returns the log lines that should be visible on the active
// screen. Historical load errors are logged once but stay hidden unless they
// still belong to the active tab's current notice.
func (m Model) activityLines() []string {
	allowed := make(map[string]bool)
	for _, err := range m.tabErrors() {
		allowed[err.Error()] = true
	}
	if m.err != nil {
		allowed[m.err.Error()] = true
	}
	blocked := make(map[string]bool)
	for tab := range m.errorLog {
		for _, line := range m.errorLog[tab] {
			if !allowed[line] {
				blocked[line] = true
			}
		}
	}
	if len(blocked) == 0 {
		return m.lines
	}
	out := make([]string, 0, len(m.lines))
	for _, line := range m.lines {
		if !blocked[line] {
			out = append(out, line)
		}
	}
	return out
}

func (m Model) activityContent(width, height int) string {
	lines := m.activityLines()
	if len(lines) == 0 {
		return lipgloss.NewStyle().
			Foreground(mocha.Overlay0).
			Render("Run an operation to see its output here.")
	}
	if width <= 0 || height <= 0 {
		return ""
	}
	vp := m.log
	vp.SetWidth(width)
	vp.SetHeight(height)
	vp.SetContentLines(append([]string(nil), lines...))
	vp.GotoBottom()
	return vp.View()
}

// commandStrip renders the one-line search or filter editor.
func (m Model) commandStrip(width int) string {
	if m.filterEditing {
		input := m.filterInput
		input.SetWidth(max(width-4, 1))
		return input.View()
	}
	if m.tab == TabSearch {
		input := m.search
		input.SetWidth(max(width-4, 1))
		line := input.View()
		if m.filterQuery != "" {
			line += "  " + m.filterSummary()
		}
		return line
	}
	if m.filterQuery != "" {
		return m.filterSummary()
	}
	return ""
}

func (m Model) filterSummary() string {
	prompt := lipgloss.NewStyle().Foreground(mocha.Mauve).Bold(true).Render("filter:")
	value := lipgloss.NewStyle().Foreground(mocha.Text).Render(m.filterQuery)
	hint := lipgloss.NewStyle().Foreground(mocha.Subtext0).Render("  / edit")
	return prompt + " " + value + hint
}

type hint struct {
	key  string
	desc string
}

func (h hint) render() string {
	if h.key == "" {
		return lipgloss.NewStyle().Foreground(mocha.Subtext0).Render(h.desc)
	}
	key := lipgloss.NewStyle().Foreground(mocha.Lavender).Bold(true).Render(h.key)
	desc := lipgloss.NewStyle().Foreground(mocha.Subtext0).Render(h.desc)
	return key + " " + desc
}

func (m Model) footerHints() []hint {
	switch {
	case m.exiting:
		return []hint{{desc: "cancelling…"}}
	case m.confirmExit:
		return []hint{{key: "y / enter", desc: "quit"}, {key: "esc / n", desc: "cancel"}}
	case m.bulkConfirm:
		return []hint{{key: "y / enter", desc: "upgrade all"}, {key: "esc / n", desc: "cancel"}}
	case m.confirm != nil:
		return []hint{{key: "y / enter", desc: "run"}, {key: "esc", desc: "cancel"}}
	case m.showSummary:
		return []hint{{key: "enter / esc", desc: "close"}}
	case m.showHelp:
		return []hint{{key: "? / esc", desc: "close"}}
	case m.filterEditing:
		return []hint{{key: "enter", desc: "apply"}, {key: "esc", desc: "cancel"}}
	case m.running:
		hints := []hint{{key: "esc", desc: "cancel running op"}}
		if len(m.queue) > 0 {
			hints = append(hints, hint{desc: fmt.Sprintf("%d queued", len(m.queue))})
		}
		return append(hints, hint{key: "ctrl+q", desc: "quit"})
	case m.tab == TabSearch && m.search.Focused():
		return []hint{
			{key: "enter", desc: "search"},
			{key: "tab", desc: "switch"},
			{key: "esc", desc: "cancel"},
			{key: "ctrl+q", desc: "quit"},
		}
	case m.tab == TabUpdates:
		hints := []hint{{key: "U", desc: "upgrade all"}}
		if m.filterQuery != "" {
			hints = append(hints, hint{key: "enter", desc: "edit filter"})
		}
		return append(hints,
			hint{key: "x", desc: "uninstall"},
			hint{key: "u", desc: "upgrade"},
			hint{key: "r", desc: "refresh"},
			hint{key: "/", desc: "filter"},
			hint{key: "s", desc: "sort"},
			hint{key: "?", desc: "help"},
			hint{key: "ctrl+q", desc: "quit"},
		)
	case m.tab == TabSearch:
		filterDesc := "filter"
		if m.filterQuery != "" {
			filterDesc = "edit filter"
		}
		return []hint{
			{key: "enter", desc: "edit query"},
			{key: "i", desc: "install"},
			{key: "/", desc: filterDesc},
			{key: "s", desc: "sort"},
			{key: "?", desc: "help"},
			{key: "ctrl+q", desc: "quit"},
		}
	default:
		hints := make([]hint, 0, 9)
		if m.filterQuery != "" {
			hints = append(hints, hint{key: "enter", desc: "edit filter"})
		}
		return append(hints,
			hint{key: "/", desc: "filter"},
			hint{key: "s", desc: "sort"},
			hint{key: "i", desc: "install"},
			hint{key: "x", desc: "uninstall"},
			hint{key: "u", desc: "upgrade"},
			hint{key: "U", desc: "upgrade all"},
			hint{key: "?", desc: "help"},
			hint{key: "ctrl+q", desc: "quit"},
		)
	}
}

func (m Model) footerLine(width int) string {
	if width <= 0 {
		return ""
	}
	status := m.status
	if m.loading {
		status = m.spinner.View() + " " + status
	}
	left := lipgloss.NewStyle().Foreground(mocha.Subtext1).Render(status)
	leftWidth := lipgloss.Width(left)

	avail := width - leftWidth - 2
	selected := make([]string, 0, len(m.footerHints()))
	used := 0
	for _, h := range m.footerHints() {
		rendered := h.render()
		w := lipgloss.Width(rendered)
		gap := 0
		if len(selected) > 0 {
			gap = 2
		}
		if used+gap+w > avail {
			break
		}
		selected = append(selected, rendered)
		used += gap + w
	}
	if len(selected) == 0 {
		return fitLine(left, width)
	}

	right := strings.Join(selected, "  ")
	gap := width - leftWidth - lipgloss.Width(right)
	if gap < 2 {
		return fitLine(left, width)
	}
	return left + strings.Repeat(" ", gap) + right
}

func (m Model) noticeLine(width int) string {
	text := m.noticeText()
	if text == "" {
		return strings.Repeat(" ", max(width, 0))
	}
	return noticeStyle().Render(fitLine(text, width))
}

// modalBoxStyle frames confirm, summary, and help overlays with an opaque
// Catppuccin Base background so the dimmed workspace cannot show through.
func modalBoxStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(mocha.Lavender).
		BorderBackground(mocha.Base).
		Background(mocha.Base).
		Padding(0, 1)
}

// modalBlock returns the overlay content when one is open.
func (m Model) modalBlock(width int) (string, bool) {
	switch {
	case m.exiting || m.confirmExit:
		return m.exitView(width), true
	case m.confirm != nil:
		return m.confirmView(width), true
	case m.bulkConfirm:
		return m.bulkConfirmView(width), true
	case m.showSummary:
		return m.summaryView(width), true
	case m.showHelp:
		return m.helpOverlay(width), true
	default:
		return "", false
	}
}

const dimKeepPercent = 35

// compositeModal draws the modal over the dimmed workspace using Lip Gloss
// canvas and layer composition. Both inputs are laid out for width x height;
// oversized modals are clipped by the canvas rather than panicking.
func compositeModal(workspace, modal string, width, height int) string {
	width = max(width, 1)
	height = max(height, 1)

	canvas := lipgloss.NewCanvas(width, height)
	canvas.Compose(lipgloss.NewLayer(fitRows(strings.Split(workspace, "\n"), width, height)))
	dimCanvas(canvas)
	dimmed := canvas.Render()

	modal = clipBlock(modal, width, height)
	lines := strings.Split(modal, "\n")
	modalWidth := 0
	for _, line := range lines {
		if w := lipgloss.Width(line); w > modalWidth {
			modalWidth = w
		}
	}
	left := max((width-modalWidth)/2, 0)
	top := max((height-len(lines))/2, 0)

	comp := lipgloss.NewCompositor(
		lipgloss.NewLayer(dimmed).X(0).Y(0).Z(0),
		lipgloss.NewLayer(modal).X(left).Y(top).Z(1),
	)
	return comp.Render()
}

// dimCanvas pulls every cell's colors toward Crust while keeping text legible.
func dimCanvas(canvas *lipgloss.Canvas) {
	for y := 0; y < canvas.Height(); y++ {
		for x := 0; x < canvas.Width(); x++ {
			cell := canvas.CellAt(x, y)
			if cell == nil {
				continue
			}
			cell.Style.Fg = dimColor(cell.Style.Fg, mocha.Text, mocha.Crust)
			cell.Style.Bg = dimColor(cell.Style.Bg, mocha.Base, mocha.Crust)
			if cell.Style.UnderlineColor != nil {
				cell.Style.UnderlineColor = dimColor(cell.Style.UnderlineColor, mocha.Text, mocha.Crust)
			}
		}
	}
}

// dimColor blends c toward target, substituting fallback when c is unset.
func dimColor(c, fallback, target color.Color) color.Color {
	if c == nil {
		c = fallback
	}
	cr, cg, cb, _ := c.RGBA()
	tr, tg, tb, _ := target.RGBA()
	mix := func(from, to uint32) uint8 {
		f := int(from >> 8)
		t := int(to >> 8)
		return uint8((f*dimKeepPercent + t*(100-dimKeepPercent) + 50) / 100)
	}
	return color.RGBA{
		R: mix(cr, tr),
		G: mix(cg, tg),
		B: mix(cb, tb),
		A: 255,
	}
}

// wrapText splits text into lines no wider than width cells, wrapping on
// whitespace. Empty input and explicit blank lines are preserved.
func wrapText(text string, width int) []string {
	if width < 1 {
		width = 1
	}
	var lines []string
	for _, paragraph := range strings.Split(text, "\n") {
		words := strings.Fields(paragraph)
		if len(words) == 0 {
			lines = append(lines, "")
			continue
		}
		line := words[0]
		for _, word := range words[1:] {
			if lipgloss.Width(line)+1+lipgloss.Width(word) <= width {
				line += " " + word
				continue
			}
			lines = append(lines, line)
			line = word
		}
		lines = append(lines, line)
	}
	return lines
}

// renderWrapped styles each wrapped line of text with style.
func renderWrapped(style lipgloss.Style, text string, width int) string {
	lines := wrapText(text, width)
	for i, line := range lines {
		lines[i] = style.Render(line)
	}
	return strings.Join(lines, "\n")
}

// modalContentWidth returns the widest child line a modal can hold while
// leaving a one-cell gutter on each side of the terminal.
func modalContentWidth(width int) int {
	return max(width-6, 1)
}

// renderWrappedPlain wraps plain modal copy to width cells.
func renderWrappedPlain(text string, width int) string {
	return strings.Join(wrapText(text, width), "\n")
}
