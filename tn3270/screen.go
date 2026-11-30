// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2020, 2025 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package tn3270

import (
	"bytes"
	"net"

	"github.com/D-Modem/go-ibmterm"
)

// fieldmap is a map of field buffer addresses and the corresponding field
// name.
type fieldmap map[int]string

// WriteScreen sends the 3270 data stream of the screen (see
// ibmterm.ShowScreenOpts) and returns the function that reads the response.
func (d *deviceInfo) WriteScreen(conn net.Conn, screen ibmterm.Screen,
	values map[string]string, opts ibmterm.ScreenOpts) (ibmterm.ReadFunc, error) {

	cp := ibmterm.CodepageFor(opts)
	rows, cols := ibmterm.ScreenSize(opts)
	// A plain Write keeps the screen that the terminal shows now. It is
	// not correct when that screen has a different size, or when the
	// operator pressed Clear (the screen is empty and can be the default
	// screen). Then erase the screen.
	clear := !opts.NoClear || d.cleared || rows != d.curRows || cols != d.curCols
	fm, err := showScreenInternal(screen, values, opts.CursorRow,
		opts.CursorCol, conn, clear, d, rows, cols, cp)
	if err != nil {
		return nil, err
	}
	d.curRows, d.curCols, d.cleared = rows, cols, false
	if opts.NoResponse {
		return nil, nil
	}
	return func() (ibmterm.Response, error) {
		return readResponse(conn, fm, d, cols, cp)
	}, nil
}

// showScreenInternal builds the data stream for screen on a screen of rows
// and cols and sends it: an Erase/Write (Erase/Write Alternate if the
// screen is not the default screen of dev) and the cursor at crow, ccol if
// clear is true, else a plain Write that keeps modified data tags. It
// returns the writable fields' buffer addresses mapped to their names, for
// reading the response.
func showScreenInternal(screen ibmterm.Screen, values map[string]string,
	crow, ccol int, conn net.Conn, clear bool, dev *deviceInfo,
	rows, cols int, cp ibmterm.Codepage) (fieldmap, error) {

	var b bytes.Buffer
	var fm = make(fieldmap) // field buffer positions -> name

	if clear {
		if rows != dev.defRows || cols != dev.defCols {
			b.WriteByte(0x7e) // Erase/Write Alternate to terminal
		} else {
			b.WriteByte(0xf5) // Erase/Write to terminal
		}
	} else {
		b.WriteByte(0xf1) // Write to terminal
	}
	if clear {
		b.WriteByte(0xc3) // WCC = Reset, Unlock Keyboard, Reset MDT
	} else {
		// Don't clear modified data tag if we're not clearing the screen;
		// we still want the client to send any data a user has modified
		// in fields.
		b.WriteByte(0xc2) // WCC = Reset, Unlock Keyboard (*no* reset MDT)
	}

	// Build the commands for each field on the screen
	for _, fld := range screen {
		if fld.Row < 0 || fld.Row > rows-1 || fld.Col < 0 || fld.Col > cols-1 {
			// Invalid field position
			continue
		}

		b.Write(sba(fld.Row, fld.Col, cols))
		if !fld.PositionOnly {
			b.Write(buildField(fld))
		}

		// Use fld.Content, unless the field is named and appears in the
		// value map.
		content := fld.Content
		if fld.Name != "" {
			if val, ok := values[fld.Name]; ok {
				content = val
			}
		}
		// Encoded text is telnet-escaped: a code page may map a character
		// (a C1 control in text from a user, say) to 0xFF, which would
		// otherwise end the record or start a telnet command.
		if fld.Raw != nil {
			b.Write(telnetEscape(fld.Raw))
		} else if content != "" {
			b.Write(telnetEscape(cp.Encode(content)))
		}

		// If a writable field, add it to the field map. We add 1 to bufaddr
		// to make the value match the reported position (I'm guessing it's
		// because we get the position of the field's first input position,
		// not the position of the field attribute byte).
		if fld.Write {
			bufaddr := fld.Row*cols + fld.Col
			fm[bufaddr+1] = fld.Name
		}
	}

	// If we cleared the screen, set the cursor position to the
	// caller-provided coordinates.
	if clear {
		// Set cursor position. Correct out-of-bounds values to 0.
		if crow < 0 || crow > rows-1 {
			crow = 0
		}
		if ccol < 0 || ccol > cols-1 {
			ccol = 0
		}
		b.Write(ic(crow, ccol, cols))
	}

	b.Write([]byte{0xff, 0xef}) // Telnet IAC EOR

	// Now write the datastream to the writer, returning any potential error.
	debugf("sending datastream: %x\n", b.Bytes())
	if _, err := conn.Write(b.Bytes()); err != nil {
		return nil, err
	}

	return fm, nil
}

// sba is the "set buffer address" 3270 command.
func sba(row, col, cols int) []byte {
	result := make([]byte, 1, 3)
	result[0] = 0x11 // SBA
	result = append(result, getpos(row, col, cols)...)
	return result
}

// buildField will return either an sf or sfe command depending for the
// field, or an sa if only setting attributes.
func buildField(f ibmterm.Field) []byte {
	var buf bytes.Buffer

	if f.AttributeOnly {
		buf.WriteByte(0x28) // sa - "set attribute"
		// We will always set both highlighting and color bytes
		buf.WriteByte(0x41)
		buf.WriteByte(byte(f.Highlighting))
		buf.WriteByte(0x28) // sa - "set attribute"
		buf.WriteByte(0x42)
		buf.WriteByte(byte(f.Color))
		if f.CharSet != 0 || f.DefaultCharSet {
			buf.WriteByte(0x28) // sa - "set attribute"
			buf.WriteByte(0x43)
			buf.WriteByte(f.CharSet)
		}
		return buf.Bytes()
	}

	if f.Color == ibmterm.DefaultColor && f.Highlighting == ibmterm.DefaultHighlight &&
		f.CharSet == 0 {
		// this is a traditional field, issue a normal sf command
		buf.WriteByte(0x1d) // sf - "start field"
		buf.WriteByte(sfAttribute(f.Write, f.Intense, f.Hidden, f.Autoskip,
			f.NumericOnly))
		return buf.Bytes()
	}

	// Otherwise, this needs an extended attribute field
	buf.WriteByte(0x29)     // sfe - "start field extended"
	var paramCount byte = 1 // we will always have the basic field attribute
	if f.Color != ibmterm.DefaultColor {
		paramCount++
	}
	if f.Highlighting != ibmterm.DefaultHighlight {
		paramCount++
	}
	if f.CharSet != 0 {
		paramCount++
	}
	buf.WriteByte(paramCount)

	// Write the basic field attribute
	buf.WriteByte(0xc0)
	buf.WriteByte(sfAttribute(f.Write, f.Intense, f.Hidden, f.Autoskip,
		f.NumericOnly))

	// Write the highlighting attribute
	if f.Highlighting != ibmterm.DefaultHighlight {
		buf.WriteByte(0x41)
		buf.WriteByte(byte(f.Highlighting))
	}

	// Write the color attribute
	if f.Color != ibmterm.DefaultColor {
		buf.WriteByte(0x42)
		buf.WriteByte(byte(f.Color))
	}

	// Write the character set attribute
	if f.CharSet != 0 {
		buf.WriteByte(0x43)
		buf.WriteByte(f.CharSet)
	}

	return telnetEscape(buf.Bytes())
}

// sfAttribute builds the attribute byte for the "start field" 3270 command
func sfAttribute(write, intense, hidden, skip, numeric bool) byte {
	var attribute byte
	if !write {
		attribute |= 1 << 5 // set "bit 2"
		if skip {
			attribute |= 1 << 4 // set "bit 3"
		}
	} else {
		// The MDT bit -- we always want writable field values returned,
		// even if unchanged
		attribute |= 1 // set "bit 7"
		if numeric {
			attribute |= 1 << 4 // set "bit 3"
		}
	}
	if intense {
		attribute |= 1 << 3 // set "bit 4"
	}
	if hidden {
		attribute |= 1 << 3 // set "bit 4"
		attribute |= 1 << 2 // set "bit 5"
	}
	// Fill in top 2 bits with appropriate values
	attribute = codes[attribute]
	return attribute
}

// ic is the "insert cursor" 3270 command. This function will include the
// appropriate SBA command.
func ic(row, col, cols int) []byte {
	result := make([]byte, 0, 3)
	result = append(result, sba(row, col, cols)...)
	result = append(result, 0x13) // IC
	return result
}

// getpos translates row and col to buffer address control characters.
func getpos(row, col, cols int) []byte {
	address := row*cols + col

	// Use 12-bit addressing if the buffer address fits in 12 bits
	if address < 1<<12 {
		hi := (address & 0xfc0) >> 6
		lo := address & 0x3f
		return []byte{codes[hi], codes[lo]}
	}

	// Otherwise, use 14-bit addressing. The library limits terminal size to
	// fit within 14-bit addressing, because 16-bit addressing would require
	// us to track state that the current API design doesn't lend itself to.
	// Someday, perhaps in a v2 library version, we'll support absurdly large
	// terminal sizes. But for now, 14 bits is as big as we can go.
	hi := (address & 0x3f00) >> 8
	lo := address & 0xff

	// It's possible the low byte is 0xff, in which case we need to telnet-
	// escape it.
	if lo == 0xff {
		return []byte{byte(hi), 0xff, byte(lo)}
	}

	return []byte{byte(hi), byte(lo)}
}
