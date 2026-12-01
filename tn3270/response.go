// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2020 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package tn3270

import (
	"bytes"
	"net"

	"github.com/D-Modem/go-ibmterm"
)

// aid is a 3270 attention identifier byte.
type aid byte

// The 3270 AID bytes.
const (
	aidNone          aid = 0x60
	aidEnter         aid = 0x7D
	aidPA1           aid = 0x6C
	aidPA2           aid = 0x6E
	aidPA3           aid = 0x6B
	aidClear         aid = 0x6D
	aidQueryResponse aid = 0x88
)

// pfAIDs are the AID bytes of PF1 to PF24, in sequence.
var pfAIDs = [24]aid{
	0xF1, 0xF2, 0xF3, 0xF4, 0xF5, 0xF6, 0xF7, 0xF8, 0xF9, 0x7A, 0x7B, 0x7C,
	0xC1, 0xC2, 0xC3, 0xC4, 0xC5, 0xC6, 0xC7, 0xC8, 0xC9, 0x4A, 0x4B, 0x4C,
}

// key changes a 3270 AID byte to its ibmterm.Key.
func (a aid) key() ibmterm.Key {
	switch a {
	case aidEnter:
		return ibmterm.KeyEnter
	case aidPA1:
		return ibmterm.KeyPA1
	case aidPA2:
		return ibmterm.KeyPA2
	case aidPA3:
		return ibmterm.KeyPA3
	case aidClear:
		return ibmterm.KeyClear
	}
	for i, p := range pfAIDs {
		if p == a {
			return ibmterm.FKey(i + 1)
		}
	}
	return ibmterm.KeyNone
}

// readResponse reads the client's response to a screen: the AID and, unless it
// is Clear or a PA key, the cursor position and the values of the fields in fm.
// The screen is cols wide. Field data is decoded with cp (the default
// codepage if nil). The Clear key is kept in dev (if not nil): the next
// write must erase the screen.
func readResponse(c net.Conn, fm fieldmap, dev *deviceInfo, cols int,
	cp ibmterm.Codepage) (ibmterm.Response, error) {

	var r ibmterm.Response
	a, err := readAID(c)
	if err != nil {
		return r, err
	}
	r.Key = a.key()

	// Clear and the PA keys send only the AID.
	// TODO: actually, we should consume the 0xffef, but that will
	// currently get taken care of in our next AID search.
	if a == aidClear || a == aidPA1 || a == aidPA2 || a == aidPA3 {
		if a == aidClear && dev != nil {
			dev.cleared = true
		}
		return r, nil
	}

	row, col, _, err := readPosition(c, cols)
	if err != nil {
		return r, err
	}
	r.Col = col
	r.Row = row

	var fieldValues map[string]string
	if fieldValues, err = readFields(c, fm, cols, cp); err != nil {
		return r, err
	}

	r.Values = fieldValues

	return r, nil
}

// readAID reads and discards bytes until it finds a valid AID byte, and returns
// it.
func readAID(c net.Conn) (aid, error) {
	for {
		b, valid, _, err := telnetRead(c, false)
		if !valid && err != nil {
			return aidNone, err
		}
		if (b == 0x60) || (b >= 0x6b && b <= 0x6e) ||
			(b >= 0x7a && b <= 0x7d) || (b >= 0x4a && b <= 0x4c) ||
			(b >= 0xf1 && b <= 0xf9) || (b >= 0xc1 && b <= 0xc9) {
			// We found a valid AID
			debugf("Got AID byte: %x\n", b)
			return aid(b), nil
		}
		// Consume non-AID bytes continuing loop
		debugf("Got non-AID byte: %x\n", b)
	}
}

// readPosition reads a 2-byte buffer address and returns it, along with the row
// and column it is on a screen cols wide.
func readPosition(c net.Conn, cols int) (row, col, addr int, err error) {
	raw := make([]byte, 2)

	// Read two bytes
	for i := 0; i < 2; i++ {
		b, _, _, err := telnetRead(c, false)
		if err != nil {
			return 0, 0, 0, err
		}
		raw[i] = b
	}

	// Decode the raw position
	addr = decodeBufAddr([2]byte{raw[0], raw[1]})
	col = addr % cols
	row = (addr - col) / cols

	debugf("Got position bytes %02x %02x, decoded to %d\n", raw[0], raw[1],
		addr)

	return row, col, addr, nil
}

// readFields reads the modified fields up to the telnet EOR and returns the
// decoded values of those in fm, by name. Each field begins with an SBA order;
// fields not in fm are dropped.
func readFields(c net.Conn, fm fieldmap, cols int,
	cp ibmterm.Codepage) (map[string]string, error) {

	var infield bool
	var fieldpos int
	var fieldval bytes.Buffer
	var values = make(map[string]string)
	var total int

	// consume bytes until we get 0xffef
	for {
		// Read a byte
		b, _, eor, err := telnetRead(c, true)
		if err != nil {
			return nil, err
		}

		// Stop when the client sends more than any screen can hold.
		total++
		if total > maxRecord {
			return nil, ErrRecordTooLong
		}

		// Check for end of data stream (0xffef)
		if eor {
			// Finish the current field
			if infield {
				value := cp.Decode(fieldval.Bytes())
				debugf("Field %d: %s\n", fieldpos, value)
				handleField(fieldpos, value, fm, values)
			}

			return values, nil
		}

		// No? Check for start-of-field
		if b == 0x11 {
			// Finish the previous field, if necessary
			if infield {
				value := cp.Decode(fieldval.Bytes())
				debugf("Field %d: %s\n", fieldpos, value)
				handleField(fieldpos, value, fm, values)
			}
			// Start a new field
			infield = true
			fieldval = bytes.Buffer{}
			fieldpos = 0

			if _, _, fieldpos, err = readPosition(c, cols); err != nil {
				return nil, err
			}
			continue
		}

		// Consume all other bytes as field contents if we're in a field
		if !infield {
			debugf("Got unexpected byte while processing fields: %02x\n", b)
			continue
		}
		fieldval.WriteByte(b)
	}
}

// handleField stores value in values under the name fm gives the field at
// buffer address addr. It returns false if fm has no field there.
func handleField(addr int, value string, fm fieldmap, values map[string]string) bool {
	name, ok := fm[addr]

	// Field is not present in the fieldmap
	if !ok {
		return false
	}

	// Otherwise, populate the value
	values[name] = value
	return true
}

// decodeBufAddr decodes a raw 2-byte encoded buffer address and returns the
// integer value of the address.
func decodeBufAddr(raw [2]byte) int {
	// 14-bit addressing (binary, its top two bits 0)
	if raw[0]&0xc0 == 0 {
		return int(raw[0])<<8 + int(raw[1])
	}

	// 12-bit addressing
	return int(raw[0]&0x3f)<<6 + int(raw[1]&0x3f)
}
