package runner

import (
	"regexp"
	"strings"
)

// ansiPattern matches CSI sequences (colors, cursor movement) and OSC
// sequences (window titles) emitted by console tools.
var ansiPattern = regexp.MustCompile("\x1b\\[[0-9;?]*[ -/]*[@-~]|\x1b\\][^\x07\x1b]*(?:\x07|\x1b\\\\)")

// Sanitize removes terminal control sequences from line, keeps the last
// carriage-return progress segment, and trims trailing spaces.
func Sanitize(line string) string {
	line = ansiPattern.ReplaceAllString(line, "")

	line = strings.TrimSuffix(line, "\r")
	if i := strings.LastIndexByte(line, '\r'); i >= 0 {
		line = line[i+1:]
	}

	return strings.TrimRight(line, " ")
}
