package win32

import (
	"time"
	"unsafe"

	"github.com/goodmorningkay/fixlinks/internal/resource"
	"golang.org/x/sys/windows"
)

// Keep the Win32 names here so each value can be found in shellapi.h or winuser.h.
const (
	smCXSmallIcon = 49
	smCYSmallIcon = 50
	imageIcon     = 1

	nimAdd             = 0
	nimModify          = 1
	nimDelete          = 2
	nimSetVersion      = 4
	notifyIconVersion4 = 4

	nifMessage = 0x01
	nifIcon    = 0x02
	nifTip     = 0x04
	nifInfo    = 0x10
	nifShowTip = 0x80
	niifInfo   = 1

	ninSelect    = 0x0400
	ninKeySelect = 0x0401
	wmLButtonUp  = 0x0202
	wmRButtonUp  = 0x0205

	mfGrayed    = 0x0001
	mfChecked   = 0x0008
	mfPopup     = 0x0010
	mfSeparator = 0x0800

	tpmRightButton   = 0x0002
	tpmReturnCommand = 0x0100
)

var (
	notify      = shell32.NewProc("Shell_NotifyIconW")
	metric      = user32.NewProc("GetSystemMetrics")
	loadImage   = user32.NewProc("LoadImageW")
	destroyIcon = user32.NewProc("DestroyIcon")
	createMenu  = user32.NewProc("CreatePopupMenu")
	destroyMenu = user32.NewProc("DestroyMenu")
	appendItem  = user32.NewProc("AppendMenuW")
	trackMenu   = user32.NewProc("TrackPopupMenuEx")
	getCursor   = user32.NewProc("GetCursorPos")
)

// iconData mirrors NOTIFYICONDATAW on Windows x64. Keep the field order.
type iconData struct {
	size                uint32
	window              uintptr
	id, flags, callback uint32
	icon                uintptr
	tip                 [128]uint16
	state, mask         uint32
	info                [256]uint16
	version             uint32 // union with uTimeout
	title               [64]uint16
	infoFlags           uint32
	guid                windows.GUID
	balloonIcon         uintptr
}

func (n *iconData) send(action uintptr) bool {
	ok, _, _ := notify.Call(action, uintptr(unsafe.Pointer(n)))
	return ok != 0
}

func (w *Window) notification(flags uint32) iconData {
	n := iconData{
		window: w.Handle, id: 1, flags: flags,
		callback: wmTray, icon: w.icon,
	}
	n.size = uint32(unsafe.Sizeof(n))
	copy(n.tip[:], windows.StringToUTF16(w.tooltip))
	return n
}

func (w *Window) ShowIcon(tip string) error {
	width, _, _ := metric.Call(smCXSmallIcon)
	height, _, _ := metric.Call(smCYSmallIcon)
	icon, _, err := loadImage.Call(w.instance, resource.Icon, imageIcon, width, height, 0)
	if icon == 0 {
		return err
	}
	w.icon, w.tooltip = icon, tip
	w.restoreIcon(0)
	return nil
}

// Explorer can still be starting at login. A successful registration or
// TaskbarCreated broadcast supersedes pending retries. No timer runs at idle.
func (w *Window) restoreIcon(attempt int) {
	const maxRetries = 7
	w.iconGeneration++
	n := w.notification(nifMessage | nifIcon | nifTip | nifShowTip)
	if n.send(nimAdd) || n.send(nimModify) {
		n.version = notifyIconVersion4
		n.send(nimSetVersion)
		return
	}
	if attempt >= maxRetries {
		Alert(w.Handle, "FixLinks", "Could not show the tray icon. Restart FixLinks.", true)
		w.Quit()
		return
	}

	generation := w.iconGeneration
	delay := 100 * time.Millisecond << attempt
	time.AfterFunc(delay, func() {
		w.Post(func() {
			if w.iconGeneration == generation {
				w.restoreIcon(attempt + 1)
			}
		})
	})
}

func (w *Window) removeIcon() {
	n := w.notification(0)
	n.send(nimDelete)
	destroyIcon.Call(w.icon)
}

func (w *Window) Tooltip(tip string) {
	w.tooltip = tip
	n := w.notification(nifTip | nifShowTip)
	n.send(nimModify)
}

func (w *Window) Balloon(title, text string) {
	n := w.notification(nifInfo)
	n.infoFlags = niifInfo
	copy(n.title[:], windows.StringToUTF16(title))
	copy(n.info[:], windows.StringToUTF16(text))
	n.send(nimModify)
}

// Version 4 puts the event in the low word and the icon ID in the high word.
// The legacy callback reports a button release in the whole parameter.
func opensMenu(param uintptr) bool {
	switch param & 0xffff {
	case wmContextMenu, ninSelect, ninKeySelect:
		return true
	}
	return param == wmRButtonUp || param == wmLButtonUp
}

// Item is a command, a submenu with Children, or a separator with no label.
type Item struct {
	ID                int
	Label             string
	Checked, Disabled bool
	Children          []Item
}

func (item Item) flags() uintptr {
	var flags uintptr
	if item.Label == "" {
		flags |= mfSeparator
	}
	if item.Checked {
		flags |= mfChecked
	}
	if item.Disabled {
		flags |= mfGrayed
	}
	if len(item.Children) > 0 {
		flags |= mfPopup
	}
	return flags
}

func buildMenu(items []Item) uintptr {
	handle, _, _ := createMenu.Call()
	if handle == 0 {
		return 0
	}
	for _, item := range items {
		id := uintptr(item.ID)
		if len(item.Children) > 0 {
			id = buildMenu(item.Children)
			if id == 0 {
				destroyMenu.Call(handle)
				return 0
			}
		}
		ok, _, _ := appendItem.Call(handle, item.flags(), id, uintptr(unsafe.Pointer(wide(item.Label))))
		if ok == 0 {
			// A submenu belongs to its parent only after AppendMenu succeeds.
			if len(item.Children) > 0 {
				destroyMenu.Call(id)
			}
			destroyMenu.Call(handle)
			return 0
		}
	}
	return handle
}

func (w *Window) popup() {
	if w.Menu == nil || w.menuOpen {
		return
	}
	handle := buildMenu(w.Menu())
	if handle == 0 {
		return
	}
	defer destroyMenu.Call(handle)
	var pos point
	getCursor.Call(uintptr(unsafe.Pointer(&pos)))
	setForeground.Call(w.Handle)
	// TrackPopupMenuEx runs a nested message loop. Ignore repeated tray
	// activations until it returns an actual selection or cancellation.
	w.menuOpen = true
	flags := uintptr(tpmReturnCommand | tpmRightButton)
	id, _, _ := trackMenu.Call(handle, flags, uintptr(pos.x), uintptr(pos.y), w.Handle, 0)
	w.menuOpen = false
	// A posted WM_NULL lets Windows dismiss subsequent notification area menus.
	postMessage.Call(w.Handle, wmNull, 0, 0)
	if id != 0 {
		w.Command(int(id))
	}
}
