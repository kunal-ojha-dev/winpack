# winpack

`winpack` is a terminal UI for Windows that manages packages from **winget**
(including the Microsoft Store source), **Chocolatey**, and **Scoop** from one
screen. It is built with
[Bubble Tea v2](https://github.com/charmbracelet/bubbletea) and released under
the MIT license.

## Highlights

- Unified Installed table across every detected package manager
- Search across managers with a live result table
- Updates tab with a one-keystroke bulk upgrade and per-manager failure summary
- Install, uninstall, and upgrade with a confirmation preview of the exact argv
- Catppuccin Mocha multi-pane workspace with responsive layout, details pane,
  activity pane, and centered modals
- Case-insensitive subsequence filter (`/`) and column sorting (`s`)
- Contextual help (`?`) and a keymap-driven footer with responsive hints
- One-line notices scoped to the active tab and logged to Activity
- Remembers the last tab, sort key, filter, and help state in
  `%APPDATA%\winpack\config.json`
- Writes a session log to `%LOCALAPPDATA%\winpack\logs\winpack-<date>.log`

## Requirements

- Windows 10 or Windows 11 (Windows Terminal recommended)
- At least one supported package manager on `PATH`: `winget`, `choco`, `scoop`
- Go 1.27 to build from source

## Install

Download `winpack_<version>_windows_<arch>.zip` from GitHub Releases, or build
from source:

```powershell
go build -o winpack.exe ./cmd/winpack
.\winpack.exe
```

Print the version with:

```powershell
.\winpack.exe --version
```

## Supported managers

| Manager | Read | Write | Elevation |
|---------|------|-------|-----------|
| winget | Installed, Search, Updates | Install, Uninstall, Upgrade, Upgrade all | Per-user, never elevated |
| Chocolatey | Installed, Search, Updates | Install, Uninstall, Upgrade, Upgrade all | UAC prompt per write |
| Scoop | Installed, Search, Updates | Install, Uninstall, Upgrade, Upgrade all | Never elevated |
| Microsoft Store (`store`, via `winget --source msstore`) | Installed, Search, Updates | Install, Uninstall, Upgrade, Upgrade all | Per-user, never elevated |

All subprocesses run with argument vectors, never shell strings. Every manager
command passes the CLI's non-interactive flags where they exist (winget,
Chocolatey) and always supplies explicit arguments, so nothing waits on stdin.
Scoop's `list`, `search`, `status`, `install`, `uninstall`, and `update`
commands do not define non-interactive flags and run non-interactively with the
given package arguments.

## Interface

`winpack` renders a Catppuccin Mocha workspace with a brand/manager header, tab
pills, optional search/filter command strip, a tab-scoped notice strip, a
focused package table, a details pane in wide terminals, a streamed activity
pane, and a footer pairing status with contextual key hints. Layout adapts
across compact, narrow, medium, and wide breakpoints, down to a borderless
single-column view at tiny terminal sizes.

Load warnings stay scoped to their tab, render as a single-line notice, and are
also logged to Activity; empty Search and Updates results are explained without
being treated as errors. See [docs/ui.md](docs/ui.md) for breakpoints, the
palette, component map, and notice behavior.

## Keybindings

| Key | Action |
|-----|--------|
| `up` / `k`, `down` / `j` | Move selection |
| `tab` | Switch Installed / Search / Updates |
| `enter` | In Search: run the focused query or return focus to results; on Installed/Updates: reopen a committed filter; in filter: apply |
| `/` | Open or reopen the filter input prefilled (case-insensitive subsequence over name, ID, source) |
| `s` | Cycle sort column: name → version → source |
| `i` | Install the selected package |
| `x` | Uninstall the selected package |
| `u` | Upgrade the selected package |
| `U` | Open the confirmation to upgrade all outdated packages on every manager |
| `r` | Refresh the active tab |
| `esc` | Cancel the active operation, close a filter/overlay, or exit query editing |
| `?` | Toggle the full keyboard help overlay |
| `y` / `enter` | Confirm the pending operation, upgrade-all, or exit |
| `n` | Dismiss a confirmation overlay (same as `esc`) |
| `ctrl+q` | Quit (always asks for confirmation) |

A committed filter shows `filter: <query>` with a `/ edit` hint. Press `/` on
any tab to reopen it prefilled with the cursor at the end, or press `enter` on
Installed or Updates. On Search, `enter` while results have focus returns to
the query field with the cursor at the end; pressing `enter` in that field runs
the search and returns focus to the results. The footer advertises the active
edit action (`enter edit query` or `enter edit filter`).

`ctrl+c` is ignored everywhere, including inputs and modals, and plain `q` no
longer quits (`q` still closes help and summary). The exit confirmation warns
when work is active; confirming cancels queued operations, running operations,
loads, searches, and elevated Chocolatey helpers, then waits for them to stop
before quitting. `esc` or `n` dismisses the exit confirmation without changing
the underlying screen.

winpack clears the visible terminal when it starts and after a confirmed exit
while preserving scrollback. The confirmation overlay shows the exact command
that will run. When an operation starts, its output streams into the log pane;
`esc` cancels it, and `esc` during a bulk upgrade stops before the next
manager. Queued operations run one at a time, and the package list refreshes
after every outcome so cancelled or failed writes do not leave stale rows.
Search results stream in per manager as each CLI finishes instead of waiting
for the slowest manager, and a new query cancels stale searches.

## Elevation behavior

`winpack` itself always runs with your normal user token. It never requests
administrator rights up front.

- **winget**, **Microsoft Store**, and **Scoop** writes run directly as your
  user. Scoop is never elevated.
- **Chocolatey** writes require administrator rights. For each choco install,
  uninstall, upgrade, or upgrade-all, winpack generates a temporary
  PowerShell helper, launches it through
  `Start-Process -Verb RunAs` (which shows the Windows UAC prompt), and tails
  its UTF-8 log file into the log pane. Cancelling stops the elevated child
  process tree. If UAC is declined, the operation ends with status
  `elevation cancelled` and no queued operation is lost.
- The confirmation overlay warns when accepting will trigger a UAC prompt.

## Layout

```text
winpack/
  cmd/winpack/            entry point: flags, wiring, version
  internal/ui/            root model, responsive workspace, theme, tabs, overlays, keymap
  internal/pkgmgr/        Package, Manager, registry, parallel loaders, ops
  internal/pkgmgr/<mgr>/  winget, choco, scoop, store integrations + fixtures
  internal/pkgmgr/pkgmgrtest/  conformance suite every manager passes
  internal/runner/        exec, streaming, cancellation, ANSI/CR sanitizing
  internal/elevate/       UAC helper/launcher generation, cancellation, log tailing
  internal/config/        JSON config load/save
  docs/                   architecture and contributor guides
```

See [docs/architecture.md](docs/architecture.md) for the design,
[docs/ui.md](docs/ui.md) for the workspace UI, and
[docs/adding-a-manager.md](docs/adding-a-manager.md) for the manager contract.

## Development

```powershell
gofmt -l .                      # must print nothing
go vet ./...                    # must be clean
golangci-lint run               # must be clean
go test ./...                   # offline tests
go test -race ./...             # run in CI (needs cgo)
go test -tags integration ./... # optional, uses real package managers
go run ./cmd/winpack
```

Tests are offline by default; anything that invokes a real package manager
lives behind the `integration` build tag.

## Release builds

Release archives for amd64 and arm64 are built by GoReleaser on `v*` tags with
`CGO_ENABLED=0`, `-trimpath`, and `-s -w` stripping. To reproduce an amd64
release build locally:

```powershell
$env:CGO_ENABLED = '0'
go build -trimpath `
  -ldflags="-s -w -X main.version=v0.1.0" `
  -o dist\winpack-windows-amd64.exe `
  ./cmd/winpack
```

## License

MIT — see [LICENSE](LICENSE).
