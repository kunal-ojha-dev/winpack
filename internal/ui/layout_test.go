package ui

import (
	"errors"
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"winpack/internal/pkgmgr"
)

var ansiPattern = regexp.MustCompile(`\x1b\[[0-9;?]*[ -/]*[@-~]`)

func stripANSI(s string) string {
	return ansiPattern.ReplaceAllString(s, "")
}

func assertRect(t *testing.T, name string, got, want Rect) {
	t.Helper()
	if got != want {
		t.Fatalf("%s = %+v, want %+v", name, got, want)
	}
}

func TestBreakpointClassification(t *testing.T) {
	cases := []struct {
		w, h int
		want Breakpoint
	}{
		{20, 5, BreakpointCompact},
		{39, 30, BreakpointCompact},
		{40, 9, BreakpointCompact},
		{40, 10, BreakpointNarrow},
		{63, 24, BreakpointNarrow},
		{64, 9, BreakpointCompact},
		{64, 10, BreakpointMedium},
		{99, 24, BreakpointMedium},
		{100, 19, BreakpointMedium},
		{100, 20, BreakpointWide},
		{200, 50, BreakpointWide},
	}

	for _, tc := range cases {
		if got := breakpointFor(tc.w, tc.h); got != tc.want {
			t.Fatalf("breakpointFor(%d, %d) = %v, want %v", tc.w, tc.h, got, tc.want)
		}
	}
}

func TestLayoutCompact(t *testing.T) {
	compact := computeLayout(39, 24, false, false)
	if compact.Breakpoint != BreakpointCompact {
		t.Fatalf("39x24 breakpoint = %v, want compact", compact.Breakpoint)
	}
	assertRect(t, "compact header", compact.Header, Rect{0, 0, 39, 1})
	assertRect(t, "compact tabs", compact.Tabs, Rect{})
	assertRect(t, "compact command", compact.Command, Rect{})
	assertRect(t, "compact notice", compact.Notice, Rect{})
	assertRect(t, "compact table", compact.Table, Rect{0, 1, 39, 22})
	assertRect(t, "compact details", compact.Details, Rect{})
	assertRect(t, "compact activity", compact.Activity, Rect{})
	assertRect(t, "compact footer", compact.Footer, Rect{0, 23, 39, 1})

	tiny := computeLayout(20, 5, true, true)
	assertRect(t, "tiny header", tiny.Header, Rect{0, 0, 20, 1})
	assertRect(t, "tiny command", tiny.Command, Rect{0, 1, 20, 1})
	assertRect(t, "tiny table", tiny.Table, Rect{0, 2, 20, 2})
	assertRect(t, "tiny notice", tiny.Notice, Rect{})
	assertRect(t, "tiny footer", tiny.Footer, Rect{0, 4, 20, 1})
}

func TestLayoutNarrow(t *testing.T) {
	narrow := computeLayout(40, 24, false, false)
	if narrow.Breakpoint != BreakpointNarrow {
		t.Fatalf("40x24 breakpoint = %v, want narrow", narrow.Breakpoint)
	}
	assertRect(t, "narrow header", narrow.Header, Rect{0, 0, 40, 1})
	assertRect(t, "narrow tabs", narrow.Tabs, Rect{0, 1, 40, 1})
	assertRect(t, "narrow table", narrow.Table, Rect{0, 2, 40, 16})
	assertRect(t, "narrow activity", narrow.Activity, Rect{0, 18, 40, 5})
	assertRect(t, "narrow details", narrow.Details, Rect{})
	assertRect(t, "narrow footer", narrow.Footer, Rect{0, 23, 40, 1})
}

func TestLayoutMediumShowsActivityOnlyWhenTallEnough(t *testing.T) {
	medium := computeLayout(80, 24, false, false)
	if medium.Breakpoint != BreakpointMedium {
		t.Fatalf("80x24 breakpoint = %v, want medium", medium.Breakpoint)
	}
	assertRect(t, "medium table", medium.Table, Rect{0, 2, 80, 16})
	assertRect(t, "medium activity", medium.Activity, Rect{0, 18, 80, 5})
	assertRect(t, "medium details", medium.Details, Rect{})
	assertRect(t, "medium footer", medium.Footer, Rect{0, 23, 80, 1})
	assertRect(t, "medium table content", medium.TableContent(), Rect{1, 3, 78, 14})
	assertRect(t, "medium activity content", medium.ActivityContent(), Rect{1, 19, 78, 3})
	assertRect(t, "medium details content", medium.DetailsContent(), Rect{})

	short := computeLayout(80, 14, false, false)
	if short.Activity.Empty() != true {
		t.Fatalf("80x14 should hide the activity pane, got %+v", short.Activity)
	}
	assertRect(t, "short table", short.Table, Rect{0, 2, 80, 11})
	assertRect(t, "short footer", short.Footer, Rect{0, 13, 80, 1})

	tallEnough := computeLayout(80, 15, false, false)
	assertRect(t, "15-row activity", tallEnough.Activity, Rect{0, 10, 80, 4})
	assertRect(t, "15-row table", tallEnough.Table, Rect{0, 2, 80, 8})
}

func TestLayoutWide(t *testing.T) {
	wide := computeLayout(100, 30, false, false)
	if wide.Breakpoint != BreakpointWide {
		t.Fatalf("100x30 breakpoint = %v, want wide", wide.Breakpoint)
	}
	assertRect(t, "wide table", wide.Table, Rect{0, 2, 72, 19})
	assertRect(t, "wide activity", wide.Activity, Rect{0, 21, 72, 8})
	assertRect(t, "wide details", wide.Details, Rect{72, 2, 28, 27})
	assertRect(t, "wide footer", wide.Footer, Rect{0, 29, 100, 1})
	assertRect(t, "wide table content", wide.TableContent(), Rect{1, 3, 70, 17})
	assertRect(t, "wide activity content", wide.ActivityContent(), Rect{1, 22, 70, 6})
	assertRect(t, "wide details content", wide.DetailsContent(), Rect{73, 3, 26, 25})

	mid := computeLayout(120, 30, false, false)
	assertRect(t, "120 details", mid.Details, Rect{87, 2, 33, 27})

	huge := computeLayout(300, 100, false, false)
	assertRect(t, "300 table", huge.Table, Rect{0, 2, 262, 87})
	assertRect(t, "300 activity", huge.Activity, Rect{0, 89, 262, 10})
	assertRect(t, "300 details", huge.Details, Rect{262, 2, 38, 97})
	assertRect(t, "300 footer", huge.Footer, Rect{0, 99, 300, 1})
}

func TestLayoutCommandAndNoticeStrips(t *testing.T) {
	withStrips := computeLayout(80, 24, true, true)
	assertRect(t, "command", withStrips.Command, Rect{0, 2, 80, 1})
	assertRect(t, "notice", withStrips.Notice, Rect{0, 3, 80, 1})
	assertRect(t, "table", withStrips.Table, Rect{0, 4, 80, 15})
	assertRect(t, "activity", withStrips.Activity, Rect{0, 19, 80, 4})

	wide := computeLayout(100, 20, true, true)
	assertRect(t, "wide command", wide.Command, Rect{0, 2, 100, 1})
	assertRect(t, "wide notice", wide.Notice, Rect{0, 3, 100, 1})
	assertRect(t, "wide table", wide.Table, Rect{0, 4, 72, 11})
	assertRect(t, "wide activity", wide.Activity, Rect{0, 15, 72, 4})
	assertRect(t, "wide details", wide.Details, Rect{72, 4, 28, 15})
}

func TestLayoutRectsStayInBoundsAcrossSizes(t *testing.T) {
	sizes := []struct{ w, h int }{
		{10, 5}, {20, 5}, {39, 9}, {40, 10}, {63, 19}, {64, 19},
		{80, 14}, {80, 15}, {80, 24}, {99, 40}, {100, 20}, {140, 50}, {300, 100},
	}
	options := []struct {
		name            string
		command, notice bool
	}{
		{"plain", false, false},
		{"command", true, false},
		{"notice", false, true},
		{"both", true, true},
	}

	for _, size := range sizes {
		for _, opt := range options {
			layout := computeLayout(size.w, size.h, opt.command, opt.notice)
			rects := []struct {
				name string
				r    Rect
			}{
				{"header", layout.Header},
				{"tabs", layout.Tabs},
				{"command", layout.Command},
				{"notice", layout.Notice},
				{"table", layout.Table},
				{"details", layout.Details},
				{"activity", layout.Activity},
				{"footer", layout.Footer},
			}

			for _, entry := range rects {
				r := entry.r
				if r.Empty() {
					continue
				}
				if r.X < 0 || r.Y < 0 || r.X+r.Width > size.w || r.Y+r.Height > size.h {
					t.Fatalf("%dx%d %s: %s out of bounds: %+v", size.w, size.h, opt.name, entry.name, r)
				}
			}

			for i := range rects {
				for j := i + 1; j < len(rects); j++ {
					if overlaps(rects[i].r, rects[j].r) {
						t.Fatalf("%dx%d %s: %s %+v overlaps %s %+v", size.w, size.h, opt.name,
							rects[i].name, rects[i].r, rects[j].name, rects[j].r)
					}
				}
			}

			if size.w >= 10 && size.h >= 5 && layout.Table.Height < 1 {
				t.Fatalf("%dx%d %s: table height = %d, want >= 1", size.w, size.h, opt.name, layout.Table.Height)
			}
		}
	}
}

func overlaps(a, b Rect) bool {
	if a.Empty() || b.Empty() {
		return false
	}
	return a.X < b.X+b.Width && b.X < a.X+a.Width &&
		a.Y < b.Y+b.Height && b.Y < a.Y+a.Height
}

func layoutTestModel() Model {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	return m
}

func TestRenderPaneExactSizeAndTitle(t *testing.T) {
	content := "alpha\nbeta\ngamma is a far too long line that must not wrap or spill over\nomega"
	out := renderPane("Installed", content, 24, 7, true)
	plain := stripANSI(out)
	lines := strings.Split(plain, "\n")
	if len(lines) != 7 {
		t.Fatalf("pane rendered %d lines, want 7:\n%s", len(lines), plain)
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != 24 {
			t.Fatalf("pane line %d width = %d, want 24: %q", i, got, line)
		}
	}
	if !strings.Contains(lines[0], "Installed") {
		t.Fatalf("top border missing title: %q", lines[0])
	}
	if !strings.HasPrefix(lines[0], "╭") || !strings.HasSuffix(lines[0], "╮") {
		t.Fatalf("top border glyphs wrong: %q", lines[0])
	}
	for i, line := range lines[1 : len(lines)-1] {
		if !strings.HasPrefix(line, "│") || !strings.HasSuffix(line, "│") {
			t.Fatalf("body line %d lacks side borders: %q", i+1, line)
		}
	}
	last := lines[len(lines)-1]
	if !strings.HasPrefix(last, "╰") || !strings.HasSuffix(last, "╯") {
		t.Fatalf("bottom border glyphs wrong: %q", last)
	}
	if !strings.Contains(plain, "alpha") || !strings.Contains(plain, "omega") {
		t.Fatalf("pane content missing:\n%s", plain)
	}
	if strings.Contains(plain, "spill over") {
		t.Fatalf("long content line was not clipped:\n%s", plain)
	}
}

func TestRenderPaneTruncatesLongTitle(t *testing.T) {
	out := stripANSI(renderPane("VeryLongPaneTitle", "x", 12, 4, false))
	lines := strings.Split(out, "\n")
	if len(lines) != 4 {
		t.Fatalf("pane rendered %d lines, want 4:\n%s", len(lines), out)
	}
	if got := lipgloss.Width(lines[0]); got != 12 {
		t.Fatalf("top border width = %d, want 12: %q", got, lines[0])
	}
	if !strings.Contains(lines[0], "Very") {
		t.Fatalf("truncated title missing prefix: %q", lines[0])
	}
	if !strings.HasSuffix(lines[0], "╮") {
		t.Fatalf("top border missing corner: %q", lines[0])
	}
}

func TestRenderPaneDegenerateSizesDoNotPanic(t *testing.T) {
	for _, w := range []int{-1, 0, 1, 2, 3, 4, 5} {
		for _, h := range []int{-1, 0, 1, 2, 3} {
			out := renderPane("Title", "body\nmore", w, h, false)
			if w > 0 && h > 0 && out == "" {
				t.Fatalf("renderPane(%d, %d) returned empty output", w, h)
			}
			if w >= 3 && h >= 2 {
				if got := lipgloss.Height(out); got != h {
					t.Fatalf("renderPane(%d, %d) height = %d, want %d:\n%s", w, h, got, h, stripANSI(out))
				}
				for i, line := range strings.Split(stripANSI(out), "\n") {
					if got := lipgloss.Width(line); got != w {
						t.Fatalf("renderPane(%d, %d) line %d width = %d, want %d: %q", w, h, i, got, w, line)
					}
				}
			}
		}
	}
}

func TestPaneColorsFollowFocus(t *testing.T) {
	if got := colorHex(paneBorderColor(true)); got != colorHex(mocha.Lavender) {
		t.Fatalf("focused pane border = %s, want lavender", got)
	}
	if got := colorHex(paneBorderColor(false)); got != colorHex(mocha.Surface1) {
		t.Fatalf("unfocused pane border = %s, want surface1", got)
	}
	if got := colorHex(paneTitleColor(true)); got != colorHex(mocha.Lavender) {
		t.Fatalf("focused pane title = %s, want lavender", got)
	}
	if got := colorHex(paneTitleColor(false)); got != colorHex(mocha.Subtext0) {
		t.Fatalf("unfocused pane title = %s, want subtext0", got)
	}
}

func TestTableColumnsFitAvailableWidth(t *testing.T) {
	for _, width := range []int{10, 11, 13, 14, 15, 20, 31, 32, 33, 34, 40, 47, 48, 49, 63, 64, 80, 100, 160} {
		cols := tableColumns(width)
		if len(cols) == 0 {
			t.Fatalf("tableColumns(%d) returned no columns", width)
		}
		total := 0
		for _, col := range cols {
			if col.Width < 1 {
				t.Fatalf("tableColumns(%d): %q width = %d, want >= 1", width, col.Title, col.Width)
			}
			total += col.Width + 2
		}
		if total > width {
			t.Fatalf("tableColumns(%d) needs %d cells: %+v", width, total, cols)
		}
	}
}

func TestTableColumnsAdaptToWidth(t *testing.T) {
	cases := []struct {
		width int
		want  string
	}{
		{10, "Name"},
		{13, "Name"},
		{14, "Name,Latest"},
		{20, "Name,Latest"},
		{33, "Name,Latest"},
		{34, "Name,Version,Latest"},
		{47, "Name,Version,Latest"},
		{48, "Name,Version,Latest,Source"},
		{80, "Name,Version,Latest,Source"},
	}

	for _, tc := range cases {
		cols := tableColumns(tc.width)
		titles := make([]string, len(cols))
		for i, col := range cols {
			titles[i] = col.Title
		}
		if got := strings.Join(titles, ","); got != tc.want {
			t.Fatalf("tableColumns(%d) = %s, want %s", tc.width, got, tc.want)
		}
	}
}

func TestViewNeverPanicsAcrossSizes(t *testing.T) {
	ready := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
			Name: "Git", ID: "Git.Git", Version: "2.55.0", Latest: "2.56.1",
			Source: "winget", Installed: true, Outdated: true,
		}}})
	}
	loading := func() Model {
		m := New()
		m.loading = true
		return m
	}
	empty := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{}})
	}
	errored := func() Model {
		m := New()
		m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
		return apply(t, m, InstalledMsg{Errs: []error{errors.New("boom")}})
	}
	helpOpen := func() Model {
		m := ready()
		return apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
	}

	views := []struct {
		name string
		make func() Model
	}{
		{"ready", ready},
		{"loading", loading},
		{"empty", empty},
		{"error", errored},
		{"help", helpOpen},
	}

	for _, view := range views {
		for w := 10; w <= 300; w += 23 {
			for h := 5; h <= 100; h += 5 {
				m := view.make()
				m = apply(t, m, tea.WindowSizeMsg{Width: w, Height: h})
				if got := m.View().Content; got == "" {
					t.Fatalf("%s view at %dx%d is empty", view.name, w, h)
				}
			}
		}
	}
}

func TestStatesRenderExplicitly(t *testing.T) {
	m := New()
	m.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	m = apply(t, m, tea.WindowSizeMsg{Width: 100, Height: 30})

	if got := m.state(); got != StateEmpty {
		t.Fatalf("fresh model state = %v, want StateEmpty", got)
	}

	m = apply(t, m, InstalledMsg{Packages: []pkgmgr.Package{{
		Name: "Git", ID: "Git.Git", Source: "winget", Installed: true,
	}}})
	if got := m.state(); got != StateReady {
		t.Fatalf("populated model state = %v, want StateReady", got)
	}

	m = apply(t, m, InstalledMsg{Errs: []error{errors.New("boom")}})
	if got := m.state(); got != StateReady {
		t.Fatalf("rows plus error should stay StateReady, got %v", got)
	}

	empty := New()
	empty.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	empty.loading = true
	if got := empty.state(); got != StateLoading {
		t.Fatalf("loading model state = %v, want StateLoading", got)
	}
	if !strings.Contains(empty.View().Content, "Loading") {
		t.Fatalf("loading state missing message:\n%s", empty.View().Content)
	}

	failed := New()
	failed.managers = []pkgmgr.Manager{fakeManager{name: "winget"}}
	failed = apply(t, failed, InstalledMsg{Errs: []error{errors.New("boom")}})
	if got := failed.state(); got != StateError {
		t.Fatalf("failed model state = %v, want StateError", got)
	}
	if view := failed.View().Content; !strings.Contains(view, "boom") || !strings.Contains(view, "retry") {
		t.Fatalf("error state should show the error and next action:\n%s", view)
	}
}
