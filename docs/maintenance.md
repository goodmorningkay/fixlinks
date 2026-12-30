# Maintain FixLinks

Use [the build instructions](../README.md#build-and-test) to set up a checkout. For a normal change, start with the row for the behavior you want to change.

| Change                            | Start here                                                                                                                                                | Check                                                                    |
| --------------------------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------------------------------------------------------------------ |
| Accept a post path or source host | [Service rules](../internal/links/services.go)                                                                                                            | [Link cases](../test/fixtures/links.json) and `go test ./internal/links` |
| Change URL handling               | [Rewrite](../internal/links/links.go) and [the Windows prefix check](../internal/links/prefix.go)                                                         | `go test ./internal/links`                                               |
| Change the destination rules      | [Host validation](../internal/links/hostname.go)                                                                                                          | `go test ./internal/links ./internal/settings`                           |
| Change clipboard behavior         | [Monitor](../internal/clipboard/monitor.go) and [Windows clipboard](../internal/win32/clipboard_windows.go)                                               | `go test ./internal/clipboard` and the desktop test                      |
| Add a saved preference            | [Settings](../internal/settings/settings.go) and [tray commands](../cmd/fixlinks/menu_windows.go)                                                         | `go test ./internal/settings` and the Windows app tests                  |
| Change a dialog                   | [Dialog templates](../scripts/resources/dialogs.go), [control IDs](../internal/resource/ids.go) and [event handlers](../internal/win32/dialog_windows.go) | `npm start` on Windows                                                   |
| Change login or installation      | [Installation paths](../cmd/fixlinks/installation_windows.go) and [login entry](../internal/win32/login_windows.go)                                       | [Installed update test](update-testing.md)                               |
| Change update behavior            | [Update manager](../internal/updates/manager.go) and [Squirrel commands](../internal/updates/squirrel_windows.go)                                         | `go test ./internal/updates` and the installed update test               |

## Follow one clipboard change

1. [Startup](../cmd/fixlinks/production_windows.go) records the current sequence number and registers the clipboard listener. A final check covers a copy during registration.
2. The [window thread](../internal/win32/window_windows.go) receives `WM_CLIPBOARDUPDATE`. It signals the worker. Multiple signals can share one pending check because the worker reads the latest value.
3. The worker compares the clipboard sequence and the settings revision. A new copy changes the sequence. A rule change or resume changes the revision. A notification from our own write has neither change.
4. The worker opens the clipboard, reads text and records the sequence again. A delayed read can change that number. The worker closes the clipboard before converting the link.
5. The worker opens the clipboard again. It checks the sequence, text and preferences before replacing the content. Windows owns a text buffer only after a successful write. The app keeps a backup until that point.
6. If the clipboard is busy, the worker schedules a limited number of retries. A new copy takes priority. At idle there is no clipboard timer.

Keep clipboard text in the current operation. Use synthetic values in tests and error reports.

## Change a link rule

Keep the service decision in one place. Both direct substitution and the full URL parser call `Options.destination`. The prefix check may admit an unrelated string. It must let every supported link reach `Rewrite`.

Use a representative example for each distinct rule. Add a test when a change introduces a new behavior or fixes a bug. Avoid repeating a case for every equivalent hostname. The installed test also runs the shared JSON cases against the archived Electron release. Keep intentional changes to the old behavior in separate Go tests. To check for unexpected inputs and allocation changes, run the following commands.

```sh
go test -fuzz=FuzzRewrite -fuzztime=30s ./internal/links
go test -run='^$' -bench=BenchmarkRewrite -benchmem ./internal/links
```

## Change a setting

The window thread owns the settings store, tray and update manager. Send background results to that thread with `Window.Post`. The clipboard worker receives a copy of the active options. It must not read the store directly.

Set the default for a missing preference and test import from an old profile. Use `SaveSwitches` for the tray options. Only `SaveHosts` replaces the destination map. This separation preserves an invalid saved host until the user can correct it. Pause lasts for one session.

## Change Windows code

Keep Windows calls under [internal/win32](../internal/win32). Use names from the Windows headers for flags and messages. The field order of native structures matters. The [layout tests](../internal/win32/window_windows_amd64_test.go) check sizes and offsets for x64. Keep each clipboard open and close on the same thread.

Run `go test ./cmd/fixlinks ./internal/win32` on Windows for the launch and menu tests. For clipboard writes, use the [disposable desktop procedure](update-testing.md#check-the-windows-desktop). The benchmark also replaces clipboard contents.

## Change updates

[State.Menu](../internal/updates/state.go) maps the update state to the tray action. A timer or a completed command posts its result to the window thread. A stopped manager ignores late results. A failed restart returns to the ready state so the user can try again.

The production build uses the stable feed. The `installedtest` build uses a [test driver](../cmd/fixlinks/installedtest_windows.go) and a [local feed](../test/fixtures/update-feed.mjs). The [installed test](../scripts/test-installed-updates.mjs) runs each scenario in order. The next scenario uses the installed state from the previous one. See [the update test instructions](update-testing.md) for the expected results.

Run `npm run check` before submission. For installer and update changes, also run the installed test and inspect its report.
