package win32

import (
	"unsafe"

	"github.com/goodmorningkay/fixlinks/internal/links"
	"github.com/goodmorningkay/fixlinks/internal/resource"
	"golang.org/x/sys/windows"
)

const (
	wmNextDlgCtl = 0x0028
	wmSetIcon    = 0x0080
	wmInitDialog = 0x0110
	wmCommand    = 0x0111
	emSetSel     = 0x00b1
	iconSmall    = 0
)

var (
	createDialog = user32.NewProc("CreateDialogParamW")
	showWindow   = user32.NewProc("ShowWindow")
	setText      = user32.NewProc("SetDlgItemTextW")
	getText      = user32.NewProc("GetDlgItemTextW")
	getControl   = user32.NewProc("GetDlgItem")
	sendMessage  = user32.NewProc("SendMessageW")
	dialogBox    = user32.NewProc("DialogBoxParamW")
	endDialog    = user32.NewProc("EndDialog")
	restartProc  = windows.NewCallback(restartDialog)
)

type SettingsDialog struct {
	Hosts   links.Hosts
	Invalid bool
	Save    func(links.Hosts) error
}

func (w *Window) HasSettings() bool { return w.dialog != 0 }

// ShowSettings keeps one modeless dialog. Reopening it must preserve edits.
func (w *Window) ShowSettings(d SettingsDialog) error {
	if w.dialog == 0 {
		w.settings = d
		if w.dialogProc == 0 {
			w.dialogProc = windows.NewCallback(w.settingsProc)
		}
		h, _, err := createDialog.Call(w.instance, resource.Settings, 0, w.dialogProc, 0)
		if h == 0 {
			return err
		}
		w.dialog = h
	}
	showWindow.Call(w.dialog, windows.SW_RESTORE)
	setForeground.Call(w.dialog)
	return nil
}

func setLabel(hwnd, id uintptr, text string) {
	setText.Call(hwnd, id, uintptr(unsafe.Pointer(wide(text))))
}

func fillHosts(hwnd uintptr, h links.Hosts) {
	setLabel(hwnd, resource.Instagram, h.Instagram)
	setLabel(hwnd, resource.Twitter, h.Twitter)
	setLabel(hwnd, resource.TikTok, h.TikTok)
}

func selectField(hwnd, id uintptr) {
	field, _, _ := getControl.Call(hwnd, id)
	sendMessage.Call(hwnd, wmNextDlgCtl, field, 1)
	sendMessage.Call(field, emSetSel, 0, ^uintptr(0)) // Select all characters.
}

func (w *Window) saveSettings(hwnd uintptr) {
	var hosts links.Hosts
	fields := []struct {
		id    uintptr
		value *string
		name  string
	}{
		{resource.Instagram, &hosts.Instagram, "Instagram"},
		{resource.Twitter, &hosts.Twitter, "X/Twitter"},
		{resource.TikTok, &hosts.TikTok, "TikTok"},
	}
	for _, f := range fields {
		// Reject a truncated field even if the visible prefix is a valid host.
		var buf [1024]uint16
		n, _, _ := getText.Call(hwnd, f.id, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		host, ok := links.NormalizeHost(windows.UTF16ToString(buf[:n]))
		if !ok || n >= uintptr(len(buf)-1) {
			setLabel(hwnd, resource.Notice, "Enter a full "+f.name+" hostname, such as example.com.")
			selectField(hwnd, f.id)
			return
		}
		*f.value = host
	}
	if err := w.settings.Save(hosts); err != nil {
		setLabel(hwnd, resource.Notice, "Could not save your settings. Try again.")
		return
	}
	destroyWindow.Call(hwnd)
}

func (w *Window) settingsProc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmInitDialog:
		sendMessage.Call(hwnd, wmSetIcon, iconSmall, w.icon)
		fillHosts(hwnd, w.settings.Hosts)
		if w.settings.Invalid {
			setLabel(hwnd, resource.Notice, "Some saved hostnames are invalid. FixLinks uses their defaults until you save.")
		}
	case wmCommand:
		switch wp & 0xffff {
		case resource.OK:
			w.saveSettings(hwnd)
		case resource.Cancel:
			destroyWindow.Call(hwnd)
		case resource.Restore:
			fillHosts(hwnd, links.Defaults().TargetHosts)
			setLabel(hwnd, resource.Notice, "")
			selectField(hwnd, resource.Instagram)
		default:
			return 0
		}
	case wmClose:
		destroyWindow.Call(hwnd)
	case wmDestroy:
		w.dialog = 0
		w.settings = SettingsDialog{}
	default:
		return 0
	}
	return 1
}

func restartDialog(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmInitDialog:
		return 1
	case wmCommand:
		if id := wp & 0xffff; id == resource.OK || id == resource.Cancel {
			endDialog.Call(hwnd, id)
			return 1
		}
	case wmClose:
		endDialog.Call(hwnd, resource.Cancel)
		return 1
	}
	return 0
}

func (w *Window) ConfirmRestart() bool {
	if w.dialog == 0 {
		return true
	}
	showWindow.Call(w.dialog, windows.SW_RESTORE)
	setForeground.Call(w.dialog)
	result, _, _ := dialogBox.Call(w.instance, resource.Restart, w.dialog, restartProc, 0)
	return result == resource.OK
}
