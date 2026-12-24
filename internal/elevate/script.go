package elevate

import "strings"

// Script returns the PowerShell helper that runs the requested command, sends
// every output stream to LogPath, and writes the process exit code to
// ExitPath so the non-elevated parent can report failures reliably.
func (r Request) Script() string {
	var b strings.Builder

	b.WriteString("$ErrorActionPreference = 'Continue'\n")
	b.WriteString("$PSDefaultParameterValues['Out-File:Encoding'] = 'utf8'\n")
	b.WriteString("& ")
	b.WriteString(psQuote(r.File))

	for _, arg := range r.Args {
		b.WriteString(" ")
		b.WriteString(psQuote(arg))
	}

	b.WriteString(" *> ")
	b.WriteString(psQuote(r.LogPath))
	b.WriteString("\n")

	b.WriteString("$code = $LASTEXITCODE\n")
	b.WriteString("if ($null -eq $code) { $code = 1 }\n")
	b.WriteString("Set-Content -LiteralPath ")
	b.WriteString(psQuote(r.ExitPath))
	b.WriteString(" -Value $code -Encoding ASCII\n")

	return b.String()
}

// launcherScript builds the small PowerShell launcher that triggers the UAC
// prompt and waits for the elevated helper process to finish.
func launcherScript(helperPath string) string {
	quotedPath := strings.ReplaceAll(helperPath, `"`, `\"`)
	args := `-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "` + quotedPath + `"`

	return "Start-Process -FilePath 'powershell.exe' -ArgumentList " +
		psQuote(args) +
		" -Verb RunAs -WindowStyle Hidden -Wait\n"
}

// psQuote wraps a value in a PowerShell single-quoted literal. Single quotes
// are doubled, which keeps spaces, variables, and double quotes literal.
func psQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
