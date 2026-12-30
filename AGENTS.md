# Repository Guidelines

FixLinks is a Windows x64 tray app for clipboard links. Use Go 1.27.x, Node.js 24.x and npm. The app runs in a single native process.

## Project structure

See [the maintenance guide](docs/maintenance.md) for the code path and tests for each feature.

- `cmd/fixlinks` contains the lifecycle, tray commands and Windows integration.
- `internal/links`, `internal/clipboard`, `internal/settings` and `internal/updates` contain the rules and state. Keep platform-independent code testable on other systems.
- `internal/win32` contains the Windows API calls. Keep the message loop and all UI actions on the locked window thread. Use the clipboard worker for reads and writes.
- `internal/resource` and `scripts/resources` define the Windows resources. `assets` contains the icon.
- `cmd/measure` contains the Windows performance test. `test/fixtures` contains the shared link cases and the Electron migration driver.
- `scripts` contains the build, installer, release and update checks. `.github/workflows` contains the CI and release workflows.

Treat `dist/`, `dist-test/` and `out/` as generated output. Do not edit or commit these folders.

## Build and test

- Use `npm ci` to install locked build dependencies.
- Use `npm start` to build and start the development app on Windows.
- Use `npm run build` to compile the Windows app and add the native resources.
- Use `npm test` to run Go and Node.js tests.
- Use `npm run check` to check formatting, lint, test and build before submission.
- Use `npm run make` to create the Windows installer under `out/make/squirrel.windows/x64/`.
- For updater or packaging changes, run `npm run test:installed` on Windows. Fetch the `v1.4.0` tag first. Follow [the test instructions](docs/update-testing.md) and inspect the saved report and events.
- Use a disposable desktop for `go test -count=1 -tags=desktoptest ./internal/win32` and `npm run benchmark`. These commands replace clipboard contents.

## Coding style and tests

Use UTF-8 and LF. Use `npm run format` for gofmt and Prettier. Use `npm run lint` for Go vet and Biome. Use the standard Go naming conventions and `_windows.go` suffixes for Windows code. In JavaScript, use two spaces, single quotes, no trailing commas and braces for control statements. Use lowercase file names with hyphens for scripts.

Put Go tests next to the code in `*_test.go`. Use `node:test` and `node:assert/strict` for `test/*.test.mjs`. Use descriptive behaviour names. Test changed link rules, clipboard races and update states. Keep the shared Electron cases in `test/fixtures/links.json`. There is no numeric coverage target.

## Commits and pull requests

Prefer the existing `feat:`, `fix:` and `docs:` prefixes followed by a short action, such as `fix: prevent duplicate update checks`.

Describe the problem, resulting behaviour and validation in each pull request. Link related issues. Include screenshots for visible UI changes.

## Security, releases and agent instructions

Keep clipboard text local. Do not log, store or transmit it. Keep the test driver and local feed out of production builds. Preserve the IPC sender checks, renderer isolation and sandbox of the archived Electron app during migration tests. Keep the release tag equal to `v` followed by the version in `package.json` and `package-lock.json`.

Use ASD-STE100 Simplified Technical English in agent replies and contributor documentation.
