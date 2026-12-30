# Architecture

`winpack` is a single-binary, Windows-only terminal UI written in Go. It
orchestrates existing package manager CLIs rather than reimplementing package
management.

## Goals and constraints

- One unified view over winget, Chocolatey, Scoop, and winget's msstore feed.
- Windows-only: no cross-platform build tags or fallbacks.
- No shell strings: every subprocess is `exec.Command` with a `[]string` argv.
- No interactive subprocesses: manager commands pass their non-interactive
  flags where the CLI offers them and always supply explicit arguments, never
  waiting on stdin.
- The UI never blocks: all I/O, exec, and file access runs in `tea.Cmd`
  goroutines that report back through messages.
- Every blocking function takes `context.Context` first and honours
  cancellation.
- The TUI always runs non-elevated; only Chocolatey writes are elevated.
- Dependencies are limited to the Charm stack and the Go standard library
  (`golang.org/x/sync/errgroup`, already in the module graph, powers parallel
  loading).

## Dependency direction

```text
cmd/winpack ──▶ internal/ui ──▶ internal/pkgmgr ──▶ internal/runner
                      │                 │                 │
                      └────────────▶ internal/config    internal/elevate
```

- `internal/ui` owns the root Bubble Tea model, keybindings, responsive
  workspace layout, Catppuccin theme, table, overlays, panes, and queue. It
  never imports a concrete manager package.
- `internal/pkgmgr` owns the domain types (`Package`, `Manager`, `Op`), the
  constructor registry, sentinel errors, and parallel fan-out helpers. It must
  never import `ui` or a concrete manager.
- `internal/pkgmgr/<mgr>` packages implement the manager contract and pure
  parsers for their CLI's output.
- `internal/runner` executes external commands, streams combined output,
  cancels process trees via `taskkill /T`, and sanitizes ANSI/CR noise. It
  never imports `pkgmgr`.
- `internal/elevate` generates and launches the UAC helper script and tails
  its log.
- `internal/config` reads and writes `%APPDATA%\winpack\config.json`.
- `cmd/winpack` is the only place concrete managers are registered.

## Manager contract

Every integration implements `pkgmgr.Manager`:

- `Name`, `Detect`, `Installed`, `Search`, `Updates`, `Install`, `Uninstall`,
  `Upgrade`.
- Optional `ArgBuilder` exposes the argv and `needsAdmin` flag for the
  confirmation overlay and queue without executing anything.
- Optional `BulkUpgrader` implements upgrade-all for the Updates tab.

`Package.Key()` is `Source + "/" + ID`, making rows unique across managers.
Parsers are pure functions over `[]byte` and live beside fixture files under
`testdata/`. Every manager passes `pkgmgrtest.Run`, which checks naming,
detection, sentinel errors, the blank-query `Search("")` contract, source
tagging, unique keys, and missing-CLI write behavior. See
[adding-a-manager.md](adding-a-manager.md).

`cmd/winpack/main.go` registers the four constructors via `pkgmgr.Register`;
`pkgmgr.All()` returns them in registration order, skipping nil constructors
and duplicate names.

## State and message flow

1. Startup runs `pkgmgr.Available`, probing every manager's `Detect`
   concurrently (15 s per-manager timeout) in a `tea.Cmd`, and emits
   `ManagersMsg`.
2. Tab data loads through `pkgmgr.InstalledAll` and `pkgmgr.UpdatesAll`; each
   manager runs concurrently via `errgroup.WithContext` with its own 90 s
   timeout. Search streams instead: each manager runs as its own command with
   a 30 s timeout and emits a `SearchManagerMsg` as it finishes, so fast
   managers appear immediately and a new query cancels stale searches.
   Failures become `pkgmgr.ManagerError` values (manager name plus wrapped
   cause) while healthy results survive. Results are sorted by source then
   name and deduplicated by key. For Installed and Updates, the UI merges fresh
   rows from successful managers with previous rows from failed managers, so a
   partial failure never collapses those tables to one manager's rows. Search
   resets its result set for each query and streams successful managers' rows
   into it, with failures shown as tab-scoped notices.
3. Messages are typed structs in `ui` (`ManagersMsg`, `InstalledMsg`,
   `SearchManagerMsg`, `UpdatesMsg`, `LineMsg`, `OpDoneMsg`, `BulkDoneMsg`).
   There is no stringly typed routing.
4. One root model owns tabs (state, not separate programs), the active filter
   and sort key, operation/upgrade-all/exit confirmations, the summary/help
   overlays, the operation queue, the cancel function for the running
   operation, and the shared lifecycle tracker. The tracker owns the root
   context for every detect, load, search, and write command and counts
   registered/active commands so confirmed exit can cancel and wait for all of
   them (including elevated Chocolatey helpers) before quitting.
5. `View()` is pure: it only formats model state and never performs I/O or
   mutations. `layout.go` computes responsive `Rect` regions for compact,
   narrow, medium, and wide terminals, including optional command/notice
   strips and table/details/activity panes. `View` composes Catppuccin-styled
   panes, strips, header/tabs, footer hints, and centered modals into an exact
   `width × height` frame; sizes from 20×5 to 300×100 clamp safely. See
   [ui.md](ui.md) for the breakpoints, palette, and component map.
6. The main body renders explicit states: loading, empty (with a next action),
   error (keeping previous rows and showing a one-line tab-scoped notice), and
   ready. Load errors are also logged to Activity; successful empty Search or
   Updates results render an explanation without an error notice.

## Operations and queueing

Pressing `i`, `x`, or `u` builds an `Op` through `ArgBuilder.ArgsFor` and opens
a confirmation overlay. Accepting enqueues it; only one operation runs at a
time. `esc` cancels the active context but the next queued operation waits for
`OpDoneMsg`, so operations never overlap. Every completion marks Installed
stale and Updates unloaded, refreshes the active tab, and reloads Installed
when that tab is visited, even after cancellation or failure, because a partial
write can still change system state.

Winget-backed managers serialize all `winget.exe` invocations and retry read
commands twice on winget's transient internal error (`0x8A150001`); writes are
never retried. Persistent failures surface as readable manager errors. Their
table parser requires `Name`, `Id`, and `Version`, while `Available` and
`Source` are optional because `winget search --source msstore` and some Store
list/upgrade output omit them; missing optional columns parse as empty fields
rather than failing. Header errors are manager-neutral and prefixed with the
actual manager name (for example `store: table header not found`).

Scoop omits its table entirely when there are no installed apps (`scoop list`
prints `WARN  There aren't any apps installed.`) or no updates (`scoop status`
prints up-to-date or bucket-warning lines). The Scoop parsers recognize those
specific table-less messages as empty successful results, even when the
underlying PowerShell exits non-zero through a shim; unknown output, unrelated
failures, and cancellation still error.

`U` validates the request (managers exist, no operation is running, and at
least one manager supports bulk upgrade) and opens an upgrade-all confirmation
listing managers in order. Accepting starts a bulk upgrade; each manager
implementing `BulkUpgrader` runs sequentially, streamed line-by-line into the
log pane, and failures are recorded in a summary overlay without stopping the
remaining managers. `esc` cancels the active context, stops the loop before the
next manager, and records cancelled remaining managers in the summary.

## Quit and terminal lifecycle

`ctrl+c` is ignored everywhere, including inside inputs and modals; the main
program also filters Bubble Tea's OS interrupt messages. `ctrl+q` is the only
quit key and always opens an exit confirmation without mutating underlying
screen, modal, or focus state. `esc`/`n` dismisses it; `y`/`enter` enters a
non-dismissible cancelling state, discards the queue, closes the lifecycle
tracker (rejecting or skipping new work), and cancels the root context. A
dedicated wait command blocks until every registered command has finished, then
the model blanks its view, clears the visible screen, and quits. There is no
timeout force-quit. `main` also calls the idempotent model `Shutdown()` after
`Program.Run` returns for any reason, which seals unexecuted commands and waits
for active ones before closing the log file.

On startup, `main` enables the boot clear: the initial view is empty, a clear
command erases the visible screen, and then the workspace renders and detection
begins. Both boot and exit clears stay in Bubble Tea's inline renderer, so
scrollback is preserved; no alternate screen is used.

## Elevation

Scoop must not run elevated. Chocolatey writes require administrator rights.
Because the TUI always runs non-elevated:

1. On accepting a choco write, the manager creates a temp directory containing
   a runner `.ps1` (runs the choco command with its non-interactive flags,
   redirects all streams to the log file, and writes its exit code), an elevated
   helper `.ps1`, a non-elevated launcher `.ps1`, and marker files for
   started/error/decline/cancel.
2. The launcher starts the elevated helper through
   `Start-Process -Verb RunAs -PassThru`, which raises the UAC prompt, records
   whether the helper started or why it failed, and waits. The helper spawns the
   runner and watches the cancel marker; on cancellation it terminates the
   runner's process tree before exiting.
3. The tailer polls the log file, strips BOM/CR, and emits sanitized lines to
   the UI.
4. Cancelling the operation writes the cancel marker and waits a short grace
   period for the elevated helper to stop the child tree, then kills and reaps
   the non-elevated launcher.
5. The launcher records a UAC decline (`ERROR_CANCELLED`, Win32 1223 /
   `0x800704C7`) in a dedicated marker, which maps to
   `elevate.ErrElevationCancelled` and shows status `elevation cancelled`. Other
   launcher start failures are reported with their message. A missing exit file
   with no launcher failure after the helper started also falls back to
   `ErrElevationCancelled`.

Because the TUI is not elevated, it cannot kill an elevated helper directly.
Cancellation is cooperative: if a stalled helper ignores the cancel marker past
the grace period, the non-elevated launcher is killed and reaped, but that
helper may keep running after temporary-file cleanup.

## Persistence and logging

- Config: `%APPDATA%\winpack\config.json` holds last tab, sort key, filter,
  and show-help. Missing config uses defaults; corrupt JSON falls back to
  defaults with a warning instead of blocking startup.
- Session log: `%LOCALAPPDATA%\winpack\logs\winpack-<date>.log` receives every
  log-pane line in append mode.

## Testing strategy

| Layer | Style |
|-------|-------|
| Parsers | Table-driven tests over captured fixtures, plus fuzz targets |
| Runner | Real `cmd.exe` invocations with short timeouts |
| Elevation | Script and tailer assertions; no real UAC in unit tests |
| UI model | `Update` with messages, assertions on state and returned `Cmd`; `View` substring, exact-size, and breakpoint checks |
| Managers | Offline conformance fakes in unit tests; real-CLI smoke tests under `//go:build integration` |
| Parallel loads | Partial results, deduplication, and shortened injected timeouts |

Default `go test ./...` is offline. CI runs `gofmt -l .`, `go vet ./...`,
`golangci-lint run`, `go test -race ./...`, and `scripts/install.tests.ps1` on
`windows-latest`; pushing a `v*` tag triggers GoReleaser to build
`windows/amd64` and `windows/arm64` zip archives and raw `.exe` assets, upload
`scripts/install.ps1` as `install.ps1`, and publish `checksums.txt` plus a
conventional-commit changelog. The per-user installer verifies the archive
checksum before installing under `%LOCALAPPDATA%\Programs\winpack` and updating
the user PATH.
