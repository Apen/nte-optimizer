# Development

## Prerequisites

- Windows 10/11
- Go (see the minimum version in the root `go.mod`) and Git

## Build and launch NTE Optimizer

From the repository root:

```powershell
.\scripts\build-app.ps1 -Launch
```

The local build refreshes the executable and data in
`build/nte-optimizer-portable/current/portable`.

To refresh an existing installation, pass its absolute path for one build:

```powershell
.\scripts\build-app.ps1 -Launch -DeployDirectory 'C:\Apps\NTE Optimizer'
```

The deployment copies the application as `nte-optimizer.exe`, the scanner, and
bundled files. Account data stays in LocalAppData.

Run the following to build and smoke-test the Windows release archive:

```powershell
.\scripts\build-app.ps1 -Quality -SmokeTest
```

The repository root `go.mod` provides the minimum Go version for every
command. CI and releases read that file when selecting the Go toolchain.

The build runs the scanner, optimizer, and native UI tests in the same module.
To run them from the repository root, use `go test -tags mygo_nowebview ./...`.

## Coverage

Generate a coverage profile in PowerShell with quoted Go flags:

```powershell
go test ./... '-coverprofile=coverage.out'
go tool cover '-func=coverage.out'
```

Race detection requires CGO and a supported C compiler on Windows. The current
local environment does not provide that toolchain, so `go test -race ./...` is
not part of the local gate.

## Code organization rules

- keep privileged capture separate from the non-elevated desktop application;
- keep scanner protocol parsing, domain decoding, and export publication
  separate;
- keep game facts, optimizer rules, recommendations, and presentation text in
  their dedicated data areas;
- do not hardcode translated game names in Go;
- avoid interfaces for single implementations without a real substitution or
  testing need;
- preserve transactional account import and cancellation behavior;
- add focused tests for behavior changes instead of targeting arbitrary 100%
  coverage.

All documentation and source-code comments must be written in English. Runtime
translations belong in the locale files and may use their target language.

See [scan diagnostics](scan-diagnostics.md) for decoding/import stages,
privacy guarantees, counter interpretation and synthetic reproduction tests.

## CI

Windows CI and the release workflow both run `build-app.ps1 -Quality -SmokeTest`
on the checked-out revision. The quality gate checks formatting, vet, module
tidiness, Staticcheck, and govulncheck before the build and smoke test.
CI also verifies the portable archive and checksum.
