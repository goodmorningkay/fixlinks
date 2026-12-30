# Test Windows updates

Use a disposable Windows x64 account. Install Go 1.27.x, Node.js 24.x with npm, Git and tar. Use a checkout with the `v1.4.0` tag. The full test builds that version from this repository and uses its locked dependencies. It needs network access to install dependencies and check the public feed.

## Check the release files

Run these commands in PowerShell from the repository root.

```powershell
npm ci
npm run check
npm run make
$env:GITHUB_REF_NAME = 'v' + (node -p "require('./package.json').version")
npm run verify:release
```

The version must match both npm files. The release directory must contain only `FixLinksSetup.exe`, `RELEASES` and the matching full package. The check compares the manifest name, size and SHA-1 value with the package. It also checks the x64 GUI executable, the Go entry point, version fields, Squirrel support, dialog resources and allowed files. A build with the installed test driver must fail verification.

## Test installation and recovery

```powershell
git rev-parse --verify "v1.4.0^{commit}"
npm run test:installed
```

If the tag is missing, use `git fetch origin tag v1.4.0`. Use `npm run test:installed -- --go-only` for a shorter Go test during development. Run the full test before release.

The full test builds Electron 1.4.0 and two Go test versions, 2.0.0 and 2.0.1. Each run has a separate package ID, executable, installation, settings directory and startup entry. The test compares Electron with [the shared link and hostname cases](../test/fixtures/links.json). The Go tests use the same cases.

The test checks the public manifest, then uses a local feed for all test updates. The real Squirrel updater installs, downloads, restarts and removes the app. A test driver supplies synthetic clipboard text and restart answers. The test calls the tray handlers and the native settings dialog. It never uses the system clipboard. Only test binaries have a control server. It listens on the loopback address and requires a test token.

Check the following results in `out/fixlinks-update-test-{run}/report.json` and `events.jsonl`. The command prints the full report path. Expect `result` to be `passed` and `cleanup` to be `uninstalled`. The test removes its temporary builds and keeps the reports and test profiles.

1. A new installation creates `config.json`. A restart with only the beta file moves the saved settings to `config.json`.
2. Electron starts, downloads the first Go package and restarts into Go. Go uses the same settings file. The startup entry uses the stable launcher.
3. A manual check works when automatic updates are off. A failed check permits clipboard conversion. A partial download permits another attempt. Multiple clicks start only one download.
4. With the settings dialog open, the user can return to save or discard changes and restart. The next Go version starts and keeps settings. A second instance exits.
5. An automatic check runs after 30 seconds. A current version stays quiet. A background download takes effect after a normal exit and launch. The disabled startup option stays off.
6. The test reinstalls Electron. It reads the preferences saved in Go. The test removes the isolated app and startup entry.

The unit tests also cover the first-run delay, the six-hour interval, late results after a stop and a failed restart. The installed test does not publish releases.

## Check the Windows desktop

Run these tests separately. The desktop test replaces the system clipboard with synthetic data. Close FixLinks and other clipboard tools first.

```powershell
go test -count=1 -tags=desktoptest ./internal/win32
go test -race ./internal/...
```

The race detector needs a supported C compiler. CI combines the tests with `go test -race -count=1 -tags=desktoptest ./internal/...` on Windows. CI also starts the production executable on the disposable desktop. It checks for one app process and five correct conversions. The release workflow runs the full installation and migration test.

1. Run the production installer on a clean test account. Check the tray icon, version, tooltip, Start menu and desktop shortcuts. Start the app twice. Confirm that there is one icon and one listener.
2. Copy one link for each service. Check pause, resume, metadata removal, service switches, rapid copies, non-text data and a busy clipboard. Check that the most recent copy wins.
3. Open **Fix services...**. Test Tab, Enter, Esc, Save, Cancel, invalid hosts and Restore defaults. Check scaling on two displays. Restart Explorer and check that the tray icon returns.
4. Check **Run at login** with sign-out and sign-in for each switch position. Check that there is only one entry and that it starts the stable launcher. Uninstall and check shortcut and startup entry removal.
5. Start the standalone executable. Confirm that login and update controls are disabled. The standalone app must make no update requests.

To measure startup, idle use and 500 clipboard conversions, exit FixLinks and run the following command on the disposable desktop. It starts the installed app and replaces the clipboard contents.

```powershell
npm run --silent benchmark -- -replace-clipboard -launch "$env:LOCALAPPDATA\fixlinks\FixLinks.exe"
```

## Check publication

Use two approved stable releases to check the public path. Install the older release. After the newer release is published, check `https://update.electronjs.org/goodmorningkay/fixlinks/win32-x64/{older-version}/RELEASES`. Allow time for the service cache to change. Check that the manifest points to the newer package. Drafts and prereleases must stay off the stable feed.

Check the download, tray notification, restart and version. Check offline conversion, retry and saved preferences. Keep the previous installer available. To return to Electron, exit FixLinks, uninstall the Go version and reinstall 1.4.0. Both versions use `%APPDATA%\FixLinks\config.json`. Confirm that the last preferences you saved in Go are still in effect.
