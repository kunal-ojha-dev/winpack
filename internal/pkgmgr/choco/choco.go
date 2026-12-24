// Package choco integrates the Chocolatey package manager.
package choco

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

// New returns a Chocolatey manager.
func New() pkgmgr.Manager {
	return &manager{run: runner.Run, lookPath: runner.LookPath}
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

// Search implements pkgmgr.Manager.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "search", query, "--limit-output")
	if err != nil {
		return nil, err
	}
	return parseLimitOutput(data)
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
func (*manager) Install(context.Context, pkgmgr.Package, io.Writer) error {
	return pkgmgr.ErrNotSupported
}

// Uninstall implements pkgmgr.Manager.
func (*manager) Uninstall(context.Context, pkgmgr.Package, io.Writer) error {
	return pkgmgr.ErrNotSupported
}

// Upgrade implements pkgmgr.Manager.
func (*manager) Upgrade(context.Context, pkgmgr.Package, io.Writer) error {
	return pkgmgr.ErrNotSupported
}

// UpgradeAll implements pkgmgr.BulkUpgrader.
func (m *manager) UpgradeAll(ctx context.Context, out io.Writer) error {
	res, err := m.run(ctx, runner.Spec{
		Name: source,
		Args: []string{"upgrade", "all", "-y", "--no-progress"},
	}, out)
	if err != nil {
		return fmt.Errorf("%s upgrade all: %w", source, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("%s upgrade all: exit code %d", source, res.ExitCode)
	}
	return nil
}

var _ pkgmgr.BulkUpgrader = (*manager)(nil)

func (m *manager) output(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	if _, err := m.run(ctx, runner.Spec{Name: "choco", Args: args}, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
