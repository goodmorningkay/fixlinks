//go:build desktoptest

package win32

import (
	"errors"
	"fmt"
	"runtime"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/goodmorningkay/fixlinks/internal/clipboard"
	"github.com/goodmorningkay/fixlinks/internal/links"
	"golang.org/x/sys/windows"
)

func putText(p Clipboard, s string) error {
	until := time.Now().Add(time.Second)
	for !p.Open() {
		if time.Now().After(until) {
			return fmt.Errorf("clipboard busy")
		}
		time.Sleep(time.Millisecond)
	}
	defer p.Close()
	return p.Replace("", s)
}

func expectText(p Clipboard, want string) error {
	until := time.Now().Add(2 * time.Second)
	for time.Now().Before(until) {
		if p.Open() {
			got, err := p.Text()
			p.Close()
			if err != nil {
				return err
			}
			if got == want {
				return nil
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	return fmt.Errorf("clipboard did not have the expected test value")
}

// Exercise the real EmptyClipboard and recovery write, failing only the first
// SetClipboardData. Run it before starting the monitor.
func checkRestore(p Clipboard) error {
	const old = "original text"
	if err := putText(p, old); err != nil {
		return err
	}
	if !p.Open() {
		return fmt.Errorf("clipboard busy before restore test")
	}
	defer p.Close()
	failure := errors.New("simulated write failure")
	writes := 0
	err := replaceText(old, "replacement", func(handle uintptr) error {
		writes++
		if writes == 1 {
			return failure
		}
		return setTextHandle(handle)
	})
	got, readErr := p.Text()
	if err != failure || writes != 2 || readErr != nil || got != old {
		return errors.New("failed to restore the original text")
	}
	return nil
}

func putNonText(p Clipboard) (uintptr, error) {
	format, _, err := user32.NewProc("RegisterClipboardFormatW").Call(uintptr(unsafe.Pointer(wide("FixLinks.Test.Binary"))))
	if format == 0 {
		return 0, err
	}
	if !p.Open() {
		return 0, errors.New("clipboard busy before non-text test")
	}
	defer p.Close()
	h, err := textHandle("https://x.com/clip/status/42")
	if err != nil {
		return 0, err
	}
	if ok, _, err := emptyClipboard.Call(); ok == 0 {
		globalFree.Call(h)
		return 0, err
	}
	if ok, _, err := setData.Call(format, h); ok == 0 {
		globalFree.Call(h)
		return 0, err
	}
	return format, nil
}

// This opt-in test replaces the desktop clipboard. Use a disposable account.
func TestDesktopClipboard(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	w, err := NewWindow("FixLinks.ListenerTest", "")
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	// A second HWND supplies a delayed CF_UNICODETEXT value on request.
	const original = "https://x.com/clip/status/1?ref=x"
	const converted = "https://fixupx.com/clip/status/1?ref=x"
	rendered := make(chan bool, 1)
	render := func(hwnd, msg, wp, lp uintptr) uintptr {
		if msg == 0x305 && wp == unicodeText { // WM_RENDERFORMAT
			h, err := textHandle(original)
			if err == nil {
				ok, _, _ := setData.Call(unicodeText, h)
				if ok == 0 {
					globalFree.Call(h)
				}
				rendered <- ok != 0
			} else {
				rendered <- false
			}
			return 0
		}
		ret, _, _ := defaultProc.Call(hwnd, msg, wp, lp)
		return ret
	}
	class := windowClass{instance: w.instance, proc: windows.NewCallback(render), name: wide("FixLinks.WriterTest")}
	class.size = uint32(unsafe.Sizeof(class))
	if atom, _, err := registerClass.Call(uintptr(unsafe.Pointer(&class))); atom == 0 {
		t.Fatal(err)
	}
	writer, _, err := createWindow.Call(0, uintptr(unsafe.Pointer(class.name)), 0, 0, 0, 0, 0, 0, 0, 0, w.instance, 0)
	if writer == 0 {
		t.Fatal(err)
	}
	defer destroyWindow.Call(writer)
	p := Clipboard{Window: writer, AllText: true}
	if err := checkRestore(p); err != nil {
		t.Fatal(err)
	}
	m := clipboard.Start(Clipboard{Window: w.Handle}, links.Defaults())
	defer m.Stop()
	w.OnClipboard = m.Changed
	if err := w.Listen(); err != nil {
		t.Fatal(err)
	}
	go func() {
		defer w.Post(w.Quit)
		if !p.Open() {
			t.Error("cannot set delayed text")
			return
		}
		emptyClipboard.Call()
		setData.Call(unicodeText, 0)
		p.Close()
		select {
		case ok := <-rendered:
			if !ok {
				t.Error("rendering failed")
				return
			}
		case <-time.After(2 * time.Second):
			t.Error("owner did not receive WM_RENDERFORMAT")
			return
		}
		if err := expectText(p, converted); err != nil {
			t.Error(err)
			return
		}
		// One value exercises UTF-16, a long query and the full-buffer path.
		long := " https://instagram.com/p/🍋?ref=" + strings.Repeat("b", 8192)
		if err := putText(p, long); err != nil {
			t.Error(err)
			return
		}
		if err := expectText(p, links.Rewrite(long, links.Defaults())); err != nil {
			t.Error(err)
			return
		}
		format, err := putNonText(p)
		if err != nil {
			t.Error(err)
			return
		}
		time.Sleep(100 * time.Millisecond)
		if ok, _, _ := formatAvailable.Call(format); ok == 0 {
			t.Error("replaced non-text data")
		}
	}()
	if err := w.Run(); err != nil {
		t.Fatal(err)
	}
}
