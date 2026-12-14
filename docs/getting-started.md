# Getting started

This guide covers installation, the first account scan, the main application
areas, updates, and uninstallation.

## Requirements

- Windows 10 or Windows 11;
- Neverness to Everness installed and able to reach its login screen;
- permission to approve one Windows administrator prompt when scanning.

The packaged application does not require Go, Node.js, npm, or WebView2.

## Install

1. Download `nte-optimizer-windows.zip` and its `.sha256` file from the release.
2. Optionally verify the archive from PowerShell:

   ```powershell
   Get-FileHash .\nte-optimizer-windows.zip -Algorithm SHA256
   ```

3. Extract the archive to a writable folder.
4. Start `nte-optimizer.exe`.

The archive contains the desktop application, the scanner helper, and the
static data required by the optimizer. It does not install a Windows service or
add a startup task.

## Reuse an existing account

NTE Optimizer opens the existing account in `%LOCALAPPDATA%\NTE Optimizer` by default,
including the inventory, saved builds, character priority, and strategy settings.
If that directory is absent, the application can reopen an existing `NTE Optimizer MyGo`
trial profile.

To open a separate workspace, pass its root on the command line:

```powershell
.\nte-optimizer.exe -workspace (Join-Path $env:LOCALAPPDATA 'NTE Optimizer Test')
```

## Import an account

1. Start NTE and stop on the login screen.
2. In NTE Optimizer, open **Import**.
3. Use the default 35-second capture window or choose a longer **Maximum
   duration** next to **Start guided scan**. The longest option is 180 seconds.
4. Select **Start guided scan**.
5. Approve the Windows elevation prompt for `nte-scan.exe`.
6. Wait until the scanner console asks you to log in.
7. Log in to NTE and let the account finish loading.
8. The scanner stops, validates the decoded records, closes, and hands the
   result back to the desktop application.

The previous account import remains available if elevation is refused, capture
fails, or validation detects an incomplete result.

![Guided account import and latest import summary](images/guided-import.png)

## Use the application

### Characters

The character list shows the imported roster. Reorder characters to establish
equipment priority: builds and currently equipped pieces belonging to a
higher-priority character are protected from lower-priority searches by
default.

Open a character to inspect imported progression, skills, current equipment,
and the account-specific values decoded at login.

![Imported characters ordered by equipment priority](images/characters-priority.png)

### Builds

Choose a character strategy, desired main stat, and stat goals.
Each goal can define a target, tolerance, importance, strict minimum, or strict
maximum. Modules can be pinned or excluded before starting the search.

The optimizer uses a fast objective-oriented search. It reduces the candidate
space while preserving strong stat, geometry, set, and currently equipped
options, then explores valid placements and ranks the resulting builds.

The results table ranks valid combinations. Open a result for module placement,
set activation, stat provenance, conditional effects, and damage estimates.
Saving a build stores a local plan only; it does not equip anything in NTE.

### Cartridges and Modules

These pages expose the imported inventory with search and filters. They show
stats, level, set, lock state, current owner, and module geometry where
applicable.

![Cartridge inventory with set and stat filters](images/cartridges-inventory.png)

![Module inventory with geometry and stat filters](images/modules-inventory.png)

### Arcs

The Arc list shows imported progression and ownership. Arc statistics and
supported passive effects are included in build projections.

![Imported Arc inventory and current owners](images/arcs-inventory.png)

### Resources

The Resources page shows the supported decoded currencies and materials. The
scanner may not recognize every item record immediately after a game update.

![Decoded account resources with quantities and game icons](images/resources-inventory.png)

### Import

This page starts the guided scanner and summarizes the last successful import.
Direct folder import is intentionally not exposed in the user interface.

## Update

If you are upgrading from v1.5.0, download the new Windows ZIP directly from
the release page. The updater in v1.5.0 looks for the previous archive name.

1. Close NTE Optimizer.
2. Extract the new archive over the previous application folder, or replace the
   old folder with the new one.
3. Start `nte-optimizer.exe`.

Account data and preferences live under `%LOCALAPPDATA%\NTE Optimizer`, outside
the extracted application folder, so replacing the application does not erase
them.

## Uninstall

Delete the extracted application folder. To also remove imported account data,
saved builds, and preferences, delete:

```text
%LOCALAPPDATA%\NTE Optimizer
```

These are separate steps so reinstalling the application can reuse existing
local data.

## Standalone scanner

Developers can run the scanner directly from an administrator PowerShell:

```powershell
go run .\cmd\nte-scan -login-capture -login-seconds 35 -output-dir "$env:LOCALAPPDATA\NTE Optimizer\workspace\scan-output"
```

Use a new or empty output directory, or reuse a previous scanner export.
The scanner refuses to replace a directory that contains unrelated files or
lacks a recognizable scanner manifest.

Normal users should prefer the guided scan in the desktop application.

## Troubleshooting

The Import page shows a live **Scan diagnostic** during a guided scan and keeps
the last attempt visible after it finishes. If a scan fails, copy this diagnostic
into a GitHub issue along with the on-screen error. It records stage names,
timestamps, and aggregate counts only; do not attach ETL/PCAPNG captures or
decoded account exports. The latest diagnostic is also stored locally at
`%LOCALAPPDATA%\NTE Optimizer\scan-diagnostic.jsonl` and is replaced when a new
guided scan starts.

### The administrator prompt was refused

No new import is published. Start the scan again and approve the prompt when
ready.

### The capture is incomplete

If the game reaches the login screen slowly, wait for that screen before
starting the scan. If account loading after login takes longer than the
selected capture window, try 90, 120, or 180 seconds. Wait for the scanner to
indicate it is ready before logging in, and let the account screen finish
loading. Longer windows take more time to capture and process. The last
successful import remains available.

### The scanner helper is missing

Use the complete release archive. `nte-optimizer.exe`, `nte-scan.exe`, and the
`data` directory must remain together.

### Windows blocks the executable

Only use releases obtained from a source you trust and verify the published
checksum. Windows may warn about unsigned community applications. Review the
release source and security model before choosing whether to run it.

### A game update changed imported values

The network format or game catalogs may have changed. Keep the previous export,
report the affected record, and update the generated game data or decoder before
trusting the new value.

### A VPN interferes with the scan

VPN software can interfere with packet capture or hide the game traffic from
the scanner. If a guided scan remains incomplete, temporarily disconnect the
VPN or set up split tunnel and try the scan again.
