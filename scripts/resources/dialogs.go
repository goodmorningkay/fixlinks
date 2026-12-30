package main

import (
	"encoding/binary"
	"unicode/utf16"

	"github.com/goodmorningkay/fixlinks/internal/resource"
)

// Standard class ordinals and styles from winuser.h.
const (
	buttonClass = 0x80
	editClass   = 0x81
	labelClass  = 0x82

	wsPopup   = 0x80000000
	wsChild   = 0x40000000
	wsVisible = 0x10000000
	wsCaption = 0x00c00000
	wsBorder  = 0x00800000
	wsSysMenu = 0x00080000
	wsTabStop = 0x00010000

	dsCenter        = 0x0800
	dsModalFrame    = 0x0080
	dsSetFont       = 0x0040
	esAutoHScroll   = 0x0080
	bsDefPushButton = 0x0001
)

// Positions use dialog units. Windows scales them with the font and DPI.
// List controls in keyboard navigation order.
type rect struct{ x, y, width, height uint16 }

type control struct {
	class, id uint16
	style     uint32
	box       rect
	text      string
}

func label(box rect, text string) control {
	return control{class: labelClass, box: box, text: text}
}

func field(id uint16, box rect) control {
	return control{class: editClass, id: id, style: wsTabStop | wsBorder | esAutoHScroll, box: box}
}

func button(id uint16, box rect, text string) control {
	return control{class: buttonClass, id: id, style: wsTabStop, box: box, text: text}
}

func defaultButton(id uint16, box rect, text string) control {
	c := button(id, box, text)
	c.style |= bsDefPushButton
	return c
}

func settingsDialog() []byte {
	const help = "Enter the full hostname from each provider, such as example.com. " +
		"FixLinks cannot check if the provider supports these links. " +
		"Opening or sharing a changed link sends it to that provider."
	return dialog("Fix services", 282, 246,
		label(rect{12, 10, 258, 12}, "&Instagram hostname"),
		field(resource.Instagram, rect{12, 23, 258, 16}),
		label(rect{12, 48, 258, 12}, "&X/Twitter hostname"),
		field(resource.Twitter, rect{12, 61, 258, 16}),
		label(rect{12, 86, 258, 12}, "&TikTok hostname"),
		field(resource.TikTok, rect{12, 99, 258, 16}),
		label(rect{12, 128, 258, 44}, help),
		control{class: labelClass, id: resource.Notice, box: rect{12, 176, 258, 34}},
		button(resource.Restore, rect{12, 216, 85, 18}, "&Restore defaults"),
		button(resource.Cancel, rect{154, 216, 55, 18}, "Cancel"),
		defaultButton(resource.OK, rect{215, 216, 55, 18}, "&Save"),
	)
}

func restartDialog() []byte {
	const prompt = "The settings window is open. Return to save your changes, or discard them and restart FixLinks."
	return dialog("Restart to update", 258, 78,
		label(rect{12, 10, 234, 30}, prompt),
		defaultButton(resource.Cancel, rect{12, 48, 100, 18}, "&Return to settings"),
		button(resource.OK, rect{118, 48, 128, 18}, "&Discard changes and restart"),
	)
}

// Encode a standard DLGTEMPLATE header followed by its DLGITEMTEMPLATE
// records. Both formats use UTF-16 strings with a terminating NUL.
func dialog(title string, width, height uint16, controls ...control) []byte {
	var data []byte
	words := func(values ...uint16) {
		for _, v := range values {
			data = binary.LittleEndian.AppendUint16(data, v)
		}
	}
	style := func(flags uint32) {
		data = binary.LittleEndian.AppendUint32(data, flags)
		data = binary.LittleEndian.AppendUint32(data, 0) // no extended styles
	}
	text := func(s string) {
		words(utf16.Encode([]rune(s))...)
		words(0)
	}

	style(wsPopup | wsCaption | wsSysMenu | dsCenter | dsModalFrame | dsSetFont)
	words(uint16(len(controls)), 0, 0, width, height)
	words(0, 0) // no menu, default dialog class
	text(title)
	words(9) // font size in points
	text("Segoe UI")

	for _, c := range controls {
		if len(data)%4 != 0 {
			words(0) // Each control starts on a DWORD boundary.
		}
		style(wsChild | wsVisible | c.style)
		words(c.box.x, c.box.y, c.box.width, c.box.height, c.id)
		words(0xffff, c.class) // predefined class ordinal
		text(c.text)
		words(0) // no extra creation data
	}
	return data
}
