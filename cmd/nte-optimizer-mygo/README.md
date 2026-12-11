# Windows desktop application

From the repository root in PowerShell, build and test the portable package:

```powershell
.\scripts\build-app.ps1
```

For repeated local builds, run `.\scripts\build-app.ps1 -Local`. It refreshes
`build/nte-optimizer-portable/current/portable/nte-optimizer.exe` without creating
an archive. Close the local test application before rebuilding it.

Open `nte-optimizer.exe` in the printed package directory or extract
`nte-optimizer-windows.zip` and open it from there. The package
contains the scanner helper, game data, localizations and images. It does not
require Node.js or WebView2 at runtime. By default, the application stores account data and
preferences in the existing `%LOCALAPPDATA%\NTE Optimizer` profile.
If that directory is absent, the application can reopen an existing trial profile under
`%LOCALAPPDATA%\NTE Optimizer MyGo`. To select an isolated account, pass the parent of
its `workspace` directory as `-workspace`. Imports, priority changes, strategy
settings, and saved builds are written to the selected workspace.

To test the optimizer with the synthetic inventory, run the executable from its
portable directory:

```powershell
.\nte-optimizer.exe -demo
```

From a source checkout, use:

```powershell
Push-Location cmd/nte-optimizer-mygo
go run -tags mygo_nowebview . -demo
Pop-Location
```

Open Builds, choose a profile, optimize and select an alternative. The
Equipment tab shows console placements and module controls. Use the
`-inventory` flag in place of `-demo` to test an inventory JSON in a temporary
workspace. Both modes clean their temporary workspace on normal exit.

To validate an actual capture, start the portable build and use Import. The
automated MyGo tests exercise the import controls and diagnostics using simulated
results. A live scan requires the scanner helper and the usual Windows elevation
and game login.

The native interaction suite runs in the separate Go module:

```powershell
go test -tags mygo_nowebview -v ./...
```

Run that command from `cmd/nte-optimizer-mygo`.
