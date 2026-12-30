# FixLinks

FixLinks is a Windows x64 tray app. Copy a direct Instagram, X/Twitter or TikTok post link, then paste it into Discord. FixLinks changes the hostname so that Discord can show an embed.

FixLinks 2 uses Go and native Windows controls. It runs in one process. Windows tells FixLinks when the clipboard changes. The app does no periodic clipboard reads. It only creates the settings window when you need it.

## Use FixLinks

1. Download and run [FixLinksSetup.exe](https://github.com/goodmorningkay/fixlinks/releases/latest/download/FixLinksSetup.exe). If you install an update manually, exit the previous version first.
2. Find the FixLinks icon in the notification area. The tooltip shows whether conversion is active or paused.
3. Copy a supported link and paste it. Right-click the icon to change options or select **Exit**.

For example, FixLinks changes the first link to the second link.

```text
https://www.instagram.com/reel/ABC123/?igsh=example
https://kkinstagram.com/reel/ABC123/?igsh=example
```

| Service   | Direct post paths                                                                                                       | Default embed host |
| --------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------ |
| Instagram | `/p/{code}`, `/reel/{code}`, `/tv/{code}`                                                                               | `kkinstagram.com`  |
| X/Twitter | `/{handle}/status/{id}`, `/i/status/{id}`, `/i/web/status/{id}` with an optional `/photo/{number}` or `/video/{number}` | `fixupx.com`       |
| TikTok    | `/@{account}/video/{id}`, `/@{account}/photo/{id}`                                                                      | `tnktok.com`       |

Copy one complete HTTPS URL. FixLinks leaves profiles, short links, unsupported paths, multiple links, credentials, explicit ports and malformed input alone. It preserves outer whitespace. It keeps the post path and, by default, the query and fragment. It skips links that it has already changed.

Clipboard text stays on your computer. FixLinks does not log it, save it to disk or send it to a provider. The app ignores existing clipboard data at startup and checks for a newer copy before it writes. Conversion replaces the clipboard contents with plain Unicode text. Opening or sharing a changed link can send it to the provider that you selected.

## Tray options

- Clear **Enabled** to pause for this session. FixLinks stops reading the clipboard. Select it again to check the current text and resume.
- Select **Remove metadata** to remove the query and fragment during conversion. This option is off by default.
- Use **Services** to enable or disable each service. All three are on by default.
- Use **Fix services...** to change the destination hostnames. **Save** checks and applies all three. **Restore defaults** only changes the fields. Select **Save** to keep those changes. **Cancel**, Esc and the close button discard edits.
- The installed app starts at login by default. Clear **Run at login** to disable this option. Only one instance can run in a Windows session.

Use the full hostname from the provider, such as `embed.example.com`. It must have at least two labels. Each label must have 1 to 63 ASCII letters, digits or internal hyphens. Valid ASCII punycode is permitted. The maximum length is 253 characters. FixLinks trims outer whitespace and changes letters to lowercase. It rejects source platform hosts, IP addresses, schemes, credentials, ports, paths, query strings, fragments, internal spaces, backslashes and a final dot.

FixLinks does not contact the provider to check the hostname. Choose a provider that accepts the original post paths. Changing the host keeps the service switch as it was. It does not change links that were already converted.

## Settings and upgrades

FixLinks saves preferences in `%APPDATA%\FixLinks\config.json`. Version 2 uses the same file as version 1.4.0. Missing hosts use their defaults. For an invalid host, FixLinks shows a warning and uses the default until you save the settings. Other preferences stay in effect.

If you used the Go beta, FixLinks moves your settings from `config-go.json` to `config.json`. If both files exist, FixLinks uses the newer file. It uses `config.json` if the timestamps match. If the contents differ, it keeps the other file as a `config-*.bak` backup in the same folder.

The installed app uses Squirrel.Windows and the stable [GitHub Releases](https://github.com/goodmorningkay/fixlinks/releases) feed. The standalone executable can convert links and save settings. It has no login or update controls enabled.

- **Automatic updates** is on by default. FixLinks checks 30 seconds after startup and six hours after each completed check. If you disable this option, a download in progress continues.
- **Check for update** works when automatic updates are off. It downloads an available update. It shows a message if the version is current or the check fails. Background checks only notify you when an update is ready. Clipboard conversion continues during a check and after a failure.
- Select **Restart to update** when the download is complete, or exit and start FixLinks later. If settings are open, you can return to save your edits or discard them and restart.

The updater sends the repository name, platform, architecture, version and normal connection information to `update.electronjs.org`. It downloads packages from GitHub. It does not send clipboard text or provider settings. Users of 1.3.1 or earlier must install a newer version manually. The stable feed excludes prereleases.

## Build and test

Use Windows x64, Go 1.27.x, Node.js 24.x, npm and Git. The build uses npm for tooling and installer creation. The installed app needs no Go, Node.js or Electron installation.

```sh
npm ci
npm run check
npm start
```

| Command                              | Result                                                                                               |
| ------------------------------------ | ---------------------------------------------------------------------------------------------------- |
| `npm run build` or `npm run package` | Build `out/FixLinks-win32-x64/FixLinks.exe` with its icon, dialogs, manifest and version.            |
| `npm run make`                       | Build `out/make/squirrel.windows/x64/FixLinksSetup.exe`, `RELEASES` and the full update package.     |
| `npm test`                           | Run Go tests and Node.js release checks.                                                             |
| `npm run format`                     | Format Go with gofmt and other source files with Prettier.                                           |
| `npm run lint`                       | Run Biome and Go vet for Windows.                                                                    |
| `npm run check`                      | Check formatting, lint, test and build.                                                              |
| `npm run test:installed`             | Test an isolated Electron upgrade, Go updates, recovery and uninstall. Fetch the `v1.4.0` tag first. |

The default tests use synthetic data and leave the clipboard alone. The Windows desktop check and performance benchmark are separate.

Use the npm build command for the app. A direct `go build` omits the Windows resources. See [the Windows update and desktop tests](docs/update-testing.md).

## Project layout

Use the [maintenance guide](docs/maintenance.md) to trace a clipboard change and find the tests for each feature.

- [cmd/fixlinks](cmd/fixlinks) controls the app, menu and update actions.
- [internal/links](internal/links), [internal/clipboard](internal/clipboard), [internal/settings](internal/settings) and [internal/updates](internal/updates) contain the rules and state.
- [internal/win32](internal/win32) controls the Windows clipboard, tray, dialogs and startup entry.
- [scripts](scripts) builds and verifies the Windows files. [cmd/measure](cmd/measure) measures startup, idle use and conversion time.

## Releases

CI builds and verifies the Windows installer and checks the app with five clipboard conversions. The release workflow also tests installed upgrades from Electron and Go. It checks that the `v*` tag matches both npm version files. It checks the package contents, manifest name, size and SHA-1 value. It uploads the three files to a draft, downloads them and verifies them again before publication. A retry can replace a draft. The workflow leaves published versions alone.

Tags with a suffix such as `v1.5.0-beta.1` create prereleases. Use an annotated tag to supply release notes. For a lightweight tag, GitHub generates the notes.

## License

FixLinks uses the BSD Zero Clause License (0BSD). See [LICENSE](LICENSE). The build adds dependency notices to the packaged license file.
