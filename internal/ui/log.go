package ui

// appendLine adds a line to the log and keeps the view pinned to the bottom.
func (m *Model) appendLine(text string) {
	m.lines = append(m.lines, text)
	m.log.SetContentLines(m.lines)
	m.log.GotoBottom()
}
