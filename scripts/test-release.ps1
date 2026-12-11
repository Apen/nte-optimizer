[CmdletBinding()]
param(
    [string]$Archive = "",

    [string]$ExecutableName = "nte-optimizer-mygo.exe"
)

$ErrorActionPreference = "Stop"
$projectDir = Split-Path -Parent $PSScriptRoot
if ([string]::IsNullOrWhiteSpace($Archive)) {
    $Archive = Join-Path $projectDir "build/release/nte-optimizer-mygo-windows.zip"
}
$Archive = [System.IO.Path]::GetFullPath($Archive)
if (-not (Test-Path -LiteralPath $Archive -PathType Leaf)) {
    throw "Release archive not found: $Archive"
}

$smokeRoot = Join-Path ([System.IO.Path]::GetTempPath()) ("nte-optimizer-release-smoke-" + [guid]::NewGuid().ToString("N"))
$oldLocalAppData = $env:LOCALAPPDATA
$desktopProcess = $null
try {
    New-Item -ItemType Directory -Path $smokeRoot | Out-Null
    Expand-Archive -LiteralPath $Archive -DestinationPath $smokeRoot

    $desktopPath = Join-Path $smokeRoot $ExecutableName
    $scannerPath = Join-Path $smokeRoot "nte-scan.exe"
    $required = @(
        $desktopPath,
        $scannerPath,
        (Join-Path $smokeRoot "data\game\images\characters"),
        (Join-Path $smokeRoot "data\game\images\equipment\core"),
        (Join-Path $smokeRoot "data\game\images\equipment\module"),
        (Join-Path $smokeRoot "data\game\images\forks"),
        (Join-Path $smokeRoot "data\game\images\resources"),
        (Join-Path $smokeRoot "data\game\account\puka_training.json"),
        (Join-Path $smokeRoot "data\presentation\fr.json"),
        (Join-Path $smokeRoot "data\optimizer\config.json"),
        (Join-Path $smokeRoot "data\recommendations\targets")
    )
    foreach ($path in $required) {
        if (-not (Test-Path -LiteralPath $path)) {
            throw "Release is missing required path: $path"
        }
    }

    $scannerVersion = & $scannerPath -version
    if ($LASTEXITCODE -ne 0 -or [string]::IsNullOrWhiteSpace(($scannerVersion | Out-String))) {
        throw "Packaged scanner did not start correctly."
    }

    $env:LOCALAPPDATA = Join-Path $smokeRoot "UserData"
    $desktopProcess = Start-Process -FilePath $desktopPath -WorkingDirectory $smokeRoot -WindowStyle Hidden -PassThru
    Start-Sleep -Seconds 3
    if ($desktopProcess.HasExited) {
        throw "Packaged desktop application exited during startup with code $($desktopProcess.ExitCode)."
    }
    if (!(Test-Path -LiteralPath (Join-Path $env:LOCALAPPDATA "NTE Optimizer") -PathType Container)) {
        throw "Packaged MyGo did not initialize its isolated account workspace."
    }
    Write-Host "[SMOKE] Packaged scanner and MyGo desktop started successfully." -ForegroundColor Green
}
finally {
    if ($null -ne $desktopProcess -and -not $desktopProcess.HasExited) {
        Stop-Process -Id $desktopProcess.Id -Force
        $desktopProcess.WaitForExit()
    }
    $env:LOCALAPPDATA = $oldLocalAppData
    $expectedPrefix = [System.IO.Path]::GetFullPath([System.IO.Path]::GetTempPath())
    $resolvedSmokeRoot = [System.IO.Path]::GetFullPath($smokeRoot)
    if ($resolvedSmokeRoot.StartsWith($expectedPrefix, [System.StringComparison]::OrdinalIgnoreCase) -and
        [System.IO.Path]::GetFileName($resolvedSmokeRoot).StartsWith("nte-optimizer-release-smoke-")) {
        Remove-Item -LiteralPath $resolvedSmokeRoot -Recurse -Force -ErrorAction SilentlyContinue
    }
}
