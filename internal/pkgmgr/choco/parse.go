package choco

import (
	"fmt"
	"strings"

	"winpack/internal/pkgmgr"
)

const source = "choco"

// parseLimitOutput parses `choco list` and `choco search --limit-output` rows
// of the form name|version.
func parseLimitOutput(data []byte) ([]pkgmgr.Package, error) {
	var pkgs []pkgmgr.Package

	err := eachRow(data, func(n int, line string) error {
		fields := strings.SplitN(line, "|", 2)
		if len(fields) != 2 {
			return fmt.Errorf("choco: line %d: expected name|version, got %q", n, line)
		}

		name := strings.TrimSpace(fields[0])
		pkgs = append(pkgs, pkgmgr.Package{
			Name:    name,
			ID:      name,
			Version: strings.TrimSpace(fields[1]),
			Source:  source,
		})
		return nil
	})

	return pkgs, err
}

// parseOutdated parses `choco outdated --limit-output` rows of the form
// name|current|available|pinned.
func parseOutdated(data []byte) ([]pkgmgr.Package, error) {
	var pkgs []pkgmgr.Package

	err := eachRow(data, func(n int, line string) error {
		fields := strings.Split(line, "|")
		if len(fields) != 4 {
			return fmt.Errorf("choco: line %d: expected name|current|available|pinned, got %q", n, line)
		}

		name := strings.TrimSpace(fields[0])
		pkgs = append(pkgs, pkgmgr.Package{
			Name:      name,
			ID:        name,
			Version:   strings.TrimSpace(fields[1]),
			Latest:    strings.TrimSpace(fields[2]),
			Source:    source,
			Installed: true,
			Outdated:  true,
		})
		return nil
	})

	return pkgs, err
}

// eachRow walks non-blank lines, passing the original 1-based line number.
func eachRow(data []byte, fn func(n int, line string) error) error {
	for i, raw := range strings.Split(string(data), "\n") {
		line := strings.TrimRight(raw, "\r")
		if strings.TrimSpace(line) == "" {
			continue
		}
		if err := fn(i+1, line); err != nil {
			return err
		}
	}
	return nil
}
