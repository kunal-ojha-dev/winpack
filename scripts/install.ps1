[CmdletBinding()]
param(
    [string] $Version,
    [string] $InstallDir,
    [switch] $NoPath,
    [switch] $Uninstall
)

Set-StrictMode -Version Latest

$script:WinpackRepo = 'kunal-ojha-dev/winpack'

function Normalize-WinpackVersion {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $Version
    )

    if ([string]::IsNullOrWhiteSpace($Version)) {
        throw 'version is required'
    }
    $trimmed = $Version.Trim()
    if ($trimmed -notmatch '^(?:v)?(\d+\.\d+\.\d+(?:-[0-9A-Za-z]+(?:[.-][0-9A-Za-z]+)*)?)$') {
        throw "invalid version '$Version'; expected a release tag such as v0.1.0"
    }
    $bare = $Matches[1]
    return [pscustomobject]@{
        Tag = 'v' + $bare
        Version = $bare
    }
}

function Convert-WinpackArchitecture {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $Architecture
    )

    $normalized = $Architecture.Trim()
    if ($normalized -match '^(x64|amd64)$') {
        return 'amd64'
    }
    if ($normalized -match '^arm64$') {
        return 'arm64'
    }
    throw "unsupported architecture '$Architecture'; winpack supports amd64 and arm64"
}

function Get-WinpackArchiveName {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $Version,
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $Architecture
    )

    $normalized = Normalize-WinpackVersion -Version $Version
    $arch = Convert-WinpackArchitecture -Architecture $Architecture
    return "winpack_$($normalized.Version)_windows_$arch.zip"
}

function Get-WinpackChecksum {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $Checksums,
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $FileName
    )

    if ([string]::IsNullOrWhiteSpace($FileName)) {
        throw 'file name is required'
    }
    foreach ($line in ($Checksums -split "`r?`n")) {
        $trimmed = $line.Trim()
        if ($trimmed -eq '') {
            continue
        }
        if ($trimmed -match '^([0-9A-Fa-f]{64})\s+\*?(.+)$') {
            $hash = $Matches[1].ToLowerInvariant()
            $name = $Matches[2].Trim()
            if ([string]::Equals($name, $FileName, [System.StringComparison]::OrdinalIgnoreCase)) {
                return $hash
            }
        }
    }
    throw "no checksum found for '$FileName' in checksums.txt"
}

function Test-WinpackChecksum {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string] $Path,
        [Parameter(Mandatory = $true)]
        [AllowEmptyString()]
        [string] $ExpectedHash
    )

    if (-not (Test-Path -LiteralPath $Path -PathType Leaf)) {
        throw "file not found: $Path"
    }
    if ($ExpectedHash -notmatch '^[0-9A-Fa-f]{64}$') {
        throw 'expected checksum must be 64 hex characters'
    }
    $actual = (Get-FileHash -LiteralPath $Path -Algorithm SHA256).Hash.ToLowerInvariant()
    return $actual -eq $ExpectedHash.ToLowerInvariant()
}

function Get-WinpackComparablePath {
    param([AllowNull()][AllowEmptyString()][string] $Path)

    if ([string]::IsNullOrWhiteSpace($Path)) {
        return ''
    }
    return $Path.Trim().TrimEnd([System.IO.Path]::DirectorySeparatorChar, [System.IO.Path]::AltDirectorySeparatorChar)
}

function Test-WinpackPathEntry {
    param([AllowNull()][AllowEmptyString()][string] $PathValue, [string] $Entry)

    $target = Get-WinpackComparablePath -Path $Entry
    if ($target -eq '' -or [string]::IsNullOrEmpty($PathValue)) {
        return $false
    }
    foreach ($part in ($PathValue -split ';')) {
        if ([string]::Equals((Get-WinpackComparablePath -Path $part), $target, [System.StringComparison]::OrdinalIgnoreCase)) {
            return $true
        }
    }
    return $false
}

function Add-WinpackPathEntry {
    [CmdletBinding()]
    param(
        [AllowNull()]
        [AllowEmptyString()]
        [string] $PathValue,
        [Parameter(Mandatory = $true)]
        [string] $Entry
    )

    if ([string]::IsNullOrWhiteSpace($Entry)) {
        throw 'path entry is required'
    }
    if (Test-WinpackPathEntry -PathValue $PathValue -Entry $Entry) {
        return $PathValue
    }
    if ([string]::IsNullOrWhiteSpace($PathValue)) {
        return $Entry
    }
    $trimmed = $PathValue.TrimEnd([char] ';')
    if ($trimmed -eq '') {
        return $Entry
    }
    return $trimmed + ';' + $Entry
}

function Remove-WinpackPathEntry {
    [CmdletBinding()]
    param(
        [AllowNull()]
        [AllowEmptyString()]
        [string] $PathValue,
        [Parameter(Mandatory = $true)]
        [string] $Entry
    )

    if ([string]::IsNullOrWhiteSpace($Entry)) {
        throw 'path entry is required'
    }
    if ([string]::IsNullOrEmpty($PathValue)) {
        return ''
    }
    $target = Get-WinpackComparablePath -Path $Entry
    $kept = New-Object System.Collections.Generic.List[string]
    foreach ($part in ($PathValue -split ';')) {
        if ([string]::Equals((Get-WinpackComparablePath -Path $part), $target, [System.StringComparison]::OrdinalIgnoreCase)) {
            continue
        }
        $kept.Add($part)
    }
    return ($kept.ToArray() -join ';')
}

function Expand-WinpackArchive {
    [CmdletBinding()]
    param(
        [Parameter(Mandatory = $true)]
        [string] $ZipPath,
        [Parameter(Mandatory = $true)]
        [string] $Destination
    )

    if (-not (Test-Path -LiteralPath $ZipPath -PathType Leaf)) {
        throw "archive not found: $ZipPath"
    }
    if (Test-Path -LiteralPath $Destination) {
        $existing = @(Get-ChildItem -LiteralPath $Destination -Force)
        if ($existing.Count -gt 0) {
            throw "destination is not empty: $Destination"
        }
    } else {
        $null = New-Item -ItemType Directory -Path $Destination -Force
    }

    Add-Type -AssemblyName System.IO.Compression
    Add-Type -AssemblyName System.IO.Compression.FileSystem

    $destRoot = [System.IO.Path]::GetFullPath($Destination)
    if (-not $destRoot.EndsWith([string] [System.IO.Path]::DirectorySeparatorChar)) {
        $destRoot += [System.IO.Path]::DirectorySeparatorChar
    }
    $zip = [System.IO.Compression.ZipFile]::OpenRead($ZipPath)
    try {
        foreach ($entry in $zip.Entries) {
            if ([string]::IsNullOrEmpty($entry.Name)) {
                continue
            }
            $target = [System.IO.Path]::GetFullPath((Join-Path $destRoot $entry.FullName))
            if (-not $target.StartsWith($destRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
                throw "archive entry escapes extraction directory: $($entry.FullName)"
            }
            $parent = [System.IO.Path]::GetDirectoryName($target)
            if (-not (Test-Path -LiteralPath $parent)) {
                $null = New-Item -ItemType Directory -Path $parent -Force
            }
            [System.IO.Compression.ZipFileExtensions]::ExtractToFile($entry, $target, $true)
        }
    } finally {
        $zip.Dispose()
    }

    $exe = Join-Path $Destination 'winpack.exe'
    if (-not (Test-Path -LiteralPath $exe -PathType Leaf)) {
        throw 'archive does not contain winpack.exe'
    }
}

function Get-WinpackArchitecture {
    $raw = $null
    try {
        $raw = [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture.ToString()
    } catch {
        $raw = $null
    }
    if ([string]::IsNullOrWhiteSpace($raw)) {
        $raw = $env:PROCESSOR_ARCHITEW6432
    }
    if ([string]::IsNullOrWhiteSpace($raw)) {
        $raw = $env:PROCESSOR_ARCHITECTURE
    }
    return Convert-WinpackArchitecture -Architecture ([string] $raw)
}

function Get-WinpackLatestVersion {
    $headers = @{
        'User-Agent' = 'winpack-install'
        'Accept' = 'application/vnd.github+json'
    }
    try {
        $release = Invoke-RestMethod -UseBasicParsing -Uri "https://api.github.com/repos/$script:WinpackRepo/releases/latest" -Headers $headers
    } catch {
        throw "failed to query the latest winpack release: $($_.Exception.Message)"
    }
    if ($null -eq $release -or [string]::IsNullOrWhiteSpace([string] $release.tag_name)) {
        throw 'latest release response did not include a tag_name'
    }
    return Normalize-WinpackVersion -Version ([string] $release.tag_name)
}

function Save-WinpackFile {
    param([string] $Uri, [string] $OutFile)

    $previousProgress = $ProgressPreference
    $ProgressPreference = 'SilentlyContinue'
    try {
        Invoke-WebRequest -UseBasicParsing -Uri $Uri -OutFile $OutFile
    } catch {
        throw "failed to download $Uri`: $($_.Exception.Message)"
    } finally {
        $ProgressPreference = $previousProgress
    }
}

function Invoke-WinpackInstall {
    param(
        [string] $Tag,
        [string] $BareVersion,
        [string] $InstallDir,
        [bool] $NoPath
    )

    $arch = Get-WinpackArchitecture
    $archiveName = Get-WinpackArchiveName -Version $BareVersion -Architecture $arch
    $baseUrl = "https://github.com/$script:WinpackRepo/releases/download/$Tag"
    $tempRoot = Join-Path ([System.IO.Path]::GetTempPath()) ('winpack-install-' + [guid]::NewGuid().ToString('N'))
    $null = New-Item -ItemType Directory -Path $tempRoot -Force
    try {
        $zipPath = Join-Path $tempRoot $archiveName
        $checksumsPath = Join-Path $tempRoot 'checksums.txt'
        Save-WinpackFile -Uri "$baseUrl/$archiveName" -OutFile $zipPath
        Save-WinpackFile -Uri "$baseUrl/checksums.txt" -OutFile $checksumsPath

        $checksumsText = [System.IO.File]::ReadAllText($checksumsPath)
        $expectedHash = Get-WinpackChecksum -Checksums $checksumsText -FileName $archiveName
        if (-not (Test-WinpackChecksum -Path $zipPath -ExpectedHash $expectedHash)) {
            throw "checksum verification failed for $archiveName"
        }

        $extractDir = Join-Path $tempRoot 'extract'
        Expand-WinpackArchive -ZipPath $zipPath -Destination $extractDir

        if (-not (Test-Path -LiteralPath $InstallDir)) {
            $null = New-Item -ItemType Directory -Path $InstallDir -Force
        }
        try {
            Copy-Item -LiteralPath (Join-Path $extractDir 'winpack.exe') -Destination (Join-Path $InstallDir 'winpack.exe') -Force
        } catch {
            $running = @(Get-Process -Name winpack -ErrorAction SilentlyContinue)
            if ($running.Count -gt 0) {
                throw 'winpack.exe is in use; close winpack and run the installer again'
            }
            throw "failed to install winpack.exe into '$InstallDir': $($_.Exception.Message)"
        }
        foreach ($file in @('LICENSE', 'README.md')) {
            $source = Join-Path $extractDir $file
            if (Test-Path -LiteralPath $source -PathType Leaf) {
                Copy-Item -LiteralPath $source -Destination (Join-Path $InstallDir $file) -Force
            }
        }

        $pathChanged = $false
        if (-not $NoPath) {
            $currentPath = [Environment]::GetEnvironmentVariable('Path', 'User')
            $updatedPath = Add-WinpackPathEntry -PathValue $currentPath -Entry $InstallDir
            if ($updatedPath -cne $currentPath) {
                [Environment]::SetEnvironmentVariable('Path', $updatedPath, 'User')
                $pathChanged = $true
            }
        }

        Write-Host "Installed winpack $BareVersion to $InstallDir"
        if ($pathChanged) {
            Write-Host 'Added the install directory to your user PATH. Open a new terminal to use winpack.'
        } else {
            Write-Host 'Run winpack from a new terminal.'
        }
    } finally {
        if (Test-Path -LiteralPath $tempRoot) {
            Remove-Item -LiteralPath $tempRoot -Recurse -Force -ErrorAction SilentlyContinue
        }
    }
}

function Assert-WinpackRemovalTarget {
    param([string] $InstallDir)

    if ([string]::IsNullOrWhiteSpace($InstallDir)) {
        throw 'install directory is required'
    }
    $full = [System.IO.Path]::GetFullPath($InstallDir).TrimEnd([System.IO.Path]::DirectorySeparatorChar, [System.IO.Path]::AltDirectorySeparatorChar)
    $root = [System.IO.Path]::GetPathRoot($full).TrimEnd([System.IO.Path]::DirectorySeparatorChar, [System.IO.Path]::AltDirectorySeparatorChar)
    if ($full -eq $root) {
        throw "refusing to remove drive root '$full'"
    }
    $leaf = [System.IO.Path]::GetFileName($full)
    if (-not [string]::Equals($leaf, 'winpack', [System.StringComparison]::OrdinalIgnoreCase)) {
        throw "refusing to remove '$full': install directory must end with 'winpack'"
    }
    return $full
}

function Invoke-WinpackUninstall {
    param([string] $InstallDir, [bool] $NoPath)

    $safeDir = Assert-WinpackRemovalTarget -InstallDir $InstallDir
    if (Test-Path -LiteralPath $safeDir) {
        try {
            Remove-Item -LiteralPath $safeDir -Recurse -Force
        } catch {
            $running = @(Get-Process -Name winpack -ErrorAction SilentlyContinue)
            if ($running.Count -gt 0) {
                throw 'winpack.exe is in use; close winpack and run the installer again'
            }
            throw "failed to remove '$safeDir': $($_.Exception.Message)"
        }
        Write-Host "Removed $safeDir"
    } else {
        Write-Host "Install directory not found: $safeDir"
    }

    if (-not $NoPath) {
        $currentPath = [Environment]::GetEnvironmentVariable('Path', 'User')
        $updatedPath = Remove-WinpackPathEntry -PathValue $currentPath -Entry $safeDir
        if ($updatedPath -cne $currentPath) {
            [Environment]::SetEnvironmentVariable('Path', $updatedPath, 'User')
            Write-Host 'Removed the install directory from your user PATH.'
        }
    }
}

function Invoke-WinpackScript {
    param(
        [string] $Version,
        [string] $InstallDir,
        [bool] $NoPath,
        [bool] $Uninstall
    )

    if ([System.Environment]::OSVersion.Platform -ne [System.PlatformID]::Win32NT) {
        throw 'winpack is Windows-only'
    }
    try {
        [System.Net.ServicePointManager]::SecurityProtocol = [System.Net.ServicePointManager]::SecurityProtocol -bor [System.Net.SecurityProtocolType]::Tls12
    } catch {
        # Older runtimes may not expose Tls12; default protocols remain in use.
    }

    if ([string]::IsNullOrWhiteSpace($InstallDir)) {
        if ([string]::IsNullOrWhiteSpace($env:LOCALAPPDATA)) {
            throw 'LOCALAPPDATA is not set; pass -InstallDir explicitly'
        }
        $InstallDir = Join-Path $env:LOCALAPPDATA 'Programs\winpack'
    }
    $resolvedDir = [System.IO.Path]::GetFullPath($InstallDir)

    if ($Uninstall) {
        Invoke-WinpackUninstall -InstallDir $resolvedDir -NoPath $NoPath
        return
    }

    if ([string]::IsNullOrWhiteSpace($Version)) {
        $normalized = Get-WinpackLatestVersion
    } else {
        $normalized = Normalize-WinpackVersion -Version $Version
    }
    Invoke-WinpackInstall -Tag $normalized.Tag -BareVersion $normalized.Version -InstallDir $resolvedDir -NoPath $NoPath
}

if ($MyInvocation.InvocationName -ne '.') {
    try {
        Invoke-WinpackScript -Version $Version -InstallDir $InstallDir -NoPath ([bool] $NoPath) -Uninstall ([bool] $Uninstall)
    } catch {
        [Console]::Error.WriteLine("winpack install failed: $($_.Exception.Message)")
        exit 1
    }
}
