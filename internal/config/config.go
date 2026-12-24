// Package config loads and saves winpack's JSON settings in
// %APPDATA%\winpack\config.json.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
)

// Config holds the UI preferences persisted between launches. Warning is a
// non-persisted diagnostic populated when a corrupt file falls back to defaults.
type Config struct {
	LastTab  int    `json:"last_tab"`
	SortKey  int    `json:"sort_key"`
	Filter   string `json:"filter"`
	ShowHelp bool   `json:"show_help"`
	Warning  string `json:"-"`
}

// Default returns the pristine settings used when no config exists.
func Default() Config {
	return Config{}
}

func configPath() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("config: resolve user config dir: %w", err)
	}
	return filepath.Join(base, "winpack", "config.json"), nil
}

// Load reads the config file. A missing file returns Default with no error. A
// malformed file also returns Default with no error, carrying a warning on the
// returned Config instead of blocking startup.
func Load() (Config, error) {
	path, err := configPath()
	if err != nil {
		return Default(), err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Default(), nil
		}
		return Default(), fmt.Errorf("config: read %s: %w", path, err)
	}

	var cfg Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		fallback := Default()
		fallback.Warning = fmt.Sprintf("config file %s is invalid; using defaults: %v", path, err)
		return fallback, nil
	}
	return cfg, nil
}

// Save writes cfg to %APPDATA%\winpack\config.json, creating the directory
// when needed.
func Save(cfg Config) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("config: create dir: %w", err)
	}

	cfg.Warning = ""
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("config: encode: %w", err)
	}
	data = append(data, '\n')

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("config: write %s: %w", path, err)
	}
	return nil
}
