# Release process

Optimizer releases use the version of NTE supported by the bundled game
catalogs. For example, NTE 1.5 is published as `v1.5.0`.

## Publish from a Git tag

Push a semantic version tag to create a GitHub Release automatically:

```powershell
git tag -a v1.5.0 -m "Release v1.5.0"
git push origin v1.5.0
```

Tags must use `vMAJOR.MINOR.PATCH`, with an optional suffix such as
`v1.0.0-preview.1`. A suffix automatically marks the GitHub Release as a
prerelease.

The **Release** workflow validates the version and runs the same quality
checks and Windows build as CI on the release revision. It smoke-tests the
portable archive before creating the GitHub Release and attaching both files:

```text
nte-optimizer-windows.zip
nte-optimizer-windows.zip.sha256
```

## Publish manually

The same workflow can be started without creating the tag locally:

1. open **Actions**;
2. select **Release**;
3. choose **Run workflow**;
4. enter a version such as `v1.5.0` or `v1.5.0-preview.1`;
5. select whether the version is a prerelease;
6. run the workflow.

Both triggers also keep the package as a temporary GitHub Actions artifact. A
version tag must be unique: use a new version when publishing another test or
release.

## Build a local release

From a clean repository root:

```powershell
.\scripts\build-app.ps1 -Quality -SmokeTest
```

The script injects the requested version (or dev), Git commit, and UTC build date, then
produces:

```text
build/nte-optimizer-portable/<build-id>/portable/nte-optimizer.exe
build/nte-optimizer-portable/<build-id>/portable/nte-scan.exe
build/release/nte-optimizer-windows.zip
build/release/nte-optimizer-windows.zip.sha256
```

The portable directory and ZIP include both executables and the complete static
`data` directory.

## Build options

Use an explicit release version:

```powershell
.\scripts\build-app.ps1 -Version v1.5.1
```

Build to another executable name:

```powershell
.\scripts\build-app.ps1 -Name nte-optimizer-dev.exe
```

Build and launch NTE Optimizer from the stable local directory:

```powershell
.\scripts\build-app.ps1 -Launch
```

With -Launch alone, the script refreshes build/nte-optimizer-portable/current/portable without creating an archive. Use -SmokeTest to also build and verify a release archive.

### Test the update notification

Use `-Version` to simulate an installed version older than the latest GitHub
Release, and combine it with `-Launch` to start that build immediately. For
example, from this checkout when `v1.5.1` or later is available:

```powershell
.\scripts\build-app.ps1 -Version v1.5.0 -Launch
```

At startup, the application should display the localized update dialog and its
download button should open the Windows archive attached to `v0.1.3`. This test
requires Internet access and a public GitHub Release newer than the value given
to `-Version`.

Close any running copy of NTE Optimizer before executing the command because
Windows may otherwise lock the executable in the portable folder. The
simulated version changes build metadata only; persistent data under
`%LOCALAPPDATA%\NTE Optimizer` is not reset or removed.

## Smoke test

`-SmokeTest` extracts the generated ZIP into a temporary directory, validates
its files, runs the packaged scanner with `-version`, and starts the packaged
desktop application with an isolated `LOCALAPPDATA`. It does not read or modify
the developer's current imported account.

## Release checklist

1. confirm `git status` is clean;
2. run `build-app.ps1 -Quality -SmokeTest`;
3. confirm the embedded version does not contain `dirty`;
4. verify the ZIP contains both executables and `data`;
5. verify the `.sha256` value against the archive;
6. test installation and guided import on a clean Windows user profile;
7. review game-data and asset redistribution rights;
8. publish release notes describing game-data compatibility and known decoder
   limitations;
9. attach the ZIP and checksum together.

## Update and compatibility

Users update by replacing the extracted application folder. Persistent account
data lives under `%LOCALAPPDATA%\NTE Optimizer`, so it survives updates.

The application copies an older portable `workspace` to the user-data location
on first launch when no destination workspace exists. The original portable
workspace is not deleted automatically.

Scanner export schemas and generated game-data schemas must be reviewed when a
game update changes network records. Never publish a decoder change and a large
protocol refactor in the same release without capture-based validation.

## Signing and reputation

The current build process does not sign Windows executables. Before broad public
distribution, consider code signing and publishing reproducible release
metadata. Until then, Windows reputation warnings may appear even for an
unchanged release; users should verify the checksum and source provenance.
