package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadMissingReturnsDefaults(t *testing.T) {
	t.Setenv("APPDATA", t.TempDir())

	cfg, err := Load()
	if err != nil {
		t.Fatalf("load missing config: %v", err)
	}
	if cfg != Default() {
		t.Fatalf("got %+v, want defaults %+v", cfg, Default())
	}
	if cfg.Warning != "" {
		t.Fatalf("missing config should not warn, got %q", cfg.Warning)
	}
}

func TestSaveLoadRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	want := Config{
		LastTab:  2,
		SortKey:  1,
		Filter:   "git",
		ShowHelp: true,
	}
	if err := Save(want); err != nil {
		t.Fatalf("save: %v", err)
	}

	path := filepath.Join(dir, "winpack", "config.json")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config was not written to %s: %v", path, err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got != want {
		t.Fatalf("round trip = %+v, want %+v", got, want)
	}
	if got.Warning != "" {
		t.Fatalf("valid config should not warn, got %q", got.Warning)
	}
}

func TestCorruptConfigFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("APPDATA", dir)

	path := filepath.Join(dir, "winpack", "config.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte(`{"last_tab": `), 0o600); err != nil {
		t.Fatalf("write corrupt config: %v", err)
	}

	got, err := Load()
	if err != nil {
		t.Fatalf("corrupt config must not return an error: %v", err)
	}
	if got.LastTab != Default().LastTab ||
		got.SortKey != Default().SortKey ||
		got.Filter != Default().Filter ||
		got.ShowHelp != Default().ShowHelp {
		t.Fatalf("corrupt config did not fall back to defaults: %+v", got)
	}
	if got.Warning == "" {
		t.Fatal("corrupt config should carry a warning")
	}
	if !strings.Contains(strings.ToLower(got.Warning), "config") {
		t.Fatalf("warning should mention config: %q", got.Warning)
	}
}
