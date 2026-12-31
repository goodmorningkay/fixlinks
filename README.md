# FixLinks

FixLinks is a Windows x64 tray app that rewrites Instagram, X/Twitter and TikTok links on your clipboard so Discord can show post previews.

| Action | Link                                                  |
| ------ | ----------------------------------------------------- |
| Copy   | `https://www.instagram.com/reel/ABC123/?igsh=example` |
| Paste  | `https://kkinstagram.com/reel/ABC123/?igsh=example`   |

Download and run [FixLinksSetup.exe](https://github.com/goodmorningkay/fixlinks/releases/latest/download/FixLinksSetup.exe). For a manual update, exit FixLinks first.

## Supported links

Copy one complete HTTPS link to a post. FixLinks changes the hostname and keeps the rest of the URL by default.

| Service   | Direct post paths                                                                                                       | Default embed host |
| --------- | ----------------------------------------------------------------------------------------------------------------------- | ------------------ |
| Instagram | `/p/{code}`, `/reel/{code}`, `/tv/{code}`                                                                               | `kkinstagram.com`  |
| X/Twitter | `/{handle}/status/{id}`, `/i/status/{id}`, `/i/web/status/{id}` with an optional `/photo/{number}` or `/video/{number}` | `fixupx.com`       |
| TikTok    | `/@{account}/video/{id}`, `/@{account}/photo/{id}`                                                                      | `tnktok.com`       |

FixLinks skips profiles, short links, links with credentials or explicit ports, and text with multiple links.

## Clipboard and privacy

FixLinks ignores text already on the clipboard at startup. Each conversion replaces the clipboard contents with a plain text link.

FixLinks does not log, save or send clipboard text. If you open or share a converted link, the embed provider can receive the URL.

## Tray options

Right-click the FixLinks icon in the Windows notification area.

- Clear **Enabled** to pause clipboard monitoring for this session. When you resume, FixLinks checks the current clipboard text.
- Select **Remove metadata** to strip the query (`?...`) and fragment (`#...`) from links.
- Under **Services**, clear any platform you want to skip. All three are on by default.
- The installed app starts when you sign in unless you clear **Run at login**.

### Custom embed providers

Select **Fix services...** and enter a hostname such as `embed.example.com`. Omit the scheme, port and path. The provider must support the original post paths. FixLinks [checks the hostname](internal/links/hostname.go) without contacting the provider.

To reset all three hostnames, select **Restore defaults**, then **Save**.

## Settings and upgrades

FixLinks 2 and 1.4.0 both use `%APPDATA%\FixLinks\config.json`. If a saved hostname is invalid, FixLinks warns you and uses the default.

When you upgrade from the Go beta, FixLinks moves your settings from `config-go.json` to `config.json`. If both files exist, FixLinks uses the newer file. It prefers `config.json` when the timestamps match and keeps a `config-*.bak` backup when the contents differ.

### Updates

The installed app checks for stable [GitHub releases](https://github.com/goodmorningkay/fixlinks/releases) 30 seconds after startup and six hours after each check.

- Clear **Automatic updates** to stop scheduled checks. Downloads in progress continue.
- Select **Check for update** to download an available update, even if automatic updates are off.
- Select **Restart to update** or let FixLinks apply the update the next time it starts.

Versions 1.3.1 and earlier require a manual update. The standalone executable has no update or login controls.

The updater sends the repository name, platform, architecture and app version to `update.electronjs.org`. It downloads packages from GitHub. It never sends clipboard text or provider settings.

## Build and test

Use Windows x64, Go 1.27.x, Node.js 24.x, npm and Git. The installed app needs no separate runtime.

```sh
npm ci
npm run check
npm start
```

A direct `go build` omits the Windows resources.

| Command                              | Result                                                                                             |
| ------------------------------------ | -------------------------------------------------------------------------------------------------- |
| `npm start`                          | Build and start the development app.                                                               |
| `npm run build` or `npm run package` | Build `out/FixLinks-win32-x64/FixLinks.exe`.                                                       |
| `npm run make`                       | Create `FixLinksSetup.exe`, `RELEASES` and the update package in `out/make/squirrel.windows/x64/`. |
| `npm test`                           | Run Go tests and Node.js release checks.                                                           |
| `npm run format`                     | Format source files with gofmt and Prettier.                                                       |
| `npm run lint`                       | Run Biome and Go vet for Windows.                                                                  |
| `npm run check`                      | Check formatting, lint, test and build.                                                            |
| `npm run test:installed`             | Test upgrades from Electron and Go, recovery and uninstall. Fetch the `v1.4.0` tag first.          |

The default tests leave the clipboard unchanged. Run the [Windows desktop test and benchmark](docs/update-testing.md#check-the-windows-desktop) on a disposable desktop because both replace the clipboard contents.

See the [maintenance guide](docs/maintenance.md) for source files and tests by feature.

## Releases

Match the tag to the version in `package.json` and `package-lock.json`. Prefix the version with `v`. A suffix such as `-beta.1` marks a prerelease.

Use an annotated tag to supply release notes. For a lightweight tag, GitHub generates the notes.

The release workflow tests upgrades from Electron and Go and verifies the installer and update files before publication. A retry can replace a draft release. Published releases stay unchanged.

## License

[BSD Zero Clause License (0BSD)](LICENSE). The packaged license file includes dependency notices.
