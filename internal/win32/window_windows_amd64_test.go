package win32

import (
	"testing"
	"unsafe"
)

// Win32 reads these structures directly. Check the x64 ABI independently of
// the size values that we pass to the APIs.
func TestWindowStructureLayout(t *testing.T) {
	tests := []struct {
		name      string
		got, want uintptr
	}{
		{"WNDCLASSEXW", unsafe.Sizeof(windowClass{}), 80},
		{"MSG", unsafe.Sizeof(message{}), 48},
		{"NOTIFYICONDATAW", unsafe.Sizeof(iconData{}), 976},
		{"NOTIFYICONDATAW.szTip", unsafe.Offsetof(iconData{}.tip), 40},
		{"NOTIFYICONDATAW.uVersion", unsafe.Offsetof(iconData{}.version), 816},
	}
	for _, test := range tests {
		if test.got != test.want {
			t.Errorf("%s: got %d bytes, want %d", test.name, test.got, test.want)
		}
	}
}

func TestMenuOpensOnceForModernAndLegacyCallbacks(t *testing.T) {
	const iconID = 1 << 16
	for _, event := range []uintptr{
		wmLButtonUp, wmRButtonUp,
		iconID | wmContextMenu, iconID | ninSelect, iconID | ninKeySelect,
	} {
		if !opensMenu(event) {
			t.Errorf("ignored activation %#x", event)
		}
	}
	// Version 4 sends a separate activation after the button release.
	for _, event := range []uintptr{wmNull, iconID | wmLButtonUp, iconID | wmRButtonUp} {
		if opensMenu(event) {
			t.Errorf("unexpected activation %#x", event)
		}
	}
}
