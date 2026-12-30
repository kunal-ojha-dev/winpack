# winpack

`winpack` is a Windows terminal UI that manages packages across **winget**
(including the Microsoft Store source), **Chocolatey**, and **Scoop** from one
screen. It orchestrates the existing package manager CLIs instead of replacing
them, and is built with [Bubble Tea v2](https://github.com/charmbracelet/bubbletea)
under the MIT license.

## Highlights

- Unified **Installed** table across every detected package manager
- **Search** across managers with results streaming in as each CLI finishes
- **Updates** tab with per-package upgrade and one-keystroke **upgrade all**,
  followed by a per-manager outcome summary
- Install, uninstall, and upgrade confirmation showing the exact command that
  will run, including a UAC warning for Chocolatey writes
- Catppuccin Mocha multi-pane workspace with a responsive table, details pane,
  activity pane, and centered modals
- Case-insensitive subsequence filter (`/`) over name, ID, and source, plus
  column sorting (`s`)
- Contextual help (`?`) and a keymap-driven footer with responsive hints
- One-line notices scoped to the active tab and logged to Activity
- Remembers the last tab, sort key, filter, and help state in
  `%APPDATA%\winpack\config.json`
- Writes a session log to `%LOCALAPPDATA%\winpack\logs\winpack-<date>.log`

## Requirements

- Windows 10 or Windows 11 (Windows Terminal is recommended)
- At least one supported package manager installed and on `PATH`: `winget`,
  `choco`, `scoop`
- Go 1.27.3 only if you want to build from source

## Install

### Recommended: per-user installer

Run this in a normal PowerShell window. It does not request administrator
rights:

```powershell
$installer = Join-Path $env:TEMP 'winpack-install.ps1'
Invoke-WebRequest -UseBasicParsing 'https://github.com/kunal-ojha-dev/winpack/releases/latest/download/install.ps1' -OutFile $installer
powershell -NoProfile -ExecutionPolicy Bypass -File $installer
```

The installer:

- Detects `amd64` or `arm64` automatically
- Downloads the matching release archive and `checksums.txt`
- Verifies the archive's SHA-256 checksum before installing
- Installs `winpack.exe` (plus `LICENSE` and `README.md`) to
  `%LOCALAPPDATA%\Programs\winpack`
- Adds that directory to your **user** `PATH` if it is not already there

Restart any open terminals (or open a new one) so they pick up the updated
`PATH`, then check the install:

```powershell
winpack --version
```

Useful options:

```powershell
# Install a specific release instead of the latest one
powershell -NoProfile -ExecutionPolicy Bypass -File $installer -Version v0.1.0

# Install to a custom directory (the directory name must be "winpack")
powershell -NoProfile -ExecutionPolicy Bypass -File $installer -InstallDir 'D:\Tools\winpack'

# Skip the PATH update
powershell -NoProfile -ExecutionPolicy Bypass -File $installer -NoPath

# Update: close winpack, then rerun the same installer command
powershell -NoProfile -ExecutionPolicy Bypass -File $installer

# Uninstall: removes the "winpack" install directory and matching user PATH entry
powershell -NoProfile -ExecutionPolicy Bypass -File $installer -Uninstall
```

If `winpack.exe` is running when you install or update, the installer stops and
asks you to close winpack first. You can review the installer before running it;
the same script lives at `scripts/install.ps1` in this repository.

### Portable executable

Prefer not to run an installer? Download an executable directly from the
[Releases page](https://github.com/kunal-ojha-dev/winpack/releases) and run it:

- `winpack_<version>_windows_amd64.exe` for x64 Windows
- `winpack_<version>_windows_arm64.exe` for Windows on ARM

`<version>` is the release tag without the leading `v`; for example tag
`v0.1.0` publishes `winpack_0.1.0_windows_amd64.exe`. The matching `.zip`
archives contain the same executable with `LICENSE` and `README.md`.

The portable executable makes no PATH changes, so run it by path or rename it to
`winpack.exe` and place it in a directory you already use. Print its version
with `.\winpack_0.1.0_windows_amd64.exe --version`.

### Unsigned builds and SmartScreen

The executables and installer script are not code-signed, so Windows SmartScreen
may warn on first run. Only continue if you downloaded them from the official
GitHub Releases page and verified the checksum against `checksums.txt`. Checksums
protect against corrupt or tampered downloads; they do not replace code signing
as proof of publisher identity.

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

## Using winpack

The workspace has three tabs: **Installed** (detected packages, with outdated
ones marked `↑`), **Search** (query each detected manager), and **Updates**
(packages with newer versions available). The header shows which managers were
detected. On wide terminals a details pane describes the selected package and a
streamed activity pane shows command output; smaller layouts stack or hide those
panes while keeping the same actions available.

### Keybindings

| Key | Action |
|-----|--------|
| `up` / `k`, `down` / `j` | Move selection |
| `tab` | Switch Installed / Search / Updates |
| `enter` | In Search: run the focused query or return focus to results; on Installed/Updates: reopen a committed filter; in the filter: apply |
| `/` | Open or reopen the filter input prefilled (case-insensitive subsequence over name, ID, source) |
| `s` | Cycle sort column: name → version → source |
| `i` | Install the selected package |
| `x` | Uninstall the selected package |
| `u` | Upgrade the selected package |
| `U` | Open the confirmation to upgrade all outdated packages on every manager |
| `r` | Refresh the active tab (or detect managers again when none were found) |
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

`ctrl+c` is ignored everywhere, including inputs and modals, and plain `q` does
not quit (`q` still closes help and summary). The exit confirmation warns when
work is active; confirming cancels queued operations, running operations, loads,
searches, and elevated Chocolatey helpers, then waits for them to stop before
quitting. `esc` or `n` dismisses the exit confirmation without changing the
underlying screen. `winpack` clears the visible terminal on start and after a
confirmed exit while preserving scrollback.

The confirmation overlay shows the exact command that will run. When an
operation starts, its output streams into the activity pane; `esc` cancels it,
and `esc` during a bulk upgrade stops before the next manager. Queued operations
run one at a time, and the package list refreshes after every outcome so
cancelled or failed writes do not leave stale rows. A new search query cancels
stale searches.

### Elevation behavior

`winpack` itself always runs with your normal user token. It never requests
administrator rights up front.

- **winget**, **Microsoft Store**, and **Scoop** writes run directly as your
  user. Scoop is never elevated.
- **Chocolatey** writes require administrator rights. For each choco install,
  uninstall, upgrade, or upgrade-all, winpack generates a temporary PowerShell
  helper, launches it through `Start-Process -Verb RunAs` (which shows the
  Windows UAC prompt), and tails its UTF-8 log file into the activity pane.
  Cancelling stops the elevated child process tree. If UAC is declined, the
  operation ends with status `elevation cancelled` and no queued operation is
  lost.
- The confirmation overlay warns when accepting will trigger a UAC prompt.

### Configuration and logs

- `%APPDATA%\winpack\config.json` stores the last tab, sort key, filter, and
  help state between launches. A missing file uses defaults; an invalid file
  also falls back to defaults and prints a warning on startup. Delete or edit
  the file to reset preferences.
- `%LOCALAPPDATA%\winpack\logs\winpack-<date>.log` is an append-only session log
  written as you use the app.

## Troubleshooting

- **No package managers found** — `winpack` shows the install links for
  `winget`, `choco`, and `scoop`. Install at least one, make sure its executable
  is on `PATH`, then open a new terminal and press `r` to detect again.
- **Empty or slow first load** — winget and Microsoft Store calls are
  serialized inside winpack because `winget.exe` does not tolerate concurrent
  invocations. Press `r` to retry a tab. Successful empty results show guidance
  rather than an error notice.
- **Chocolatey UAC prompt declined** — the operation ends as
  `elevation cancelled`; rerun it when ready. Do not start winpack as
  administrator: only Chocolatey writes are elevated, and Scoop must not run
  elevated.
- **`winpack` is not recognized after installing** — restart your terminal (and
  any already-open Windows Terminal windows) so it inherits the updated user
  `PATH`, or run `%LOCALAPPDATA%\Programs\winpack\winpack.exe` directly.
- **Installer says `winpack.exe` is in use** — close every winpack window, then
  run the installer again.
- **Terminal rendering looks cramped** — the layout adapts from tiny to large
  terminals; Windows Terminal gives the best results. Resize the window or press
  `?` to see the available actions.
- **SmartScreen blocked the download** — see
  [Unsigned builds and SmartScreen](#unsigned-builds-and-smartscreen) and verify
  the checksum before bypassing the warning.

## Build from source

Go 1.27.3 is required. From the repository root:

```powershell
go run ./cmd/winpack
go build -o winpack.exe ./cmd/winpack
.\winpack.exe --version
```

Run the test and lint gates:

```powershell
gofmt -l .                      # must print nothing
go vet ./...                    # must be clean
golangci-lint run               # must be clean
go test ./... -count=1
$env:CGO_ENABLED = '1'; go test -race ./... -count=1
powershell -NoProfile -ExecutionPolicy Bypass -File scripts/install.tests.ps1
go test -tags integration ./... # optional; uses real package managers
```

Tests are offline by default; anything that invokes a real package manager lives
behind the `integration` build tag.

See [docs/architecture.md](docs/architecture.md) for the design,
[docs/ui.md](docs/ui.md) for the workspace UI, and
[docs/adding-a-manager.md](docs/adding-a-manager.md) for the manager contract.

## Releases

Pushing a `v*` tag runs the GitHub Actions test job (including the installer
script tests) and then GoReleaser publishes a GitHub Release. Each release for
tag `v<version>` contains:

- `winpack_<version>_windows_amd64.zip` and
  `winpack_<version>_windows_arm64.zip` — archives containing `winpack.exe`,
  `LICENSE`, and `README.md`
- `winpack_<version>_windows_amd64.exe` and
  `winpack_<version>_windows_arm64.exe` — portable executables
- `install.ps1` — the per-user installer script
- `checksums.txt` — SHA-256 checksums for every zip, executable, and
  `install.ps1`

Builds use `CGO_ENABLED=0`, `-trimpath`, and `-s -w`, with the version injected
via `-X main.version=<tag>`. To verify a downloaded asset:

```powershell
$asset = 'winpack_0.1.0_windows_amd64.exe'
(Get-FileHash $asset -Algorithm SHA256).Hash.ToLowerInvariant()
Select-String -Path .\checksums.txt -Pattern $asset
```

To reproduce an amd64 build locally:

```powershell
$env:CGO_ENABLED = '0'
go build -trimpath `
  -ldflags="-s -w -X main.version=v0.1.0" `
  -o dist\winpack-windows-amd64.exe `
  ./cmd/winpack
```

See the [Releases page](https://github.com/kunal-ojha-dev/winpack/releases) for
published versions.

## License

MIT — see [LICENSE](LICENSE).
