package ui

import "fmt"

// appendLine adds a line to the log, mirrors it to the session log file when
// one is attached, and keeps the view pinned to the bottom.
func (m *Model) appendLine(text string) {
	m.lines = append(m.lines, text)
	m.log.SetContentLines(m.lines)
	m.log.GotoBottom()
	if m.logger != nil {
		_, _ = fmt.Fprintln(m.logger, text)
	}
}
