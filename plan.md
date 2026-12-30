# winpack Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** A Windows TUI that lists, searches, installs, upgrades, and removes packages across winget, Chocolatey, and Scoop from one screen.

**Architecture:** One Bubble Tea model renders a unified package table with a `Source` column. Each package manager is a small `pkgmgr.Manager` implementation that shells out to its CLI through a shared streaming runner. Mutations run one at a time, stream into a log pane, and refresh state on completion. Chocolatey writes go through an elevated helper that logs to a temp file the TUI tails.

**Tech Stack:** Go 1.27, Bubble Tea v2 (`charm.land/bubbletea/v2`), Bubbles v2, Lip Gloss v2. Standard library otherwise.

**Spec:** This document's Design section (approved 2026-11-29).

## Global Constraints

- Windows 10 1809+ and Windows 11 only. No cross-platform fallbacks.
- Dependencies: the Charm stack above plus the Go standard library. No YAML, no `huh`, no fuzzy library.
- Import paths are rooted at module `winpack` (`winpack/internal/...`).
- Every subprocess receives arguments as `[]string`; never build a shell command string.
- Every subprocess is non-interactive by construction (agreed flags below). A prompt that waits for input is a bug.
- Every blocking call takes `context.Context`. `Update` never blocks; work happens in `tea.Cmd`.
- User-facing failures return errors; no `panic` outside programmer-error assertions.
- Every exported identifier has a doc comment.
- Gate for every task: `gofmt -l .` empty, `go vet ./...`, `golangci-lint run`, `go test -race ./...`.
- Tests that touch real CLIs use `//go:build integration`; default `go test` is offline.

## Review Focus

These are the failure modes a user will hit that no single task's happy-path test covers. Each is pinned by a test in the task named.

1. **No package manager installed** — the app must explain what to install and stay usable, not show a blank table (Task 3, Task 11).
2. **Unparseable or localized CLI output** — the parser returns a descriptive error, the UI keeps previous data and shows the error, and nothing panics (Tasks 8–10).
3. **User cancels an operation mid-run** — the process is stopped, the UI returns to idle, and the list refreshes rather than showing stale state (Tasks 7, 13).
4. **Terminal resized very small or very large** — no panic, no garbled layout, keybindings still reachable (Tasks 7, 22).
5. **Package names containing spaces, quotes, or non-ASCII** — passed as one argv element, never interpreted by a shell (Task 12).

---

## Design

### Approved decisions

| # | Decision | Choice |
|---|----------|--------|
| 1 | Integration | Shell out to each manager's CLI; no native APIs in v1 |
| 2 | View model | One unified table with `Source` column and a manager filter; tabs are Installed / Search / Updates |
| 3 | Elevation | TUI stays non-elevated; Chocolatey writes use an elevated PowerShell helper that logs to a temp file the TUI tails |
| 4 | v1 scope | Detect, browse installed, search, install, uninstall, upgrade, list updates, upgrade all |
| 5 | Dependencies | Charm stack + stdlib; JSON config in `%APPDATA%\winpack` |

### Out of scope for v1

Bucket/repository management, export/import bundles, config editing inside the TUI, plugin loading, non-Windows builds.

### Package layout

```
winpack/
├─ cmd/winpack/main.go          # flags, wiring, tea.NewProgram
├─ internal/
│  ├─ ui/                       # root model, tabs, table, log pane, overlays, styles, keymap
│  ├─ pkgmgr/                   # Package, Manager, registry, errors, op builders
│  │  ├─ winget/ choco/ scoop/  # command builders + parsers + testdata/
│  │  └─ pkgmgrtest/            # conformance suite for manager implementations
│  ├─ runner/                   # exec, streaming, cancellation, ANSI/CR sanitizing
│  └─ elevate/                  # helper script generation + log tailing
└─ docs/adding-a-manager.md
```

### Core contracts

```go
// internal/pkgmgr

type Package struct {
    Name      string // display name
    ID        string // manager-native identifier (winget Id, choco/scoop name)
    Version   string // installed or search-result version
    Latest    string // newest known version, empty if unknown
    Source    string // "winget" | "choco" | "scoop" | future
    Installed bool
    Outdated  bool
    Truncated bool // manager replaced the end of a field with "…"
}

type Info struct {
    Version    string
    Path       string
    NeedsAdmin bool // writes require elevation
}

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

// Optional capability, asserted at runtime.
type BulkUpgrader interface {
    UpgradeAll(ctx context.Context, out io.Writer) error
}
```

```go
// internal/runner

type Spec struct {
    Name string
    Args []string
    Dir  string
    Env  []string
}

type Result struct {
    ExitCode int
}

func Run(ctx context.Context, spec Spec, out io.Writer) (Result, error)
func LookPath(name string) (string, error)
```

### UI

```
 winpack            winget • choco • scoop            v0.1.0
┌ Installed ─┬─ Search ─┬─ Updates ─────────────────────────┐
│ Name                 Version    Latest    Source          │
│ 7-Zip                24.09      —         winget          │
│ git                  2.45.1     2.46.0    scoop    ↑       │
│ vscode               1.90.0     1.91.0    choco    ↑       │
└───────────────────────────────────────────────────────────┘
┌ Output ───────────────────────────────────────────────────┐
│ > choco upgrade vscode -y --no-progress                   │
│ Downloading vscode 1.91.0 ......... 80%                    │
└───────────────────────────────────────────────────────────┘
 ↑↓ move   / filter   i install   u upgrade   U upgrade all
 x uninstall   tab switch   esc cancel   ? help   q quit
```

### Non-interactive command reference

| Manager | Read | Write |
|---------|------|-------|
| winget | `winget list --disable-interactivity`; `winget search <q> --accept-source-agreements --disable-interactivity`; `winget upgrade --include-unknown --disable-interactivity` | `winget install --id <id> -e --source <src> --accept-package-agreements --accept-source-agreements --disable-interactivity`; `winget uninstall --id <id> -e --disable-interactivity`; `winget upgrade --id <id> -e --accept-package-agreements --accept-source-agreements --disable-interactivity` |
| choco | `choco list --local-only --limit-output`; `choco search <q> --limit-output`; `choco outdated --limit-output` | `choco install <name> -y --no-progress`; `choco uninstall <name> -y --no-progress`; `choco upgrade <name> -y --no-progress`; `choco upgrade all -y --no-progress` |
| scoop | `scoop list`; `scoop search <q>`; `scoop status` | `scoop install <app>`; `scoop uninstall <app>`; `scoop update <app>`; `scoop update *` |

### Phase overview

| Phase | Deliverable | Est. |
|-------|-------------|------|
| 0 | Skeleton, contracts, detection | ½ day |
| 1 | Streaming runner + log pane | 1 day |
| 2 | Installed + search for all three managers | 2–3 days |
| 3 | Install/uninstall/upgrade (winget, scoop) | 2 days |
| 4 | Updates + upgrade all | 1–2 days |
| 5 | Chocolatey elevation | 1–2 days |
| 6 | UX polish, config, logging | 2 days |
| 7 | Extensibility, conformance, release | 2 days |

---

## Phase 0 — Skeleton and contracts

**Exit criteria:** `go run ./cmd/winpack` lists detected managers; contracts compile; lint and tests pass.

### Task 1: Repository layout and hygiene

**Files:**
- Create: `cmd/winpack/main.go`
- Delete: `main.go`
- Modify: `go.mod`
- Create: `.gitignore`

**Interfaces:**
- Consumes: nothing.
- Produces: `func main()` in `cmd/winpack`, entry point `go run ./cmd/winpack`.

- [x] **Step 1: Move the prototype** to `cmd/winpack/main.go` unchanged except `%v/n` → `%v\n`.
- [x] **Step 2: Verify** `go build ./...` succeeds and `go run ./cmd/winpack` prints the detected managers.
- [x] **Step 3: Run `go mod tidy`** and confirm no `// indirect` markers remain on direct dependencies.
- [x] **Step 4: Add `.gitignore`** with `winpack.exe`, `dist/`, `*.log`, `coverage.out`.
- [x] **Step 5: Commit** `chore: move entry point to cmd/winpack and tidy modules`.

### Task 2: Domain types and manager contract

**Files:**
- Create: `internal/pkgmgr/package.go`, `internal/pkgmgr/manager.go`, `internal/pkgmgr/errors.go`, `internal/pkgmgr/package_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type Package struct` with fields from Design.
  - `func (p Package) Key() string` returning `Source + "/" + ID`.
  - `type Info struct`.
  - `type Manager interface` and `type BulkUpgrader interface` exactly as in Design.
  - `var ErrNotSupported error`, `var ErrNeedsElevation error`.

- [x] **Step 1: Write failing test** `internal/pkgmgr/package_test.go`:

```go
func TestPackageKeyIsStableAndScoped(t *testing.T) {
    a := Package{ID: "Git.Git", Source: "winget"}
    b := Package{ID: "Git.Git", Source: "winget"}
    c := Package{ID: "Git.Git", Source: "scoop"}
    if a.Key() != b.Key() {
        t.Fatalf("same package produced different keys: %q vs %q", a.Key(), b.Key())
    }
    if a.Key() == c.Key() {
        t.Fatalf("packages from different managers share key %q", a.Key())
    }
}

func TestSentinelsMatchThemselves(t *testing.T) {
    if !errors.Is(fmt.Errorf("wrapped: %w", ErrNeedsElevation), ErrNeedsElevation) {
        t.Fatal("ErrNeedsElevation must survive wrapping")
    }
}
```

- [x] **Step 2: Run** `go test ./internal/pkgmgr -run TestPackageKeyIsStableAndScoped -v` → FAIL (undefined).
- [x] **Step 3: Implement** the types, `Key`, and sentinel errors with doc comments.
- [x] **Step 4: Run** `go test ./internal/pkgmgr -v` → PASS.
- [x] **Step 5: Commit** `feat(pkgmgr): define Package, Manager, and sentinel errors`.

### Task 3: Registry and detection

**Files:**
- Create: `internal/pkgmgr/registry.go`, `internal/pkgmgr/registry_test.go`

**Interfaces:**
- Consumes: `Manager`, `Info` from Task 2.
- Produces:
  - `func All() []Manager` returning winget, choco, scoop constructors in that order.
  - `func Available(ctx context.Context) ([]Manager, []error)` — detected managers and non-fatal probe errors.
  - `type Detected struct { Manager Manager; Info Info }`.

- [x] **Step 1: Write failing test** using a fake manager with a scripted `Detect`:

```go
func TestAvailableSkipsUndetectedAndKeepsGoing(t *testing.T) {
    ok := fakeManager{name: "ok", info: Info{Version: "1.0"}}
    missing := fakeManager{name: "missing", err: runner.ErrNotFound}
    broken := fakeManager{name: "broken", err: errors.New("boom")}

    got, errs := availableFrom(context.Background(), []Manager{ok, missing, broken})

    if len(got) != 1 || got[0].Manager.Name() != "ok" {
        t.Fatalf("want only ok, got %+v", got)
    }
    if len(errs) != 1 {
        t.Fatalf("want 1 probe error (broken), got %d: %v", len(errs), errs)
    }
}

func TestAvailableWithNoManagersReturnsEmptyNotError(t *testing.T) {
    got, errs := availableFrom(context.Background(), nil)
    if len(got) != 0 || len(errs) != 0 {
        t.Fatalf("want empty result, got %d managers, %d errors", len(got), len(errs))
    }
}
```

- [x] **Step 2: Run** the tests → FAIL.
- [x] **Step 3: Implement** `availableFrom` (unexported, testable), `Available` (calls `All`), and `ErrNotFound` in `runner`.
- [x] **Step 4: Run** `go test ./...` → PASS. This pins Review Focus #1 at the data layer.
- [x] **Step 5: Commit** `feat(pkgmgr): add registry and tolerant manager detection`.

### Task 4: Lint and CI gates

**Files:**
- Create: `.golangci.yml`, `.github/workflows/ci.yml`

**Interfaces:**
- Consumes: nothing.
- Produces: the commands every later task runs.

- [x] **Step 1: Add `.golangci.yml`** enabling `govet`, `errcheck`, `staticcheck`, `revive`, `gofmt`, `goimports`, `misspell`, with `errcheck` excluding `fmt.Fprint*`.
- [x] **Step 2: Add CI** running on `windows-latest`: `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test -race ./...`.
- [x] **Step 3: Verify locally** `golangci-lint run` reports zero issues; fix any it finds.
- [x] **Step 4: Commit** `chore: add lint config and Windows CI`.

---

## Phase 1 — Streaming runner and log pane

**Exit criteria:** pressing `v` streams `winget --version` into a log pane; `esc` cancels a long command with no orphan process.

### Task 5: Command runner

**Files:**
- Create: `internal/runner/runner.go`, `internal/runner/runner_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type Spec`, `type Result` as in Design.
  - `func Run(ctx context.Context, spec Spec, out io.Writer) (Result, error)`.
  - `func LookPath(name string) (string, error)` returning `ErrNotFound` when absent.
  - `var ErrNotFound error`.

- [x] **Step 1: Write failing tests:**

```go
func TestRunStreamsStdoutAndStderr(t *testing.T) {
    var buf bytes.Buffer
    res, err := Run(context.Background(), Spec{Name: "cmd", Args: []string{"/c", "echo out & echo err 1>&2"}}, &buf)
    if err != nil || res.ExitCode != 0 {
        t.Fatalf("err=%v code=%d", err, res.ExitCode)
    }
    if !strings.Contains(buf.String(), "out") || !strings.Contains(buf.String(), "err") {
        t.Fatalf("missing streams in %q", buf.String())
    }
}

func TestRunReturnsExitCode(t *testing.T) {
    res, err := Run(context.Background(), Spec{Name: "cmd", Args: []string{"/c", "exit 7"}}, io.Discard)
    if err == nil {
        t.Fatal("want error for non-zero exit")
    }
    if res.ExitCode != 7 {
        t.Fatalf("want 7, got %d", res.ExitCode)
    }
}

func TestRunCancelStopsProcess(t *testing.T) {
    ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
    defer cancel()
    start := time.Now()
    _, err := Run(ctx, Spec{Name: "cmd", Args: []string{"/c", "ping -n 10 127.0.0.1 >nul"}}, io.Discard)
    if !errors.Is(err, context.DeadlineExceeded) {
        t.Fatalf("want deadline error, got %v", err)
    }
    if time.Since(start) > 3*time.Second {
        t.Fatalf("process outlived context by %v", time.Since(start))
    }
}
```

- [x] **Step 2: Run** `go test ./internal/runner -v` → FAIL.
- [x] **Step 3: Implement** with `exec.CommandContext`, both pipes wired to `out`, `cmd.Wait` for exit code, and `%w` wrapping of `ctx.Err()`.
- [x] **Step 4: Run** `go test -race ./internal/runner -v` → PASS.
- [x] **Step 5: Commit** `feat(runner): stream subprocess output with cancellation`.

### Task 6: Output sanitizer

**Files:**
- Create: `internal/runner/sanitize.go`, `internal/runner/sanitize_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces: `func Sanitize(line string) string` — strips ANSI CSI/OSC sequences, collapses carriage-return progress to the final segment, trims trailing space.

- [x] **Step 1: Write table-driven test** with cases: plain text unchanged; `\x1b[32mok\x1b[0m` → `ok`; `50%\r80%\r100%` → `100%`; OSC title sequence removed; empty input → empty.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** with `regexp` compiled once at package level.
- [x] **Step 4: Run** `go test -race ./internal/runner` → PASS.
- [x] **Step 5: Commit** `feat(runner): sanitize ANSI and carriage-return output`.

### Task 7: Log pane and cancellation wiring

**Files:**
- Create: `internal/ui/app.go`, `internal/ui/log.go`, `internal/ui/stream.go`, `internal/ui/app_test.go`
- Modify: `cmd/winpack/main.go`

**Interfaces:**
- Consumes: `runner.Run`, `runner.Spec`, `runner.Sanitize`.
- Produces:
  - `type LineMsg struct { Source, Text string }`
  - `type DoneMsg struct { Source string; Err error }`
  - `func streamCmd(p *tea.Program, spec runner.Spec, source string) tea.Cmd`
  - Root `type Model struct` with `log viewport.Model`, `cancel context.CancelFunc`.
  - `func New() Model`.

- [x] **Step 1: Write failing tests:** `TestLineMsgAppendsToLog` (Update returns model whose viewport contains the text); `TestDoneMsgWithErrorShowsBanner`; `TestResizeTinyTerminalDoesNotPanic` (send `tea.WindowSizeMsg{Width: 20, Height: 5}` then call `View`); `TestEscCancelsActiveCommand` (with a cancel func recorded, `esc` invokes it).
- [x] **Step 2: Run** `go test ./internal/ui -v` → FAIL.
- [x] **Step 3: Implement** `lineWriter` (buffers partial lines, sends `Sanitize`d `LineMsg`), `streamCmd`, and the log viewport. `esc` calls the stored cancel and sets status "cancelling".
- [x] **Step 4: Wire `v`** to run `winget --version` and verify manually in Windows Terminal.
- [x] **Step 5: Run** `go test -race ./...` → PASS, then commit `feat(ui): stream command output into a log pane`.

---

## Phase 2 — Installed and search

**Exit criteria:** all three managers populate Installed and Search tabs from captured fixtures; no CLI required to run tests.

### Task 8: Chocolatey read path

**Files:**
- Create: `internal/pkgmgr/choco/choco.go`, `internal/pkgmgr/choco/parse.go`, `internal/pkgmgr/choco/parse_test.go`
- Create fixtures: `internal/pkgmgr/choco/testdata/list.txt`, `search.txt`, `outdated.txt`

**Interfaces:**
- Consumes: `pkgmgr.Manager`, `pkgmgr.Package`, `runner.Run`.
- Produces: `func New() pkgmgr.Manager`; `func parseLimitOutput(data []byte) ([]pkgmgr.Package, error)`; `func parseOutdated(data []byte) ([]pkgmgr.Package, error)`.

- [x] **Step 1: Write failing parser tests** against fixtures: `TestParseListLimitOutput` (`7zip|24.09` → one package, `Source: "choco"`); `TestParseSearch`; `TestParseOutdated` (`name|current|available|pinned` → `Latest` set, `Outdated: true`); `TestParseMalformedReturnsError` (garbage line → error mentioning the line, no panic); `TestParseEmptyOutput` (→ empty slice, nil error).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** commands exactly as the reference table; parse `|`-separated rows; skip blank lines; return a wrapped error with line number on shape mismatch.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/choco -v` → PASS. This pins Review Focus #2.
- [x] **Step 5: Commit** `feat(choco): list, search, and outdated parsers`.

### Task 9: Scoop read path

**Files:**
- Create: `internal/pkgmgr/scoop/scoop.go`, `internal/pkgmgr/scoop/parse.go`, `internal/pkgmgr/scoop/parse_test.go`
- Create fixtures: `testdata/list.txt`, `search.txt`, `status.txt`

**Interfaces:**
- Consumes: same as Task 8.
- Produces: `func New() pkgmgr.Manager`; `func parseList`, `func parseSearch`, `func parseStatus` with the same `([]pkgmgr.Package, error)` shape.

- [x] **Step 1: Write failing tests:** `TestParseList` (header `Name Version Source Updated Apps` and two rows); `TestParseSearch` (`bucket/app version` lines → ID `bucket/app`); `TestParseStatus` (outdated rows set `Latest` and `Outdated`); `TestParseIgnoresBannerLines` (`'scoop' is not recognized` style preamble does not become a package).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** with header detection and fixed-width slicing; treat lines before the header as noise.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/scoop -v` → PASS.
- [x] **Step 5: Commit** `feat(scoop): list, search, and status parsers`.

### Task 10: Winget read path

**Files:**
- Create: `internal/pkgmgr/winget/winget.go`, `internal/pkgmgr/winget/table.go`, `internal/pkgmgr/winget/table_test.go`
- Create fixtures: `testdata/list.txt`, `search.txt`, `upgrade.txt`

**Interfaces:**
- Consumes: same as Task 8.
- Produces: `func New() pkgmgr.Manager`; `func parseTable(data []byte, columns []string) ([]pkgmgr.Package, error)` where `columns` names the header fields to extract by offset.

- [x] **Step 1: Write failing tests:** `TestParseTableSearch` (`Name Id Version Match Source` header, two rows); `TestParseTableList` (includes `Available`); `TestParseTableSkipsProgressNoise` (lines containing `█`, `-`, `\` spinner frames are ignored); `TestParseTableNoHeaderReturnsError`; `TestParseTableTruncatedRow` (row shorter than header → best-effort row, no panic).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** header-offset parsing: locate header line, compute start index of each requested column, slice rows, trim; strip a trailing `…` marker and mark the row as truncated.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/winget -v` → PASS.
- [x] **Step 5: Commit** `feat(winget): table parser for list, search, and upgrade`.

### Task 11: Installed and Search tabs

**Files:**
- Create: `internal/ui/tabs.go`, `internal/ui/table.go`, `internal/ui/search.go`, `internal/ui/tabs_test.go`
- Modify: `internal/ui/app.go`

**Interfaces:**
- Consumes: `pkgmgr.Manager`, `pkgmgr.Package`, `pkgmgr.Available`.
- Produces:
  - `type Tab int` with `TabInstalled`, `TabSearch`, `TabUpdates`.
  - `type InstalledMsg struct { Packages []pkgmgr.Package; Errs []error }`, `type SearchResultsMsg`.
  - `func loadInstalledCmd(ctx context.Context, managers []pkgmgr.Manager) tea.Cmd` (fans out sequentially in v1; parallelized in Task 26).
  - `func searchCmd(ctx context.Context, managers []pkgmgr.Manager, query string) tea.Cmd`.

- [x] **Step 1: Write failing tests:** `TestInstalledMsgPopulatesTable`; `TestSearchRequiresQuery` (empty query shows hint, no command); `TestNoManagersShowsGuidance` (renders install instructions, pins Review Focus #1 at the UI); `TestParserErrorKeepsPreviousRows` (error banner plus old rows); `TestTabSwitchPreservesFilter`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the table with columns Name, Version, Latest, Source; `textinput` for the query; `spinner` while loading; error banner row.
- [ ] **Step 4: Verify manually** against real winget, choco, and scoop installs. (Pending human check: Chocolatey is not installed on the build machine and the harness cannot drive the interactive TUI.)
- [x] **Step 5: Run** `go test -race ./...` → PASS, then commit `feat(ui): installed and search tabs with per-manager fan-out`.

---

## Phase 3 — Writes (winget and scoop)

**Exit criteria:** install a package found via search, then uninstall it, watching real output. Chocolatey writes report "requires administrator" until Phase 5.

### Task 12: Operation model and argument builders

**Files:**
- Create: `internal/pkgmgr/op.go`, `internal/pkgmgr/op_test.go`

**Interfaces:**
- Consumes: `Package`, `Manager`.
- Produces:
  - `type OpKind int` with `OpInstall`, `OpUninstall`, `OpUpgrade`.
  - `type Op struct { Kind OpKind; Manager Manager; Package Package; Args []string; NeedsAdmin bool }`
  - `func (o Op) Command() string` for display only.
  - Each manager exposes `func (m manager) ArgsFor(kind OpKind, pkg Package) ([]string, bool)` where the bool is `needsAdmin`.

- [x] **Step 1: Write failing tests** pinning Review Focus #5 and the non-interactive flags:

```go
func TestWingetArgsKeepPackageNameAsOneElement(t *testing.T) {
    args, _ := wingetArgs(OpInstall, Package{ID: `My Pkg "x" 日本語`})
    if !contains(args, `My Pkg "x" 日本語`) {
        t.Fatalf("package id was split or altered: %q", args)
    }
    if contains(args, "cmd") || contains(args, "/c") {
        t.Fatal("args must not route through a shell")
    }
}

func TestAllWriteArgsAreNonInteractive(t *testing.T) {
    for _, tc := range []struct{ mgr string; args []string }{
        {"winget", wingetArgsMust(OpInstall)},
        {"choco", chocoArgsMust(OpInstall)},
        {"scoop", scoopArgsMust(OpInstall)},
    } {
        if !hasNonInteractiveFlag(tc.mgr, tc.args) {
            t.Errorf("%s args can prompt: %q", tc.mgr, tc.args)
        }
    }
}
```

- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** builders returning `[]string` exactly per the reference table; `NeedsAdmin` is `true` for all choco writes and for winget only when `pkg.Source == "winget"` and the package is machine-scoped (default false in v1).
- [x] **Step 4: Run** `go test ./internal/pkgmgr -v` → PASS.
- [x] **Step 5: Commit** `feat(pkgmgr): operation model and non-interactive argument builders`.

### Task 13: Confirmation overlay and operation queue

**Files:**
- Create: `internal/ui/confirm.go`, `internal/ui/queue.go`, `internal/ui/queue_test.go`
- Modify: `internal/ui/app.go`

**Interfaces:**
- Consumes: `pkgmgr.Op`, `runner.Run`.
- Produces:
  - `type ConfirmMsg struct { Op pkgmgr.Op }`, `type OpDoneMsg struct { Op pkgmgr.Op; Err error }`.
  - `func (m *Model) enqueue(op pkgmgr.Op) tea.Cmd` — starts immediately if idle, otherwise appends.
  - `func (m *Model) startNext() tea.Cmd`.

- [x] **Step 1: Write failing tests:** `TestConfirmShowsExactCommand` (overlay text contains `Op.Command()`); `TestCancelConfirmRunsNothing`; `TestQueueRunsOneAtATime` (enqueue two ops against a fake manager that blocks; assert only one started); `TestEscCancelsRunningOpAndAdvancesQueue` (pins Review Focus #3).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** overlay as a bordered Lip Gloss box rendered over the table; queue as a slice plus `running bool`; `esc` cancels the active context, then advances.
- [x] **Step 4: Run** `go test ./internal/ui -v` → PASS.
- [x] **Step 5: Commit** `feat(ui): confirmation overlay and serialized operation queue`.

### Task 14: Winget and Scoop writes

**Files:**
- Modify: `internal/pkgmgr/winget/winget.go`, `internal/pkgmgr/scoop/scoop.go`
- Create: `internal/pkgmgr/winget/commands_test.go`, `internal/pkgmgr/scoop/commands_test.go`
- Modify: `internal/ui/app.go` (keybindings `i`, `x`, `u`)

**Interfaces:**
- Consumes: `runner.Run`, `ArgsFor`.
- Produces: `Install`, `Uninstall`, `Upgrade` methods on both managers; `UpgradeAll` on both (`scoop update *`, `winget upgrade --all`).

- [x] **Step 1: Write failing tests** using a fake `runner` function injected into the manager (`runFunc func(ctx, Spec, io.Writer) (Result, error)`): assert exact `Spec` for each op and that a non-zero exit propagates as a wrapped error.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the methods and the UI keys; after `OpDoneMsg` with no error, re-run `loadInstalledCmd`.
- [ ] **Step 4: Verify manually** install and remove a small package (for example `scoop install jq` then `scoop uninstall jq`). (Pending human check in the interactive TUI; the real-CLI Scoop integration test covers the manager write path.)
- [x] **Step 5: Commit** `feat: install, uninstall, and upgrade for winget and scoop`.

### Task 15: Needs-elevation state

**Files:**
- Modify: `internal/ui/queue.go`, `internal/ui/app.go`
- Create: `internal/ui/elevation_test.go`

**Interfaces:**
- Consumes: `pkgmgr.ErrNeedsElevation`, `Op.NeedsAdmin`.
- Produces: status banner text and a "press `e` to elevate" affordance that is a no-op placeholder until Task 19.

- [x] **Step 1: Write failing tests:** `TestAdminOpShowsElevationBanner`; `TestAdminOpDoesNotStartUntilPhase5` (asserts no runner call); `TestNonAdminOpUnaffected`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the gate: if `op.NeedsAdmin`, set status "requires administrator (elevation arrives in Phase 5)" and skip execution.
- [x] **Step 4: Run** `go test ./...` → PASS.
- [x] **Step 5: Commit** `feat(ui): explicit needs-elevation state for chocolatey writes`.

---

## Phase 4 — Updates

**Exit criteria:** outdated packages are marked in both Installed and Updates tabs; `u` upgrades one, `U` upgrades all, and one failure does not abort the batch.

### Task 16: Updates for all managers

**Files:**
- Modify: `internal/pkgmgr/choco/choco.go`, `internal/pkgmgr/scoop/scoop.go`, `internal/pkgmgr/winget/winget.go`
- Create: `internal/pkgmgr/choco/outdated_test.go`, `internal/pkgmgr/scoop/status_test.go`, `internal/pkgmgr/winget/upgrade_test.go`

**Interfaces:**
- Consumes: existing parsers.
- Produces: `Updates(ctx) ([]Package, error)` on all three; `BulkUpgrader` on choco and winget and scoop.

- [x] **Step 1: Write failing tests** asserting `Outdated: true` and `Latest` populated from each fixture, and that `Updates` on a manager with no outdated packages returns an empty slice and nil error.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the methods; choco uses `choco outdated --limit-output` with the pinned field ignored.
- [x] **Step 4: Run** `go test -race ./...` → PASS.
- [x] **Step 5: Commit** `feat: updates for winget, choco, and scoop`.

### Task 17: Updates tab and bulk upgrade

**Files:**
- Modify: `internal/ui/tabs.go`, `internal/ui/queue.go`, `internal/ui/app.go`
- Create: `internal/ui/updates_test.go`

**Interfaces:**
- Consumes: `Updates`, `BulkUpgrader`, queue.
- Produces: `type UpdatesMsg struct { Packages []pkgmgr.Package; Errs []error }`; `func bulkUpgradeCmd(...)`.

- [x] **Step 1: Write failing tests:** `TestUpdatesTabMarksOutdatedRows`; `TestBulkUpgradeContinuesAfterFailure` (two fake managers, first fails, second still runs); `TestBulkUpgradeSummarizesResults`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the tab, `u`, `U`, and a summary overlay listing per-manager outcome.
- [ ] **Step 4: Verify manually** with at least one genuinely outdated package per manager. (Pending human check: winget and Scoop were verified, Chocolatey is not installed on the build machine.)
- [x] **Step 5: Commit** `feat(ui): updates tab and resilient bulk upgrade`.

---

## Phase 5 — Chocolatey elevation

**Exit criteria:** choco install, upgrade, and uninstall work from the TUI without relaunching it; cancelling UAC is handled cleanly.

### Task 18: Elevated helper and log tail

**Files:**
- Create: `internal/elevate/elevate.go`, `internal/elevate/script.go`, `internal/elevate/tail.go`, `internal/elevate/elevate_test.go`

**Interfaces:**
- Consumes: nothing.
- Produces:
  - `type Request struct { File string; Args []string; LogPath, ExitPath string }`
  - `func (r Request) Script() string` — PowerShell that runs the command, redirects all streams to `LogPath`, writes `$LASTEXITCODE` to `ExitPath`.
  - `func Run(ctx context.Context, req Request, onLine func(string)) (int, error)` — launches via `Start-Process -Verb RunAs -Wait`, tails `LogPath` until the process exits.
  - `var ErrElevationCancelled error`.

- [x] **Step 1: Write failing tests:** `TestScriptQuotesArguments` (argument containing a space appears single-quoted and is not split); `TestScriptWritesExitCodeFile`; `TestTailReadsAppendedLines` (write file in chunks, assert ordered lines); `TestMissingExitFileMeansCancelled` (no exit file and process exit → `ErrElevationCancelled`).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** script generation with `-NoProfile -ExecutionPolicy Bypass`, `Start-Process -Verb RunAs -Wait`, 100 ms tail polling, and exit-file parsing.
- [x] **Step 4: Run** `go test -race ./internal/elevate` → PASS.
- [x] **Step 5: Commit** `feat(elevate): UAC helper with streamed temp-file log`.

### Task 19: Chocolatey writes through the helper

**Files:**
- Modify: `internal/pkgmgr/choco/choco.go`, `internal/ui/queue.go`
- Create: `internal/pkgmgr/choco/elevated_test.go`

**Interfaces:**
- Consumes: `elevate.Run`, `pkgmgr.ErrNeedsElevation`.
- Produces: choco `Install`/`Uninstall`/`Upgrade` route through `elevate.Run` when `NeedsAdmin`; `Op` gains `UseElevation bool`.

- [x] **Step 1: Write failing tests** with a fake `elevateRunner`: assert the request carries the choco executable, the exact args, and that lines reach the log sink; assert a cancelled UAC maps to `ErrElevationCancelled` and surfaces "elevation cancelled" in the UI.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the routing and remove the Phase 3 placeholder gate.
- [ ] **Step 4: Verify manually** with a real choco install (UAC prompt appears, output streams, list refreshes).
- [x] **Step 5: Commit** `feat(choco): elevated install, upgrade, and uninstall`.

---

## Phase 6 — UX polish

**Exit criteria:** comfortable at 80×24 and 200×50, help discoverable, settings persisted, full logs on disk.

### Task 20: Filter and sort

**Files:**
- Create: `internal/ui/filter.go`, `internal/ui/filter_test.go`
- Modify: `internal/ui/table.go`

**Interfaces:**
- Consumes: table rows.
- Produces: `func fuzzyMatch(pattern, s string) bool` (subsequence match, case-insensitive); `type SortKey int` with `SortName`, `SortVersion`, `SortSource`.

- [x] **Step 1: Write failing tests:** `TestFuzzyMatchSubsequence` (`"gg"` matches `"Git.Git"`, `"xyz"` does not); `TestFilterNarrowsRows`; `TestSortCyclesColumns`; `TestFilterSurvivesRefresh` (new data keeps the active filter).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** and bind `/` to filter, `s` to cycle sort.
- [x] **Step 4: Run** `go test ./internal/ui -v` → PASS.
- [x] **Step 5: Commit** `feat(ui): fuzzy filter and column sorting`.

### Task 21: Help overlay and keymap

**Files:**
- Create: `internal/ui/keymap.go`, `internal/ui/help.go`, `internal/ui/keymap_test.go`
- Modify: `internal/ui/app.go`

**Interfaces:**
- Consumes: `bubbles/key`, `bubbles/help`.
- Produces: `type KeyMap struct` with `Up`, `Down`, `Filter`, `Install`, `Uninstall`, `Upgrade`, `UpgradeAll`, `Cancel`, `Help`, `Quit`; `func (k KeyMap) ShortHelp()`, `FullHelp()`.

- [x] **Step 1: Write failing test:** `TestKeymapBindingsAreUnique` (no two actions share a key); `TestHelpToggle`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the keymap and a `?` overlay; render `ShortHelp` in the status bar.
- [x] **Step 4: Run** `go test ./internal/ui` → PASS.
- [x] **Step 5: Commit** `feat(ui): keymap and help overlay`.

### Task 22: Responsive layout and states

**Files:**
- Create: `internal/ui/layout.go`, `internal/ui/layout_test.go`
- Modify: `internal/ui/app.go`

**Interfaces:**
- Consumes: `tea.WindowSizeMsg`.
- Produces: `func (m Model) layout(w, h int) (tableH, logH int)`; `type State int` with `StateLoading`, `StateEmpty`, `StateError`, `StateReady`.

- [x] **Step 1: Write failing tests:** `TestLayoutAt80x24`, `TestLayoutAt200x50`, `TestLayoutTinyClampsToMinimum` (20×5 → no negative heights), `TestViewNeverPanicsAcrossSizes` (loop 10×5 to 300×100). Pins Review Focus #4.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** height budgeting (status 1, help 1, log 40% capped at 12 rows, table gets the rest), and per-state rendering.
- [x] **Step 4: Run** `go test ./internal/ui -v` → PASS.
- [x] **Step 5: Commit** `feat(ui): responsive layout and explicit view states`.

### Task 23: Config and log file

**Files:**
- Create: `internal/config/config.go`, `internal/config/config_test.go`, `internal/ui/logfile.go`
- Modify: `cmd/winpack/main.go`

**Interfaces:**
- Consumes: `os.UserConfigDir`.
- Produces: `func Load() (Config, error)` and `func Save(c Config) error` writing `%APPDATA%\winpack\config.json`; `func NewLogger() (*os.File, error)` writing `%LOCALAPPDATA%\winpack\logs\winpack-<date>.log`.

- [x] **Step 1: Write failing tests** using `t.Setenv("APPDATA", t.TempDir())`: `TestLoadMissingReturnsDefaults`; `TestSaveLoadRoundTrip`; `TestCorruptConfigFallsBackToDefaults` (invalid JSON → defaults plus a warning, no error).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** with `encoding/json`; persist last tab, sort key, filter, and show-help.
- [x] **Step 4: Run** `go test -race ./...` → PASS.
- [x] **Step 5: Commit** `feat: persist settings and write a session log`.

---

## Phase 7 — Extensibility and release

**Exit criteria:** v0.1.0 Windows binary published; adding a manager is a documented, test-enforced one-package job.

### Task 24: Manager conformance suite

**Files:**
- Create: `internal/pkgmgr/pkgmgrtest/conformance.go`, `internal/pkgmgr/pkgmgrtest/conformance_test.go`
- Create: `docs/adding-a-manager.md`

**Interfaces:**
- Consumes: `pkgmgr.Manager`.
- Produces: `func Run(t *testing.T, m pkgmgr.Manager)` asserting name non-empty, `Detect` populates `Path`, `Search("")` returns a sentinel error or empty slice (never panics), every returned `Package.Source` equals `m.Name()`, `Key()` values are unique within a result set, and write methods return `ErrNeedsElevation` or a wrapped runner error (never panic) when the CLI is missing.

- [x] **Step 1: Write failing test** `TestFakesPassConformance` and `TestBadFakeFailsConformance` (a deliberately broken fake must fail each assertion).
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** the suite and the guide; the guide's checklist is: implement the interface, add fixtures, register with `pkgmgr.Register` in `cmd/winpack/main.go` (so it appears in `pkgmgr.All()`), and run conformance plus integration tests.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/pkgmgrtest -v` → PASS.
- [x] **Step 5: Commit** `feat(pkgmgr): conformance suite and manager authoring guide`.

### Task 25: Store manager as proof

**Files:**
- Create: `internal/pkgmgr/store/store.go`, `internal/pkgmgr/store/store_test.go`
- Modify: `internal/pkgmgr/registry.go`

**Interfaces:**
- Consumes: winget command builders and table parser.
- Produces: a `Manager` named `"store"` that delegates to winget with `--source msstore`, `NeedsAdmin: false`.

- [x] **Step 1: Write failing tests:** `TestStoreSearchAddsSourceFlag`; `TestStorePackagesAreTaggedStore`; `TestStorePassesConformance`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** by reusing `winget` internals behind a `source` field.
- [x] **Step 4: Run** `go test -race ./...` → PASS and confirm `All()` now returns four managers once `main` registers them.
- [x] **Step 5: Commit** `feat(store): add Microsoft Store manager as reuse proof`.

### Task 26: Parallel state loading

**Files:**
- Modify: `internal/ui/tabs.go`, `internal/pkgmgr/registry.go`
- Create: `internal/pkgmgr/parallel_test.go`

**Interfaces:**
- Consumes: `golang.org/x/sync/errgroup` (already in `go.sum`).
- Produces: `func InstalledAll(ctx context.Context, ms []pkgmgr.Manager) ([]pkgmgr.Package, []error)` and `SearchAll`, each with a per-manager 90 s timeout and partial results on failure.

- [x] **Step 1: Write failing tests:** `TestInstalledAllReturnsPartialResults` (one fake errors, others return); `TestInstalledAllRespectsPerManagerTimeout` (a fake that blocks past 90 s is cancelled via a shortened injected timeout); `TestInstalledAllDedupesByKey`.
- [x] **Step 2: Run** → FAIL.
- [x] **Step 3: Implement** with `errgroup.WithContext`, a mutex-protected result slice, and sorted output by `Source` then `Name`.
- [x] **Step 4: Run** `go test -race ./...` → PASS.
- [x] **Step 5: Commit** `perf: load manager state in parallel with partial results`.

### Task 27: Release pipeline and docs

**Files:**
- Create: `.goreleaser.yaml`, `cmd/winpack/version.go`, `README.md`, `LICENSE` (MIT), `docs/architecture.md`
- Modify: `.github/workflows/ci.yml` (add release job on tag)

**Interfaces:**
- Consumes: nothing.
- Produces: `var version = "dev"` overridden with `-ldflags "-X main.version=..."`; `winpack --version` prints it.

- [x] **Step 1: Add version flag** and a test that `--version` exits 0 and prints the injected value (use `go test` with `exec.Command` on the built binary, or a unit test on `versionString()`).
- [x] **Step 2: Add GoReleaser config** for `windows/amd64` and `windows/arm64`, zip archives, checksums, changelog grouped by conventional commits.
- [x] **Step 3: Verify** `goreleaser build --snapshot --clean` produces both binaries and `winpack.exe --version` prints the tag.
- [x] **Step 4: Write README** covering install (winget, scoop, choco), keybindings, supported managers, and the elevation behavior.
- [x] **Step 5: Commit and tag** `feat: v0.1.0 release pipeline` then `git tag v0.1.0`.

---

## Self-review notes

- Every approved decision maps to a task: shell-out (Tasks 8–10), unified view (Task 11), elevation (Tasks 18–19), v1 scope (Phase 7 excludes buckets/bundles), dependency limit (Task 4 enforces).
- Review Focus items are pinned: #1 Tasks 3/11, #2 Tasks 8–10, #3 Tasks 7/13, #4 Tasks 7/22, #5 Task 12.
- Type names are consistent across tasks: `Package`, `Info`, `Manager`, `Op`, `OpKind`, `Spec`, `Result`, `LineMsg`, `DoneMsg`, `InstalledMsg`, `SearchResultsMsg`, `UpdatesMsg`.
- Deferred deliberately: winget JSON output (if a future release adds it, only `internal/pkgmgr/winget/table.go` changes), package bundles, bucket management.

---

## Phase 8 - UI redesign and no-match fixes (approved 2026-12-25)

**Exit criteria:** Search/Updates no longer show false errors from empty results or stale loads; winpack renders a Catppuccin Mocha multi-pane workspace with a responsive table, details, activity, and styled overlays.

**Spec:** Approved design in the 2026-12-25 conversation: Option A bordered workspace, Catppuccin Mocha, breakpoints at 40/64/100 cols and 10/16/20 rows.

### Task 28: Treat empty search results as success

**Files:**
- Modify: `internal/pkgmgr/winget/winget.go`, `internal/pkgmgr/winget/commands_test.go`
- Modify: `internal/pkgmgr/scoop/scoop.go`, `internal/pkgmgr/scoop/parse_test.go`
- Create: `internal/pkgmgr/winget/testdata/search_no_results.txt`, `internal/pkgmgr/scoop/testdata/search_no_results.txt`

**Interfaces:** `Search` returns `nil, nil` when the CLI reports no matches; other non-zero exits and cancellation still return errors.

- [x] **Step 1: Write failing tests** for winget no-results output/exit `0x8A150014` and scoop `WARN  No matches found.`/exit 1, plus a test that unrelated failures still error.
- [x] **Step 2: Run** `go test ./internal/pkgmgr/winget ./internal/pkgmgr/scoop` → FAIL.
- [x] **Step 3: Implement** no-match detection scoped to `Search`; keep output on runner error so managers can inspect it.
- [x] **Step 4: Run** the package tests → PASS.
- [x] **Step 5: Commit** `fix(pkgmgr): treat empty search results as success`.

### Task 29: Scope UI notices to the active tab

**Files:**
- Modify: `internal/ui/app.go`, `internal/ui/tabs.go`, `internal/ui/layout.go`
- Add tests in `internal/ui/review_fixes_test.go`, `internal/ui/tabs_test.go`

**Interfaces:** per-tab load errors are stored per tab and only rendered for the active tab; loading a tab clears that tab's previous errors; operation errors are transient notices.

- [x] **Step 1: Write failing tests** for stale errors disappearing on tab switch, per-tab error isolation, and clearing when a new load starts.
- [x] **Step 2: Run** `go test ./internal/ui` → FAIL.
- [x] **Step 3: Implement** tab-scoped error state and notice rendering.
- [x] **Step 4: Run** `go test ./internal/ui` → PASS.
- [x] **Step 5: Commit** `fix(ui): scope load warnings to the active tab`.

### Task 30: Catppuccin Mocha theme foundation

**Files:**
- Create: `internal/ui/theme.go`, `internal/ui/theme_test.go`

**Interfaces:** palette constants/values for Mocha; semantic styles for header/tabs/footer, panes, table, inputs, notices, source badges, and modals.

- [x] **Step 1: Write failing tests** pinning palette values and source/status color mapping.
- [x] **Step 2: Run** `go test ./internal/ui` → FAIL.
- [x] **Step 3: Implement** the palette and styles; style table/textinput/spinner/help through their style structs.
- [x] **Step 4: Run** `go test ./internal/ui` → PASS.
- [x] **Step 5: Commit** `feat(ui): add catppuccin mocha theme`.

### Task 31: Responsive multi-pane layout engine

**Files:**
- Modify: `internal/ui/layout.go`, `internal/ui/table.go`, `internal/ui/layout_test.go`, `internal/ui/review_fixes_test.go`

**Interfaces:** pure layout computation for compact/narrow/medium/wide breakpoints with exact rects; pure titled pane renderer; adaptive table columns.

- [x] **Step 1: Write failing tests** at 20×5 through 300×100 asserting bounds, breakpoint visibility, column fit, and pane borders/titles.
- [x] **Step 2: Run** `go test ./internal/ui` → FAIL.
- [x] **Step 3: Implement** the layout structs, pane renderer, and adaptive table columns.
- [x] **Step 4: Run** `go test ./internal/ui` → PASS.
- [x] **Step 5: Commit** `feat(ui): add responsive multi-pane layout`.

### Task 32: Render the workspace

**Files:**
- Modify: `internal/ui/app.go`, `internal/ui/table.go`, `internal/ui/confirm.go`, `internal/ui/help.go`, `internal/ui/filter.go`, `internal/ui/search.go`
- Modify UI tests: `app_test.go`, `layout_test.go`, `actions_test.go`, `tabs_test.go`, `review_fixes_test.go`, `filter_test.go`, `updates_test.go`

**Interfaces:** `View` composes header bar/tabs, command strip, notice strip, table pane, details pane, activity pane, footer, and centered modals; existing key behavior unchanged.

- [x] **Step 1: Write failing view tests** for header/tab/manager status, details pane, activity pane, footer hints, Catppuccin modal titles, and compact rendering.
- [x] **Step 2: Run** `go test ./internal/ui` → FAIL.
- [x] **Step 3: Implement** the workspace renderers and update existing view expectations without weakening behavior assertions.
- [x] **Step 4: Run** `go test ./internal/ui` → PASS.
- [x] **Step 5: Commit** `feat(ui): render winpack as a catppuccin workspace`.

### Task 33: Docs, manual verification, gates

**Files:**
- Create: `docs/ui.md`
- Modify: `docs/architecture.md`, `README.md`, `work-reports/YYYY-MM-DD.md`

- [x] **Step 1: Document** layout breakpoints, palette, component map, and notice behavior.
- [x] **Step 2: Run** all gates: `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./...`.
- [x] **Step 3: Preview** wide/medium/narrow/compact renders and verify Search no-match/Updates behavior.
- [x] **Step 4: Update** the work report and commit `docs: document ui layout and catppuccin palette`.

### Task 34: Winget read resilience and installed-list refresh

**Files:**
- Modify: `internal/pkgmgr/errors.go`, `internal/pkgmgr/registry.go`, `internal/pkgmgr/winget/winget.go`
- Modify: `internal/ui/app.go`, `internal/ui/queue.go`
- Create: `internal/pkgmgr/manager_error_test.go`, `internal/pkgmgr/winget/resilience_test.go`, `internal/ui/refresh_test.go`
- Modify: `internal/pkgmgr/winget/search_test.go`

**Interfaces:** `pkgmgr.ManagerError` attributes load/detect errors to a manager; winget reads retry transient internal error `0x8A150001` behind an in-process gate while writes never retry; UI merges partial load rows per manager; writes mark Installed stale and tab switches auto-load stale tabs.

- [x] **Step 1: Write failing tests** for winget retry/read-only/gate/readable error mapping, `ManagerError` attribution, partial-failure row preservation, post-write Installed reload, and tab-switch load replacement.
- [x] **Step 2: Run** `go test ./internal/pkgmgr ./internal/pkgmgr/winget ./internal/ui` — FAIL.
- [x] **Step 3: Implement** the manager gate/retry and error attribution, per-manager row merge, stale-tab tracking, and auto-load on tab switch.
- [x] **Step 4: Run** all gates — PASS.
- [x] **Step 5: Commit** `fix: retry transient winget errors and keep installed rows fresh`.

### Task 35: Fix command input sizing and stream search results

**Files:**
- Modify: `internal/ui/app.go`, `internal/ui/tabs.go`
- Modify: `internal/ui/search_test.go`

**Interfaces:** search and filter inputs are sized from terminal width on resize and before input updates; each manager emits `SearchManagerMsg` progressively with its own 30 s timeout, per-manager pending state, and stale-search cancellation.

- [x] **Step 1: Write failing tests** for search/filter input width after resize and compact layouts, progressive per-manager results, pending manager state, timeout, and stale-search cancellation.
- [x] **Step 2: Run** `go test ./internal/ui` - FAIL.
- [x] **Step 3: Implement** unconditional input sizing and streaming per-manager search commands with `searchTimeout = 30s`.
- [x] **Step 4: Run** `go test ./internal/ui` - PASS.
- [x] **Step 5: Commit** `fix(ui): size search and filter inputs from terminal width` and `perf(ui): stream search results per manager`.

### Task 36: Treat reduced and empty search output as no matches

**Files:**
- Modify: `internal/pkgmgr/scoop/parse.go`, `internal/pkgmgr/choco/choco.go`, `internal/pkgmgr/errors.go`
- Modify/add tests and fixtures in `internal/pkgmgr/scoop`, `internal/pkgmgr/choco`, `internal/pkgmgr`

**Interfaces:** Scoop's "Results from other known buckets" reduced `Name Source` table and Chocolatey's zero-package output return an empty successful search; unrelated failures still error; `ManagerError` does not repeat an existing manager prefix.

- [x] **Step 1: Write failing tests** for Scoop other-buckets output, Chocolatey empty/zero-package output and exit 0, genuine failures, and deduped `ManagerError` prefixes.
- [x] **Step 2: Run** `go test ./internal/pkgmgr/...` - FAIL.
- [x] **Step 3: Implement** scoped no-match handling in Scoop and Chocolatey plus `ManagerError.Error()` prefix deduplication.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/...` - PASS.
- [x] **Step 5: Commit** `fix(pkgmgr): treat empty search output as no matches`.

### Task 37: Dim the workspace behind opaque modal overlays

**Files:**
- Modify: `internal/ui/app.go`, `internal/ui/workspace.go`, `internal/ui/workspace_test.go`

**Interfaces:** modals render over the exact-size workspace dimmed toward Catppuccin Crust by blending cell colors to 35% retention; the modal box has an opaque Base background and clips safely from 20×5 upward.

- [x] **Step 1: Write failing tests** asserting the dimmed workspace remains visible behind modals, the modal background is opaque Base, and all modal variants fit every size from 20×5 to 300×100.
- [x] **Step 2: Run** `go test ./internal/ui` - FAIL.
- [x] **Step 3: Implement** canvas/layer composition with `compositeModal`, `dimCanvas`, and `dimColor`; remove workspace replacement for overlays.
- [x] **Step 4: Run** `go test ./internal/ui` - PASS.
- [x] **Step 5: Commit** `feat(ui): dim workspace behind opaque modal overlays`.

### Task 38: Confirm quit and upgrade-all, cancel tracked work, and clear the terminal

**Files:**
- Create: `internal/ui/lifecycle.go`, `internal/ui/exit_test.go`
- Modify: `internal/ui/app.go`, `internal/ui/confirm.go`, `internal/ui/queue.go`, `internal/ui/tabs.go`, `internal/ui/keymap.go`, `internal/ui/workspace.go`
- Modify: `internal/ui/workspace_test.go`, `internal/ui/updates_test.go`, `internal/ui/keymap_test.go`, `internal/ui/review_fixes_test.go`
- Modify: `cmd/winpack/main.go`, `cmd/winpack/main_test.go`

**Interfaces:** `ctrl+c` is ignored everywhere and `ctrl+q` always opens exit confirmation; confirmed exit cancels and waits for every tracked detect/load/search/write/elevated command without timeout; boot and confirmed exit clear the visible screen inline while preserving scrollback; `U` opens an upgrade-all confirmation listing managers; bulk upgrade outcomes include `Cancelled` and stop before the next manager on cancellation.

- [x] **Step 1: Write failing tests** for ignored `ctrl+c`, non-quitting `q`, exit confirmation/dismissal restoring state, active-work/UAC warnings, tracked cancellation and stubborn-work waits, unexecuted command discarding, idempotent fallback `Shutdown()`, boot clear, upgrade-all confirmation/cancellation, cancelled summary, and modal layout variants.
- [x] **Step 2: Run** `go test ./internal/ui ./cmd/winpack` - FAIL.
- [x] **Step 3: Implement** the shared lifecycle tracker, tracked commands and guards, exit/cancelling and upgrade-all modals, bulk cancellation outcomes, `tea.Sequence` clear flows, `bootClear`, OS interrupt filter, and post-`Run` shutdown fallback.
- [x] **Step 4: Run** `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./... -count=1` - PASS.
- [x] **Step 5: Commit** `feat(ui): confirm quit and upgrade-all, drain work before exit`.

### Task 39: Docs and work report for quit, confirmations, and streaming search

**Files:**
- Modify: `README.md`, `docs/ui.md`, `docs/architecture.md`, `plan.md`
- Create: `work-reports/2026-12-29.md`

- [x] **Step 1: Document** `ctrl+q` confirmation, ignored `ctrl+c`, `q` behavior, boot/exit clear, lifecycle drain, dimmed opaque modals, upgrade-all confirmation/cancellation, streaming search, and no-match behavior.
- [x] **Step 2: Run** all gates: `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./... -count=1` - PASS.
- [x] **Step 3: Update** the work report and commit `docs: document quit confirmation and tracked shutdown`.

### Task 40: Parse optional winget table columns for the Store feed

**Files:**
- Modify: `internal/pkgmgr/winget/table.go`, `internal/pkgmgr/winget/winget.go`, `internal/pkgmgr/winget/table_test.go`
- Modify: `internal/pkgmgr/store/store_test.go`
- Create: `internal/pkgmgr/winget/testdata/search_msstore.txt`

**Interfaces:** `parseTable` takes required (`Name`, `Id`, `Version`) and optional (`Available`, `Source`) columns; missing optional columns yield empty fields, missing required columns still error, and table errors are prefixed with the actual manager name (`store: table header not found`).

- [x] **Step 1: Write failing tests** for captured msstore search output without `Available`/`Source`, Store list/search/upgrade fixtures with the msstore shape, required-column failure, and manager-name error prefixing.
- [x] **Step 2: Run** `go test ./internal/pkgmgr/winget ./internal/pkgmgr/store -count=1` - FAIL.
- [x] **Step 3: Implement** required/optional column parsing, update winget read call sites, and wrap parse errors with the manager name.
- [x] **Step 4: Run** `go test ./internal/pkgmgr/winget ./internal/pkgmgr/store -count=1` - PASS.
- [x] **Step 5: Commit** `fix(winget): tolerate missing optional table columns`.

### Task 41: Make Search and filter inputs re-activatable

**Files:**
- Modify: `internal/ui/app.go`, `internal/ui/filter.go`, `internal/ui/workspace.go`
- Create: `internal/ui/input_edit_test.go`

**Interfaces:** Search results `enter` blurs the table and focuses the query at the end without starting another search; `/` reopens a committed filter prefilled on every tab; `enter` reopens it on Installed/Updates; filter editing owns focus exclusively and returns it to the table on commit/cancel; footer and filter summary advertise the edit action.

- [x] **Step 1: Write failing tests** for Search table `enter`, `/` and `enter` filter reopening (prefilled, cursor at end, focus exclusivity, escape restore), no-filter `enter` no-op, and visible edit hints.
- [x] **Step 2: Run** `go test ./internal/ui -run 'TestSearchTableEnterReopensQueryEditing|TestFilterReopensWithSlashAndEnter|TestEnterWithoutCommittedFilterIsNotFilterEdit|TestFooterAndFilterSummaryAdvertiseEditing' -count=1` - FAIL.
- [x] **Step 3: Implement** focus/cursor transitions, table `enter` filter reopening, `/ edit` summary hint, and footer edit hints.
- [x] **Step 4: Run** `go test ./... -count=1` - PASS.
- [x] **Step 5: Commit** `fix(ui): reopen search and filter editing from the table`.

### Task 42: Docs and work report for optional columns and input editing

**Files:**
- Modify: `README.md`, `docs/ui.md`, `docs/architecture.md`, `plan.md`
- Create: `work-reports/2026-12-30.md`

- [x] **Step 1: Document** optional winget columns and Store table errors, plus Search/filter reactivation and edit hints.
- [x] **Step 2: Run** all gates: `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./... -count=1` - PASS.
- [x] **Step 3: Update** the work report and commit `docs: document input editing and optional winget columns`.

### Task 43: Treat Scoop's table-less empty list/status output as empty success

**Files:**
- Modify: `internal/pkgmgr/scoop/parse.go`, `internal/pkgmgr/scoop/parse_test.go`, `internal/pkgmgr/scoop/scoop.go`
- Create: `internal/pkgmgr/scoop/testdata/list_empty.txt`, `internal/pkgmgr/scoop/testdata/status_empty.txt`
- Modify: `docs/ui.md`, `docs/architecture.md`, `plan.md`, `work-reports/2026-12-30.md`

**Interfaces:** `parseList` treats Scoop's `There aren't any apps installed.` warning as an empty successful Installed result; `parseStatus` treats table-less up-to-date, out-of-date, bucket-warning, and `Everything is ok!` output as an empty successful Updates result. `Installed`/`Updates` accept those recognized warnings even when the command exits non-zero, while cancellation, unknown output, and unrelated failures still error.

- [x] **Step 1: Write failing tests** for captured `scoop list` and `scoop status` empty outputs, styled up-to-date output, shim exit 0, direct non-zero exit, cancellation, and unrecognized failures.
- [x] **Step 2: Run** `go test ./internal/pkgmgr/scoop -count=1` - FAIL.
- [x] **Step 3: Implement** scoped empty-output detection in the Scoop parsers and manager read paths.
- [x] **Step 4: Run** `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./... -count=1`, `go test -race ./... -count=1` - PASS.
- [x] **Step 5: Commit** `fix(scoop): treat empty list and status warnings as empty results`.

### Task 44: Final release cleanup and distribution build

**Files:**
- Modify: `internal/ui/*`, `internal/pkgmgr/*`, `internal/runner/runner.go`, `internal/elevate/*`
- Modify: `README.md`, `docs/architecture.md`, `docs/ui.md`, `.goreleaser.yaml`, `cmd/winpack/version.go`, `plan.md`, `work-reports/2026-12-30.md`

**Interfaces:** no behavior change; removes the legacy `DoneMsg`/`SearchResultsMsg`/`LineMsg.Source` protocol, duplicate elevation fields, unused manager/fan-out metadata, unused runner fields, and the unread elevation completion marker. Corrects release and filter documentation and adds `-trimpath` to release builds.

- [x] **Step 1: Update tests** to the live operation/search protocol and single `NeedsAdmin` flag; remove tests for deleted dead APIs; assert the elevated helper no longer writes a completion marker.
- [x] **Step 2: Run** targeted package tests — initial failures for the removed elevation flag and helper signature, then PASS after implementation.
- [x] **Step 3: Implement** the cleanup, documentation corrections, README install/release sections, and GoReleaser `-trimpath` setting.
- [x] **Step 4: Run** `gofmt -l .`, `go vet ./...`, `golangci-lint run`, `go test ./... -count=1`, `go test -race ./... -count=1` - PASS.
- [x] **Step 5: Commit** the UI, package-manager, runtime, and documentation cleanup.
- [x] **Step 6: Build and verify** fresh `v0.1.0` windows amd64/arm64 release exes with `CGO_ENABLED=0`, `-trimpath`, and `-s -w`.
