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

// scriptArgumentList formats the PowerShell arguments for running a script
// file hidden with no profile.
func scriptArgumentList(scriptPath string) string {
	quotedPath := strings.ReplaceAll(scriptPath, `"`, `\"`)
	return `-NoProfile -ExecutionPolicy Bypass -WindowStyle Hidden -File "` + quotedPath + `"`
}

// launcherScript builds the small PowerShell launcher that triggers the UAC
// prompt, records that the elevated helper started, and waits for it to exit.
// start failures are written to errorPath so the parent can distinguish a UAC
// decline from a launcher error.
func launcherScript(helperPath, startedPath, errorPath string) string {
	args := scriptArgumentList(helperPath)

	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Stop'\n")
	b.WriteString("try {\n")
	b.WriteString("  $p = Start-Process -FilePath 'powershell.exe' -ArgumentList ")
	b.WriteString(psQuote(args))
	b.WriteString(" -Verb RunAs -WindowStyle Hidden -PassThru\n")
	b.WriteString("} catch {\n")
	b.WriteString("  Set-Content -LiteralPath ")
	b.WriteString(psQuote(errorPath))
	b.WriteString(" -Value $_.Exception.Message -Encoding UTF8\n")
	b.WriteString("  exit 2\n")
	b.WriteString("}\n")
	b.WriteString("Set-Content -LiteralPath ")
	b.WriteString(psQuote(startedPath))
	b.WriteString(" -Value $p.Id -Encoding ASCII\n")
	b.WriteString("$p.WaitForExit()\n")
	b.WriteString("exit $p.ExitCode\n")
	return b.String()
}

// helperScript builds the elevated helper. It runs the runner script in a
// child PowerShell process, watches cancelPath, and kills the child process
// tree when the parent requests cancellation. donePath is written before the
// helper exits so the parent knows it is safe to remove temporary files.
func helperScript(runnerPath, donePath, cancelPath string) string {
	var b strings.Builder
	b.WriteString("$ErrorActionPreference = 'Continue'\n")
	b.WriteString("if (Test-Path -LiteralPath ")
	b.WriteString(psQuote(cancelPath))
	b.WriteString(") {\n")
	b.WriteString("  Set-Content -LiteralPath ")
	b.WriteString(psQuote(donePath))
	b.WriteString(" -Value 'cancelled' -Encoding ASCII\n")
	b.WriteString("  exit 0\n")
	b.WriteString("}\n")
	b.WriteString("$runner = Start-Process -FilePath 'powershell.exe' -ArgumentList ")
	b.WriteString(psQuote(scriptArgumentList(runnerPath)))
	b.WriteString(" -WindowStyle Hidden -PassThru\n")
	b.WriteString("while ($true) {\n")
	b.WriteString("  $runner.Refresh()\n")
	b.WriteString("  if ($runner.HasExited) { break }\n")
	b.WriteString("  if (Test-Path -LiteralPath ")
	b.WriteString(psQuote(cancelPath))
	b.WriteString(") {\n")
	b.WriteString("    & taskkill.exe /PID $runner.Id /T /F *> $null\n")
	b.WriteString("    if (-not $runner.HasExited) { [void]$runner.WaitForExit(5000) }\n")
	b.WriteString("    Set-Content -LiteralPath ")
	b.WriteString(psQuote(donePath))
	b.WriteString(" -Value 'cancelled' -Encoding ASCII\n")
	b.WriteString("    exit 0\n")
	b.WriteString("  }\n")
	b.WriteString("  Start-Sleep -Milliseconds 100\n")
	b.WriteString("}\n")
	b.WriteString("Set-Content -LiteralPath ")
	b.WriteString(psQuote(donePath))
	b.WriteString(" -Value $runner.ExitCode -Encoding ASCII\n")
	b.WriteString("exit $runner.ExitCode\n")
	return b.String()
}

// psQuote wraps a value in a PowerShell single-quoted literal. Single quotes
// are doubled, which keeps spaces, variables, and double quotes literal.
func psQuote(value string) string {
	return "'" + strings.ReplaceAll(value, "'", "''") + "'"
}
