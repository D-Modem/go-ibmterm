// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn5250

import (
	"errors"
	"net"
	"strings"

	"github.com/D-Modem/go-ibmterm"
)

// ErrBadRecord is the error when the client sends a record that is not a
// 5250 record.
var ErrBadRecord = errors.New("tn5250: bad record from the client")

// aidKeys are the ibmterm keys of the 5250 AID bytes.
var aidKeys = map[byte]ibmterm.Key{
	0xf1: ibmterm.KeyEnter,           // Enter, Record Advance
	0x3f: ibmterm.KeyEnter,           // an Auto Enter field
	0xbd: ibmterm.KeyClear,           // Clear
	0xf3: ibmterm.KeyHelp,            // Help
	0xf4: ibmterm.KeyPageUp,          // Roll Down
	0xf5: ibmterm.KeyPageDown,        // Roll Up
	0xf6: ibmterm.KeyPrint,           // Print
	0xf8: ibmterm.KeyRecordBackspace, // Record Backspace
}

// keyOf returns the ibmterm key of a 5250 AID byte: 0x31 to 0x3C are F1 to
// F12, and 0xB1 to 0xBC are F13 to F24.
func keyOf(aid byte) ibmterm.Key {
	switch {
	case aid >= 0x31 && aid <= 0x3c:
		return ibmterm.FKey(int(aid-0x31) + 1)
	case aid >= 0xb1 && aid <= 0xbc:
		return ibmterm.FKey(int(aid-0xb1) + 13)
	}
	return aidKeys[aid]
}

// parsed is an input record from the client.
type parsed struct {
	key      ibmterm.Key
	row, col int            // the cursor, 0-based
	fields   map[int][]byte // field data by the address of the first data position
}

// parseInput reads an input record (after the telnet layer): the GDS header,
// then the cursor row and column, the AID and the modified fields, each
// with an SBA order. A record with no data and no flags (a
// response to a no-op) gives ok false.
func parseInput(rec []byte, cols int) (p parsed, ok bool, err error) {
	if len(rec) < 10 || int(rec[2])<<8|int(rec[3]) != recordType {
		return p, false, ErrBadRecord
	}
	vl := int(rec[6])
	if vl < 4 || 6+vl > len(rec) {
		return p, false, ErrBadRecord
	}
	flags := rec[7]
	data := rec[6+vl:]

	switch {
	case flags&flagATN != 0:
		return parsed{key: ibmterm.KeyAttn}, true, nil
	case flags&flagSRQ != 0:
		return parsed{key: ibmterm.KeySysReq}, true, nil
	case flags&flagHLP != 0:
		return parsed{key: ibmterm.KeyHelp}, true, nil
	}
	if len(data) < 3 {
		return p, false, nil
	}

	p.row, p.col = int(data[0])-1, int(data[1])-1
	if p.row < 0 {
		p.row = 0
	}
	if p.col < 0 {
		p.col = 0
	}
	p.key = keyOf(data[2])
	p.fields = map[int][]byte{}
	rest := data[3:]
	for len(rest) >= 3 && rest[0] == ordSBA {
		addr := (int(rest[1])-1)*cols + int(rest[2]) - 1
		rest = rest[3:]
		i := 0
		for i < len(rest) && rest[i] != ordSBA {
			i++
		}
		p.fields[addr] = rest[:i]
		rest = rest[i:]
	}
	return p, true, nil
}

// decodeField returns the text of field data: nulls at the end go, and
// other nulls become spaces.
func decodeField(b []byte, cp ibmterm.Codepage) string {
	end := len(b)
	for end > 0 && b[end-1] == 0x00 {
		end--
	}
	c := make([]byte, end)
	for i := 0; i < end; i++ {
		if b[i] == 0x00 {
			c[i] = 0x40
		} else {
			c[i] = b[i]
		}
	}
	return strings.TrimRight(cp.Decode(c), "\x00")
}

// readResponse reads records from the client until one has a key, and
// returns it with the values of the fields in fm.
func (d *deviceInfo) readResponse(conn net.Conn, fm fieldmap,
	cp ibmterm.Codepage) (ibmterm.Response, error) {

	_, cols := d.Size()
	for {
		rec, err := readRecord(conn)
		if err != nil {
			return ibmterm.Response{}, err
		}
		ibmterm.Debugf("tn5250: received %x\n", rec)
		p, ok, err := parseInput(rec, cols)
		if err != nil {
			return ibmterm.Response{}, err
		}
		if !ok {
			continue
		}
		r := ibmterm.Response{Key: p.key, Row: p.row, Col: p.col}
		if len(p.fields) > 0 {
			r.Values = map[string]string{}
			for addr, b := range p.fields {
				if name, ok := fm[addr]; ok {
					r.Values[name] = decodeField(b, cp)
				}
			}
		}
		return r, nil
	}
}
