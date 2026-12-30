// FixLinks is a single-process notification area app for Windows x64.
package main

import (
	"errors"
	"fmt"
	"os"
	"runtime"

	"github.com/goodmorningkay/fixlinks/internal/clipboard"
	"github.com/goodmorningkay/fixlinks/internal/settings"
	"github.com/goodmorningkay/fixlinks/internal/updates"
	"github.com/goodmorningkay/fixlinks/internal/win32"
	"golang.org/x/sys/windows"
)

var version = "dev" // set from package.json by scripts/build.mjs

// The installedtest build substitutes an isolated profile, local update
// feed and test clipboard. The production binary has no runtime override.
type environment struct {
	id      string
	profile string
	feed    string
	connect func(*application) error
}

type application struct {
	window  *win32.Window
	store   *settings.Store
	monitor *clipboard.Monitor
	updater updates.Manager
	login   win32.Login

	enabled    bool // pause is local to this session
	installed  bool
	restarting bool
	confirm    func() bool
}

func main() {
	// Windows dispatches messages on the thread that created the window.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	if err := run(); err != nil && !errors.Is(err, win32.ErrRunning) {
		win32.Alert(0, "FixLinks", "Could not start FixLinks.\n\n"+err.Error(), true)
	}
}

func run() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	env, err := configuration(exe)
	if err != nil {
		return err
	}
	install := locateInstallation(exe, env)
	arg := ""
	if len(os.Args) > 1 {
		arg = os.Args[1]
	}
	if handled, err := install.handleEvent(arg); handled {
		return err
	}
	return runTray(env, install, arg == "--squirrel-firstrun")
}

func runTray(env environment, install installation, firstRun bool) error {
	mutex, err := win32.SingleInstance(env.id)
	if err != nil {
		return err
	}
	defer windows.CloseHandle(mutex)

	store, err := settings.Open(env.profile)
	if err != nil {
		return fmt.Errorf("cannot load settings: %w", err)
	}
	w, err := win32.NewWindow(env.id+".Tray", install.login.ID)
	if err != nil {
		return err
	}
	defer w.Close()

	a := &application{
		window:    w,
		store:     store,
		login:     install.login,
		enabled:   true,
		installed: install.updater != nil,
		confirm:   w.ConfirmRestart,
	}
	w.Menu = a.menu
	w.Command = a.command
	a.updater.Post = w.Post
	a.updater.Notify = a.notice
	if a.installed {
		a.updater.Backend = install.updater
		if err := a.login.Apply(store.Current().RunAtLogin); err != nil {
			win32.Alert(w.Handle, "FixLinks", "Could not apply the run-at-login setting.", true)
		}
	}

	if err := env.connect(a); err != nil {
		return err
	}
	defer a.monitor.Stop()
	if err := w.ShowIcon(activeTooltip); err != nil {
		return err
	}
	a.updater.Start(store.Current().AutomaticUpdates, firstRun)
	defer a.updater.Stop()
	if store.InvalidHosts() {
		a.showSettings()
	}
	return w.Run()
}
