// Package scoop integrates the Scoop package manager.
package scoop

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

// noMatchesText is the warning Scoop prints when a search has no matches.
const noMatchesText = "no matches found"

type runnerFunc func(context.Context, runner.Spec, io.Writer) (runner.Result, error)
type lookPathFunc func(string) (string, error)

type manager struct {
	run      runnerFunc
	lookPath lookPathFunc
}

// New returns a Scoop manager.
func New() pkgmgr.Manager {
	return &manager{run: runner.Run, lookPath: runner.LookPath}
}

// Name implements pkgmgr.Manager.
func (m *manager) Name() string {
	return source
}

// Detect implements pkgmgr.Manager.
func (m *manager) Detect(ctx context.Context) (pkgmgr.Info, error) {
	path, err := m.lookPath("scoop")
	if err != nil {
		return pkgmgr.Info{}, err
	}

	_, data, err := m.output(ctx, "--version")
	if err != nil {
		return pkgmgr.Info{}, err
	}

	return pkgmgr.Info{Version: parseVersion(data), Path: path}, nil
}

// Installed implements pkgmgr.Manager.
func (m *manager) Installed(ctx context.Context) ([]pkgmgr.Package, error) {
	_, data, err := m.output(ctx, "list")
	if err != nil {
		if ctx.Err() == nil && isEmptyListOutput(data) {
			return nil, nil
		}
		return nil, err
	}
	return parseList(data)
}

// Search implements pkgmgr.Manager. A blank query returns no rows without
// running Scoop.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	res, data, err := m.output(ctx, "search", query)
	if err != nil || res.ExitCode != 0 {
		if isNoMatchSearch(res, data, err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s search: exit code %d", source, res.ExitCode)
	}
	return parseSearch(data)
}

// Updates implements pkgmgr.Manager.
func (m *manager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	_, data, err := m.output(ctx, "status")
	if err != nil {
		if ctx.Err() == nil && isEmptyStatusOutput(data) {
			return nil, nil
		}
		return nil, err
	}
	return parseStatus(data)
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
	return m.writeArgs(ctx, pkgmgr.OpUpgrade, []string{"update", "*"}, out)
}

func (m *manager) write(ctx context.Context, kind pkgmgr.OpKind, pkg pkgmgr.Package, out io.Writer) error {
	args, _ := m.ArgsFor(kind, pkg)
	return m.writeArgs(ctx, kind, args, out)
}

func (m *manager) writeArgs(ctx context.Context, kind pkgmgr.OpKind, args []string, out io.Writer) error {
	res, err := m.run(ctx, runner.Spec{Name: source, Args: args}, out)
	if err != nil {
		return fmt.Errorf("%s %s: %w", source, kind, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("%s %s: exit code %d", source, kind, res.ExitCode)
	}
	return nil
}

var (
	_ pkgmgr.ArgBuilder   = (*manager)(nil)
	_ pkgmgr.BulkUpgrader = (*manager)(nil)
)

func (m *manager) output(ctx context.Context, args ...string) (runner.Result, []byte, error) {
	var out bytes.Buffer
	res, err := m.run(ctx, runner.Spec{Name: source, Args: args}, &out)
	return res, out.Bytes(), err
}

// isNoMatchSearch reports whether a failed Scoop search simply matched
// nothing: exit code 1 with the "No matches found." warning. Cancellation and
// deadline errors are always real failures.
func isNoMatchSearch(res runner.Result, data []byte, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	return res.ExitCode == 1 && strings.Contains(strings.ToLower(string(data)), noMatchesText)
}
