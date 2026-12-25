package ui

import (
	"image/color"
	"strings"

	"charm.land/bubbles/v2/help"
	"charm.land/bubbles/v2/table"
	"charm.land/bubbles/v2/textinput"
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

// palette holds the Catppuccin Mocha colors used across the interface.
type palette struct {
	Rosewater color.Color
	Flamingo  color.Color
	Pink      color.Color
	Mauve     color.Color
	Red       color.Color
	Maroon    color.Color
	Peach     color.Color
	Yellow    color.Color
	Green     color.Color
	Teal      color.Color
	Sky       color.Color
	Sapphire  color.Color
	Blue      color.Color
	Lavender  color.Color

	Text     color.Color
	Subtext1 color.Color
	Subtext0 color.Color
	Overlay2 color.Color
	Overlay1 color.Color
	Overlay0 color.Color
	Surface2 color.Color
	Surface1 color.Color
	Surface0 color.Color
	Base     color.Color
	Mantle   color.Color
	Crust    color.Color
}

// mocha is the Catppuccin Mocha palette.
var mocha = palette{
	Rosewater: lipgloss.Color("#f5e0dc"),
	Flamingo:  lipgloss.Color("#f2cdcd"),
	Pink:      lipgloss.Color("#f5c2e7"),
	Mauve:     lipgloss.Color("#cba6f7"),
	Red:       lipgloss.Color("#f38ba8"),
	Maroon:    lipgloss.Color("#eba0ac"),
	Peach:     lipgloss.Color("#fab387"),
	Yellow:    lipgloss.Color("#f9e2af"),
	Green:     lipgloss.Color("#a6e3a1"),
	Teal:      lipgloss.Color("#94e2d5"),
	Sky:       lipgloss.Color("#89dceb"),
	Sapphire:  lipgloss.Color("#74c7ec"),
	Blue:      lipgloss.Color("#89b4fa"),
	Lavender:  lipgloss.Color("#b4befe"),

	Text:     lipgloss.Color("#cdd6f4"),
	Subtext1: lipgloss.Color("#bac2de"),
	Subtext0: lipgloss.Color("#a6adc8"),
	Overlay2: lipgloss.Color("#9399b2"),
	Overlay1: lipgloss.Color("#7f849c"),
	Overlay0: lipgloss.Color("#6c7086"),
	Surface2: lipgloss.Color("#585b70"),
	Surface1: lipgloss.Color("#45475a"),
	Surface0: lipgloss.Color("#313244"),
	Base:     lipgloss.Color("#1e1e2e"),
	Mantle:   lipgloss.Color("#181825"),
	Crust:    lipgloss.Color("#11111b"),
}

// sourceColor returns the accent color for a package manager. Unknown future
// managers fall back to a muted overlay color.
func sourceColor(source string) color.Color {
	switch source {
	case "winget":
		return mocha.Blue
	case "scoop":
		return mocha.Green
	case "choco":
		return mocha.Peach
	case "store":
		return mocha.Mauve
	default:
		return mocha.Overlay1
	}
}

// tableStyles returns the Catppuccin table styles. Cell text keeps the
// terminal's default foreground so the selected style can color the whole row
// without nested ANSI resets breaking the row background.
func tableStyles() table.Styles {
	return table.Styles{
		Header: lipgloss.NewStyle().
			Bold(true).
			Foreground(mocha.Subtext1).
			Background(mocha.Mantle).
			Padding(0, 1).
			Transform(strings.ToUpper),
		Cell: lipgloss.NewStyle().Padding(0, 1),
		Selected: lipgloss.NewStyle().
			Bold(true).
			Foreground(mocha.Lavender).
			Background(mocha.Surface0),
	}
}

// headerBarStyle styles the full-width brand and manager status bar.
func headerBarStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(mocha.Subtext1).
		Background(mocha.Mantle)
}

// tabPillStyle styles an active or inactive tab pill.
func tabPillStyle(active bool) lipgloss.Style {
	if active {
		return lipgloss.NewStyle().
			Bold(true).
			Foreground(mocha.Crust).
			Background(mocha.Lavender).
			Padding(0, 1)
	}
	return lipgloss.NewStyle().
		Foreground(mocha.Subtext1).
		Background(mocha.Surface0).
		Padding(0, 1)
}

// modalTitleStyle styles the title at the top of confirm, summary, and help
// overlays.
func modalTitleStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(mocha.Lavender)
}

// codeBlockStyle styles command previews inside modal dialogs.
func codeBlockStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(mocha.Text).
		Background(mocha.Mantle).
		Padding(0, 1)
}

// warningStyle highlights destructive or elevation warnings such as UAC.
func warningStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Bold(true).
		Foreground(mocha.Peach)
}

// noticeStyle styles the one-line scoped error strip.
func noticeStyle() lipgloss.Style {
	return lipgloss.NewStyle().
		Foreground(mocha.Red).
		Bold(true)
}

// inputStyles returns the Catppuccin styles shared by search and filter
// inputs.
func inputStyles() textinput.Styles {
	return textinput.Styles{
		Focused: textinput.StyleState{
			Text:        lipgloss.NewStyle().Foreground(mocha.Text),
			Placeholder: lipgloss.NewStyle().Foreground(mocha.Overlay0),
			Suggestion:  lipgloss.NewStyle().Foreground(mocha.Overlay1),
			Prompt:      lipgloss.NewStyle().Foreground(mocha.Mauve).Bold(true),
		},
		Blurred: textinput.StyleState{
			Text:        lipgloss.NewStyle().Foreground(mocha.Subtext1),
			Placeholder: lipgloss.NewStyle().Foreground(mocha.Overlay0),
			Suggestion:  lipgloss.NewStyle().Foreground(mocha.Overlay1),
			Prompt:      lipgloss.NewStyle().Foreground(mocha.Subtext0),
		},
		Cursor: textinput.CursorStyle{
			Color: mocha.Peach,
			Shape: tea.CursorBar,
			Blink: true,
		},
	}
}

// helpStyles returns the Catppuccin styles for the contextual footer and the
// help overlay.
func helpStyles() help.Styles {
	return help.Styles{
		Ellipsis:       lipgloss.NewStyle().Foreground(mocha.Overlay0),
		ShortKey:       lipgloss.NewStyle().Foreground(mocha.Lavender),
		ShortDesc:      lipgloss.NewStyle().Foreground(mocha.Subtext0),
		ShortSeparator: lipgloss.NewStyle().Foreground(mocha.Surface2),
		FullKey:        lipgloss.NewStyle().Foreground(mocha.Lavender).Bold(true),
		FullDesc:       lipgloss.NewStyle().Foreground(mocha.Text),
		FullSeparator:  lipgloss.NewStyle().Foreground(mocha.Surface2),
	}
}

// spinnerStyle returns the accent style for the loading spinner.
func spinnerStyle() lipgloss.Style {
	return lipgloss.NewStyle().Foreground(mocha.Mauve)
}
