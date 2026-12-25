package ui

import (
	"image/color"
	"strings"

	"charm.land/lipgloss/v2"
)

// State identifies what the main body should render.
type State int

const (
	// StateLoading means a fetch is in flight and there are no rows yet.
	StateLoading State = iota
	// StateEmpty means the fetch finished with no matching rows.
	StateEmpty
	// StateError means the fetch failed and there are no rows to keep.
	StateError
	// StateReady means rows are available to show.
	StateReady
)

// Breakpoint selects the responsive workspace arrangement for a terminal size.
type Breakpoint int

const (
	// BreakpointCompact is used below 40 columns or 10 rows: no borders or
	// side panes, just the header, table, and a single status/notice line.
	BreakpointCompact Breakpoint = iota
	// BreakpointNarrow is 40-63 columns: table above an optional activity pane.
	BreakpointNarrow
	// BreakpointMedium is 64-99 columns, or wide widths under 20 rows: no
	// details pane, with the activity pane below the table when space permits.
	BreakpointMedium
	// BreakpointWide is at least 100 columns and 20 rows: table and activity
	// on the left, full-height details pane on the right.
	BreakpointWide
)

const (
	compactMinWidth  = 40
	compactMinHeight = 10
	narrowMaxWidth   = 63
	wideMinWidth     = 100
	wideMinHeight    = 20

	minDetailsWidth       = 28
	maxDetailsWidth       = 38
	detailsPercent        = 28
	wideActivityMax       = 10
	narrowActivityMin     = 4
	narrowActivityMax     = 8
	mediumActivityMinBody = 12
)

// String names the breakpoint for diagnostics and tests.
func (b Breakpoint) String() string {
	switch b {
	case BreakpointCompact:
		return "compact"
	case BreakpointNarrow:
		return "narrow"
	case BreakpointMedium:
		return "medium"
	case BreakpointWide:
		return "wide"
	default:
		return "unknown"
	}
}

// Rect is a cell rectangle with its origin at the top-left of the workspace.
type Rect struct {
	X      int
	Y      int
	Width  int
	Height int
}

// Empty reports whether r covers no cells.
func (r Rect) Empty() bool {
	return r.Width <= 0 || r.Height <= 0
}

// inset shrinks r by n cells on every side, clamping to an empty rect.
func (r Rect) inset(n int) Rect {
	if r.Empty() {
		return Rect{}
	}
	width := r.Width - 2*n
	height := r.Height - 2*n
	if width < 0 {
		width = 0
	}
	if height < 0 {
		height = 0
	}
	return Rect{X: r.X + n, Y: r.Y + n, Width: width, Height: height}
}

// Layout holds the pure region calculation for one terminal size. Pane rects
// (Table, Details, Activity) describe the outer box, including the rounded
// border in non-compact modes; the *Content methods return the drawable inner
// rect.
type Layout struct {
	Width      int
	Height     int
	Breakpoint Breakpoint
	Header     Rect
	Tabs       Rect
	Command    Rect
	Notice     Rect
	Table      Rect
	Details    Rect
	Activity   Rect
	Footer     Rect
}

// TableContent returns the rect the table widget may draw into.
func (l Layout) TableContent() Rect {
	return l.paneContent(l.Table)
}

// DetailsContent returns the inner rect of the details pane, if visible.
func (l Layout) DetailsContent() Rect {
	return l.paneContent(l.Details)
}

// ActivityContent returns the inner rect of the activity pane, if visible.
func (l Layout) ActivityContent() Rect {
	return l.paneContent(l.Activity)
}

func (l Layout) paneContent(r Rect) Rect {
	if r.Empty() || l.Breakpoint == BreakpointCompact {
		return r
	}
	return r.inset(1)
}

// breakpointFor classifies a terminal size into a responsive breakpoint.
func breakpointFor(width, height int) Breakpoint {
	switch {
	case width < compactMinWidth || height < compactMinHeight:
		return BreakpointCompact
	case width <= narrowMaxWidth:
		return BreakpointNarrow
	case width >= wideMinWidth && height >= wideMinHeight:
		return BreakpointWide
	default:
		return BreakpointMedium
	}
}

// computeLayout divides a terminal of width by height cells into the workspace
// regions. Command and notice reserve one-line strips in non-compact layouts.
// The calculation is pure and safe for any dimensions.
func computeLayout(width, height int, command, notice bool) Layout {
	if width < 1 {
		width = 1
	}
	if height < 1 {
		height = 1
	}

	bp := breakpointFor(width, height)
	if bp == BreakpointCompact {
		return compactLayout(width, height, command)
	}
	return standardLayout(width, height, bp, command, notice)
}

// workspaceLayout computes the regions for the model's current tab, command
// strip, and notice state.
func (m Model) workspaceLayout() Layout {
	return computeLayout(m.width, m.height, m.hasCommandStrip(), m.hasNoticeStrip())
}

// hasCommandStrip reports whether the search or filter input needs a row.
func (m Model) hasCommandStrip() bool {
	return m.tab == TabSearch || m.filterEditing || m.filterQuery != ""
}

// hasNoticeStrip reports whether the active tab has a load or operation notice.
func (m Model) hasNoticeStrip() bool {
	return len(m.activeErrors()) > 0
}

func compactLayout(width, height int, command bool) Layout {
	layout := Layout{Width: width, Height: height, Breakpoint: BreakpointCompact}
	layout.Header = Rect{X: 0, Y: 0, Width: width, Height: 1}

	remaining := height - 1
	footerHeight := 0
	if remaining >= 2 {
		footerHeight = 1
	}

	commandHeight := 0
	if command && remaining-footerHeight >= 2 {
		commandHeight = 1
	}

	tableHeight := remaining - footerHeight - commandHeight
	y := 1
	if commandHeight == 1 {
		layout.Command = Rect{X: 0, Y: y, Width: width, Height: 1}
		y++
	}
	if tableHeight > 0 {
		layout.Table = Rect{X: 0, Y: y, Width: width, Height: tableHeight}
	}
	if footerHeight == 1 {
		layout.Footer = Rect{X: 0, Y: height - 1, Width: width, Height: 1}
	}
	return layout
}

func standardLayout(width, height int, bp Breakpoint, command, notice bool) Layout {
	layout := Layout{Width: width, Height: height, Breakpoint: bp}
	layout.Header = Rect{X: 0, Y: 0, Width: width, Height: 1}
	layout.Tabs = Rect{X: 0, Y: 1, Width: width, Height: 1}

	y := 2
	if command {
		layout.Command = Rect{X: 0, Y: y, Width: width, Height: 1}
		y++
	}
	if notice {
		layout.Notice = Rect{X: 0, Y: y, Width: width, Height: 1}
		y++
	}

	footerY := height - 1
	layout.Footer = Rect{X: 0, Y: footerY, Width: width, Height: 1}

	bodyHeight := footerY - y
	if bodyHeight <= 0 {
		return layout
	}

	if bp == BreakpointWide {
		detailsWidth := max(minDetailsWidth, min(maxDetailsWidth, width*detailsPercent/100))
		if detailsWidth >= width {
			detailsWidth = max(width-1, 0)
		}
		leftWidth := width - detailsWidth

		activityHeight := 0
		if bodyHeight >= 6 {
			activityHeight = max(3, min(wideActivityMax, bodyHeight*30/100))
		}
		tableHeight := bodyHeight - activityHeight

		if leftWidth > 0 && tableHeight > 0 {
			layout.Table = Rect{X: 0, Y: y, Width: leftWidth, Height: tableHeight}
		}
		if leftWidth > 0 && activityHeight > 0 {
			layout.Activity = Rect{X: 0, Y: y + tableHeight, Width: leftWidth, Height: activityHeight}
		}
		if detailsWidth > 0 {
			layout.Details = Rect{X: leftWidth, Y: y, Width: detailsWidth, Height: bodyHeight}
		}
		return layout
	}

	activityHeight := 0
	if bodyHeight >= mediumActivityMinBody {
		activityHeight = max(narrowActivityMin, min(narrowActivityMax, bodyHeight/4))
	}
	tableHeight := bodyHeight - activityHeight
	if tableHeight > 0 {
		layout.Table = Rect{X: 0, Y: y, Width: width, Height: tableHeight}
	}
	if activityHeight > 0 {
		layout.Activity = Rect{X: 0, Y: y + tableHeight, Width: width, Height: activityHeight}
	}
	return layout
}

func paneBorderColor(focused bool) color.Color {
	if focused {
		return mocha.Lavender
	}
	return mocha.Surface1
}

func paneTitleColor(focused bool) color.Color {
	if focused {
		return mocha.Lavender
	}
	return mocha.Subtext0
}

// renderPane draws content inside a rounded border that occupies exactly
// width columns and height rows. The title is embedded in the top border when
// it fits; long titles are truncated and long content lines are clipped.
func renderPane(title, content string, width, height int, focused bool) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	if width < 3 || height < 2 {
		return clipBlock(content, width, height)
	}

	innerWidth := width - 2
	innerHeight := height - 2
	box := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(paneBorderColor(focused)).
		Width(width).
		Height(height).
		Render(clipBlock(content, innerWidth, innerHeight))

	lines := strings.Split(box, "\n")
	if len(lines) > 0 {
		lines[0] = paneTopBorder(title, width, paneBorderColor(focused), paneTitleColor(focused))
	}
	if len(lines) > height {
		lines = lines[:height]
	}
	return strings.Join(lines, "\n")
}

// clipBlock truncates content to at most width cells per line and height
// lines. ANSI sequences are measured and preserved via lipgloss.
func clipBlock(content string, width, height int) string {
	if width <= 0 || height <= 0 {
		return ""
	}
	lines := strings.Split(content, "\n")
	if len(lines) > height {
		lines = lines[:height]
	}
	clip := lipgloss.NewStyle().MaxWidth(width)
	for i, line := range lines {
		lines[i] = clip.Render(line)
	}
	return strings.Join(lines, "\n")
}

// paneTopBorder builds the top border with an optional embedded title while
// preserving an exact display width.
func paneTopBorder(title string, width int, borderColor, titleColor color.Color) string {
	border := lipgloss.RoundedBorder()
	borderStyle := lipgloss.NewStyle().Foreground(borderColor)
	if width <= 0 {
		return ""
	}
	if width == 1 {
		return borderStyle.Render(border.TopLeft)
	}

	title = strings.TrimSpace(title)
	if title == "" || width < 7 {
		return borderStyle.Render(border.TopLeft + strings.Repeat(border.Top, width-2) + border.TopRight)
	}

	maxTitle := width - 6
	renderedTitle := lipgloss.NewStyle().MaxWidth(maxTitle).Render(title)
	titleWidth := lipgloss.Width(renderedTitle)
	fill := width - 5 - titleWidth
	if fill < 1 {
		fill = 1
	}

	return borderStyle.Render(border.TopLeft+border.Top+" ") +
		lipgloss.NewStyle().Foreground(titleColor).Bold(true).Render(renderedTitle) +
		borderStyle.Render(" "+strings.Repeat(border.Top, fill)+border.TopRight)
}

// clipLines trims rendered content to max lines so tiny terminals never scroll
// or overflow, regardless of overlays, errors, or wrapped content.
func clipLines(content string, limit int) string {
	if limit < 1 {
		limit = 1
	}
	lines := strings.Split(content, "\n")
	if len(lines) <= limit {
		return content
	}
	return strings.Join(lines[:limit], "\n")
}

// state classifies the current view for explicit loading/empty/error/ready
// rendering. Existing rows always win so a failed refresh keeps them visible.
func (m Model) state() State {
	if len(m.displayedPackages()) > 0 {
		return StateReady
	}
	if m.loading {
		return StateLoading
	}
	if len(m.activeErrors()) > 0 {
		return StateError
	}
	return StateEmpty
}

// loadingMessage names the in-flight work for the active tab.
func (m Model) loadingMessage() string {
	switch m.tab {
	case TabSearch:
		return "Searching…"
	case TabUpdates:
		return "checking for updates…"
	default:
		return "Loading installed packages…"
	}
}
