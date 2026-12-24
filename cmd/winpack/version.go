package main

// version is the release version. GoReleaser overrides it with
// -ldflags "-X main.version={{.Version}}"; local builds report "dev".
var version = "dev"

// versionString formats the version line printed by --version.
func versionString() string {
	return "winpack " + version
}
