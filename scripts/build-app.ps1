[CmdletBinding()]
param(
    [ValidateNotNullOrEmpty()]
    [string]$Name = "nte-optimizer-mygo.exe",
    [string]$Version = "dev",
    [string]$BuildDirectory,
    [switch]$Launch,
    [switch]$SmokeTest,
    [switch]$Quality
)

$ErrorActionPreference = "Stop"
if ($Quality) {
    & (Join-Path $PSScriptRoot "check-quality.ps1")
}

$options = @{ Version = $Version; Name = $Name; Launch = $Launch; SmokeTest = $SmokeTest }
if ($Launch -and !$SmokeTest -and !$BuildDirectory) {
    $options.Local = $true
} elseif ($BuildDirectory) {
    $options.ArchiveDirectory = Join-Path $BuildDirectory "release"
} else {
    $options.ArchiveDirectory = Join-Path (Split-Path -Parent $PSScriptRoot) "build/release"
}
& (Join-Path $PSScriptRoot "build-mygo.ps1") @options
