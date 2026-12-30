package main

import (
	"github.com/goodmorningkay/fixlinks/internal/links"
	"github.com/goodmorningkay/fixlinks/internal/settings"
	"github.com/goodmorningkay/fixlinks/internal/updates"
	"github.com/goodmorningkay/fixlinks/internal/win32"
)

const (
	activeTooltip = "FixLinks — active"
	pausedTooltip = "FixLinks — paused"
)

const (
	toggleEnabled = iota + 1
	toggleMetadata
	toggleInstagram
	toggleTwitter
	toggleTikTok
	toggleLogin
	fixServices
	toggleAutomatic
	update
	exit
)

func (a *application) menu() []win32.Item {
	cfg := a.store.Current()
	label, available := a.updater.State().Menu()
	return []win32.Item{
		{ID: toggleEnabled, Label: "Enabled", Checked: a.enabled},
		{ID: toggleMetadata, Label: "Remove metadata", Checked: cfg.RemoveMetadata},
		{Label: "Services", Children: []win32.Item{
			{ID: toggleInstagram, Label: "Instagram", Checked: cfg.Instagram},
			{ID: toggleTwitter, Label: "X/Twitter", Checked: cfg.Twitter},
			{ID: toggleTikTok, Label: "TikTok", Checked: cfg.TikTok},
		}},
		{ID: toggleLogin, Label: "Run at login", Checked: cfg.RunAtLogin, Disabled: !a.installed},
		{ID: fixServices, Label: "Fix services..."},
		{},
		{Label: "FixLinks " + version, Disabled: true},
		{ID: toggleAutomatic, Label: "Automatic updates", Checked: cfg.AutomaticUpdates, Disabled: !a.installed},
		{ID: update, Label: label, Disabled: !available},
		{},
		{ID: exit, Label: "Exit"},
	}
}

func (a *application) command(id int) {
	if a.restarting {
		return
	}
	switch id {
	case toggleEnabled:
		a.enabled = !a.enabled
		a.monitor.Configure(a.enabled, a.store.Current().Options)
		if a.enabled {
			a.window.Tooltip(activeTooltip)
		} else {
			a.window.Tooltip(pausedTooltip)
		}
	case fixServices:
		a.showSettings()
	case update:
		if a.updater.State() == updates.Ready {
			a.restart()
		} else {
			a.updater.CheckNow()
		}
	case exit:
		a.window.Quit()
	default:
		a.changeSwitch(id)
	}
}

// toggleSwitch changes only a proposed settings snapshot. Reject actions
// that do not apply to a standalone copy.
func toggleSwitch(cfg *settings.Config, id int, installed bool) bool {
	if !installed && (id == toggleLogin || id == toggleAutomatic) {
		return false
	}
	switch id {
	case toggleMetadata:
		cfg.RemoveMetadata = !cfg.RemoveMetadata
	case toggleInstagram:
		cfg.Instagram = !cfg.Instagram
	case toggleTwitter:
		cfg.Twitter = !cfg.Twitter
	case toggleTikTok:
		cfg.TikTok = !cfg.TikTok
	case toggleLogin:
		cfg.RunAtLogin = !cfg.RunAtLogin
	case toggleAutomatic:
		cfg.AutomaticUpdates = !cfg.AutomaticUpdates
	default:
		return false
	}
	return true
}

func (a *application) changeSwitch(id int) {
	before := a.store.Current()
	next := before
	if !toggleSwitch(&next, id, a.installed) {
		return
	}

	// Verify the Windows login entry first and roll it back if saving fails.
	loginChanged := next.RunAtLogin != before.RunAtLogin
	if loginChanged {
		if err := a.login.Set(next.RunAtLogin); err != nil || a.login.Enabled() != next.RunAtLogin {
			a.login.Apply(before.RunAtLogin)
			win32.Alert(a.window.Handle, "FixLinks", "Could not change the run-at-login setting.", true)
			return
		}
	}
	if err := a.store.SaveSwitches(next); err != nil {
		if loginChanged {
			a.login.Apply(before.RunAtLogin)
		}
		win32.Alert(a.window.Handle, "FixLinks", "Could not save your settings. Try again.", true)
		return
	}
	if next.AutomaticUpdates != before.AutomaticUpdates {
		a.updater.SetAutomatic(next.AutomaticUpdates)
	}
	if next.Options != before.Options {
		a.monitor.Configure(a.enabled, next.Options)
	}
}

func (a *application) showSettings() {
	err := a.window.ShowSettings(win32.SettingsDialog{
		Hosts:   a.store.Current().TargetHosts,
		Invalid: a.store.InvalidHosts(),
		Save: func(hosts links.Hosts) error {
			if err := a.store.SaveHosts(hosts); err != nil {
				return err
			}
			a.monitor.Configure(a.enabled, a.store.Current().Options)
			return nil
		},
	})
	if err != nil {
		win32.Alert(a.window.Handle, "FixLinks", "Could not open settings.", true)
	}
}

func (a *application) restart() {
	a.restarting = true
	if a.window.HasSettings() && !a.confirm() {
		a.restarting = false
		return
	}
	cfg := a.store.Current()
	a.monitor.Configure(false, cfg.Options)
	if a.updater.Restart() {
		a.window.Quit()
		return
	}
	a.restarting = false
	a.monitor.Configure(a.enabled, cfg.Options)
}

func (a *application) notice(n updates.Notice) {
	if n == updates.Downloaded {
		a.window.Balloon("FixLinks update ready", "Select Restart to update from the tray menu, or restart FixLinks later.")
		return
	}
	message := "FixLinks is up to date."
	if n == updates.Error {
		message = "Could not complete the update. Try again later."
	}
	win32.Alert(a.window.Handle, "FixLinks updates", message+"\n\nInstalled version: "+version, n == updates.Error)
}
