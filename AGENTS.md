# AGENTS.md

Instructions for any agent (human-directed or autonomous) working in this repository.

## What this project is

`winpack` is a Windows terminal UI for managing packages across **winget**, **Chocolatey**, and **Scoop** from one screen. It is open source (MIT) and built to grow: adding a package manager should be a one-package job with a documented contract.

Stack: Go 1.27, Bubble Tea v2 (`charm.land/bubbletea/v2`), Bubbles v2, Lip Gloss v2. Standard library otherwise.

`docs/architecture.md` is the tracked source of truth for scope, architecture, and interfaces. If a local `plan.md` exists, it is a gitignored maintainer task list; never commit it. Work reports under `work-reports/` are also local-only and gitignored.

## Non-negotiables

1. **Windows-only.** Do not add build tags or fallbacks for Linux/macOS.
2. **No new dependencies** beyond the Charm stack and stdlib without explicit approval. In particular: no YAML, no `huh`, no fuzzy-matching library, no logging framework.
3. **No shell strings.** Every subprocess is `exec.Command` with `[]string` args. Never `cmd /c "<user input>"`.
4. **No interactive subprocesses.** Every manager command carries its non-interactive flags (`-y`, `--no-progress`, `--disable-interactivity`, `--accept-*`). A command that waits for stdin is a bug.
5. **`Update` never blocks.** All I/O, exec, and file access happens inside `tea.Cmd` or a goroutine that sends messages via `tea.Program.Send`.
6. **Context everywhere.** Every blocking function takes `context.Context` as its first parameter and honours cancellation.
7. **No panics for user errors.** Return wrapped errors (`fmt.Errorf("...: %w", err)`); reserve panics for impossible programmer states.
8. **Tests are offline by default.** Anything touching a real package manager goes behind `//go:build integration`.

## Commands

Run from the repository root (PowerShell):

```powershell
gofmt -l .                      # must print nothing
go vet ./...                    # must be clean
golangci-lint run               # must be clean
go test -race ./...             # must pass
go test -tags integration ./... # optional, requires real managers installed
go run ./cmd/winpack            # run the TUI
go build -o winpack.exe ./cmd/winpack
```

Definition of done for any change: all four gates green, new behaviour covered by a test, tracked docs updated, and the relevant task in the local `plan.md` checked off if that file exists. Never stage `plan.md` or `work-reports/`.

## Architecture

```
cmd/winpack/            entry point: flags, wiring, tea.NewProgram
internal/ui/            root model, tabs, table, log pane, overlays, keymap, styles
internal/pkgmgr/        Package, Manager, registry, sentinel errors, op builders
internal/pkgmgr/<mgr>/  one package per manager: commands, parser, testdata
internal/pkgmgr/pkgmgrtest/  conformance suite every manager must pass
internal/runner/        exec, streaming, cancellation, ANSI/CR sanitizing
internal/elevate/       UAC helper script generation and log tailing
```

Dependency direction is one-way: `ui` → `pkgmgr` → `runner`/`elevate`. `pkgmgr` must never import `ui`; `runner` must never import `pkgmgr`.

### The manager contract

A manager implements `pkgmgr.Manager` (`Name`, `Detect`, `Installed`, `Search`, `Updates`, `Install`, `Uninstall`, `Upgrade`). Optional capabilities are separate interfaces (`BulkUpgrader`), asserted at runtime. Adding a manager means:

1. Create `internal/pkgmgr/<name>/` with `New()`, command builders, and parsers.
2. Add fixture files under `testdata/` captured from a real CLI run.
3. Register the constructor in `pkgmgr.All()`.
4. Pass `pkgmgrtest.Run(t, m)`.
5. Follow `docs/adding-a-manager.md`.

Parsers are pure functions over `[]byte` and are the most valuable tests in the repo. Never parse inside `Update`, never parse in a goroutine that touches UI state directly.

### Elevation rule

Scoop **must not** run elevated; Chocolatey writes **require** it. Therefore the TUI always runs non-elevated and only choco writes are routed through `internal/elevate`, which writes a `.ps1` helper, launches it with `Start-Process -Verb RunAs -Wait`, and tails its log file. Do not "fix" this by relaunching the whole app as administrator.

## Go standards

Follow the `golang-pro` skill. Specifically:

- Interfaces are small and defined by the consumer, not the implementer.
- Errors are wrapped with `%w` and checked with `errors.Is`/`errors.As`.
- Table-driven tests with `t.Run` subtests; `-race` always.
- Fuzz parsers where input is untrusted (`FuzzParseTable`, `FuzzParseLimitOutput`).
- Doc comments on every exported identifier, starting with its name.
- No naked returns, no ignored errors without a comment, no `init()` side effects.
- Prefer `strings.Builder` and precompiled `regexp` in hot paths.
- Goroutines always have a clear owner and exit path; use `errgroup` for fan-out.

## TUI standards (Bubble Tea v2)

- This repo uses **v2** imports: `charm.land/bubbletea/v2`, `charm.land/bubbles/v2/...`, `charm.land/lipgloss/v2`. Do not copy v1 examples from the web.
- v2 specifics already in use: `tea.KeyPressMsg`, `View() tea.View`, `tea.NewView(string)`. Verify against the installed module before adding new API surface (`go doc charm.land/bubbletea/v2`).
- One root model; tabs are state, not separate programs.
- Messages are typed structs in the `ui` package; commands return them. No stringly-typed message routing.
- Long-running work reports progress as line messages and always ends with a completion message carrying an error.
- Any list that can be empty has an explicit empty state with a next action.
- Layout must survive 20×5 through 300×100 without panicking. `View` is pure: no I/O, no mutation.

## Testing standards

| Layer | Style |
|-------|-------|
| Parsers | Table-driven over `testdata/` fixtures, plus fuzz targets |
| Runner | Real `cmd.exe` invocations with short timeouts |
| Elevation | Script content assertions; no real UAC in unit tests |
| UI model | Call `Update` with messages, assert state and returned `Cmd`; call `View` and assert substrings |
| Managers | Conformance suite + `//go:build integration` smoke tests |

Do not use snapshot/golden tests for the whole screen; assert on the specific row or banner that matters.

## Git conventions

- Conventional commits: `feat(scope):`, `fix(scope):`, `chore:`, `docs:`, `test:`, `perf:`, `refactor:`.
- One logical change per commit; every commit must build and pass tests.
- Branch per phase when working with worktrees: `phase-2-read-paths`.
- Never commit secrets, `winpack.exe`, `dist/`, or log files.

## Work reports

Work reports are local-only and gitignored; never stage them. If you keep them, every working day gets a report at `work-reports/YYYY-MM-DD.md` (UTC date). Keep it factual and short:

```markdown
# Work report — YYYY-MM-DD

## Done
- What shipped, with file/PR references.

## Decisions
- Decision and reason, only if it changes future work.

## Blocked / risks
- Anything waiting on a human or an external dependency.

## Next
- The next task id from plan.md.
```

Do not rewrite past reports; append a new dated file.

## Skills to use

Invoke these before acting. They are not optional when their trigger matches.

| Situation | Skill |
|-----------|-------|
| New feature, new screen, new manager, any "let's build X" | `brainstorming` first, then `writing-plans` |
| Executing an approved plan | `subagent-driven-development` or `executing-plans` |
| Writing any implementation code | `test-driven-development` |
| Any bug, failing test, or unexpected behaviour | `systematic-debugging` |
| Writing or changing Go code | `golang-pro` |
| Before claiming work is complete | `verification-before-completion` |
| Before merging or after finishing a task | `requesting-code-review` |
| Receiving review feedback | `receiving-code-review` |
| Isolated feature work | `using-git-worktrees` |
| Wrapping up a branch | `finishing-a-development-branch` |
| Packaging, CI, release workflow | `devops-engineer` |
| User-facing copy, README, docs site | `code-documenter` |
| Security review of exec/argv handling | `security-reviewer` |

Rules that follow from the skills:

- No implementation before an approved design/plan.
- No "done" claim without pasted command output proving it.
- No fix without a reproduced failure first.
- No review feedback applied blindly; verify each point technically.

## Working with the plan

- If a local, gitignored `plan.md` exists, its tasks are ordered; later tasks assume earlier interfaces.
- Check off steps in the local `plan.md` as they land (`- [x]`), but never commit or stage it.
- If a task turns out wrong, update the local `plan.md` and work report to note why; keep tracked architecture docs in sync in the same commit as the code change.
- Do not skip Phase 0 hygiene or Phase 7 conformance; they are what keep the project extensible.
