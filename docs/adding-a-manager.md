# Adding a package manager

`winpack` grows by adding a package, not by editing the UI. Every manager
implements the same small contract and is held to it by a conformance suite.

## Checklist

1. Implement `pkgmgr.Manager` (and optional capabilities) in a new
   `internal/pkgmgr/<name>/` package.
2. Capture fixture files from a real CLI run under
   `internal/pkgmgr/<name>/testdata/` and test the pure parsers against them.
3. Register the constructor in `cmd/winpack/main.go` with
   `pkgmgr.Register(<name>.New)` so it appears in `pkgmgr.All()`.
4. Run the conformance suite (`go test ./internal/pkgmgr/pkgmgrtest`) plus
   the manager's integration tests (`go test -tags integration
   ./internal/pkgmgr/<name>`).

## The interface

```go
type Manager interface {
	Name() string
	Detect(ctx context.Context) (Info, error)
	Installed(ctx context.Context) ([]Package, error)
	Search(ctx context.Context, query string) ([]Package, error)
	Updates(ctx context.Context) ([]Package, error)
	Install(ctx context.Context, pkg Package, out io.Writer) error
	Uninstall(ctx context.Context, pkg Package, out io.Writer) error
	Upgrade(ctx context.Context, pkg Package, out io.Writer) error
}
```

Optional capabilities are separate interfaces asserted at runtime:

- `pkgmgr.ArgBuilder` returns the argv (and `needsAdmin` flag) for one
  operation without executing it. The UI uses this to build confirmation text
  and queue entries.
- `pkgmgr.BulkUpgrader` upgrades every outdated package in one command.

Rules that are not negotiable:

- **No shell strings.** Build `runner.Spec{Name: ..., Args: []string{...}}`.
  A package name is always one argv element, never interpolated into a shell
  command.
- **No interactive subprocesses.** Every command carries its non-interactive
  flags (`-y`, `--no-progress`, `--disable-interactivity`, `--accept-*`).
- **Parsers are pure.** Put parsing in `parse*.go` functions over `[]byte`,
  never inside a goroutine that mutates UI state.
- **Errors wrap sentinels.** Return `%w`-wrapped errors; use
  `pkgmgr.ErrNotSupported`, `pkgmgr.ErrNeedsElevation`, and
  `runner.ErrNotFound` where they apply.
- **Elevation lives in the manager.** The TUI always runs non-elevated.
  Managers whose writes need administrator rights (Chocolatey) must route
  writes through `internal/elevate`; managers that must not run elevated
  (Scoop) must never request it.
- **`Package.Source` equals `Name()`.** Every returned row is tagged with the
  manager's stable name so `Key()` is unique across managers.

## Test fixtures

Capture real output with the non-interactive flags your commands use, strip
nothing, and commit the file. For example:

```text
internal/pkgmgr/foo/
  foo.go
  parse.go
  parse_test.go
  testdata/search.txt
```

Parser tests are table-driven over the fixtures, plus fuzz targets for
untrusted output. Keep default `go test` offline: inject fake runners rather
than touching the real CLI. Real-CLI tests belong behind
`//go:build integration`.

## Conformance contract

`pkgmgrtest.Run(t, m)` checks:

- `Name()` is non-empty.
- `Detect` returns an `Info` with a non-empty `Path` on success, or an error
  wrapping `runner.ErrNotFound` when the CLI is missing.
- `Installed`, `Search("")`, and `Updates` never panic and either return rows
  or a sentinel error (`ErrNotSupported`, `ErrNeedsElevation`,
  `runner.ErrNotFound`).
- Every returned row has `Source == Name()` and `Key()` values are unique
  within a result set.
- When the CLI is missing, `Install`, `Uninstall`, and `Upgrade` return an
  error wrapping `ErrNeedsElevation` or `runner.ErrNotFound` (never nil, never
  a panic). The suite does not probe writes when the CLI is present, so it is
  safe to run; it still only belongs in integration tests for managers that
  shell out.

Run it against in-package fakes in a normal unit test so the contract is
checked offline, then against the real manager under the integration tag:

```go
func TestConformance(t *testing.T) {
	pkgmgrtest.Run(t, newFakeManager(t)) // offline
}
```

```go
//go:build integration

func TestIntegrationConformance(t *testing.T) {
	pkgmgrtest.Run(t, New())
}
```
