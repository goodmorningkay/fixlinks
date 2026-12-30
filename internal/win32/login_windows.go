package win32

import (
	"errors"
	"strings"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const runKey = `Software\Microsoft\Windows\CurrentVersion\Run`
const approvedKey = `Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run`

type Login struct {
	ID       string
	Launcher string
}

func (l Login) matches(command string) bool {
	args, err := windows.DecomposeCommandLine(command)
	return err == nil && len(args) == 2 && strings.EqualFold(args[0], l.Launcher) && args[1] == "--started-at-login"
}

// Use the stable Squirrel launcher. Remove an old Electron entry only if
// its exact launch command belongs to this installation.
func (l Login) Apply(enabled bool) error {
	k, _, err := registry.CreateKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE|registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer k.Close()
	names, err := k.ReadValueNames(-1)
	if err != nil {
		return err
	}
	if enabled {
		command := windows.ComposeCommandLine([]string{l.Launcher, "--started-at-login"})
		current, _, err := k.GetStringValue(l.ID)
		if err != nil || !l.matches(current) {
			if err := k.SetStringValue(l.ID, command); err != nil {
				return err
			}
		}
	}
	for _, name := range names {
		if strings.EqualFold(name, l.ID) {
			if enabled {
				continue
			}
		} else {
			value, _, err := k.GetStringValue(name)
			if err != nil || !l.matches(value) {
				continue
			}
		}
		if err := k.DeleteValue(name); err != nil && !errors.Is(err, registry.ErrNotExist) {
			return err
		}
	}
	return nil
}

// Set is called for an explicit tray action. Do not undo a Task Manager
// preference on every launch.
func (l Login) Set(enabled bool) error {
	if err := l.Apply(enabled); err != nil {
		return err
	}
	k, err := registry.OpenKey(registry.CURRENT_USER, approvedKey, registry.SET_VALUE)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer k.Close()
	if err = k.DeleteValue(l.ID); errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	return err
}

func (l Login) Enabled() bool {
	k, err := registry.OpenKey(registry.CURRENT_USER, runKey, registry.QUERY_VALUE)
	if err != nil {
		return false
	}
	defer k.Close()
	value, _, err := k.GetStringValue(l.ID)
	return err == nil && l.matches(value)
}
