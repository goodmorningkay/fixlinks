package main

import (
	"os"
	"path/filepath"
	"strings"

	"github.com/goodmorningkay/fixlinks/internal/updates"
	"github.com/goodmorningkay/fixlinks/internal/win32"
)

type installation struct {
	login   win32.Login
	updater *updates.Squirrel // nil outside the Squirrel installation tree
}

// The installed app runs from <id>/app-<version>/FixLinks.exe. Updates can
// replace that directory. The login entry must use the launcher in <id>.
func locateInstallation(exe string, env environment) installation {
	dir := filepath.Dir(exe)
	root := filepath.Dir(dir)
	name := filepath.Base(exe)
	install := installation{login: win32.Login{
		ID:       "com.squirrel." + env.id + "." + strings.TrimSuffix(name, ".exe"),
		Launcher: filepath.Join(root, name),
	}}

	if !strings.HasPrefix(filepath.Base(dir), "app-") || !strings.EqualFold(filepath.Base(root), env.id) {
		return install
	}
	path := filepath.Join(root, "Update.exe")
	if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
		install.updater = &updates.Squirrel{Path: path, Executable: name, URL: env.feed}
	}
	return install
}

// Squirrel starts short-lived processes while the old app may still hold
// the mutex. Handle those events before starting a tray or clipboard worker.
func (i installation) handleEvent(arg string) (handled bool, err error) {
	switch arg {
	case "--squirrel-install", "--squirrel-updated", "--squirrel-uninstall":
		if i.updater == nil {
			return true, nil
		}
		uninstall := arg == "--squirrel-uninstall"
		if uninstall {
			// A registry failure must not prevent shortcut removal.
			i.login.Set(false)
		}
		return true, i.updater.Shortcuts(!uninstall)
	case "--squirrel-obsolete":
		return true, nil
	default:
		return false, nil
	}
}
