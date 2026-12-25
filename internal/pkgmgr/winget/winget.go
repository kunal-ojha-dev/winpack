// Package winget integrates the Windows Package Manager.
package winget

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

// noApplicationsFoundExit is winget's APPINSTALLER_CLI_ERROR_NO_APPLICATIONS_FOUND
// (0x8A150014) returned by a search that matched nothing.
const noApplicationsFoundExit = -1978335212

// noApplicationsFoundText is the message winget writes for an empty search.
const noApplicationsFoundText = "no package found matching input criteria"

type runnerFunc func(context.Context, runner.Spec, io.Writer) (runner.Result, error)
type lookPathFunc func(string) (string, error)

// Deps overrides the external dependencies of a winget-backed manager. Zero
// fields use the real winget executable and process runner.
type Deps struct {
	// Run executes a winget command, streaming output to the writer.
	Run func(context.Context, runner.Spec, io.Writer) (runner.Result, error)
	// LookPath locates the winget executable.
	LookPath func(string) (string, error)
}

type manager struct {
	// name is the manager identity and Package.Source tag (for example
	// "winget" or "store").
	name string
	// feed is the winget source passed to --source ("winget" or "msstore").
	feed     string
	run      runnerFunc
	lookPath lookPathFunc
}

// New returns a winget manager.
func New() pkgmgr.Manager {
	return NewWithDeps(source, source, Deps{})
}

// NewWithSource returns a winget-backed manager for another winget feed, such
// as the Microsoft Store. name is the manager identity and Package.Source
// tag; feed is the value passed to winget's --source flag.
func NewWithSource(name, feed string) pkgmgr.Manager {
	return NewWithDeps(name, feed, Deps{})
}

// NewWithDeps returns a winget-backed manager with injectable dependencies
// for tests.
func NewWithDeps(name, feed string, deps Deps) pkgmgr.Manager {
	m := &manager{
		name:     name,
		feed:     feed,
		run:      deps.Run,
		lookPath: deps.LookPath,
	}
	if m.name == "" {
		m.name = source
	}
	if m.feed == "" {
		m.feed = source
	}
	if m.run == nil {
		m.run = runner.Run
	}
	if m.lookPath == nil {
		m.lookPath = runner.LookPath
	}
	return m
}

// managerName tolerates zero-value manager literals in package tests.
func (m *manager) managerName() string {
	if m.name == "" {
		return source
	}
	return m.name
}

// managerFeed tolerates zero-value manager literals in package tests.
func (m *manager) managerFeed() string {
	if m.feed == "" {
		return source
	}
	return m.feed
}

// Name implements pkgmgr.Manager.
func (m *manager) Name() string {
	return m.managerName()
}

// Detect implements pkgmgr.Manager.
func (m *manager) Detect(ctx context.Context) (pkgmgr.Info, error) {
	path, err := m.lookPath(source)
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
	args := []string{"list"}
	if m.managerFeed() != source {
		args = append(args, "--source", m.managerFeed())
	}
	args = append(args, "--disable-interactivity")

	_, data, err := m.output(ctx, args...)
	if err != nil {
		return nil, err
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}

	for i := range pkgs {
		pkgs[i].Installed = true
		pkgs[i].Source = m.managerName()
	}
	return pkgs, nil
}

// Search implements pkgmgr.Manager. A blank query returns no rows without
// running winget.
func (m *manager) Search(ctx context.Context, query string) ([]pkgmgr.Package, error) {
	query = strings.TrimSpace(query)
	if query == "" {
		return nil, nil
	}
	args := []string{"search", query}
	if m.managerFeed() != source {
		args = append(args, "--source", m.managerFeed())
	}
	args = append(args, "--accept-source-agreements", "--disable-interactivity")

	res, data, err := m.output(ctx, args...)
	if err != nil || res.ExitCode != 0 {
		if isNoMatchSearch(res, data, err) {
			return nil, nil
		}
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%s search: exit code %d", source, res.ExitCode)
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}
	for i := range pkgs {
		pkgs[i].Source = m.managerName()
	}
	return pkgs, nil
}

// Updates implements pkgmgr.Manager.
func (m *manager) Updates(ctx context.Context) ([]pkgmgr.Package, error) {
	args := []string{"upgrade"}
	if m.managerFeed() != source {
		args = append(args, "--source", m.managerFeed())
	}
	args = append(args, "--include-unknown", "--disable-interactivity")

	_, data, err := m.output(ctx, args...)
	if err != nil {
		return nil, err
	}

	pkgs, err := parseTable(data, []string{"Name", "Id", "Version", "Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, err)
	}
	for i := range pkgs {
		pkgs[i].Source = m.managerName()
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
	args := []string{"upgrade", "--all"}
	if m.managerFeed() != source {
		args = append(args, "--source", m.managerFeed())
	}
	args = append(args,
		"--accept-package-agreements",
		"--accept-source-agreements",
		"--disable-interactivity",
	)
	return m.writeArgs(ctx, pkgmgr.OpUpgrade, args, out)
}

func (m *manager) write(ctx context.Context, kind pkgmgr.OpKind, pkg pkgmgr.Package, out io.Writer) error {
	args, _ := m.ArgsFor(kind, pkg)
	return m.writeArgs(ctx, kind, args, out)
}

func (m *manager) writeArgs(ctx context.Context, kind pkgmgr.OpKind, args []string, out io.Writer) error {
	name := m.managerName()
	res, err := m.run(ctx, runner.Spec{Name: source, Args: args}, out)
	if err != nil {
		return fmt.Errorf("%s %s: %w", name, kind, err)
	}
	if res.ExitCode != 0 {
		return fmt.Errorf("%s %s: exit code %d", name, kind, res.ExitCode)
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

// isNoMatchSearch reports whether a failed winget search simply matched
// nothing. Cancellation and deadline errors are always real failures.
func isNoMatchSearch(res runner.Result, data []byte, err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	if res.ExitCode == noApplicationsFoundExit {
		return true
	}
	return strings.Contains(strings.ToLower(string(data)), noApplicationsFoundText)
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
