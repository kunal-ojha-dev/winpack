// Package elevate runs a single write command through a UAC-elevated
// PowerShell helper and streams its output from a temp log file.
package elevate

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// ErrElevationCancelled reports that the elevated helper never wrote its exit
// file, which happens when the user dismisses the UAC prompt.
var ErrElevationCancelled = errors.New("elevation cancelled")

// pollInterval controls how often the log file is checked for new lines.
const pollInterval = 100 * time.Millisecond

// Request describes one command to run elevated.
type Request struct {
	File     string
	Args     []string
	LogPath  string
	ExitPath string
}

// Run launches req through Start-Process -Verb RunAs -Wait, forwards complete
// log lines to onLine while the helper runs, and returns the command's exit
// code from ExitPath. Cancelling ctx stops tailing and reports ctx.Err().
func Run(ctx context.Context, req Request, onLine func(string)) (int, error) {
	dir, err := os.MkdirTemp("", "winpack-elevate-")
	if err != nil {
		return -1, fmt.Errorf("elevate: create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	helperPath := filepath.Join(dir, "helper.ps1")
	launcherPath := filepath.Join(dir, "launch.ps1")
	if err := os.WriteFile(helperPath, []byte(req.Script()), 0o600); err != nil {
		return -1, fmt.Errorf("elevate: write helper script: %w", err)
	}
	if err := os.WriteFile(launcherPath, []byte(launcherScript(helperPath)), 0o600); err != nil {
		return -1, fmt.Errorf("elevate: write launcher script: %w", err)
	}

	// Stale artifacts from an earlier attempt must never be mistaken for this
	// run's output or exit status.
	_ = os.Remove(req.ExitPath)
	_ = os.Remove(req.LogPath)

	cmd := exec.CommandContext(ctx, "powershell.exe",
		"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", launcherPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		return -1, fmt.Errorf("elevate: start helper: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- cmd.Wait()
	}()

	tail := &logTailer{path: req.LogPath, onLine: onLine}
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()

	for {
		select {
		case waitErr := <-waitCh:
			if ctx.Err() != nil {
				return -1, ctx.Err()
			}
			if err := tail.poll(); err != nil {
				return -1, fmt.Errorf("elevate: read log: %w", err)
			}
			tail.flush()
			return finishRun(req, waitErr)

		case <-ticker.C:
			if err := tail.poll(); err != nil {
				return -1, fmt.Errorf("elevate: read log: %w", err)
			}

		case <-ctx.Done():
			_ = cmd.Process.Kill()
			return -1, ctx.Err()
		}
	}
}

// finishRun reads the exit code written by the elevated helper. A missing file
// means the helper never ran (typically UAC was dismissed), so it maps to
// ErrElevationCancelled regardless of the launcher's exit status.
func finishRun(req Request, _ error) (int, error) {
	data, err := os.ReadFile(req.ExitPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return -1, ErrElevationCancelled
		}
		return -1, fmt.Errorf("elevate: read exit file: %w", err)
	}

	code, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		return -1, fmt.Errorf("elevate: parse exit code: %w", err)
	}
	return code, nil
}
