[CmdletBinding()]
param(
    [ValidatePattern('^(dev|v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)$')]
    [string]$Version = "dev",
    [string]$ArchiveDirectory,
    [string]$DeployDirectory,
    [switch]$Local,
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9._-]*\.exe$')]
    [string]$Name = "nte-optimizer-mygo.exe",
    [switch]$Launch,
    [switch]$SmokeTest
)

$ErrorActionPreference = "Stop"
$projectDir = Split-Path -Parent $PSScriptRoot
$nativeDir = Join-Path $projectDir "cmd\nte-optimizer-mygo"
$outputRoot = Join-Path $projectDir "build\mygo-portable"
$buildDate = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
$uniqueName = "{0}-{1}" -f [DateTime]::UtcNow.ToString("yyyyMMdd-HHmmss"), [guid]::NewGuid().ToString("N").Substring(0,8)
if ($Local -and ($ArchiveDirectory -or $SmokeTest)) {
    throw "Local builds do not create an archive."
}
$artifactDir = if ($Local) { Join-Path $outputRoot "current" } else { Join-Path $outputRoot $uniqueName }
$packageDir = Join-Path $artifactDir "portable"
$executable = Join-Path $packageDir $Name

function Close-RunningApp {
    param([string]$ExecutablePath)
    $running = @(Get-Process -Name ([IO.Path]::GetFileNameWithoutExtension($ExecutablePath)) -ErrorAction SilentlyContinue |
        Where-Object { $_.Path -eq $ExecutablePath })
    foreach ($instance in $running) {
        if (!$instance.HasExited -and (!$Launch -or !$instance.CloseMainWindow() -or !$instance.WaitForExit(5000))) {
            throw "Close the running application before updating: $ExecutablePath"
        }
    }
}
if ($Local) {
    Close-RunningApp $executable
}
if ([string]::IsNullOrWhiteSpace($ArchiveDirectory)) {
    $ArchiveDirectory = $artifactDir
} else {
    $ArchiveDirectory = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($ArchiveDirectory)
}
$archiveName = "nte-optimizer-mygo-windows.zip"
$archivePath = Join-Path $ArchiveDirectory $archiveName
$checksumPath = "$archivePath.sha256"
foreach ($path in @($archivePath, $checksumPath)) {
    if (Test-Path -LiteralPath $path) {
        throw "An existing MyGo artifact uses the requested output path: $path"
    }
}

$commit = (& git -C $projectDir rev-parse --short=12 HEAD 2>$null)
if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace($commit)) {
    $commit = "unknown"
}
$metadata = "-X nte-optimizer/internal/buildinfo.Version=$Version -X nte-optimizer/internal/buildinfo.Commit=$($commit.Trim()) -X nte-optimizer/internal/buildinfo.BuildDate=$buildDate"

function Invoke-Go {
    param([string[]]$Arguments)
    & go @Arguments
    if ($LASTEXITCODE -ne 0) {
        throw "go $($Arguments -join ' ') exited with code $LASTEXITCODE."
    }
}

Write-Host "[TEST] Scanner, backend and game data"
Push-Location $projectDir
try {
    Invoke-Go @("test", "./...")
}
finally {
    Pop-Location
}

Write-Host "[TEST] Native interfaces"
Push-Location $nativeDir
try {
    Invoke-Go @("test", "-tags", "mygo_nowebview", "./...")
    New-Item -ItemType Directory -Path $packageDir -Force | Out-Null
    Invoke-Go @("build", "-tags", "mygo_nowebview", "-ldflags", "-w -s -H windowsgui $metadata", "-o", $executable, ".")
}
finally {
    Pop-Location
}

Push-Location $projectDir
try {
    Invoke-Go @("build", "-ldflags", $metadata, "-o", (Join-Path $packageDir "nte-scan.exe"), "./cmd/nte-scan")
}
finally {
    Pop-Location
}

Write-Host "[TEST] Packaged scanner offline replay"
$previousScanner = $env:NTE_TEST_PACKAGED_SCANNER
Push-Location $projectDir
try {
    $env:NTE_TEST_PACKAGED_SCANNER = Join-Path $packageDir "nte-scan.exe"
    Invoke-Go @("test", "-count=1", "-run", "TestAnalyzeUDPRecoversCompleteAccountData/diagnostic_replay_shares_guided_recovery_and_validation", "./cmd/nte-scan")
}
finally {
    $env:NTE_TEST_PACKAGED_SCANNER = $previousScanner
    Pop-Location
}

Copy-Item -LiteralPath (Join-Path $projectDir "data") -Destination $packageDir -Recurse -Force
New-Item -ItemType Directory -Path (Join-Path $packageDir "assets") -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $projectDir "assets\game_ui") -Destination (Join-Path $packageDir "assets") -Recurse -Force
$demoPath = "internal\testdata\optimizer\native_demo_inventory.json"
$demoDestination = Join-Path $packageDir $demoPath
New-Item -ItemType Directory -Path (Split-Path -Parent $demoDestination) -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $projectDir $demoPath) -Destination $demoDestination -Force
Copy-Item -LiteralPath (Join-Path $nativeDir "navigation-icons\LICENSE") -Destination (Join-Path $packageDir "LICENSE-LUCIDE.txt") -Force
Write-Host "[PACKAGE] $packageDir"
if (!$Local) {
    New-Item -ItemType Directory -Path $ArchiveDirectory -Force | Out-Null
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::CreateFromDirectory($packageDir, $archivePath, [IO.Compression.CompressionLevel]::Optimal, $false)
    $archiveHash = (Get-FileHash -LiteralPath $archivePath -Algorithm SHA256).Hash.ToLowerInvariant()
    [IO.File]::WriteAllText($checksumPath, "$archiveHash  $archiveName`n", [Text.UTF8Encoding]::new($false))
    Write-Host "[ARCHIVE] $archivePath"
    Write-Host "[SHA256] $checksumPath"
    if ($SmokeTest) {
        & (Join-Path $PSScriptRoot "test-release.ps1") -Archive $archivePath -ExecutableName $Name
    }
}

$launchDirectory = $packageDir
$launchExecutable = $executable
if ($DeployDirectory) {
    $launchDirectory = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($DeployDirectory)
    $launchExecutable = Join-Path $launchDirectory "nte-optimizer.exe"
    Close-RunningApp $launchExecutable
    $installedScanner = Join-Path $launchDirectory "nte-scan.exe"
    if (Get-Process -Name "nte-scan" -ErrorAction SilentlyContinue | Where-Object { $_.Path -eq $installedScanner }) {
        throw "Wait for the installed scanner to exit before updating: $installedScanner"
    }

    [IO.Directory]::CreateDirectory($launchDirectory) | Out-Null
    foreach ($entry in @("data", "assets", "internal", "LICENSE-LUCIDE.txt", "nte-scan.exe")) {
        Copy-Item -LiteralPath (Join-Path $packageDir $entry) -Destination $launchDirectory -Recurse -Force
    }
    Copy-Item -LiteralPath $executable -Destination $launchExecutable -Force
    Write-Host "[DEPLOY] $launchDirectory"
}
if ($Launch) {
    Write-Host "[RUN] $launchExecutable"
    Start-Process -FilePath $launchExecutable -WorkingDirectory $launchDirectory
}
