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

// ErrElevationCancelled reports that the elevated helper started but never
// wrote its exit file and did not record a launcher failure.
var ErrElevationCancelled = errors.New("elevation cancelled")

// pollInterval controls how often the log file is checked for new lines.
const pollInterval = 100 * time.Millisecond

// cancelGrace bounds how long cancellation waits for the elevated helper to
// stop its child process tree before the non-elevated launcher is killed.
const cancelGrace = 5 * time.Second

// killWait bounds waiting for the launcher to be reaped after Kill.
const killWait = 2 * time.Second

// Internal helper artifacts created inside Run's temp directory.
const (
	runnerFile   = "runner.ps1"
	helperFile   = "helper.ps1"
	launcherFile = "launch.ps1"
	startedFile  = "started.txt"
	errorFile    = "launcher-error.txt"
	declinedFile = "uac-declined.txt"
	cancelFile   = "cancel.txt"
	doneFile     = "done.txt"
)

// Request describes one command to run elevated.
type Request struct {
	File     string
	Args     []string
	LogPath  string
	ExitPath string
}

// process is the part of *exec.Cmd that Run supervises. Tests substitute a
// fake to exercise cancellation without triggering a real UAC prompt.
type process interface {
	Wait() error
	Kill() error
}

// launchFunc starts the generated launcher script.
type launchFunc func(launcherPath string) (process, error)

type execProcess struct {
	cmd *exec.Cmd
}

func (p execProcess) Wait() error {
	return p.cmd.Wait()
}

func (p execProcess) Kill() error {
	if p.cmd.Process == nil {
		return nil
	}
	return p.cmd.Process.Kill()
}

// runConfig carries the process launcher and cancellation grace period so
// tests can drive the lifecycle without PowerShell or UAC.
type runConfig struct {
	launch launchFunc
	grace  time.Duration
}

var defaultRunConfig = runConfig{launch: startLauncher, grace: cancelGrace}

func startLauncher(launcherPath string) (process, error) {
	cmd := exec.Command("powershell.exe",
		"-NoProfile", "-ExecutionPolicy", "Bypass", "-File", launcherPath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}

	if err := cmd.Start(); err != nil {
		return nil, err
	}
	return execProcess{cmd: cmd}, nil
}

// Run launches req through Start-Process -Verb RunAs, forwards complete log
// lines to onLine while the helper runs, and returns the command's exit code
// from ExitPath. Cancelling ctx writes a marker the elevated helper watches to
// stop its child process tree, waits for the launcher to exit (or kills it
// after a grace period), and reports ctx.Err().
func Run(ctx context.Context, req Request, onLine func(string)) (int, error) {
	return run(ctx, req, onLine, defaultRunConfig)
}

func run(ctx context.Context, req Request, onLine func(string), cfg runConfig) (int, error) {
	if err := ctx.Err(); err != nil {
		return -1, err
	}
	if cfg.launch == nil {
		cfg.launch = startLauncher
	}
	if cfg.grace <= 0 {
		cfg.grace = cancelGrace
	}

	dir, err := os.MkdirTemp("", "winpack-elevate-")
	if err != nil {
		return -1, fmt.Errorf("elevate: create temp dir: %w", err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	runnerPath := filepath.Join(dir, runnerFile)
	helperPath := filepath.Join(dir, helperFile)
	launcherPath := filepath.Join(dir, launcherFile)
	startedPath := filepath.Join(dir, startedFile)
	errorPath := filepath.Join(dir, errorFile)
	declinedPath := filepath.Join(dir, declinedFile)
	cancelPath := filepath.Join(dir, cancelFile)
	donePath := filepath.Join(dir, doneFile)

	if err := os.WriteFile(runnerPath, []byte(req.Script()), 0o600); err != nil {
		return -1, fmt.Errorf("elevate: write runner script: %w", err)
	}
	if err := os.WriteFile(helperPath, []byte(helperScript(runnerPath, donePath, cancelPath)), 0o600); err != nil {
		return -1, fmt.Errorf("elevate: write helper script: %w", err)
	}
	if err := os.WriteFile(launcherPath, []byte(launcherScript(helperPath, startedPath, errorPath, declinedPath)), 0o600); err != nil {
		return -1, fmt.Errorf("elevate: write launcher script: %w", err)
	}

	// Stale artifacts from an earlier attempt must never be mistaken for this
	// run's output or exit status.
	_ = os.Remove(req.ExitPath)
	_ = os.Remove(req.LogPath)

	proc, err := cfg.launch(launcherPath)
	if err != nil {
		return -1, fmt.Errorf("elevate: start helper: %w", err)
	}

	waitCh := make(chan error, 1)
	go func() {
		waitCh <- proc.Wait()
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
			return finishRun(req, waitErr, errorPath, declinedPath, startedPath)

		case <-ticker.C:
			if err := tail.poll(); err != nil {
				stopProcess(proc, waitCh, cancelPath, cfg.grace)
				return -1, fmt.Errorf("elevate: read log: %w", err)
			}

		case <-ctx.Done():
			stopProcess(proc, waitCh, cancelPath, cfg.grace)
			return -1, ctx.Err()
		}
	}
}

// stopProcess asks the elevated helper to cancel its child tree by writing the
// cancel marker, waits grace for the launcher to exit, then kills the
// non-elevated launcher and waits for it to be reaped before returning so
// callers can safely remove temporary files. If the elevated helper ignores
// the marker past the grace period, the non-elevated side cannot kill it
// directly; it may keep running after the launcher is killed and temp
// cleanup, so cancellation is best-effort for a stalled helper.
func stopProcess(proc process, waitCh <-chan error, cancelPath string, grace time.Duration) {
	_ = os.WriteFile(cancelPath, []byte("cancel\n"), 0o600)

	timer := time.NewTimer(grace)
	defer timer.Stop()
	select {
	case err := <-waitCh:
		// The process exited after cancellation; its exit status is no longer
		// relevant because the caller reports context cancellation.
		_ = err
		return
	case <-timer.C:
	}

	_ = proc.Kill()
	select {
	case err := <-waitCh:
		// Reaped after the forced kill; ignore the exit status.
		_ = err
	case <-time.After(killWait):
	}
}

// finishRun reads the exit code written by the runner script. A UAC decline
// marker maps to ErrElevationCancelled. Otherwise a missing exit file with a
// launcher error path reports the launcher's message instead of pretending the
// user cancelled elevation; a missing exit file after the launcher started the
// helper also falls back to ErrElevationCancelled.
func finishRun(req Request, waitErr error, errorPath, declinedPath, startedPath string) (int, error) {
	data, err := os.ReadFile(req.ExitPath)
	if err == nil {
		code, parseErr := strconv.Atoi(strings.TrimSpace(string(data)))
		if parseErr != nil {
			return -1, fmt.Errorf("elevate: parse exit code: %w", parseErr)
		}
		return code, nil
	}
	if !errors.Is(err, os.ErrNotExist) {
		return -1, fmt.Errorf("elevate: read exit file: %w", err)
	}

	if readTrimmed(declinedPath) != "" {
		return -1, ErrElevationCancelled
	}
	if msg := readTrimmed(errorPath); msg != "" {
		return -1, fmt.Errorf("elevate: launcher failed: %s", msg)
	}
	if _, statErr := os.Stat(startedPath); statErr != nil && waitErr != nil {
		return -1, fmt.Errorf("elevate: launcher exited before starting helper: %w", waitErr)
	}
	return -1, ErrElevationCancelled
}

func readTrimmed(path string) string {
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}
