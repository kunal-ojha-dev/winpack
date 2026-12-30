package scoop

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"winpack/internal/pkgmgr"
	"winpack/internal/runner"
)

const source = "scoop"

// errTableHeaderNotFound reports that output did not contain the table header
// a parser expects.
var errTableHeaderNotFound = errors.New("table header not found")

var (
	listHeader         = regexp.MustCompile(`^Name\s+Version\s+Source\s+Updated\s+Info$`)
	searchHeader       = regexp.MustCompile(`^Name\s+Version\s+Source\s+Binaries$`)
	otherBucketsHeader = regexp.MustCompile(`^Name\s+Source$`)
	statusHeader       = regexp.MustCompile(`^Name\s+Installed Version\s+Latest Version\s+Missing Dependencies\s+Info$`)
	versionLine        = regexp.MustCompile(`^v(\d+\.\d+\.\d+)`)
)

var (
	listColumns   = []string{"Name", "Version", "Source", "Updated", "Info"}
	searchColumns = []string{"Name", "Version", "Source", "Binaries"}
	statusColumns = []string{"Name", "Installed Version", "Latest Version", "Missing Dependencies", "Info"}
)

// tableSpec describes one of Scoop's fixed-width tables.
type tableSpec struct {
	header  *regexp.Regexp
	columns []string
	build   func(fields []string) (pkgmgr.Package, error)
}

// parseList parses `scoop list`. With no installed apps Scoop omits the table
// and warns instead, which is an empty result rather than a parse failure.
func parseList(data []byte) ([]pkgmgr.Package, error) {
	pkgs, err := parseTable(data, tableSpec{
		header:  listHeader,
		columns: listColumns,
		build: func(fields []string) (pkgmgr.Package, error) {
			name, version := fields[0], fields[1]
			if name == "" || version == "" {
				return pkgmgr.Package{}, fmt.Errorf("expected a Name and Version")
			}
			return pkgmgr.Package{
				Name:      name,
				ID:        name,
				Version:   version,
				Source:    source,
				Installed: true,
			}, nil
		},
	})
	if err != nil && errors.Is(err, errTableHeaderNotFound) && isEmptyListOutput(data) {
		return nil, nil
	}
	return pkgs, err
}

// isEmptyListOutput reports whether data is Scoop's warning that no apps are
// installed.
func isEmptyListOutput(data []byte) bool {
	return containsPhrase(data, "there aren't any apps installed")
}

// parseSearch parses `scoop search <query>`. When no local bucket matches,
// Scoop may print a reduced "other known buckets" table; those apps are not
// installable from the current buckets, so they count as zero local results.
func parseSearch(data []byte) ([]pkgmgr.Package, error) {
	pkgs, err := parseTable(data, tableSpec{
		header:  searchHeader,
		columns: searchColumns,
		build: func(fields []string) (pkgmgr.Package, error) {
			name, version, bucket := fields[0], fields[1], fields[2]
			if name == "" || version == "" || bucket == "" {
				return pkgmgr.Package{}, fmt.Errorf("expected a Name, Version, and Source")
			}
			return pkgmgr.Package{
				Name:    name,
				ID:      bucket + "/" + name,
				Version: version,
				Source:  source,
			}, nil
		},
	})
	if err != nil && errors.Is(err, errTableHeaderNotFound) && isOtherBucketsOutput(data) {
		return nil, nil
	}
	return pkgs, err
}

// isOtherBucketsOutput reports whether data is Scoop's reduced table of
// results from buckets the user has not added.
func isOtherBucketsOutput(data []byte) bool {
	lines := strings.Split(string(data), "\n")
	for i, raw := range lines {
		line := runner.Sanitize(raw)
		if strings.Contains(strings.ToLower(line), "results from other known buckets") {
			return true
		}
		if otherBucketsHeader.MatchString(line) && i+1 < len(lines) && isRule(runner.Sanitize(lines[i+1])) {
			return true
		}
	}
	return false
}

// parseStatus parses `scoop status`. When there is nothing to upgrade Scoop
// prints status chatter without a table, which is an empty result.
func parseStatus(data []byte) ([]pkgmgr.Package, error) {
	pkgs, err := parseTable(data, tableSpec{
		header:  statusHeader,
		columns: statusColumns,
		build: func(fields []string) (pkgmgr.Package, error) {
			name, installed, latest := fields[0], fields[1], fields[2]
			if name == "" || installed == "" {
				return pkgmgr.Package{}, fmt.Errorf("expected a Name and Installed Version")
			}
			return pkgmgr.Package{
				Name:      name,
				ID:        name,
				Version:   installed,
				Latest:    latest,
				Source:    source,
				Installed: true,
				Outdated:  latest != "" && latest != installed,
			}, nil
		},
	})
	if err != nil && errors.Is(err, errTableHeaderNotFound) && isEmptyStatusOutput(data) {
		return nil, nil
	}
	return pkgs, err
}

// isEmptyStatusOutput reports whether data is one of the non-table summaries
// Scoop prints when there is nothing to upgrade.
func isEmptyStatusOutput(data []byte) bool {
	return containsPhrase(data,
		"everything is ok",
		"scoop is up to date",
		"scoop out of date",
		"scoop bucket(s) out of date",
	)
}

// containsPhrase reports whether any sanitized line of data contains one of
// the phrases, case-insensitively.
func containsPhrase(data []byte, phrases ...string) bool {
	for _, raw := range strings.Split(string(data), "\n") {
		line := strings.ToLower(runner.Sanitize(raw))
		for _, phrase := range phrases {
			if strings.Contains(line, phrase) {
				return true
			}
		}
	}
	return false
}

// parseTable finds the header, ignores everything before it, and slices each
// data row at the header's column positions.
func parseTable(data []byte, spec tableSpec) ([]pkgmgr.Package, error) {
	lines := strings.Split(string(data), "\n")

	headerAt := -1
	var starts []int
	for i, raw := range lines {
		line := runner.Sanitize(raw)
		if spec.header.MatchString(line) {
			headerAt = i
			starts = columnStarts(line, spec.columns)
			break
		}
	}
	if headerAt < 0 || starts == nil {
		if strings.TrimSpace(string(data)) == "" {
			return nil, nil
		}
		return nil, fmt.Errorf("scoop: %w; expected columns: %s",
			errTableHeaderNotFound, strings.Join(spec.columns, ", "))
	}

	var pkgs []pkgmgr.Package
	for i := headerAt + 1; i < len(lines); i++ {
		line := runner.Sanitize(lines[i])
		if line == "" || isRule(line) {
			continue
		}

		pkg, err := spec.build(sliceColumns(line, starts))
		if err != nil {
			return nil, fmt.Errorf("scoop: line %d: %w", i+1, err)
		}
		pkgs = append(pkgs, pkg)
	}

	return pkgs, nil
}

// columnStarts returns the byte offset where each column begins. Labels are
// searched in order so that multi-word headers such as "Installed Version"
// are not confused with a later column.
func columnStarts(header string, columns []string) []int {
	starts := make([]int, 0, len(columns))
	from := 0

	for _, column := range columns {
		i := strings.Index(header[from:], column)
		if i < 0 {
			return nil
		}
		i += from
		starts = append(starts, i)
		from = i + len(column)
	}

	return starts
}

// sliceColumns cuts a row at the header's column positions.
func sliceColumns(line string, starts []int) []string {
	fields := make([]string, len(starts))

	for i, start := range starts {
		if start >= len(line) {
			continue
		}
		end := len(line)
		if i+1 < len(starts) && starts[i+1] < end {
			end = starts[i+1]
		}
		fields[i] = strings.TrimSpace(line[start:end])
	}

	return fields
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

// parseVersion extracts the first vX.Y.Z line from `scoop --version` output,
// which also prints bucket update chatter.
func parseVersion(data []byte) string {
	for _, raw := range strings.Split(string(data), "\n") {
		if m := versionLine.FindStringSubmatch(runner.Sanitize(raw)); m != nil {
			return m[1]
		}
	}
	return ""
}
