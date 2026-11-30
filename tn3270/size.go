// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn3270

import (
	"regexp"
	"strconv"
	"strings"
)

// A 3270 has two screen sizes:
//
//   - The default screen. Erase/Write and the Clear key use it. On models 2
//     to 5 it is 24x80.
//   - The alternate screen. Erase/Write Alternate uses it. Its size comes
//     from the model, or from the query replies of the client.
//
// The models (GA23-0059, the 3270 Data Stream Programmer's Reference):
//
//	Model 1   12x40 (3277) or 12x80 (3278, 3279)
//	Model 2   24x80
//	Model 3   32x80
//	Model 4   43x80
//	Model 5   27x132
//
// Terminal types with "-E" (for example IBM-3278-4-E) have the same sizes
// as the model without "-E". IBM-DYNAMIC has no fixed size: the client
// tells its size in the query replies.

// ScreenSize is the number of rows and columns of a 3270 screen.
type ScreenSize struct {
	Rows, Cols int
}

// maxCells is the most cells a screen can have: 14-bit buffer addresses.
// The library does not use 16-bit addresses.
const maxCells = 1 << 14

// modelTypeRegex finds the device and the model number in a terminal
// type, for example "3278" and "4" in "IBM-3278-4-E".
var modelTypeRegex = regexp.MustCompile(`^IBM-(\d{4})-(\d)`)

// ModelOf returns the model number (1 to 5) in the terminal type ttype,
// for example 4 for "IBM-3278-4-E". It returns 0 if ttype has no model
// number from 1 to 5, for example for "IBM-DYNAMIC".
func ModelOf(ttype string) int {
	m := modelTypeRegex.FindStringSubmatch(strings.ToUpper(strings.TrimSpace(ttype)))
	if m == nil {
		return 0
	}
	n, _ := strconv.Atoi(m[2])
	if n < 1 || n > 5 {
		return 0
	}
	return n
}

// ModelSizes returns the default and the alternate screen sizes of the
// terminal type ttype, from its model number. ok is false if ttype has no
// model number from 1 to 5.
func ModelSizes(ttype string) (def, alt ScreenSize, ok bool) {
	switch ModelOf(ttype) {
	case 1:
		size := ScreenSize{12, 80}
		if strings.HasPrefix(strings.ToUpper(strings.TrimSpace(ttype)), "IBM-3277") {
			size = ScreenSize{12, 40}
		}
		return size, size, true
	case 2:
		return ScreenSize{24, 80}, ScreenSize{24, 80}, true
	case 3:
		return ScreenSize{24, 80}, ScreenSize{32, 80}, true
	case 4:
		return ScreenSize{24, 80}, ScreenSize{43, 80}, true
	case 5:
		return ScreenSize{24, 80}, ScreenSize{27, 132}, true
	}
	return ScreenSize{}, ScreenSize{}, false
}

// getImplicitPartition reads the default and the alternate screen sizes
// from the Implicit Partition query reply (QCODE 0xA6). buf begins with
// the QCODE. ok is false if buf has no Implicit Partition Sizes parameter.
//
// The reply is: QCODE, 2 reserved bytes, then self-defining parameters.
// Each parameter is a length byte, an ID byte and data. Parameter 0x01
// (Implicit Partition Sizes) is: a reserved byte, the default width and
// height, and the alternate width and height (each 2 bytes, big-endian).
func getImplicitPartition(buf []byte) (def, alt ScreenSize, ok bool) {
	if len(buf) < 3 || buf[0] != 0xa6 {
		return def, alt, false
	}
	for p := buf[3:]; len(p) >= 2; {
		l := int(p[0])
		if l < 2 || l > len(p) {
			return def, alt, false
		}
		if p[1] == 0x01 && l >= 11 {
			def = ScreenSize{Rows: be16(p[5:]), Cols: be16(p[3:])}
			alt = ScreenSize{Rows: be16(p[9:]), Cols: be16(p[7:])}
			if def.Rows == 0 || def.Cols == 0 || alt.Rows == 0 || alt.Cols == 0 {
				return ScreenSize{}, ScreenSize{}, false
			}
			return fitAddressing(def), fitAddressing(alt), true
		}
		p = p[l:]
	}
	return def, alt, false
}

// be16 is the big-endian 2-byte value at the start of b.
func be16(b []byte) int {
	return int(b[0])<<8 | int(b[1])
}

// fitAddressing removes rows from s until the screen fits in 14-bit
// buffer addresses.
func fitAddressing(s ScreenSize) ScreenSize {
	for s.Rows > 1 && s.Rows*s.Cols >= maxCells {
		s.Rows--
	}
	return s
}

// resolveSizes finds the default and the alternate screen sizes of a
// client. The order of the sources is:
//
//  1. The Implicit Partition query reply (0xA6). It gives both sizes.
//  2. The Usable Area query reply (0x81). It gives the alternate size.
//  3. The model number in the terminal type.
//  4. 24x80.
//
// The default screen is never larger than the alternate screen.
func resolveSizes(ttype string, replies map[byte][]byte) (def, alt ScreenSize) {
	if r, ok := replies[0xa6]; ok {
		if d, a, ok := getImplicitPartition(r); ok {
			return smaller(d, a), a
		}
	}
	mdef, malt, hasModel := ModelSizes(ttype)
	if !hasModel {
		mdef, malt = ScreenSize{24, 80}, ScreenSize{24, 80}
	}
	if r, ok := replies[0x81]; ok {
		if rows, cols, err := getUsableArea(append([]byte{0x81}, r...)); err == nil {
			a := ScreenSize{rows, cols}
			return smaller(mdef, a), a
		}
	}
	return mdef, malt
}

// smaller returns d, but with no more rows or columns than a.
func smaller(d, a ScreenSize) ScreenSize {
	if d.Rows > a.Rows {
		d.Rows = a.Rows
	}
	if d.Cols > a.Cols {
		d.Cols = a.Cols
	}
	return d
}
