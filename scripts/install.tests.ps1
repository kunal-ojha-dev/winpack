Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

$script:Passed = 0
$script:Failed = 0

function Assert-Equal {
    param(
        [Parameter(Position = 0)] $Expected,
        [Parameter(Position = 1)] $Actual,
        [Parameter(Position = 2)] [string] $Message = 'values differ'
    )
    if ($Expected -cne $Actual) {
        throw "$Message (expected '$Expected', got '$Actual')"
    }
}

function Assert-Throws {
    param(
        [Parameter(Position = 0, Mandatory = $true)] [scriptblock] $Block,
        [Parameter(Position = 1)] [string] $Message = 'expected an exception'
    )
    $threw = $false
    try {
        & $Block
    } catch {
        $threw = $true
    }
    if (-not $threw) {
        throw $Message
    }
}

function Invoke-Test {
    param(
        [Parameter(Position = 0, Mandatory = $true)] [string] $Name,
        [Parameter(Position = 1, Mandatory = $true)] [scriptblock] $Body
    )
    try {
        & $Body
        $script:Passed++
        Write-Host "PASS $Name"
    } catch {
        $script:Failed++
        Write-Host "FAIL $Name`: $($_.Exception.Message)"
    }
}

function New-TestZip {
    param(
        [Parameter(Mandatory = $true)] [string] $ZipPath,
        [Parameter(Mandatory = $true)] [hashtable] $Entries
    )
    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $zip = [System.IO.Compression.ZipFile]::Open($ZipPath, [System.IO.Compression.ZipArchiveMode]::Create)
    try {
        foreach ($name in $Entries.Keys) {
            $entry = $zip.CreateEntry($name)
            $stream = $entry.Open()
            try {
                $bytes = [System.Text.Encoding]::UTF8.GetBytes([string]$Entries[$name])
                $stream.Write($bytes, 0, $bytes.Length)
            } finally {
                $stream.Dispose()
            }
        }
    } finally {
        $zip.Dispose()
    }
}

function New-TestTempDir {
    $path = Join-Path ([System.IO.Path]::GetTempPath()) ('winpack-test-' + [guid]::NewGuid().ToString('N'))
    $null = New-Item -ItemType Directory -Path $path
    return $path
}

. (Join-Path $PSScriptRoot 'install.ps1')

Invoke-Test 'Normalize-WinpackVersion accepts v-prefixed and bare versions' {
    $prefixed = Normalize-WinpackVersion -Version 'v0.1.0'
    Assert-Equal 'v0.1.0' $prefixed.Tag 'tag for v-prefixed version'
    Assert-Equal '0.1.0' $prefixed.Version 'bare version for v-prefixed version'

    $bare = Normalize-WinpackVersion -Version '0.1.0'
    Assert-Equal 'v0.1.0' $bare.Tag 'tag for bare version'
    Assert-Equal '0.1.0' $bare.Version 'bare version for bare version'
}

Invoke-Test 'Normalize-WinpackVersion rejects unsafe input' {
    Assert-Throws { Normalize-WinpackVersion -Version 'latest;rm' } 'semicolon injection must be rejected'
    Assert-Throws { Normalize-WinpackVersion -Version 'https://evil.example/winpack.zip' } 'URL must be rejected'
    Assert-Throws { Normalize-WinpackVersion -Version '' } 'empty version must be rejected'
    Assert-Throws { Normalize-WinpackVersion -Version 'v..1' } 'malformed version must be rejected'
}

Invoke-Test 'Convert-WinpackArchitecture maps supported architectures' {
    Assert-Equal 'amd64' (Convert-WinpackArchitecture -Architecture 'X64') 'X64 maps to amd64'
    Assert-Equal 'amd64' (Convert-WinpackArchitecture -Architecture 'Amd64') 'Amd64 maps to amd64'
    Assert-Equal 'arm64' (Convert-WinpackArchitecture -Architecture 'Arm64') 'Arm64 maps to arm64'
}

Invoke-Test 'Convert-WinpackArchitecture rejects unsupported architectures' {
    Assert-Throws { Convert-WinpackArchitecture -Architecture 'x86' } 'x86 must be rejected'
    Assert-Throws { Convert-WinpackArchitecture -Architecture 'mips' } 'unknown architecture must be rejected'
    Assert-Throws { Convert-WinpackArchitecture -Architecture '' } 'empty architecture must be rejected'
}

Invoke-Test 'Get-WinpackArchiveName builds the release archive name' {
    Assert-Equal 'winpack_0.1.0_windows_amd64.zip' (Get-WinpackArchiveName -Version '0.1.0' -Architecture 'amd64') 'amd64 archive name'
    Assert-Equal 'winpack_0.1.0_windows_arm64.zip' (Get-WinpackArchiveName -Version 'v0.1.0' -Architecture 'arm64') 'arm64 archive name strips leading v'
}

Invoke-Test 'Get-WinpackChecksum returns the matching hash' {
    $amd64 = 'a' * 64
    $arm64 = 'b' * 64
    $text = "$amd64  winpack_0.1.0_windows_amd64.zip`n$arm64  winpack_0.1.0_windows_arm64.zip`n"
    Assert-Equal $arm64 (Get-WinpackChecksum -Checksums $text -FileName 'winpack_0.1.0_windows_arm64.zip') 'arm64 hash'
    Assert-Equal $amd64 (Get-WinpackChecksum -Checksums $text -FileName 'winpack_0.1.0_windows_amd64.zip') 'amd64 hash'
}

Invoke-Test 'Get-WinpackChecksum throws when the file is absent or malformed' {
    $amd64 = 'a' * 64
    $text = "$amd64  winpack_0.1.0_windows_amd64.zip`n"
    Assert-Throws { Get-WinpackChecksum -Checksums $text -FileName 'winpack_0.1.0_windows_arm64.zip' } 'missing file must throw'
    Assert-Throws { Get-WinpackChecksum -Checksums "not-a-hash  winpack_0.1.0_windows_amd64.zip" -FileName 'winpack_0.1.0_windows_amd64.zip' } 'malformed hash must throw'
}

Invoke-Test 'Test-WinpackChecksum accepts a matching hash and rejects a changed file' {
    $dir = New-TestTempDir
    try {
        $file = Join-Path $dir 'asset.zip'
        [System.IO.File]::WriteAllText($file, 'winpack payload')
        $expected = (Get-FileHash -LiteralPath $file -Algorithm SHA256).Hash.ToLowerInvariant()
        Assert-Equal $true (Test-WinpackChecksum -Path $file -ExpectedHash $expected) 'matching hash must pass'
        [System.IO.File]::WriteAllText($file, 'tampered payload')
        Assert-Equal $false (Test-WinpackChecksum -Path $file -ExpectedHash $expected) 'changed file must fail'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Invoke-Test 'Add-WinpackPathEntry appends a missing entry' {
    $entry = 'C:\Users\Me\AppData\Local\Programs\winpack'
    $updated = Add-WinpackPathEntry -PathValue 'C:\Tools;C:\Other' -Entry $entry
    Assert-Equal "C:\Tools;C:\Other;$entry" $updated 'missing entry must be appended'
    Assert-Equal $entry (Add-WinpackPathEntry -PathValue '' -Entry $entry) 'empty PATH must become the entry'
    Assert-Equal $entry (Add-WinpackPathEntry -PathValue $null -Entry $entry) 'null PATH must become the entry'
}

Invoke-Test 'Add-WinpackPathEntry leaves existing entries untouched' {
    $entry = 'C:\Users\Me\AppData\Local\Programs\winpack'
    $existing = "C:\Tools;$entry;C:\Other"
    Assert-Equal $existing (Add-WinpackPathEntry -PathValue $existing -Entry $entry) 'exact entry must stay unchanged'

    $existingWithCase = 'C:\Tools;c:\users\me\appdata\local\programs\WINPACK\;C:\Other'
    Assert-Equal $existingWithCase (Add-WinpackPathEntry -PathValue $existingWithCase -Entry $entry) 'case and trailing slash must be ignored'
}

Invoke-Test 'Remove-WinpackPathEntry removes only the matching entry' {
    $entry = 'C:\Users\Me\AppData\Local\Programs\winpack'
    $path = "C:\Tools;$entry;C:\Other"
    Assert-Equal 'C:\Tools;C:\Other' (Remove-WinpackPathEntry -PathValue $path -Entry $entry) 'matching entry must be removed'

    $pathWithCase = 'C:\Tools;c:\users\me\appdata\local\programs\WINPACK\;C:\Other'
    Assert-Equal 'C:\Tools;C:\Other' (Remove-WinpackPathEntry -PathValue $pathWithCase -Entry $entry) 'case and trailing slash must be ignored'

    Assert-Equal 'C:\Tools;C:\Other' (Remove-WinpackPathEntry -PathValue 'C:\Tools;C:\Other' -Entry $entry) 'missing entry must be idempotent'
    Assert-Equal '' (Remove-WinpackPathEntry -PathValue $entry -Entry $entry) 'sole entry must yield an empty PATH'
}

Invoke-Test 'Expand-WinpackArchive extracts a complete archive' {
    $dir = New-TestTempDir
    try {
        $zip = Join-Path $dir 'winpack_0.1.0_windows_amd64.zip'
        New-TestZip -ZipPath $zip -Entries @{
            'winpack.exe' = 'binary'
            'LICENSE' = 'MIT'
            'README.md' = '# winpack'
        }
        $destination = Join-Path $dir 'extract'
        Expand-WinpackArchive -ZipPath $zip -Destination $destination
        Assert-Equal 'binary' ([System.IO.File]::ReadAllText((Join-Path $destination 'winpack.exe'))) 'winpack.exe content'
        Assert-Equal 'MIT' ([System.IO.File]::ReadAllText((Join-Path $destination 'LICENSE'))) 'LICENSE content'
        Assert-Equal '# winpack' ([System.IO.File]::ReadAllText((Join-Path $destination 'README.md'))) 'README content'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Invoke-Test 'Expand-WinpackArchive throws when winpack.exe is missing' {
    $dir = New-TestTempDir
    try {
        $zip = Join-Path $dir 'incomplete.zip'
        New-TestZip -ZipPath $zip -Entries @{ 'LICENSE' = 'MIT' }
        $destination = Join-Path $dir 'extract'
        Assert-Throws { Expand-WinpackArchive -ZipPath $zip -Destination $destination } 'archive without winpack.exe must throw'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Invoke-Test 'Expand-WinpackArchive rejects entries that escape the destination' {
    $dir = New-TestTempDir
    try {
        $zip = Join-Path $dir 'slip.zip'
        New-TestZip -ZipPath $zip -Entries @{
            'winpack.exe' = 'binary'
            '../escape.txt' = 'escaped'
        }
        $destination = Join-Path $dir 'extract'
        Assert-Throws { Expand-WinpackArchive -ZipPath $zip -Destination $destination } 'zip-slip entry must throw'
        Assert-Equal $false (Test-Path -LiteralPath (Join-Path $dir 'escape.txt')) 'escaped file must not be written'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Invoke-Test 'Convert-WinpackLatestTag requires a v-prefixed release tag' {
    $tag = Convert-WinpackLatestTag -Tag 'v0.1.0'
    Assert-Equal 'v0.1.0' $tag.Tag 'v-prefixed tag'
    Assert-Equal '0.1.0' $tag.Version 'bare version'
    Assert-Throws { Convert-WinpackLatestTag -Tag '0.1.0' } 'bare release tag must be rejected'
    Assert-Throws { Convert-WinpackLatestTag -Tag 'v0.1.0;rm' } 'unsafe release tag must be rejected'
    Assert-Throws { Convert-WinpackLatestTag -Tag '' } 'empty release tag must be rejected'
}

Invoke-Test 'Set-WinpackPathRegistryValue preserves the registry value kind' {
    $name = 'Software\winpack-installer-test-' + [guid]::NewGuid().ToString('N')
    $key = [Microsoft.Win32.Registry]::CurrentUser.CreateSubKey($name)
    try {
        $key.SetValue('Path', '%USERPROFILE%\tools;C:\Tools', [Microsoft.Win32.RegistryValueKind]::ExpandString)
        Set-WinpackPathRegistryValue -Key $key -PathValue '%USERPROFILE%\tools;C:\Tools;C:\Program Files\winpack'
        Assert-Equal ([Microsoft.Win32.RegistryValueKind]::ExpandString) $key.GetValueKind('Path') 'ExpandString kind must be preserved'
        $raw = [string]$key.GetValue('Path', $null, [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        Assert-Equal '%USERPROFILE%\tools;C:\Tools;C:\Program Files\winpack' $raw 'raw PATH entries must be preserved'
    } finally {
        $key.Dispose()
        [Microsoft.Win32.Registry]::CurrentUser.DeleteSubKeyTree($name, $false)
    }
}

Invoke-Test 'Assert-WinpackInstallTarget and Assert-WinpackRemovalTarget validate directories' {
    $expected = Join-Path ([System.IO.Path]::GetPathRoot([System.IO.Path]::GetTempPath())) 'Tools\winpack'
    Assert-Equal $expected (Assert-WinpackRemovalTarget -InstallDir ($expected + '\')) 'trailing separator must be removed'
    Assert-Equal $expected (Assert-WinpackInstallTarget -InstallDir $expected) 'valid install target must be accepted'
    Assert-Throws { Assert-WinpackRemovalTarget -InstallDir ([System.IO.Path]::GetPathRoot($expected)) } 'drive root must be rejected'
    Assert-Throws { Assert-WinpackRemovalTarget -InstallDir 'C:\Tools' } 'non-winpack removal target must be rejected'
    Assert-Throws { Assert-WinpackInstallTarget -InstallDir 'C:\Tools\winpack-test' } 'non-winpack install target must be rejected'
    Assert-Throws { Assert-WinpackRemovalTarget -InstallDir '' } 'empty directory must be rejected'
}

Invoke-Test 'Copy-WinpackInstallFiles replaces files and fails cleanly when winpack.exe is locked' {
    $dir = New-TestTempDir
    try {
        $extract = Join-Path $dir 'extract'
        $install = Join-Path $dir 'winpack'
        $null = New-Item -ItemType Directory -Path $extract
        $null = New-Item -ItemType Directory -Path $install
        [System.IO.File]::WriteAllText((Join-Path $extract 'winpack.exe'), 'new binary')
        [System.IO.File]::WriteAllText((Join-Path $extract 'LICENSE'), 'MIT')
        [System.IO.File]::WriteAllText((Join-Path $extract 'README.md'), '# winpack')
        [System.IO.File]::WriteAllText((Join-Path $install 'winpack.exe'), 'old binary')

        $stream = [System.IO.File]::Open((Join-Path $install 'winpack.exe'), [System.IO.FileMode]::Open, [System.IO.FileAccess]::ReadWrite, [System.IO.FileShare]::None)
        try {
            Assert-Throws {
                & {
                    $ErrorActionPreference = 'Continue'
                    Copy-WinpackInstallFiles -ExtractDir $extract -InstallDir $install
                }
            } 'locked winpack.exe must throw even when the caller prefers Continue'
        } finally {
            $stream.Dispose()
        }
        Assert-Equal 'old binary' ([System.IO.File]::ReadAllText((Join-Path $install 'winpack.exe'))) 'existing executable must remain unchanged'
        Assert-Equal 0 @(Get-ChildItem -LiteralPath $install -Filter 'winpack.exe.tmp-*').Count 'temporary copy must be cleaned up'
        Assert-Equal $false (Test-Path -LiteralPath (Join-Path $install 'LICENSE')) 'other files must not be copied after a failed executable copy'

        Copy-WinpackInstallFiles -ExtractDir $extract -InstallDir $install
        Assert-Equal 'new binary' ([System.IO.File]::ReadAllText((Join-Path $install 'winpack.exe'))) 'executable must be replaced'
        Assert-Equal 'MIT' ([System.IO.File]::ReadAllText((Join-Path $install 'LICENSE'))) 'LICENSE must be copied'
        Assert-Equal '# winpack' ([System.IO.File]::ReadAllText((Join-Path $install 'README.md'))) 'README must be copied'
        Assert-Equal 0 @(Get-ChildItem -LiteralPath $install -Filter 'winpack.exe.tmp-*').Count 'no temporary copy should remain'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Invoke-Test 'Invoke-WinpackUninstall refuses unrelated winpack directories and removes valid installs' {
    $dir = New-TestTempDir
    try {
        $unrelated = Join-Path $dir 'winpack'
        $null = New-Item -ItemType Directory -Path $unrelated
        [System.IO.File]::WriteAllText((Join-Path $unrelated 'notes.txt'), 'keep me')
        Assert-Throws { Invoke-WinpackUninstall -InstallDir $unrelated -NoPath $true } 'directory without winpack files must not be deleted'
        Assert-Equal $true (Test-Path -LiteralPath (Join-Path $unrelated 'notes.txt')) 'unrelated file must survive'

        $valid = Join-Path $dir 'valid\winpack'
        $null = New-Item -ItemType Directory -Path $valid -Force
        [System.IO.File]::WriteAllText((Join-Path $valid 'winpack.exe'), 'binary')
        Invoke-WinpackUninstall -InstallDir $valid -NoPath $true
        Assert-Equal $false (Test-Path -LiteralPath $valid) 'valid install directory must be removed'
    } finally {
        Remove-Item -LiteralPath $dir -Recurse -Force
    }
}

Write-Host "Passed: $script:Passed, Failed: $script:Failed"
if ($script:Failed -gt 0) {
    exit 1
}
