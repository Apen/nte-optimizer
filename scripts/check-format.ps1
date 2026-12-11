[CmdletBinding()]
param()

$ErrorActionPreference = "Stop"
$projectDir = Split-Path -Parent $PSScriptRoot
Push-Location $projectDir
try {
    $listedFiles = @(& git ls-files --cached --others --exclude-standard -- "*.go")
    if ($LASTEXITCODE -ne 0) { throw "Unable to enumerate Go source files." }
    $goFiles = @($listedFiles | Sort-Object -Unique | Where-Object { Test-Path -LiteralPath $_ -PathType Leaf })
    if ($goFiles.Count -eq 0) { throw "No Go source files were found." }
    $unformatted = @(& gofmt -l $goFiles)
    if ($LASTEXITCODE -ne 0) { throw "Go formatting check failed." }
    if ($unformatted.Count -gt 0) {
        throw "Run gofmt on these files: $($unformatted -join ', ')"
    }
}
finally {
    Pop-Location
}
