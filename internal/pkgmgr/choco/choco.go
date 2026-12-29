// Package choco integrates the Chocolatey package manager.
package choco

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"winpack/internal/elevate"
	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

type runnerFunc func(context.Context, runner.Spec, io.Writer) (runner.Result, error)
type lookPathFunc func(string) (string, error)
type elevateFunc func(context.Context, elevate.Request, func(string)) (int, error)

type manager struct {
	run      runnerFunc
	lookPath lookPathFunc
	elevate  elevateFunc
}

// New returns a Chocolatey manager.
func New() pkgmgr.Manager {
	return &manager{run: runner.Run, lookPath: runner.LookPath, elevate: elevate.Run}
}

// Name implements pkgmgr.Manager.
func (m *manager) Name() string {
	return source
}

// Detect implements pkgmgr.Manager.
func (m *manager) Detect(ctx context.Context) (pkgmgr.Info, error) {
	path, err := m.lookPath("choco")
	if err != nil {
		return pkgmgr.Info{}, err
	}

	var out bytes.Buffer
	if _, err := m.run(ctx, runner.Spec{Name: path, Args: []string{"--version"}}, &out); err != nil {
		return pkgmgr.Info{}, err
	}

	return pkgmgr.Info{
		Version:    strings.TrimSpace(out.String()),
		Path:       path,
		NeedsAdmin: true,
	}, nil
}

// Installed implements pkgmgr.Manager.
func (m *manager) Installed(ctx context.Context) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "list", "--local-only", "--limit-output")
	if err != nil {
		return nil, err
	}

	pkgs, err := parseLimitOutput(data)
	if err != nil {
		return nil, err
	}
	for i := range pkgs {
		pkgs[i].Installed = true
	}
	return pkgs, nil
}

// Search implements pkgmgr.Manager. A blank query returns no rows without
// running choco.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	data, err := m.output(ctx, "search", query, "--limit-output")
	if err != nil {
		if isNoMatchSearch(data, err) {
			return nil, nil
		}
		return nil, err
	}
	pkgs, parseErr := parseLimitOutput(data)
	if parseErr != nil && isNoMatchOutput(data) {
		return nil, nil
	}
	return pkgs, parseErr
}

// noMatchPattern matches Chocolatey's zero-result summary at the start of a
// line without matching non-zero counts such as "10 packages found".
var noMatchPattern = regexp.MustCompile(`(?m)^[ \t]*(?:0|no) packages? found\b`)

// isNoMatchOutput reports whether Chocolatey's output says the search matched
// nothing.
func isNoMatchOutput(data []byte) bool {
	return noMatchPattern.MatchString(strings.ToLower(string(data)))
}

// isNoMatchSearch reports whether a failed search simply matched nothing.
// Cancellation and deadline errors are always real failures.
func isNoMatchSearch(data []byte, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return isNoMatchOutput(data)
}

// Updates implements pkgmgr.Manager.
func (m *manager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "outdated", "--limit-output")
	if err != nil {
		return nil, err
	}
	return parseOutdated(data)
}

// Install implements pkgmgr.Manager.
func (m *manager) Install(ctx context.Context, pkg pkgmgr.Package, out io.Writer) error {
	return m.write(ctx, pkgmgr.OpInstall, pkg, out)
}

// Uninstall implements pkgmgr.Manager.
func (m *manager) Uninstall(ctx context.Context, pkg pkgmgr.Package, out io.Writer) error {
	return m.write(ctx, pkgmgr.OpUninstall, pkg, out)
}

// Upgrade implements pkgmgr.Manager.
func (m *manager) Upgrade(ctx context.Context, pkg pkgmgr.Package, out io.Writer) error {
	return m.write(ctx, pkgmgr.OpUpgrade, pkg, out)
}

// UpgradeAll implements pkgmgr.BulkUpgrader.
func (m *manager) UpgradeAll(ctx context.Context, out io.Writer) error {
	return m.writeArgs(ctx, pkgmgr.OpUpgrade, []string{"upgrade", "all", "-y", "--no-progress"}, out)
}

func (m *manager) write(ctx context.Context, kind pkgmgr.OpKind, pkg pkgmgr.Package, out io.Writer) error {
	args, _ := m.ArgsFor(kind, pkg)
	if len(args) == 0 {
		return fmt.Errorf("%s %s: %w", source, kind, pkgmgr.ErrNotSupported)
	}
	return m.writeArgs(ctx, kind, args, out)
}

// writeArgs routes every Chocolatey write through the elevated helper. The
// helper's output is streamed line by line to out so the TUI log pane sees
// progress while UAC is pending and after the command runs.
func (m *manager) writeArgs(ctx context.Context, kind pkgmgr.OpKind, args []string, out io.Writer) error {
	path, err := m.lookPath("choco")
	if err != nil {
		return fmt.Errorf("%s %s: %w", source, kind, err)
	}

	dir, err := os.MkdirTemp("", "winpack-choco-")
	if err != nil {
		return fmt.Errorf("%s %s: %w", source, kind, err)
	}
	defer func() { _ = os.RemoveAll(dir) }()

	req := elevate.Request{
		File:     path,
		Args:     append([]string(nil), args...),
		LogPath:  filepath.Join(dir, "choco.log"),
		ExitPath: filepath.Join(dir, "choco.exit"),
	}

	runElevated := m.elevate
	if runElevated == nil {
		runElevated = elevate.Run
	}

	onLine := func(text string) {
		if out == nil {
			return
		}
		_, _ = fmt.Fprintln(out, runner.Sanitize(text))
	}

	code, err := runElevated(ctx, req, onLine)
	if err != nil {
		return fmt.Errorf("%s %s: %w", source, kind, err)
	}
	if code != 0 {
		return fmt.Errorf("%s %s: exit code %d", source, kind, code)
	}
	return nil
}

var (
	_ pkgmgr.ArgBuilder   = (*manager)(nil)
	_ pkgmgr.BulkUpgrader = (*manager)(nil)
)

func (m *manager) output(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	_, err := m.run(ctx, runner.Spec{Name: "choco", Args: args}, &out)
	return out.Bytes(), err
}
