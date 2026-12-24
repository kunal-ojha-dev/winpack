package ui

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

// NewLogger opens (creating if needed) the session log at
// %LOCALAPPDATA%\winpack\logs\winpack-<date>.log in append mode.
func NewLogger() (*os.File, error) {
	base, err := os.UserCacheDir()
	if err != nil {
		return nil, fmt.Errorf("log: resolve user cache dir: %w", err)
	}

	dir := filepath.Join(base, "winpack", "logs")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("log: create log dir: %w", err)
	}

	name := "winpack-" + time.Now().Format("2006-01-02") + ".log"
	f, err := os.OpenFile(filepath.Join(dir, name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, fmt.Errorf("log: open %s: %w", name, err)
	}
	return f, nil
}

// SetLogger attaches the session log file that receives every log-pane line.
func (m *Model) SetLogger(w io.Writer) {
	m.logger = w
}
