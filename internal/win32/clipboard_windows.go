package win32

import (
	"errors"
	"runtime"
	"unsafe"

	"github.com/goodmorningkay/fixlinks/internal/links"
	"golang.org/x/sys/windows"
)

const (
	unicodeText  = 13 // CF_UNICODETEXT
	gmemMoveable = 0x0002
	prefixUnits  = 128
)

var (
	user32          = windows.NewLazySystemDLL("user32.dll")
	kernel32        = windows.NewLazySystemDLL("kernel32.dll")
	getSequence     = user32.NewProc("GetClipboardSequenceNumber")
	openClipboard   = user32.NewProc("OpenClipboard")
	closeClipboard  = user32.NewProc("CloseClipboard")
	getData         = user32.NewProc("GetClipboardData")
	setData         = user32.NewProc("SetClipboardData")
	emptyClipboard  = user32.NewProc("EmptyClipboard")
	formatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	globalLock      = kernel32.NewProc("GlobalLock")
	globalUnlock    = kernel32.NewProc("GlobalUnlock")
	globalAlloc     = kernel32.NewProc("GlobalAlloc")
	globalSize      = kernel32.NewProc("GlobalSize")
	globalFree      = kernel32.NewProc("GlobalFree")
	moveMemory      = kernel32.NewProc("RtlMoveMemory")
	strnlen         = windows.NewLazySystemDLL("msvcrt.dll").NewProc("wcsnlen")
)

// Clipboard implements clipboard.Port. A successful Open pins the worker
// to one Windows thread until Close. Pair every Open with a Close.
type Clipboard struct {
	Window  uintptr
	AllText bool // Measurement and test observers also read the converted URL.
}

func (Clipboard) Sequence() uint32 {
	seq, _, _ := getSequence.Call()
	return uint32(seq)
}

func (c Clipboard) Open() bool {
	runtime.LockOSThread()
	if ok, _, _ := openClipboard.Call(c.Window); ok == 0 {
		runtime.UnlockOSThread()
		return false
	}
	return true
}

func (Clipboard) Close() {
	closeClipboard.Call()
	runtime.UnlockOSThread()
}

// Inspect the prefix before converting documents to Go strings. Bound every
// read by GlobalSize, including the NUL search.
func (c Clipboard) Text() (string, error) {
	if ok, _, _ := formatAvailable.Call(unicodeText); ok == 0 {
		return "", nil
	}
	handle, _, err := getData.Call(unicodeText)
	if handle == 0 {
		return "", err
	}
	return c.readText(handle)
}

// readText must finish before GlobalUnlock. Copy only the text we need into
// Go memory so a later clipboard change cannot invalidate a returned string.
func (c Clipboard) readText(handle uintptr) (string, error) {
	size, _, _ := globalSize.Call(handle)
	ptr, _, err := globalLock.Call(handle)
	if ptr == 0 {
		return "", err
	}
	defer globalUnlock.Call(handle)
	var prefix [prefixUnits]uint16
	units := size / 2
	if units == 0 {
		return "", nil
	}
	n := min(units, uintptr(len(prefix)))
	moveMemory.Call(uintptr(unsafe.Pointer(&prefix[0])), ptr, n*2)
	if !c.AllText && !links.PossiblePrefix(prefix[:n]) {
		return "", nil
	}
	for i, unit := range prefix[:n] {
		if unit == 0 {
			return windows.UTF16ToString(prefix[:i]), nil
		}
	}
	if units == n {
		return "", nil
	}
	length, _, _ := strnlen.Call(ptr, units)
	if length < n || length == units {
		return "", nil
	}
	buf := make([]uint16, length)
	moveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), ptr, length*2)
	return windows.UTF16ToString(buf), nil
}

// SetClipboardData requires a movable Windows allocation. The caller must
// either transfer it to Windows or free it on error.
func textHandle(text string) (uintptr, error) {
	chars, err := windows.UTF16FromString(text)
	if err != nil {
		return 0, err
	}
	size := uintptr(len(chars)) * 2
	handle, _, err := globalAlloc.Call(gmemMoveable, size)
	if handle == 0 {
		return 0, err
	}
	ptr, _, err := globalLock.Call(handle)
	if ptr == 0 {
		globalFree.Call(handle)
		return 0, err
	}
	moveMemory.Call(ptr, uintptr(unsafe.Pointer(&chars[0])), size)
	globalUnlock.Call(handle)
	return handle, nil
}

// Replace runs with the clipboard open. Windows owns a handle only after
// SetClipboardData succeeds. Allocate both buffers before clearing anything.
func (Clipboard) Replace(original, replacement string) error {
	return replaceText(original, replacement, setTextHandle)
}

func setTextHandle(handle uintptr) error {
	if ok, _, err := setData.Call(unicodeText, handle); ok == 0 {
		return err
	}
	return nil
}

func replaceText(original, replacement string, write func(uintptr) error) error {
	next, err := textHandle(replacement)
	if err != nil {
		return err
	}
	backup, err := textHandle(original)
	if err != nil {
		globalFree.Call(next)
		return err
	}
	if ok, _, err := emptyClipboard.Call(); ok == 0 {
		globalFree.Call(next)
		globalFree.Call(backup)
		return err
	}
	if err := write(next); err != nil {
		globalFree.Call(next)
		if write(backup) != nil {
			globalFree.Call(backup)
			return errors.New("could not restore clipboard text")
		}
		return err
	}
	globalFree.Call(backup)
	return nil
}
