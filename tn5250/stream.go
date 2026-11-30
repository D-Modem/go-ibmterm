// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn5250

import (
	"bytes"
	"net"
	"sort"

	"github.com/D-Modem/go-ibmterm"
)

// The 5250 data stream codes (IBM SA21-9247, 5250 Functions Reference).
const (
	recordType = 0x12a0 // the GDS record type of 5250 records

	// Operation codes of the record header.
	opNoOp       = 0x00
	opInvite     = 0x01
	opOutputOnly = 0x02
	opPutGet     = 0x03

	// Header flags (the first flags byte).
	flagERR = 0x80 // data stream output error
	flagATN = 0x40 // the Attention key
	flagSRQ = 0x04 // the System Request key
	flagTRQ = 0x02 // the Test Request key
	flagHLP = 0x01 // the Help key in the error state

	esc = 0x04 // starts each command

	// Commands.
	cmdClearUnit          = 0x40
	cmdClearUnitAlternate = 0x20
	cmdWriteToDisplay     = 0x11
	cmdReadMDTFields      = 0x52

	// Orders in Write To Display.
	ordSBA = 0x11 // Set Buffer Address: row, column
	ordIC  = 0x13 // Insert Cursor: row, column
	ordSF  = 0x1d // Start of Field

	// Field Format Word, first byte.
	ffwBase    = 0x40 // bits 0 and 1 are 01
	ffwBypass  = 0x20 // the user cannot type in the field
	ffwMDT     = 0x08 // the field is modified
	ffwNumeric = 0x03 // numeric only

	// Control character 2 of Write To Display.
	cc2Unlock = 0x08 // unlock the keyboard, reset the pending AID

	// Display attributes.
	attrNormal     = 0x20
	attrReverse    = 0x01
	attrHigh       = 0x02
	attrUnderscore = 0x04
	attrNonDisplay = 0x27
)

// colorAttrs are the 5250 color attributes of the ibmterm colors, on a
// color display.
var colorAttrs = map[ibmterm.Color]byte{
	ibmterm.Green:     0x20,
	ibmterm.White:     0x22,
	ibmterm.Red:       0x28,
	ibmterm.Turquoise: 0x30,
	ibmterm.Yellow:    0x32,
	ibmterm.Pink:      0x38,
	ibmterm.Blue:      0x3a,
}

// attribute returns the 5250 display attribute of the field f. color is
// true on a color display.
func attribute(f ibmterm.Field, color bool) byte {
	if f.Hidden {
		return attrNonDisplay
	}
	a := byte(attrNormal)
	if color {
		if c, ok := colorAttrs[f.Color]; ok {
			a = c
		} else if f.Intense {
			a = colorAttrs[ibmterm.White]
		}
	} else if f.Intense || (f.Color != ibmterm.DefaultColor && f.Color != ibmterm.Green) {
		a |= attrHigh
	}
	switch f.Highlighting {
	case ibmterm.ReverseVideo:
		a |= attrReverse
	case ibmterm.Underscore:
		a |= attrUnderscore
	case ibmterm.Blink:
		if a == colorAttrs[ibmterm.Red] {
			a = 0x2a // red, blink
		}
	}
	if a&0x07 == 0x07 { // that is a non-display attribute: drop the underscore
		a &^= attrUnderscore
	}
	return a
}

// header returns the 10-byte GDS header of a record with n bytes of data.
func header(n int, flags, opcode byte) []byte {
	l := n + 10
	return []byte{byte(l >> 8), byte(l), recordType >> 8, recordType & 0xff,
		0, 0, 0x04, flags, 0, opcode}
}

// record returns a whole record for the wire: header, data with each 0xFF
// doubled, and IAC EOR.
func record(opcode byte, data []byte) []byte {
	b := append(header(len(data), 0, opcode), data...)
	return append(escape(b), tnIAC, tnEOR)
}

// text returns the EBCDIC bytes of s in cp. A byte under 0x40 is an order or
// an attribute in the 5250 data stream, so text changes it to a space.
func text(s string, cp ibmterm.Codepage) []byte {
	b := cp.Encode(s)
	for i := range b {
		if b[i] < 0x40 {
			b[i] = 0x40
		}
	}
	return b
}

// fieldmap gives the name of each input field by the address (row*cols +
// col, 0-based) of its first data position.
type fieldmap map[int]string

// placed is a field with its address on the screen.
type placed struct {
	f    ibmterm.Field
	addr int
}

// buildScreen returns the commands of a Write To Display of the screen on
// a screen of rows and cols, with the Clear Unit (24x80) or Clear Unit
// Alternate (27x132) first when clear is true, and the map of its input
// fields. unlock unlocks the keyboard.
func (d *deviceInfo) buildScreen(screen ibmterm.Screen, values map[string]string,
	cp ibmterm.Codepage, clear, unlock bool, crow, ccol, rows, cols int) ([]byte, fieldmap) {
	var b bytes.Buffer
	if clear {
		if rows == 24 && cols == 80 {
			b.Write([]byte{esc, cmdClearUnit})
		} else {
			b.Write([]byte{esc, cmdClearUnitAlternate, 0x00})
		}
	}
	cc2 := byte(0)
	if unlock {
		cc2 = cc2Unlock
	}
	b.Write([]byte{esc, cmdWriteToDisplay, 0x00, cc2})

	// The addresses of all the attributes, in sequence: an input field
	// ends at the next attribute.
	var all []placed
	var attrs []int
	for _, f := range screen {
		if f.Row < 0 || f.Row >= rows || f.Col < 0 || f.Col >= cols {
			continue
		}
		p := placed{f, f.Row*cols + f.Col}
		all = append(all, p)
		if !f.PositionOnly && !f.AttributeOnly {
			attrs = append(attrs, p.addr)
		}
	}
	sort.Ints(attrs)
	end := func(addr int) int { // the address of the next attribute
		i := sort.SearchInts(attrs, addr+1)
		if i < len(attrs) {
			return attrs[i]
		}
		return (addr/cols + 1) * cols // the end of the row
	}

	fm := fieldmap{}
	for _, p := range all {
		f := p.f
		content := f.Content
		if f.Name != "" {
			if v, ok := values[f.Name]; ok {
				content = v
			}
		}
		b.Write([]byte{ordSBA, byte(f.Row + 1), byte(f.Col + 1)})
		switch {
		case f.PositionOnly, f.AttributeOnly:
			// Only the text: a 5250 has no Set Attribute order.
		case f.Write:
			n := end(p.addr) - p.addr - 1
			if n < 1 {
				n = 1
			}
			ffw := byte(ffwBase | ffwMDT)
			if f.NumericOnly {
				ffw |= ffwNumeric
			}
			b.Write([]byte{ordSF, ffw, 0x00, attribute(f, d.model.Color),
				byte(n >> 8), byte(n)})
			fm[p.addr+1] = f.Name
			if r := []rune(content); len(r) > n {
				content = string(r[:n])
			}
		default:
			b.WriteByte(attribute(f, d.model.Color))
		}
		if f.Raw == nil && content != "" {
			b.Write(text(content, cp))
		}
	}

	if clear {
		if crow < 0 || crow >= rows {
			crow = 0
		}
		if ccol < 0 || ccol >= cols {
			ccol = 0
		}
		b.Write([]byte{ordIC, byte(crow + 1), byte(ccol + 1)})
	}
	return b.Bytes(), fm
}

// WriteScreen sends the 5250 data stream of the screen (see
// ibmterm.ShowScreenOpts) and returns the function that reads the
// response. The record has a Clear Unit (unless opts.NoClear), a Write To
// Display and (unless opts.NoResponse) a Read MDT Fields.
func (d *deviceInfo) WriteScreen(conn net.Conn, screen ibmterm.Screen,
	values map[string]string, opts ibmterm.ScreenOpts) (ibmterm.ReadFunc, error) {

	cp := ibmterm.CodepageFor(opts)
	rows, cols := ibmterm.ScreenSize(opts)
	// a plain Write To Display keeps the screen; not when its size changes
	clear := !opts.NoClear || (d.curRows != 0 && (rows != d.curRows || cols != d.curCols))
	data, fm := d.buildScreen(screen, values, cp, clear,
		!opts.NoResponse, opts.CursorRow, opts.CursorCol, rows, cols)
	op := byte(opOutputOnly)
	if !opts.NoResponse {
		data = append(data, esc, cmdReadMDTFields, 0x00, 0x00)
		op = opPutGet
	}
	rec := record(op, data)
	ibmterm.Debugf("tn5250: sending %x\n", rec)
	if _, err := conn.Write(rec); err != nil {
		return nil, err
	}
	if clear {
		d.curRows, d.curCols = rows, cols
	}
	if opts.NoResponse {
		return nil, nil
	}
	return func() (ibmterm.Response, error) {
		return d.readResponse(conn, fm, cols, cp)
	}, nil
}
