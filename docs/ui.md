# UI design

`winpack` renders a Catppuccin Mocha workspace from one pure Bubble Tea view.
`View()` reads model state only: no I/O, no goroutines, and no mutations. Every
terminal size renders an exact `width × height` frame, from `20×5` to
`300×100`.

## Layout breakpoints

The layout engine in `internal/ui/layout.go` computes pure `Rect` regions for
the current tab, command strip, and notice strip. Its breakpoints are:

| Breakpoint | When | Layout |
|------------|------|--------|
| Compact | width `< 40` or height `< 10` | Borderless header with brand and active tab, optional command strip, table/main state, and a single footer line. No tab row, borders, details pane, or activity pane. Active errors replace the footer line. |
| Narrow | `40–63` columns, height `>= 10` | Header bar, tab pills with divider, optional command strip, optional notice strip, full-width bordered table, an activity pane below it when the body is at least 12 rows (`4–8` rows, capped at a quarter of the body), and footer. No details pane. |
| Medium | `64–99` columns, or `>= 100` columns with height `< 20` | Same single-column composition as narrow with a wider table; no details pane. |
| Wide | `>= 100` columns and height `>= 20` | Header, tabs, optional command/notice strips, and footer span the width. The body splits into a left column (table plus activity pane) and a right details pane. The details pane takes `28%` of the width, clamped to `28–38` columns; activity appears when the body is at least 6 rows (`3–10` rows, capped at `30%` of the body). |

Chrome rows are reserved before the body: the header is 1 row, tabs are 1 row,
the command strip is 1 row when Search is active, the filter is editing, or a
committed filter exists, and the notice strip is 1 row when the active tab has
an error. A footer row is reserved whenever there are at least two remaining
rows after the header.

The header shows `◆ winpack` followed by manager status chips: detected
managers render as `● name version` in their source accent, missing managers
render dim as `○ name`. Trailing chips drop cleanly when the terminal is too
narrow. The tab row renders rounded pills `Installed N`, `Search`, and
`Updates N`; the active pill uses a lavender background, inactive pills use
surface0, and a surface1 divider fills the remaining width.

## Panes and table

- The table pane uses a lavender rounded border and embedded title when focused,
  or surface1/subtext0 when blurred. The details and activity panes are
  unfocused (surface1 border, subtext0 title). Panes always render an exact
  rectangle.
- Table headers are bold uppercase (`subtext1` on `mantle`). Cell text keeps the
  terminal foreground so row selection can own the background. The selected row
  is bold lavender on surface0.
- Columns adapt to the pane width. Source badges use manager accent colors, and
  outdated rows append a bold peach `↑`.
- Empty, loading, error, and guidance states replace the table contents while
  keeping the surrounding workspace. Every empty state names a next action.

The wide details pane describes the selected row: name, package ID, colored
source badge, status (`outdated` in peach, `available` in sapphire,
`up-to-date` in green), installed/latest version line, and only the actions
valid for that package and manager. Uninstalled search results show install
only; uninstall and upgrade require an installed package with manager support.
With no selection the pane wraps `Select a package to view details.` to its
width.

The activity pane displays streamed operation output in a bottom-pinned
viewport, or `Run an operation to see its output here.` when empty. On compact
screens the activity pane is hidden, but output is still retained in the model
and session log.

## Footer and command strip

The footer shows the current status on the left (including the loading spinner
while a load is in flight) and contextual key hints on the right. Hints are
ordered by priority and dropped from the right when the terminal is too narrow.
They reflect the active mode: cancelling exit, exit confirmation, upgrade-all
confirmation, operation confirmation, summary, help, filter editing, running
operation and queue, focused search, Updates tab, Search tab, or the default
Installed tab. Search results advertise `enter edit query`; a committed filter
adds `enter edit filter` on Installed and Updates.

The one-line command strip renders the search input for the Search tab, the
filter input while editing, or the committed `filter: <query>  / edit` summary.
The search field is focused when entering Search; its placeholder is `type a
query, then press enter`. Search command strip inputs are sized from the
terminal width on resize and before every input update so they stay usable in
compact layouts. Each manager's results stream in as a `SearchManagerMsg` with
its own 30-second timeout and per-manager pending state; a new query cancels
stale searches.

Input focus is exclusive: search editing, filter editing, and table navigation
never hold focus at the same time. On Search, `enter` in the focused query runs
the search and focuses the results; `enter` on the results blurs the table and
returns to the query with the cursor at the end. `/` opens the filter input
prefilled with the committed query and cursor at the end; `enter` commits,
`esc` restores the committed query, and both return focus to the table. On
Installed and Updates, `enter` reopens a committed filter, and `esc` back in the
table still cancels the active operation or load.

## Notices and errors

Notices are scoped per tab and render as a single bold red line beginning with
`!` in the strip above the body (or replacing the footer in compact mode). The
legacy multi-line `error:` format is gone.

- Load errors are stored per tab (`loadErrs [3][]error`). Only the active tab's
  errors are eligible for the notice strip, so a failed Search or Updates load
  never leaks onto Installed.
- Starting a new load for a tab clears that tab's previous errors and generation
  token, so cancelled or superseded responses cannot restore a stale notice.
- A transient operation error (`m.err`) is shown alongside the active tab's
  notice and is cleared on the next operation transition.
- Each load error is also appended to the activity log (`m.lines`) and mirrored
  to the session log file. Stale errors from other tabs remain in the log store
  but are hidden from the active activity view so notices stay scoped.
- Successful empty results are not errors. Empty Search shows
  `No matches for "<query>". Edit the query and press enter.` and empty Updates
  shows `No updates found. Press r to check again.` without a notice strip.
  Managers treat CLI "no matches" output as an empty success, and Scoop's
  table-less "no apps installed" / "nothing to update" status messages as empty
  Installed and Updates loads; cancellation and unrelated failures still
  produce errors.
- Partial load failures keep the previous rows from managers that failed and
  merge fresh rows from managers that succeeded. Only an all-success empty load
  clears the table; unattributed errors conservatively keep previous rows.
- Every completed write marks Installed stale and Updates unloaded, then
  refreshes the active tab even after cancellation or failure. Switching back to
  Installed or Updates starts the needed load automatically and cancels any
  other tab's in-flight load, so the installed list reloads after writes made
  from Search or Updates.

## Winget resilience

Winget-backed managers (`winget` and `store`) serialize every `winget.exe`
invocation in-process so concurrent loads, detection, and writes never overlap.
Read commands retry winget's transient internal error (`0x8A150001`) twice with
short context-aware backoff; writes are never retried. A persistent transient
failure maps to `winget: internal error (0x8A150001)` (or `store: ...`) while
still wrapping the original error for `errors.Is`/`errors.As`.

## Modals

Confirmation, upgrade-all confirmation, exit confirmation/cancelling, summary,
and keyboard help overlays keep the workspace visible underneath, dimmed
toward Crust by blending cell colors to 35% retention, and draw a centered
opaque Mocha Base rounded box (lavender border) on top. The title uses bold
lavender text, the exact command preview sits in a mantle code block with
text foreground, and UAC warnings use bold peach text. Modal content wraps on
word boundaries to leave a one-cell gutter on each side of the terminal, so
long commands such as `--disable-interactivity` remain visible rather than
being clipped; oversized modals clip safely to the terminal height and width.

Confirm shows `Confirm <kind>`, `Run this command?`, the exact argv joined as a
command, the UAC warning when elevation is required, and `y / enter run` /
`esc cancel`. Upgrade-all confirmation lists detected managers in execution
order with skipped managers marked, warns that commands run unattended and
Chocolatey may raise UAC, and offers `y / enter upgrade all` / `esc / n
cancel`. Exit confirmation shows `Quit winpack?`; when work is active it warns
that running work will be cancelled, counts queued operations, and notes that
an active elevated Chocolatey helper will be cancelled and waited for (dismiss
any open UAC prompt). Accepting enters the non-dismissible `Cancelling work…`
state until tracked work has stopped, then clears the screen and quits.
Summary lists one line per manager (`upgraded`, `failed: <error>`, `cancelled`,
or `skipped (not supported)`) and `enter / esc close`. Help shows `Keyboard
shortcuts`, the grouped full keymap, and `? / esc close`.

`ctrl+c` is ignored everywhere; `ctrl+q` is the only quit key. Plain `q` no
longer quits, but still closes help and summary. A confirmation dismissed with
`esc` or `n` restores the underlying modal, focus, or input unchanged.

## Palette

The palette lives in `internal/ui/theme.go` and is pinned by `theme_test.go`.
It uses Catppuccin Mocha:

| Token | Hex | Token | Hex |
|-------|-----|-------|-----|
| Rosewater | `#f5e0dc` | Text | `#cdd6f4` |
| Flamingo | `#f2cdcd` | Subtext1 | `#bac2de` |
| Pink | `#f5c2e7` | Subtext0 | `#a6adc8` |
| Mauve | `#cba6f7` | Overlay2 | `#9399b2` |
| Red | `#f38ba8` | Overlay1 | `#7f849c` |
| Maroon | `#eba0ac` | Overlay0 | `#6c7086` |
| Peach | `#fab387` | Surface2 | `#585b70` |
| Yellow | `#f9e2af` | Surface1 | `#45475a` |
| Green | `#a6e3a1` | Surface0 | `#313244` |
| Teal | `#94e2d5` | Base | `#1e1e2e` |
| Sky | `#89dceb` | Mantle | `#181825` |
| Sapphire | `#74c7ec` | Crust | `#11111b` |
| Blue | `#89b4fa` | | |
| Lavender | `#b4befe` | | |

Semantic mapping: Lavender is the brand/focus/active-tab/selected-row/modal
title color; Mantle backs the header bar, table headers, and code blocks;
Surface0 backs inactive tab pills and selected rows; Surface1 frames unfocused
panes and the tab divider. Inputs use Mauve prompts, Text/Subtext1 text,
Overlay0 placeholders, and a Peach cursor; the loading spinner is Mauve. Source
accents are winget Blue, Scoop Green, Chocolatey Peach, Store Mauve, and
unknown sources Overlay1. Status accents are outdated Peach, available
Sapphire, and up-to-date Green. Errors use Red; UAC warnings use Peach.

## Component map

| File | Responsibility |
|------|----------------|
| `internal/ui/app.go` | Root `Model`, `Update` message routing, load/operation handlers, tab/action state, `View` entry point. |
| `internal/ui/layout.go` | Breakpoints, `computeLayout` rects, state classification, `renderPane`, pane title/color helpers. |
| `internal/ui/workspace.go` | Header/tabs/strips/footer, table/details/activity panes, compact composition, modal centering, wrapping and exact-size fitting, details/activity content, footer hints. |
| `internal/ui/theme.go` | Catppuccin Mocha palette, semantic styles, table/input/help/spinner style structs, source colors. |
| `internal/ui/table.go` | Adaptive table columns, package rows, selection, source labels and outdated arrow. |
| `internal/ui/notices.go` | Per-tab load errors, active error collection, single-line notice text. |
| `internal/ui/confirm.go`, `help.go` | Operation, upgrade-all, exit/cancelling, summary, and help modal renderers plus open/close state helpers. |
| `internal/ui/lifecycle.go` | Shared root context, tracked command registry, confirmed exit wait/drain, and boot/exit clear-screen helpers. |
| `internal/ui/search.go`, `filter.go` | Search and filter text inputs, placeholder/filter rendering, case-insensitive subsequence matching. |
| `internal/ui/tabs.go`, `keymap.go` | Tab constants/messages/load commands and the unified keymap used by help and footer hints. |
| `internal/ui/log.go` | Activity line append, session log mirroring, bottom pinning. |

## Verification

The offline test suite pins exact view dimensions (`20×5`, `35×12`, `40×10`,
`50×15`, `63×19`, `80×14`, `80×24`, `100×20`, `140×40`, `300×100`), pane
visibility, palette values, header/tab/footer content, command and notice
strips, modal centering/text, compact rendering, Search no-match behavior, and
empty Updates behavior. Render previews are also checked at wide (`140×36`),
medium (`80×24`), narrow (`50×18`), and compact (`35×12`) sizes.
