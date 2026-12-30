//go:build !installedtest

package main

import (
	"os"
	"path/filepath"

	"github.com/goodmorningkay/fixlinks/internal/clipboard"
	"github.com/goodmorningkay/fixlinks/internal/updates"
	"github.com/goodmorningkay/fixlinks/internal/win32"
)

func configuration(_ string) (environment, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return environment{}, err
	}
	return environment{
		id:      "fixlinks",
		profile: filepath.Join(dir, "FixLinks"),
		feed:    updates.Feed(version),
		connect: connectClipboard,
	}, nil
}

func connectClipboard(a *application) error {
	port := win32.Clipboard{Window: a.window.Handle}
	a.monitor = clipboard.Start(port, a.store.Current().Options)
	a.window.OnClipboard = a.monitor.Changed
	if err := a.window.Listen(); err != nil {
		a.monitor.Stop()
		return err
	}
	// Cover a copy between the initial sequence read and registration.
	a.monitor.Changed()
	return nil
}
