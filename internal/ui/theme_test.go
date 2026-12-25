package ui

import (
	"fmt"
	"image/color"
	"testing"
)

func colorHex(c color.Color) string {
	r, g, b, _ := c.RGBA()
	return fmt.Sprintf("#%02x%02x%02x", uint8(r>>8), uint8(g>>8), uint8(b>>8))
}

func TestMochaPaletteValues(t *testing.T) {
	cases := []struct {
		name string
		got  color.Color
		want string
	}{
		{"rosewater", mocha.Rosewater, "#f5e0dc"},
		{"flamingo", mocha.Flamingo, "#f2cdcd"},
		{"pink", mocha.Pink, "#f5c2e7"},
		{"mauve", mocha.Mauve, "#cba6f7"},
		{"red", mocha.Red, "#f38ba8"},
		{"maroon", mocha.Maroon, "#eba0ac"},
		{"peach", mocha.Peach, "#fab387"},
		{"yellow", mocha.Yellow, "#f9e2af"},
		{"green", mocha.Green, "#a6e3a1"},
		{"teal", mocha.Teal, "#94e2d5"},
		{"sky", mocha.Sky, "#89dceb"},
		{"sapphire", mocha.Sapphire, "#74c7ec"},
		{"blue", mocha.Blue, "#89b4fa"},
		{"lavender", mocha.Lavender, "#b4befe"},
		{"text", mocha.Text, "#cdd6f4"},
		{"subtext1", mocha.Subtext1, "#bac2de"},
		{"subtext0", mocha.Subtext0, "#a6adc8"},
		{"overlay2", mocha.Overlay2, "#9399b2"},
		{"overlay1", mocha.Overlay1, "#7f849c"},
		{"overlay0", mocha.Overlay0, "#6c7086"},
		{"surface2", mocha.Surface2, "#585b70"},
		{"surface1", mocha.Surface1, "#45475a"},
		{"surface0", mocha.Surface0, "#313244"},
		{"base", mocha.Base, "#1e1e2e"},
		{"mantle", mocha.Mantle, "#181825"},
		{"crust", mocha.Crust, "#11111b"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := colorHex(tc.got); got != tc.want {
				t.Fatalf("%s = %s, want %s", tc.name, got, tc.want)
			}
		})
	}
}

func TestSourceColorMapping(t *testing.T) {
	cases := []struct {
		source string
		want   string
	}{
		{"winget", colorHex(mocha.Blue)},
		{"scoop", colorHex(mocha.Green)},
		{"choco", colorHex(mocha.Peach)},
		{"store", colorHex(mocha.Mauve)},
		{"future-manager", colorHex(mocha.Overlay1)},
	}

	for _, tc := range cases {
		t.Run(tc.source, func(t *testing.T) {
			if got := colorHex(sourceColor(tc.source)); got != tc.want {
				t.Fatalf("sourceColor(%q) = %s, want %s", tc.source, got, tc.want)
			}
		})
	}
}
