[CmdletBinding()]
param(
    [ValidatePattern('^[a-zA-Z0-9][a-zA-Z0-9._-]*\.exe$')]
    [string]$Name = "nte-optimizer.exe",
    [ValidatePattern('^(dev|v?[0-9]+\.[0-9]+\.[0-9]+(?:-[0-9A-Za-z.-]+)?)$')]
    [string]$Version = "dev",
    [string]$BuildDirectory,
    [string]$DeployDirectory,
    [switch]$Local,
    [switch]$Launch,
    [switch]$SmokeTest,
    [switch]$Quality
)

$ErrorActionPreference = "Stop"
if ($Quality) {
    & (Join-Path $PSScriptRoot "check-quality.ps1")
}

$projectDir = Split-Path -Parent $PSScriptRoot
$nativeDir = Join-Path $projectDir "cmd\nte-optimizer-mygo"
$outputRoot = Join-Path $projectDir "build\nte-optimizer-portable"
$buildDate = [DateTime]::UtcNow.ToString("yyyy-MM-ddTHH:mm:ssZ")
$uniqueName = "{0}-{1}" -f [DateTime]::UtcNow.ToString("yyyyMMdd-HHmmss"), [guid]::NewGuid().ToString("N").Substring(0,8)
if ($Local -and ($BuildDirectory -or $SmokeTest)) {
    throw "Local builds do not create an archive."
}
$localBuild = $Local -or ($Launch -and !$SmokeTest -and !$BuildDirectory)
$artifactDir = if ($localBuild) { Join-Path $outputRoot "current" } else { Join-Path $outputRoot $uniqueName }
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
if ($localBuild) {
    Close-RunningApp $executable
} else {
    $archiveDirectory = if ($BuildDirectory) {
        Join-Path ($ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($BuildDirectory)) "release"
    } else {
        Join-Path $projectDir "build\release"
    }
    $archiveName = "nte-optimizer-windows.zip"
    $archivePath = Join-Path $archiveDirectory $archiveName
    $checksumPath = "$archivePath.sha256"
    foreach ($path in @($archivePath, $checksumPath)) {
        if (Test-Path -LiteralPath $path) {
            throw "An existing NTE Optimizer artifact uses the requested output path: $path"
        }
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

Write-Host "[TEST] Scanner, optimizer and native interface"
Push-Location $projectDir
try {
    $nativeTags = @("-tags", "mygo_nowebview")
    Invoke-Go (@("test") + $nativeTags + @("./..."))
    New-Item -ItemType Directory -Path $packageDir -Force | Out-Null
    Invoke-Go (@("build") + $nativeTags + @("-ldflags", "-w -s -H windowsgui $metadata", "-o", $executable, "./cmd/nte-optimizer-mygo"))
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
    Invoke-Go @("test", "-count=1", "-run", "TestAnalyzeUDPRecoversCompleteAccountData/diagnostic_replay_shares_guided_recovery_and_validation", "./internal/scanner")
}
finally {
    $env:NTE_TEST_PACKAGED_SCANNER = $previousScanner
    Pop-Location
}

Copy-Item -LiteralPath (Join-Path $projectDir "data") -Destination $packageDir -Recurse -Force
$demoPath = "internal\testdata\optimizer\native_demo_inventory.json"
$demoDestination = Join-Path $packageDir $demoPath
New-Item -ItemType Directory -Path (Split-Path -Parent $demoDestination) -Force | Out-Null
Copy-Item -LiteralPath (Join-Path $projectDir $demoPath) -Destination $demoDestination -Force
Copy-Item -LiteralPath (Join-Path $nativeDir "navigation-icons\LICENSE") -Destination (Join-Path $packageDir "LICENSE-LUCIDE.txt") -Force
Write-Host "[PACKAGE] $packageDir"
if (!$localBuild) {
    New-Item -ItemType Directory -Path $archiveDirectory -Force | Out-Null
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
    foreach ($entry in @("data", "internal", "nte-scan.exe")) {
        Copy-Item -LiteralPath (Join-Path $packageDir $entry) -Destination $launchDirectory -Recurse -Force
    }
    Copy-Item -LiteralPath $executable -Destination $launchExecutable -Force
    Write-Host "[DEPLOY] $launchDirectory"
}
if ($Launch) {
    Write-Host "[RUN] $launchExecutable"
    Start-Process -FilePath $launchExecutable -WorkingDirectory $launchDirectory
}
