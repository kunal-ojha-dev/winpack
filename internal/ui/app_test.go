package ui

import (
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
)

func apply(t *testing.T, m Model, msg tea.Msg) Model {
	t.Helper()

	updated, _ := m.Update(msg)
	got, ok := updated.(Model)
	if !ok {
		t.Fatalf("Update returned %T, want ui.Model", updated)
	}
	return got
}

func TestLineMsgAppendsToLog(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 80, Height: 24})
	m = apply(t, m, LineMsg{Source: "winget", Text: "v1.9.0"})

	if !strings.Contains(m.View().Content, "v1.9.0") {
		t.Fatalf("log pane does not show the line:\n%s", m.View().Content)
	}
}

func TestDoneMsgWithErrorShowsBanner(t *testing.T) {
	m := apply(t, New(), DoneMsg{Source: "winget", Err: errors.New("boom")})

	if !strings.Contains(m.View().Content, "boom") {
		t.Fatalf("error banner missing from view:\n%s", m.View().Content)
	}
}

func TestResizeTinyTerminalDoesNotPanic(t *testing.T) {
	m := apply(t, New(), tea.WindowSizeMsg{Width: 20, Height: 5})

	if m.View().Content == "" {
		t.Fatal("want some content at a tiny size")
	}
}

func TestEscCancelsActiveCommand(t *testing.T) {
	m := New()
	cancelled := false
	m.cancel = func() { cancelled = true }
	m.running = true

	m = apply(t, m, tea.KeyPressMsg{Code: tea.KeyEscape})

	if !cancelled {
		t.Fatal("esc did not invoke the stored cancel func")
	}
	if m.status != "cancelling" {
		t.Fatalf("want status %q, got %q", "cancelling", m.status)
	}
}

func TestLineWriterEmitsSanitizedCompleteLines(t *testing.T) {
	var got []string
	w := &lineWriter{send: func(msg tea.Msg) {
		line, ok := msg.(LineMsg)
		if !ok {
			t.Fatalf("want LineMsg, got %T", msg)
		}
		got = append(got, line.Text)
	}}

	if _, err := w.Write([]byte("\x1b[32mhel")); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := w.Write([]byte("lo\x1b[0m\nwor")); err != nil {
		t.Fatalf("write: %v", err)
	}
	w.Flush()

	want := []string{"hello", "wor"}
	if len(got) != len(want) {
		t.Fatalf("want %q, got %q", want, got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("line %d: want %q, got %q", i, want[i], got[i])
		}
	}
}
