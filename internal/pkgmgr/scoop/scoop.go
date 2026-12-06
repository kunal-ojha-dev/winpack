// Package scoop integrates the Scoop package manager.
package scoop

import (
	"bytes"
	"context"
	"io"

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

// Search implements pkgmgr.Manager.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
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

func (m *manager) output(ctx context.Context, args ...string) ([]byte, error) {
	var out bytes.Buffer
	if _, err := m.run(ctx, runner.Spec{Name: source, Args: args}, &out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}
