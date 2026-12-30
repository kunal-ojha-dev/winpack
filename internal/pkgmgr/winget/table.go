package winget

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

const source = "winget"

var footerLine = regexp.MustCompile(`(?i)^\d+\s+upgrades?\s+available\.?$`)

// parseTable extracts packages from one of winget's fixed-width tables.
// Required columns must appear in the header; optional columns that are
// absent from the table yield empty fields. Only the requested columns are
// read, so a search table can skip the Match column.
func parseTable(data []byte, required, optional []string) ([]pkgmgr.Package, error) {
	lines := strings.Split(string(data), "\n")

	columns := append(append([]string(nil), required...), optional...)

	headerAt := -1
	var labels []string
	var starts []int

	for i, raw := range lines {
		if i+1 >= len(lines) || !isRule(runner.Sanitize(lines[i+1])) {
			continue
		}

		labels, starts = headerColumns(runner.Sanitize(raw))
		if len(labels) > 0 && allPresent(labels, required) {
			headerAt = i
			break
		}
	}
	if headerAt < 0 {
		return nil, fmt.Errorf("table header not found")
	}

	indices := make([]int, len(columns))
	for i, column := range columns {
		indices[i] = indexOf(labels, column)
	}

	var pkgs []pkgmgr.Package
	for i := headerAt + 2; i < len(lines); i++ {
		line := runner.Sanitize(lines[i])
		if footerLine.MatchString(line) {
			break
		}
		if line == "" || isRule(line) || isNoise(line) {
			continue
		}

		pkg := buildPackage(sliceColumns(line, starts, indices), columns)
		if pkg.Name == "" || pkg.ID == "" {
			continue
		}
		pkgs = append(pkgs, pkg)
	}

	return pkgs, nil
}

// buildPackage maps the requested columns onto the shared Package shape.
func buildPackage(fields, columns []string) pkgmgr.Package {
	var pkg pkgmgr.Package
	hasAvailable := false

	for i, column := range columns {
		value := strings.TrimSuffix(fields[i], "…")
		if value != fields[i] {
			pkg.Truncated = true
		}

		switch column {
		case "Name":
			pkg.Name = value
		case "Id":
			pkg.ID = value
		case "Version":
			pkg.Version = value
		case "Available":
			pkg.Latest = value
			hasAvailable = true
		}
	}

	pkg.Source = source
	if hasAvailable {
		pkg.Installed = true
		pkg.Outdated = pkg.Latest != "" && pkg.Latest != pkg.Version
	}

	return pkg
}

// headerColumns splits a table header into its labels and records the rune
// offset where each label starts.
func headerColumns(header string) ([]string, []int) {
	runes := []rune(header)
	var labels []string
	var starts []int
	start := -1

	for i, r := range runes {
		if unicode.IsSpace(r) {
			if start >= 0 {
				labels = append(labels, string(runes[start:i]))
				starts = append(starts, start)
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		labels = append(labels, string(runes[start:]))
		starts = append(starts, start)
	}

	return labels, starts
}

// sliceColumns cuts a row at the header's column positions. Runes are used so
// an ellipsis, which is three UTF-8 bytes but one column, keeps rows aligned.
func sliceColumns(line string, starts, indices []int) []string {
	runes := []rune(line)
	fields := make([]string, len(indices))

	for i, index := range indices {
		if index < 0 || starts[index] >= len(runes) {
			continue
		}

		end := len(runes)
		if index+1 < len(starts) && starts[index+1] < end {
			end = starts[index+1]
		}
		fields[i] = strings.TrimSpace(string(runes[starts[index]:end]))
	}

	return fields
}

// allPresent reports whether every required column is in labels.
func allPresent(labels, columns []string) bool {
	for _, column := range columns {
		if indexOf(labels, column) < 0 {
			return false
		}
	}
	return true
}

func indexOf(labels []string, want string) int {
	for i, label := range labels {
		if label == want {
			return i
		}
	}
	return -1
}

// isRule reports whether line is the dashes row under a table header.
func isRule(line string) bool {
	seenDash := false

	for _, r := range line {
		switch r {
		case '-':
			seenDash = true
		case ' ', '\t', '\r':
		default:
			return false
		}
	}

	return seenDash
}

// isNoise reports whether line is progress output: a block bar or a spinner
// frame, rather than a table row.
func isNoise(line string) bool {
	if strings.ContainsAny(line, "█▒░▌▐▄▀■") {
		return true
	}

	trimmed := strings.TrimSpace(line)
	if trimmed == "" || len(trimmed) > 3 {
		return false
	}
	for _, r := range trimmed {
		if !strings.ContainsRune(`-\|/`, r) {
			return false
		}
	}
	return true
}
