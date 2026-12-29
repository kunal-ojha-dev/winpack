package ui

import (
	"errors"
	"image/color"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"winpack/internal/pkgmgr"
	"winpack/internal/pkgmgr/winget"
)

func workspaceReadyModel(t *testing.T, width, height int) Model {
	t.Helper()

	m := New()
	m.managers = []pkgmgr.Manager{winget.New()}
	m = apply(t, m, tea.WindowSizeMsg{Width: width, Height: height})
	return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
			Source: "winget", Installed: true, Outdated: true,
		},
		{
			Name: "Zed", ID: "Zed.Zed", Version: "24.09",
			Source: "winget", Installed: true,
		},
	}})
}

func TestHeaderShowsBrandTabsAndManagerStatus(t *testing.T) {
	m := New()
	m.catalog = []string{"winget", "scoop", "choco", "store"}
	m = apply(t, m, tea.WindowSizeMsg{Width: 120, Height: 30})
	m = apply(t, m, ManagersMsg{Detected: []pkgmgr.Detected{
		{Manager: fakeManager{name: "winget"}, Info: pkgmgr.Info{Version: "1.30"}},
		{Manager: fakeManager{name: "scoop"}, Info: pkgmgr.Info{Version: "0.6"}},
	}})
	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{
		{Name: "Git", ID: "Git.Git", Source: "winget", Installed: true, Outdated: true},
		{Name: "7zip", ID: "7zip", Source: "scoop", Installed: true},
	}})

	lines := strings.Split(stripANSI(m.View().Content), "\n")
	if len(lines) < 2 {
		t.Fatalf("view has too few lines:\n%s", m.View().Content)
	}

	header := lines[0]
	for _, want := range []string{
		"◆ winpack", "● winget 1.30", "● scoop 0.6", "○ choco", "○ store",
	} {
		if !strings.Contains(header, want) {
			t.Fatalf("header missing %q:\n%s", want, header)
		}
	}

	tabs := lines[1]
	for _, want := range []string{"Installed 2", "Search", "Updates 0", "─"} {
		if !strings.Contains(tabs, want) {
			t.Fatalf("tab row missing %q:\n%s", want, tabs)
		}
	}

	if got := colorHex(headerBarStyle().GetBackground()); got != colorHex(mocha.Mantle) {
		t.Fatalf("header background = %s, want mantle", got)
	}
	if got := colorHex(tabPillStyle(true).GetBackground()); got != colorHex(mocha.Lavender) {
		t.Fatalf("active tab background = %s, want lavender", got)
	}
	if got := colorHex(tabPillStyle(false).GetBackground()); got != colorHex(mocha.Surface0) {
		t.Fatalf("inactive tab background = %s, want surface0", got)
	}

	if fn := tableStyles().Header.GetTransform(); fn == nil || fn("Name") != "NAME" {
		t.Fatalf("table header transform does not uppercase titles")
	}
	if got := colorHex(tableStyles().Header.GetBackground()); got != colorHex(mocha.Mantle) {
		t.Fatalf("table header background = %s, want mantle", got)
	}
	if got := colorHex(tableStyles().Selected.GetBackground()); got != colorHex(mocha.Surface0) {
		t.Fatalf("selected row background = %s, want surface0", got)
	}

	view := stripANSI(m.View().Content)
	for _, want := range []string{"NAME", "VERSION", "LATEST", "SOURCE"} {
		if !strings.Contains(view, want) {
			t.Fatalf("table is missing uppercase header %q:\n%s", want, view)
		}
	}
}

func TestDetailsPaneShowsSelectionStatusAndValidActions(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	lay := m.workspaceLayout()
	if lay.Details.Empty() {
		t.Fatalf("120x30 should show details pane, layout=%+v", lay)
	}

	view := stripANSI(m.View().Content)
	for _, want := range []string{
		"Details", "Git", "Git.Git", "winget", "outdated",
		"Installed 2.55.0 → Latest 2.56.1",
		"i install", "x uninstall", "u upgrade",
	} {
		if !strings.Contains(view, want) {
			t.Fatalf("wide view missing details text %q:\n%s", want, view)
		}
	}

	m.tab = TabSearch
	m = apply(t, m, SearchResultsMsg{
		Query: "vlc",
		Packages: []pkgmgr.Package{{
			Name: "VLC", ID: "VideoLAN.VLC", Version: "3.0.21", Source: "winget",
		}},
	})
	details := stripANSI(m.detailsContent(30))
	for _, want := range []string{"VLC", "VideoLAN.VLC", "available", "Version 3.0.21", "i install"} {
		if !strings.Contains(details, want) {
			t.Fatalf("details content missing %q:\n%s", want, details)
		}
	}
	if strings.Contains(details, "x uninstall") || strings.Contains(details, "u upgrade") {
		t.Fatalf("uninstalled search result shows invalid actions:\n%s", details)
	}

	empty := New()
	if got := stripANSI(empty.detailsContent(30)); !strings.Contains(got, "Select a package") {
		t.Fatalf("empty details pane missing next action:\n%s", got)
	}
}

func TestActivityPaneShowsOutputAndEmptyState(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	m.packages = nil
	m.refreshTable()

	emptyView := stripANSI(m.View().Content)
	for _, want := range []string{"Activity", "Run an operation"} {
		if !strings.Contains(emptyView, want) {
			t.Fatalf("activity pane missing %q:\n%s", want, emptyView)
		}
	}

	m = apply(t, m, LineMsg{Source: "winget", Text: "v1.9.0"})
	view := stripANSI(m.View().Content)
	for _, want := range []string{"Activity", "v1.9.0"} {
		if !strings.Contains(view, want) {
			t.Fatalf("activity pane missing %q:\n%s", want, view)
		}
	}
}

func TestFooterShowsStatusAndContextualHints(t *testing.T) {
	m := workspaceReadyModel(t, 120, 30)
	lines := strings.Split(stripANSI(m.View().Content), "\n")
	footer := lines[len(lines)-1]

	if !strings.Contains(footer, "2 packages installed") {
		t.Fatalf("footer missing status:\n%s", footer)
	}
	for _, want := range []string{"/ filter", "s sort", "i install", "u upgrade", "? help"} {
		if !strings.Contains(footer, want) {
			t.Fatalf("installed footer missing hint %q:\n%s", want, footer)
		}
	}

	m.tab = TabUpdates
	m.refreshTable()
	m.status = "1 updates available"
	lines = strings.Split(stripANSI(m.View().Content), "\n")
	updatesFooter := lines[len(lines)-1]
	for _, want := range []string{"U upgrade all", "x uninstall", "u upgrade"} {
		if !strings.Contains(updatesFooter, want) {
			t.Fatalf("updates footer missing hint %q:\n%s", want, updatesFooter)
		}
	}
	if strings.Contains(updatesFooter, "i install") {
		t.Fatalf("updates footer advertised invalid install hint:\n%s", updatesFooter)
	}

	search := workspaceReadyModel(t, 80, 24)
	search = apply(t, search, tea.KeyPressMsg{Code: tea.KeyTab})
	searchFooter := stripANSI(lastLine(search.View().Content))
	for _, want := range []string{"enter search", "tab switch", "ctrl+q quit"} {
		if !strings.Contains(searchFooter, want) {
			t.Fatalf("search footer missing hint %q:\n%s", want, searchFooter)
		}
	}
}

func lastLine(s string) string {
	lines := strings.Split(s, "\n")
	return lines[len(lines)-1]
}

func TestCommandStripShowsSearchAndFilter(t *testing.T) {
	m := workspaceReadyModel(t, 80, 24)
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyTab})
	lay := m.workspaceLayout()
	if lay.Command.Empty() {
		t.Fatalf("search tab should reserve a command strip, layout=%+v", lay)
	}
	searchLine := strings.Split(stripANSI(m.View().Content), "\n")[lay.Command.Y]
	if !strings.Contains(searchLine, "type a query") {
		t.Fatalf("search command strip missing placeholder:\n%s", searchLine)
	}

	filtered := workspaceReadyModel(t, 80, 24)
	filtered = apply(t, filtered, tea.KeyPressMsg{Code: '/', Text: "/"})
	filtered = typeFilter(t, filtered, "gg")
	lay = filtered.workspaceLayout()
	if lay.Command.Empty() {
		t.Fatalf("filter editing should reserve a command strip, layout=%+v", lay)
	}
	filterLine := strings.Split(stripANSI(filtered.View().Content), "\n")[lay.Command.Y]
	if !strings.Contains(filterLine, "filter:") || !strings.Contains(filterLine, "gg") {
		t.Fatalf("filter command strip missing input:\n%s", filterLine)
	}

	filtered = apply(t, filtered, tea.KeyPressMsg{Code: tea.KeyEnter})
	lay = filtered.workspaceLayout()
	if lay.Command.Empty() {
		t.Fatalf("committed filter should keep a command strip, layout=%+v", lay)
	}
	appliedLine := strings.Split(stripANSI(filtered.View().Content), "\n")[lay.Command.Y]
	if !strings.Contains(appliedLine, "filter:") || !strings.Contains(appliedLine, "gg") {
		t.Fatalf("committed filter strip missing query:\n%s", appliedLine)
	}
}

func TestNoticeStripIsSingleScopedLineAndLoggedToActivity(t *testing.T) {
	m := workspaceReadyModel(t, 100, 30)
	m = apply(t, m, InstalledMsg{
		Packages: []pkgmgr.Package{},
		Errs:     []error{errors.New("winget: network down")},
	})

	lay := m.workspaceLayout()
	if lay.Notice.Empty() {
		t.Fatalf("load error should reserve a notice strip, layout=%+v", lay)
	}
	lines := strings.Split(stripANSI(m.View().Content), "\n")
	if !strings.Contains(lines[lay.Notice.Y], "winget: network down") {
		t.Fatalf("notice strip missing error:\n%s", lines[lay.Notice.Y])
	}
	view := stripANSI(m.View().Content)
	if strings.Contains(view, "error:") {
		t.Fatalf("view still renders legacy error: lines:\n%s", view)
	}
	activity := strings.Join(m.lines, "\n")
	if !strings.Contains(activity, "winget: network down") {
		t.Fatalf("error notice was not logged to activity: %q", activity)
	}
}

func TestModalsAreCenteredAndStyled(t *testing.T) {
	if got := colorHex(modalTitleStyle().GetForeground()); got != colorHex(mocha.Lavender) {
		t.Fatalf("modal title foreground = %s, want lavender", got)
	}
	if got := colorHex(codeBlockStyle().GetBackground()); got != colorHex(mocha.Mantle) {
		t.Fatalf("code block background = %s, want mantle", got)
	}
	if got := colorHex(warningStyle().GetForeground()); got != colorHex(mocha.Peach) {
		t.Fatalf("UAC warning foreground = %s, want peach", got)
	}
	if got := colorHex(modalBoxStyle().GetBackground()); got != colorHex(mocha.Base) {
		t.Fatalf("modal background = %s, want opaque base", got)
	}

	t.Run("confirm", func(t *testing.T) {
		m := workspaceReadyModel(t, 100, 30)
		op := pkgmgr.Op{
			Kind:         pkgmgr.OpInstall,
			Manager:      m.managers[0],
			Package:      pkgmgr.Package{ID: "Git.Git", Name: "Git", Source: "winget"},
			Args:         []string{"install", "--id", "Git.Git", "-e", "--source", "winget", "--accept-package-agreements", "--accept-source-agreements", "--disable-interactivity"},
			NeedsAdmin:   true,
			UseElevation: true,
		}
		m = apply(t, m, ConfirmMsg{Op: op})

		raw := m.View().Content
		plain := stripANSI(raw)
		for _, want := range []string{
			"Confirm install", "Run this command?",
			"winget install --id Git.Git -e --source winget",
			"administrator rights (UAC)", "y / enter run", "esc cancel",
		} {
			if !strings.Contains(plain, want) {
				t.Fatalf("confirm modal missing %q:\n%s", want, plain)
			}
		}

		block, ok := m.modalBlock(100)
		if !ok {
			t.Fatal("confirm modal block missing")
		}
		wantTop := (30 - lipgloss.Height(block)) / 2
		wantLeft := (100 - lipgloss.Width(block)) / 2
		titleLine := -1
		lines := strings.Split(plain, "\n")
		for i, line := range lines {
			if strings.Contains(line, "Confirm install") {
				titleLine = i
				if idx := strings.Index(line, "Confirm install"); idx < wantLeft {
					t.Fatalf("confirm modal title starts at %d, want >= %d:\n%s", idx, wantLeft, line)
				}
				break
			}
		}
		if titleLine != wantTop+1 {
			t.Fatalf("confirm modal title line = %d, want %d:\n%s", titleLine, wantTop+1, plain)
		}
	})

	t.Run("summary", func(t *testing.T) {
		m := workspaceReadyModel(t, 100, 30)
		m.summary = []BulkOutcome{
			{Manager: "winget"},
			{Manager: "choco", Err: errors.New("boom")},
			{Manager: "scoop", Skipped: true},
		}
		m.showSummary = true

		plain := stripANSI(m.View().Content)
		for _, want := range []string{
			"Bulk upgrade", "winget: upgraded", "choco: failed: boom",
			"scoop: skipped (not supported)", "enter / esc close",
		} {
			if !strings.Contains(plain, want) {
				t.Fatalf("summary modal missing %q:\n%s", want, plain)
			}
		}
		block, _ := m.modalBlock(100)
		wantLeft := (100 - lipgloss.Width(block)) / 2
		for _, line := range strings.Split(plain, "\n") {
			if strings.Contains(line, "Bulk upgrade") {
				if idx := strings.Index(line, "Bulk upgrade"); idx < wantLeft {
					t.Fatalf("summary modal title starts at %d, want >= %d:\n%s", idx, wantLeft, line)
				}
			}
		}
	})

	t.Run("help", func(t *testing.T) {
		m := workspaceReadyModel(t, 100, 30)
		m = apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})

		plain := stripANSI(m.View().Content)
		for _, want := range []string{
			"Keyboard shortcuts", "install", "uninstall", "upgrade all",
			"filter", "cycle sort", "? / esc close",
		} {
			if !strings.Contains(plain, want) {
				t.Fatalf("help modal missing %q:\n%s", want, plain)
			}
		}
		block, _ := m.modalBlock(100)
		wantLeft := (100 - lipgloss.Width(block)) / 2
		for _, line := range strings.Split(plain, "\n") {
			if strings.Contains(line, "Keyboard shortcuts") {
				if idx := strings.Index(line, "Keyboard shortcuts"); idx < wantLeft {
					t.Fatalf("help modal title starts at %d, want >= %d:\n%s", idx, wantLeft, line)
				}
			}
		}
	})
}

func TestModalOverlayIsOpaqueAndCentered(t *testing.T) {
	const width, height = 30, 7
	workspace := strings.TrimSuffix(strings.Repeat(strings.Repeat("X", width)+"\n", height), "\n")

	modal := modalBoxStyle().Render("M")
	if lipgloss.Width(modal) != 5 || lipgloss.Height(modal) != 3 {
		t.Fatalf("test modal size = %dx%d, want 5x3", lipgloss.Width(modal), lipgloss.Height(modal))
	}

	got := strings.Split(stripANSI(compositeModal(workspace, modal, width, height)), "\n")
	if len(got) != height {
		t.Fatalf("composited height = %d, want %d", len(got), height)
	}
	for i, line := range got {
		if lipgloss.Width(line) != width {
			t.Fatalf("line %d width = %d, want %d: %q", i, lipgloss.Width(line), width, line)
		}
	}
	const left = 12 // (30-5)/2
	wantMiddle := strings.Repeat("X", left) + "│ M │" + strings.Repeat("X", width-left-5)
	if got[3] != wantMiddle {
		t.Fatalf("modal did not cover the workspace opaquely:\ngot:  %q\nwant: %q", got[3], wantMiddle)
	}
}

func TestModalOverlayExactSizeForEveryModalAndBreakpoint(t *testing.T) {
	sizes := []struct{ w, h int }{
		{20, 5}, {35, 12}, {40, 10}, {80, 24}, {100, 30}, {300, 100},
	}
	for _, size := range sizes {
		for _, modal := range []string{"confirm", "bulk confirm", "exit", "cancelling", "summary", "help"} {
			t.Run(itoa(size.w)+"x"+itoa(size.h)+"/"+modal, func(t *testing.T) {
				m := workspaceReadyModel(t, size.w, size.h)
				switch modal {
				case "confirm":
					m = apply(t, m, ConfirmMsg{Op: pkgmgr.Op{
						Kind:    pkgmgr.OpInstall,
						Package: pkgmgr.Package{ID: "Git.Git", Name: "Git", Source: "winget"},
						Args:    []string{"install", "--id", "Git.Git"},
					}})
				case "bulk confirm":
					m.bulkConfirm = true
				case "exit":
					m.confirmExit = true
				case "cancelling":
					m.exiting = true
				case "summary":
					m.summary = []BulkOutcome{{Manager: "winget"}, {Manager: "choco", Cancelled: true}}
					m.showSummary = true
				case "help":
					m.showHelp = true
				}
				lines := strings.Split(m.View().Content, "\n")
				if len(lines) != size.h {
					t.Fatalf("modal view has %d lines, want %d", len(lines), size.h)
				}
				for i, line := range lines {
					if got := lipgloss.Width(line); got != size.w {
						t.Fatalf("line %d width = %d, want %d", i, got, size.w)
					}
				}
			})
		}
	}
}

func TestDimColorBlendsTowardCrust(t *testing.T) {
	cases := []struct {
		name string
		c    color.Color
		want string
	}{
		{"text", mocha.Text, "#535667"},
		{"base", mocha.Base, "#161622"},
		{"crust stays crust", mocha.Crust, "#11111b"},
	}
	for _, tc := range cases {
		if got := colorHex(dimColor(tc.c, mocha.Text, mocha.Crust)); got != tc.want {
			t.Fatalf("%s dimmed = %s, want %s", tc.name, got, tc.want)
		}
	}
	if got := colorHex(dimColor(nil, mocha.Text, mocha.Crust)); got != "#535667" {
		t.Fatalf("nil fg fallback dimmed = %s, want #535667", got)
	}
	if got := colorHex(dimColor(nil, mocha.Base, mocha.Crust)); got != "#161622" {
		t.Fatalf("nil bg fallback dimmed = %s, want #161622", got)
	}
}

func TestDimCanvasMutatesCells(t *testing.T) {
	canvas := lipgloss.NewCanvas(4, 1)
	styled := lipgloss.NewStyle().Foreground(mocha.Text).Background(mocha.Base).Render("hi")
	canvas.Compose(lipgloss.NewLayer(styled))
	dimCanvas(canvas)

	cell := canvas.CellAt(0, 0)
	if cell == nil {
		t.Fatal("missing canvas cell")
	}
	if got := colorHex(cell.Style.Fg); got != "#535667" {
		t.Fatalf("dimmed fg = %s, want #535667", got)
	}
	if got := colorHex(cell.Style.Bg); got != "#161622" {
		t.Fatalf("dimmed bg = %s, want #161622", got)
	}
}

func TestCompactWorkspaceHidesPanesAndTabs(t *testing.T) {
	m := workspaceReadyModel(t, 35, 12)
	raw := m.View().Content
	lines := strings.Split(raw, "\n")
	if len(lines) != 12 {
		t.Fatalf("compact view rendered %d lines, want 12", len(lines))
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != 35 {
			t.Fatalf("compact line %d width = %d, want 35: %q", i, got, stripANSI(line))
		}
	}

	plain := stripANSI(raw)
	for _, want := range []string{"◆ winpack", "Installed", "NAME", "packages installed"} {
		if !strings.Contains(plain, want) {
			t.Fatalf("compact view missing %q:\n%s", want, plain)
		}
	}
	for _, unwanted := range []string{"╭", "Details", "Activity"} {
		if strings.Contains(plain, unwanted) {
			t.Fatalf("compact view should not contain %q:\n%s", unwanted, plain)
		}
	}

	withError := apply(t, m, InstalledMsg{
		Packages: []pkgmgr.Package{},
		Errs:     []error{errors.New("winget: offline")},
	})
	errorLines := strings.Split(stripANSI(withError.View().Content), "\n")
	if len(errorLines) != 12 {
		t.Fatalf("compact error view rendered %d lines, want 12", len(errorLines))
	}
	if !strings.Contains(errorLines[11], "offline") {
		t.Fatalf("compact footer missing notice:\n%s", errorLines[11])
	}
}

func TestWorkspaceLinesExactSizeAcrossBreakpoints(t *testing.T) {
	sizes := []struct{ w, h int }{
		{20, 5}, {35, 12}, {40, 10}, {50, 15}, {63, 19},
		{80, 14}, {80, 24}, {100, 20}, {140, 40}, {300, 100},
	}

	for _, size := range sizes {
		t.Run(strings.Join([]string{
			itoa(size.w), "x", itoa(size.h),
		}, ""), func(t *testing.T) {
			m := workspaceReadyModel(t, size.w, size.h)
			m = apply(t, m, LineMsg{Source: "winget", Text: "v1.9.0"})
			lines := strings.Split(m.View().Content, "\n")
			if len(lines) != size.h {
				t.Fatalf("view has %d lines, want %d", len(lines), size.h)
			}
			for i, line := range lines {
				if got := lipgloss.Width(line); got != size.w {
					t.Fatalf("line %d width = %d, want %d: %q",
						i, got, size.w, stripANSI(line))
				}
			}
		})
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var digits [20]byte
	i := len(digits)
	for n > 0 {
		i--
		digits[i] = byte('0' + n%10)
		n /= 10
	}
	return string(digits[i:])
}

func TestEmptySearchAndUpdatesDoNotShowErrors(t *testing.T) {
	m := workspaceReadyModel(t, 100, 30)
	m.tab = TabSearch
	m = apply(t, m, SearchResultsMsg{Query: "definitely-nonexistent", Packages: []pkgmgr.Package{}})

	if len(m.activeErrors()) != 0 {
		t.Fatalf("empty search recorded errors: %v", m.activeErrors())
	}
	if !m.workspaceLayout().Notice.Empty() {
		t.Fatalf("empty successful search should not reserve a notice strip")
	}
	plain := stripANSI(m.View().Content)
	if !strings.Contains(plain, `No matches for "definitely-nonexistent"`) {
		t.Fatalf("empty search state missing explanation:\n%s", plain)
	}

	m.tab = TabUpdates
	m = apply(t, m, UpdatesMsg{Packages: []pkgmgr.Package{}})
	if len(m.activeErrors()) != 0 {
		t.Fatalf("empty updates recorded errors: %v", m.activeErrors())
	}
	plain = stripANSI(m.View().Content)
	if !strings.Contains(plain, "No updates found") {
		t.Fatalf("empty updates state missing explanation:\n%s", plain)
	}
}
