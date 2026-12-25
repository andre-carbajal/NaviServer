[CmdletBinding()]
param(
    [string]$Os = 'windows',
    [string]$Arch = 'amd64',
    [string]$OutDir = 'dist\plugins',
    [string]$Catalog = ''
)

Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'

# Ensure TLS 1.2 is enabled on Windows PowerShell 5.1
try {
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12
} catch {
    # Ignore on platforms/runtimes where SecurityProtocol is managed automatically
}

$repoRoot = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($Catalog)) {
    $Catalog = Join-Path $repoRoot 'internal\plugins\official_plugins.json'
}

if (-not (Test-Path -LiteralPath $Catalog -PathType Leaf)) {
    throw "Official plugin catalog not found: $Catalog"
}

$entries = Get-Content -LiteralPath $Catalog -Raw -Encoding UTF8 | ConvertFrom-Json
if ($null -eq $entries) {
    Write-Host "No seeded official plugins found in $Catalog"
    exit 0
}
if ($entries -isnot [System.Array]) {
    $entries = @($entries)
}

$headers = @{}
if (-not [string]::IsNullOrWhiteSpace($env:GITHUB_TOKEN)) {
    $headers['Authorization'] = "Bearer $($env:GITHUB_TOKEN)"
}

Add-Type -AssemblyName System.IO.Compression.FileSystem

$stageRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("naviserver-plugins-" + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $stageRoot -Force | Out-Null

$fetchedCount = 0

try {
    New-Item -ItemType Directory -Path $OutDir -Force | Out-Null

    foreach ($entry in $entries) {
        if (-not $entry.seed) {
            continue
        }

        $pluginId = [string]$entry.id
        $version = [string]$entry.seedVersion
        $repo = ([string]$entry.repository).TrimEnd('/')

        if ([string]::IsNullOrWhiteSpace($pluginId) -or [string]::IsNullOrWhiteSpace($version) -or [string]::IsNullOrWhiteSpace($repo)) {
            throw "Incomplete seeded plugin entry in $Catalog"
        }

        $supported = $false
        if ($null -ne $entry.platforms) {
            foreach ($platform in $entry.platforms) {
                if ($platform.os -eq $Os -and $platform.arch -eq $Arch) {
                    $supported = $true
                    break
                }
            }
        }

        if (-not $supported) {
            Write-Host "Skipped $pluginId (v$version): unsupported target $Os/$Arch."
            continue
        }

        $archiveName = "${pluginId}_${version}_${Os}_${Arch}.zip"
        $baseUrl = "$repo/releases/download/v$version"
        $zipUrl = "$baseUrl/$archiveName"
        $shaUrl = "$baseUrl/$archiveName.sha256"

        $zipFile = Join-Path $stageRoot $archiveName
        $shaFile = Join-Path $stageRoot "$archiveName.sha256"
        $extractDir = Join-Path $stageRoot "extract-$pluginId"

        Write-Host "Downloading $pluginId v$version ($Os/$Arch)..."
        Invoke-WebRequest -Uri $zipUrl -OutFile $zipFile -Headers $headers -UseBasicParsing
        Invoke-WebRequest -Uri $shaUrl -OutFile $shaFile -Headers $headers -UseBasicParsing

        $shaContent = (Get-Content -LiteralPath $shaFile -Raw -Encoding Ascii).Trim()
        if ([string]::IsNullOrWhiteSpace($shaContent)) {
            throw "Empty checksum file: $archiveName.sha256"
        }

        $expectedHash = ($shaContent -split '\s+')[0].ToLowerInvariant()
        if ($expectedHash -notmatch '^[0-9a-f]{64}$') {
            throw "Invalid SHA256 checksum format in $archiveName.sha256: $expectedHash"
        }

        $actualHash = (Get-FileHash -LiteralPath $zipFile -Algorithm SHA256).Hash.ToLowerInvariant()
        if ($actualHash -ne $expectedHash) {
            throw "SHA256 mismatch for ${archiveName}: expected $expectedHash, got $actualHash"
        }

        New-Item -ItemType Directory -Path $extractDir -Force | Out-Null
        $resolvedRoot = (Resolve-Path -LiteralPath $extractDir).Path.TrimEnd('\', '/') + [System.IO.Path]::DirectorySeparatorChar

        $zipArchive = [System.IO.Compression.ZipFile]::OpenRead($zipFile)
        try {
            foreach ($zipEntry in $zipArchive.Entries) {
                $relativePath = $zipEntry.FullName -replace '/', [System.IO.Path]::DirectorySeparatorChar
                if ([System.IO.Path]::IsPathRooted($relativePath) -or $relativePath -match '(^|[\\/])\.\.([\\/]|$)') {
                    throw "Unsafe ZIP member path: $($zipEntry.FullName)"
                }

                $destPath = [System.IO.Path]::GetFullPath((Join-Path $extractDir $relativePath))
                if (-not $destPath.StartsWith($resolvedRoot, [System.StringComparison]::OrdinalIgnoreCase)) {
                    throw "ZIP member escapes target directory: $($zipEntry.FullName)"
                }

                if ($zipEntry.FullName.EndsWith('/')) {
                    New-Item -ItemType Directory -Path $destPath -Force | Out-Null
                    continue
                }

                $parentDir = Split-Path -Parent $destPath
                if (-not [string]::IsNullOrWhiteSpace($parentDir)) {
                    New-Item -ItemType Directory -Path $parentDir -Force | Out-Null
                }

                [System.IO.Compression.ZipFileExtensions]::ExtractToFile($zipEntry, $destPath, $true)
            }
        } finally {
            $zipArchive.Dispose()
        }

        $manifestPath = Join-Path $extractDir 'manifest.json'
        if (-not (Test-Path -LiteralPath $manifestPath -PathType Leaf)) {
            throw "Extracted archive $archiveName is missing manifest.json"
        }

        $targetDir = Join-Path $OutDir $pluginId
        if (Test-Path -LiteralPath $targetDir) {
            Remove-Item -LiteralPath $targetDir -Recurse -Force
        }
        Move-Item -LiteralPath $extractDir -Destination $targetDir

        Write-Host "Fetched $pluginId v$version ($Os/$Arch) -> $targetDir"
        $fetchedCount++
    }
} finally {
    if (Test-Path -LiteralPath $stageRoot) {
        Remove-Item -LiteralPath $stageRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
}

if ($fetchedCount -eq 0) {
    throw "No seeded official plugins matched target $Os/$Arch."
}
