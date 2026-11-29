package main

import (
	"errors"
	"strings"
	"testing"
)

func TestViewRendersErrorOnItsOwnLine(t *testing.T) {
	m := model{err: errors.New("boom")}

	got := m.View().Content

	if !strings.Contains(got, "boom\n") {
		t.Fatalf("error line must end with a newline, got %q", got)
	}
}
