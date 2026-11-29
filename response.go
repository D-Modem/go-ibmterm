// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2020 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package ibmterm

import "fmt"

// Response is the data that the client sent for a screen.
type Response struct {
	// Key is the key that the user pressed.
	Key Key

	// Row is the row of the cursor (0-based).
	Row int

	// Col is the column of the cursor (0-based).
	Col int

	// Values are the values of the input fields, by field name.
	Values map[string]string
}

// Key is a key that sends the screen to the host: an attention
// identifier (AID). The tn3270 and tn5250 packages change the AID bytes of
// their data streams to these values. On a 3270, F1 to F24 are the PF1 to
// PF24 keys.
type Key int

// The keys.
const (
	KeyNone  Key = iota // no key
	KeyEnter            // Enter (3270), Enter or Field Exit (5250)
	KeyF1
	KeyF2
	KeyF3
	KeyF4
	KeyF5
	KeyF6
	KeyF7
	KeyF8
	KeyF9
	KeyF10
	KeyF11
	KeyF12
	KeyF13
	KeyF14
	KeyF15
	KeyF16
	KeyF17
	KeyF18
	KeyF19
	KeyF20
	KeyF21
	KeyF22
	KeyF23
	KeyF24
	KeyPA1             // PA1 (3270 only)
	KeyPA2             // PA2 (3270 only)
	KeyPA3             // PA3 (3270 only)
	KeyClear           // Clear
	KeyPageUp          // Roll Down, also Page Up (5250 only)
	KeyPageDown        // Roll Up, also Page Down (5250 only)
	KeyHelp            // Help (5250 only)
	KeyPrint           // Print (5250 only)
	KeyAttn            // Attention (5250 only)
	KeySysReq          // System Request (5250 only)
	KeyRecordBackspace // Record Backspace (5250 only)
)

// FKey returns the key F1 to F24 for n from 1 to 24, else KeyNone.
func FKey(n int) Key {
	if n < 1 || n > 24 {
		return KeyNone
	}
	return KeyF1 + Key(n-1)
}

// HasData tells if the client sends the cursor position and the input
// fields with this key. Clear, the PA keys, Help, Print, Attention, System
// Request and Record Backspace send only the key.
func (k Key) HasData() bool {
	switch k {
	case KeyNone, KeyPA1, KeyPA2, KeyPA3, KeyClear, KeyHelp, KeyPrint,
		KeyAttn, KeySysReq, KeyRecordBackspace:
		return false
	}
	return true
}

// String returns the name of the key, for example "Enter" or "F3".
func (k Key) String() string {
	switch {
	case k >= KeyF1 && k <= KeyF24:
		return fmt.Sprintf("F%d", int(k-KeyF1)+1)
	}
	switch k {
	case KeyNone:
		return "[none]"
	case KeyEnter:
		return "Enter"
	case KeyPA1:
		return "PA1"
	case KeyPA2:
		return "PA2"
	case KeyPA3:
		return "PA3"
	case KeyClear:
		return "Clear"
	case KeyPageUp:
		return "PageUp"
	case KeyPageDown:
		return "PageDown"
	case KeyHelp:
		return "Help"
	case KeyPrint:
		return "Print"
	case KeyAttn:
		return "Attn"
	case KeySysReq:
		return "SysReq"
	case KeyRecordBackspace:
		return "RecordBackspace"
	}
	return "[unknown]"
}
