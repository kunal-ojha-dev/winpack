package ui

import (
	"bytes"
	"context"

	tea "charm.land/bubbletea/v2"

	"winpack/internal/runner"
)

// streamCmd runs spec, forwarding each output line to the program as a
// LineMsg, and finishes with a DoneMsg.
//
//nolint:unused // the install/uninstall/upgrade commands (Task 13) stream through this.
func streamCmd(ctx context.Context, program *tea.Program, spec runner.Spec, source string) tea.Cmd {
	return func() tea.Msg {
		w := &lineWriter{source: source}
		if program != nil {
			w.send = program.Send
		}

		_, err := runner.Run(ctx, spec, w)
		w.Flush()

		return DoneMsg{Source: source, Err: err}
	}
}

// lineWriter splits writes into complete lines and forwards sanitized text.
type lineWriter struct {
	send   func(tea.Msg)
	source string
	buf    []byte
}

// Write implements io.Writer.
func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)

	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			return len(p), nil
		}
		w.emit(string(w.buf[:i]))
		w.buf = w.buf[i+1:]
	}
}

// Flush emits any buffered partial line.
func (w *lineWriter) Flush() {
	if len(w.buf) == 0 {
		return
	}
	w.emit(string(w.buf))
	w.buf = nil
}

func (w *lineWriter) emit(line string) {
	line = runner.Sanitize(line)
	if line == "" || w.send == nil {
		return
	}
	w.send(LineMsg{Source: w.source, Text: line})
}
