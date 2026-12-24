// Package winget integrates the Windows Package Manager.
package winget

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

// New returns a winget manager.
func New() pkgmgr.Manager {
	return &manager{run: runner.Run, lookPath: runner.LookPath}
}

// Name implements pkgmgr.Manager.
func (m *manager) Name() string {
	return source
}

// Detect implements pkgmgr.Manager.
func (m *manager) Detect(ctx context.Context) (pkgmgr.Info, error) {
	path, err := m.lookPath(source)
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
	data, err := m.output(ctx, "list", "--disable-interactivity")
	if err != nil {
		return nil, err
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}

	for i := range pkgs {
		pkgs[i].Installed = true
	}
	return pkgs, nil
}

// Search implements pkgmgr.Manager.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "search", query, "--accept-source-agreements", "--disable-interactivity")
	if err != nil {
		return nil, err
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}
	return pkgs, nil
}

// Updates implements pkgmgr.Manager.
func (m *manager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	data, err := m.output(ctx, "upgrade", "--include-unknown", "--disable-interactivity")
	if err != nil {
		return nil, err
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}

	for i := range pkgs {
		pkgs[i].Installed = true
		pkgs[i].Outdated = true
	}
	return pkgs, nil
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
	return m.writeArgs(ctx, pkgmgr.OpUpgrade, []string{
		"upgrade", "--all",
		"--accept-package-agreements",
		"--accept-source-agreements",
		"--disable-interactivity",
	}, out)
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

// parseVersion returns the version from `winget --version`, without the
// leading v.
func parseVersion(data []byte) string {
	line := runner.Sanitize(strings.SplitN(string(data), "\n", 2)[0])
	return strings.TrimPrefix(strings.TrimSpace(line), "v")
}

// emptyOrErr turns "nothing to show" output, which has no table, into an empty
// result instead of a parse failure.
func emptyOrErr(data []byte, parseErr error) error {
	text := strings.ToLower(string(data))
	for _, phrase := range []string{
		"no installed package found",
		"no applicable upgrade found",
		"no package found",
	} {
		if strings.Contains(text, phrase) {
			return nil
		}
	}
	return parseErr
}
