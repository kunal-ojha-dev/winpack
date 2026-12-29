package main

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/ui"
)

func TestIgnoreInterruptDropsOnlyInterruptMessages(t *testing.T) {
	m := ui.New()
	if got := ignoreInterrupt(m, tea.InterruptMsg{}); got != nil {
		t.Fatalf("interrupt message = %T, want nil", got)
	}
	key := tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	if got := ignoreInterrupt(m, key); got != key {
		t.Fatalf("key press was filtered: %T", got)
	}
}

// TestSettingsToSaveUsesFinalModel pins the Bubble Tea value-receiver trap:
// Update returns a new Model value, so the startup *Model pointer still holds
// the original preferences after Run. Saving from it silently drops changes.
func TestSettingsToSaveUsesFinalModel(t *testing.T) {
	startup := ui.New()
	startup.ApplySettings(ui.Settings{Tab: int(ui.TabInstalled), SortKey: 0, Filter: "", ShowHelp: false})

	// Move from Installed to Search and cycle sort; the returned model owns
	// the changed settings while startup stays unchanged.
	updated, _ := startup.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	updated, _ = updated.Update(tea.KeyPressMsg{Code: 's', Text: "s"})
	final, ok := updated.(ui.Model)
	if !ok {
		t.Fatalf("Update returned %T, want ui.Model", updated)
	}

	if startup.Settings().Tab == final.Settings().Tab {
		t.Fatal("test setup failed: startup and final tab settings match")
	}

	got := settingsToSave(final, &startup)
	want := final.Settings()
	if got != want {
		t.Fatalf("settingsToSave = %+v, want final model settings %+v", got, want)
	}
	if got == startup.Settings() {
		t.Fatalf("settingsToSave returned stale startup settings %+v", got)
	}

	// Pointer final models and nil fallbacks are handled defensively.
	if got := settingsToSave(&final, &startup); got != want {
		t.Fatalf("settingsToSave(*ui.Model) = %+v, want %+v", got, want)
	}
	if got := settingsToSave(nil, &startup); got != startup.Settings() {
		t.Fatalf("settingsToSave(nil) = %+v, want fallback %+v", got, startup.Settings())
	}
}
