// Package scoop integrates the Scoop package manager.
package scoop

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"strings"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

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

	data, err := m.output(ctx, "--version")
	if err != nil {
		return pkgmgr.Info{}, err
	}

	return pkgmgr.Info{Version: parseVersion(data), Path: path}, nil
}

// Installed implements pkgmgr.Manager.
func (m *manager) Installed(ctx context.Context) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "list")
	if err != nil {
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
	data, err := m.output(ctx, "search", query)
	if err != nil {
		return nil, err
	}
	return parseSearch(data)
}

// Updates implements pkgmgr.Manager.
func (m *manager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "status")
	if err != nil {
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

func (m *manager) output(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	if _, err := m.run(ctx, runner.Spec{Name: source, Args: args}, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
