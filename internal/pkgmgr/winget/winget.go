// Package winget integrates the Windows Package Manager.
package winget

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

const (
	// noApplicationsFoundExit is winget's APPINSTALLER_CLI_ERROR_NO_APPLICATIONS_FOUND
	// (0x8A150014) returned by a search that matched nothing.
	noApplicationsFoundExit = 0x8A150014
	// internalErrorExit is winget's APPINSTALLER_CLI_ERROR_INTERNAL_ERROR
	// (0x8A150001). It is a transient failure that often leaves no output.
	internalErrorExit = 0x8A150001
	// readRetries is how many times a read command is retried after a
	// transient internal error.
	readRetries = 2
	// retryBackoff is the delay before the first retry; each further retry
	// doubles it.
	retryBackoff = 200 * time.Millisecond
)

// wingetGate serializes winget.exe invocations across every winget-backed
// manager (winget, store). Concurrent launches can fail transiently with
// 0x8A150001.
var wingetGate = make(chan struct{}, 1)

// requiredColumns are present in every winget table. Other columns depend on
// the feed and command and are parsed as optional.
var requiredColumns = []string{"Name", "Id", "Version"}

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

// tableError prefixes a parse error with the manager's stable name so logs
// identify which feed produced an unreadable table.
func (m *manager) tableError(err error) error {
	return fmt.Errorf("%s: %w", m.managerName(), err)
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

	pkgs, err := parseTable(data, requiredColumns, []string{"Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, m.tableError(err))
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

	pkgs, err := parseTable(data, requiredColumns, []string{"Source"})
	if err != nil {
		return nil, emptyOrErr(data, m.tableError(err))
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

	pkgs, err := parseTable(data, requiredColumns, []string{"Available", "Source"})
	if err != nil {
		return nil, emptyOrErr(data, m.tableError(err))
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
	res, err := m.runGated(ctx, runner.Spec{Name: source, Args: args}, out)
	if err != nil {
		return fmt.Errorf("%s %s: %w", name, kind, describeExitError(res, err))
	}
	if res.ExitCode != 0 {
		if res.ExitCode == internalErrorExit {
			return fmt.Errorf("%s %s: %w", name, kind, &exitError{code: res.ExitCode})
		}
		return fmt.Errorf("%s %s: exit code %d", name, kind, res.ExitCode)
	}
	return nil
}

var (
	_ pkgmgr.ArgBuilder   = (*manager)(nil)
	_ pkgmgr.BulkUpgrader = (*manager)(nil)
)

func (m *manager) output(ctx context.Context, args ...string) (runner.Result, []byte, error) {
	spec := runner.Spec{Name: source, Args: args}
	for attempt := 0; ; attempt++ {
		var out bytes.Buffer
		res, err := m.runGated(ctx, spec, &out)
		data := out.Bytes()
		if err == nil {
			return res, data, nil
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return res, data, fmt.Errorf("run %s: %w", source, ctxErr)
		}
		if !isTransientInternal(res, err) || attempt >= readRetries {
			return res, data, describeExitError(res, err)
		}
		if err := waitRetry(ctx, retryBackoff<<attempt); err != nil {
			return res, data, err
		}
	}
}

// runGated waits for exclusive access to winget.exe, honouring ctx, then runs
// one invocation. Writes and reads share the gate so winget never runs two
// instances from winpack at once.
func (m *manager) runGated(ctx context.Context, spec runner.Spec, out io.Writer) (runner.Result, error) {
	if err := ctx.Err(); err != nil {
		return runner.Result{ExitCode: -1}, fmt.Errorf("run %s: %w", spec.Name, err)
	}
	select {
	case wingetGate <- struct{}{}:
		defer func() { <-wingetGate }()
	case <-ctx.Done():
		return runner.Result{ExitCode: -1}, fmt.Errorf("run %s: %w", spec.Name, ctx.Err())
	}
	return m.run(ctx, spec, out)
}

// isTransientInternal reports whether a failed read hit winget's transient
// internal error. Cancellation and deadlines are never retried.
func isTransientInternal(res runner.Result, err error) bool {
	if err == nil || res.ExitCode != internalErrorExit {
		return false
	}
	return !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded)
}

// waitRetry sleeps for delay unless ctx ends first.
func waitRetry(ctx context.Context, delay time.Duration) error {
	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return fmt.Errorf("run %s: %w", source, ctx.Err())
	case <-timer.C:
		return nil
	}
}

// exitError replaces a raw winget exit status with a readable description
// while still unwrapping the original error.
type exitError struct {
	code int
	err  error
}

// Error implements error.
func (e *exitError) Error() string {
	return fmt.Sprintf("internal error (0x%08X)", uint32(e.code))
}

// Unwrap exposes the underlying runner error for errors.Is and errors.As.
func (e *exitError) Unwrap() error { return e.err }

// describeExitError maps the transient winget internal error to a readable
// error; every other failure keeps its original text.
func describeExitError(res runner.Result, err error) error {
	if err == nil || res.ExitCode != internalErrorExit {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	return &exitError{code: res.ExitCode, err: err}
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
