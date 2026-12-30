// Package win32 provides the native Windows UI and clipboard adapters.
package win32

import (
	"errors"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	wmNull            = 0x0000
	wmDestroy         = 0x0002
	wmClose           = 0x0010
	wmContextMenu     = 0x007b
	wmClipboardUpdate = 0x031d
	wmApp             = 0x8000
	wmTray            = wmApp + 1
	wmDispatch        = wmApp + 2
)

var (
	registerClass   = user32.NewProc("RegisterClassExW")
	createWindow    = user32.NewProc("CreateWindowExW")
	destroyWindow   = user32.NewProc("DestroyWindow")
	defaultProc     = user32.NewProc("DefWindowProcW")
	getMessage      = user32.NewProc("GetMessageW")
	translate       = user32.NewProc("TranslateMessage")
	dispatch        = user32.NewProc("DispatchMessageW")
	postQuit        = user32.NewProc("PostQuitMessage")
	postMessage     = user32.NewProc("PostMessageW")
	registerMessage = user32.NewProc("RegisterWindowMessageW")
	addListener     = user32.NewProc("AddClipboardFormatListener")
	removeListener  = user32.NewProc("RemoveClipboardFormatListener")
	isDialogMessage = user32.NewProc("IsDialogMessageW")
	setForeground   = user32.NewProc("SetForegroundWindow")
	shell32         = windows.NewLazySystemDLL("shell32.dll")
)

// windowClass and message mirror WNDCLASSEXW and MSG on Windows x64.
type windowClass struct {
	size, style                        uint32
	proc                               uintptr
	classExtra, windowExtra            int32
	instance, icon, cursor, background uintptr
	menu, name                         *uint16
	smallIcon                          uintptr
}

type point struct{ x, y int32 }
type message struct {
	window         uintptr
	id             uint32
	wParam, lParam uintptr
	time           uint32
	pt             point
	private        uint32
}

func wide(s string) *uint16 {
	p, err := windows.UTF16PtrFromString(s)
	if err != nil {
		panic(err) // Only UI strings and validated hostnames reach this helper.
	}
	return p
}

// Window and the callback fields belong to the thread running Run. Only Post
// can be called from background work.
type Window struct {
	Handle      uintptr
	OnClipboard func()
	Menu        func() []Item
	Command     func(int)

	instance  uintptr
	listening bool
	queue     chan func()
	closed    chan struct{}

	taskbarCreated uintptr
	icon           uintptr
	iconGeneration uint64
	tooltip        string
	menuOpen       bool

	settings   SettingsDialog
	dialog     uintptr
	dialogProc uintptr
}

func NewWindow(className, appID string) (*Window, error) {
	var module windows.Handle
	if err := windows.GetModuleHandleEx(windows.GET_MODULE_HANDLE_EX_FLAG_UNCHANGED_REFCOUNT, nil, &module); err != nil {
		return nil, err
	}
	w := &Window{
		instance: uintptr(module),
		queue:    make(chan func(), 16),
		closed:   make(chan struct{}),
	}
	if appID != "" {
		shell32.NewProc("SetCurrentProcessExplicitAppUserModelID").Call(uintptr(unsafe.Pointer(wide(appID))))
	}
	w.taskbarCreated, _, _ = registerMessage.Call(uintptr(unsafe.Pointer(wide("TaskbarCreated"))))
	class := windowClass{instance: w.instance, proc: windows.NewCallback(w.proc), name: wide(className)}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		return nil, err
	}
	// A hidden top-level window receives Explorer's TaskbarCreated broadcast.
	h, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), 0, 0, 0, 0, 0, 0, 0, 0, w.instance, 0)
	if h == 0 {
		return nil, err
	}
	w.Handle = h
	return w, nil
}

func (w *Window) Listen() error {
	if ok, _, err := addListener.Call(w.Handle); ok == 0 {
		return err
	}
	w.listening = true
	return nil
}

// Post schedules a callback on the window thread. The queue holds Go
// functions. The Windows message carries no pointers or application data.
func (w *Window) Post(f func()) {
	select {
	case <-w.closed:
		return
	case w.queue <- f:
		postMessage.Call(w.Handle, wmDispatch, 0, 0)
	}
}

func (w *Window) proc(hwnd, msg, wp, lp uintptr) uintptr {
	switch msg {
	case wmClipboardUpdate:
		if w.OnClipboard != nil {
			w.OnClipboard()
		}
	case wmDispatch:
		select {
		case f := <-w.queue:
			f()
		default:
		}
	case wmTray:
		if opensMenu(lp) {
			w.popup()
		}
	case wmClose:
		w.Quit()
	case wmDestroy:
		postQuit.Call(0)
	default:
		if msg != 0 && msg == w.taskbarCreated && w.icon != 0 {
			w.restoreIcon(0)
		}
		result, _, _ := defaultProc.Call(hwnd, msg, wp, lp)
		return result
	}
	return 0
}

func (w *Window) Run() error {
	var msg message
	for {
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(result) {
		case -1:
			return err
		case 0:
			return nil
		}
		if w.dialog != 0 {
			if handled, _, _ := isDialogMessage.Call(w.dialog, uintptr(unsafe.Pointer(&msg))); handled != 0 {
				continue
			}
		}
		translate.Call(uintptr(unsafe.Pointer(&msg)))
		dispatch.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (w *Window) Quit() { postQuit.Call(0) }

func (w *Window) Close() {
	close(w.closed)
	if w.listening {
		removeListener.Call(w.Handle)
	}
	if w.dialog != 0 {
		destroyWindow.Call(w.dialog)
	}
	if w.icon != 0 {
		w.removeIcon()
	}
	destroyWindow.Call(w.Handle)
}

func Alert(owner uintptr, title, text string, warning bool) {
	flags := uint32(windows.MB_ICONINFORMATION)
	if warning {
		flags = windows.MB_ICONWARNING
	}
	windows.MessageBox(windows.HWND(owner), wide(text), wide(title), flags|windows.MB_SETFOREGROUND)
}

var ErrRunning = errors.New("already running")

func SingleInstance(name string) (windows.Handle, error) {
	handle, err := windows.CreateMutex(nil, false, wide("Local\\"+name))
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		windows.CloseHandle(handle)
		return 0, ErrRunning
	}
	return handle, err
}
