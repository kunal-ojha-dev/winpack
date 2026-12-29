package ui

import (
	"strings"
	"testing"

	"charm.land/bubbles/v2/key"
	tea "charm.land/bubbletea/v2"
)

func TestKeymapBindingsAreUnique(t *testing.T) {
	km := DefaultKeyMap()
	actions := []struct {
		name    string
		binding key.Binding
	}{
		{"up", km.Up},
		{"down", km.Down},
		{"filter", km.Filter},
		{"sort", km.Sort},
		{"install", km.Install},
		{"uninstall", km.Uninstall},
		{"upgrade", km.Upgrade},
		{"upgrade all", km.UpgradeAll},
		{"cancel", km.Cancel},
		{"help", km.Help},
		{"quit", km.Quit},
	}

	seen := make(map[string]string)
	for _, action := range actions {
		keys := action.binding.Keys()
		if len(keys) == 0 {
			t.Fatalf("action %q has no bindings", action.name)
		}
		for _, k := range keys {
			if other, ok := seen[k]; ok {
				t.Fatalf("key %q is shared by %q and %q", k, other, action.name)
			}
			seen[k] = action.name
		}
		if help := action.binding.Help(); help.Key == "" || help.Desc == "" {
			t.Fatalf("action %q is missing help text: %+v", action.name, help)
		}
	}
}

func TestQuitBindingIsCtrlQOnly(t *testing.T) {
	quit := DefaultKeyMap().Quit
	if got := quit.Keys(); len(got) != 1 || got[0] != "ctrl+q" {
		t.Fatalf("quit keys = %v, want [ctrl+q]", got)
	}
	if help := quit.Help(); help.Key != "ctrl+q" || help.Desc != "quit" {
		t.Fatalf("quit help = %+v, want ctrl+q quit", help)
	}
}

func TestHelpToggle(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 100, Height: 30})

	m = apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
	if !m.showHelp {
		t.Fatal("? did not open the help overlay")
	}

	view := m.View().Content
	for _, want := range []string{"Keyboard shortcuts", "install", "uninstall", "upgrade all", "filter", "cycle sort"} {
		if !strings.Contains(view, want) {
			t.Fatalf("help overlay missing %q:\n%s", want, view)
		}
	}

	m = apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
	if m.showHelp {
		t.Fatal("? did not close the help overlay")
	}

	m = apply(t, m, tea.KeyPressMsg{Code: '?', Text: "?"})
	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})
	if m.showHelp {
		t.Fatal("esc did not close the help overlay")
	}

	// Normal status bar uses the keymap's ShortHelp.
	statusBar := m.View().Content
	for _, want := range []string{"filter", "install", "upgrade"} {
		if !strings.Contains(statusBar, want) {
			t.Fatalf("status bar missing short help %q:\n%s", want, statusBar)
		}
	}
}
