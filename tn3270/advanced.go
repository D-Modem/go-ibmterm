// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors

package tn3270

import (
	"errors"
	"fmt"
	"net"
	"os"
	"time"
)

// This file is the Advanced graphics protocol of IBM Personal
// Communications (PCOMM): the Native graphics (Object Picture and its
// friends) in a "10 13" envelope, after a Destination/Origin field. See
// docs/advanced-graphics.md. The protocol comes from a study of the PCOMM
// 5.9 DLLs. Nobody has tried it on a live session yet: it is experimental.
//
// A server cannot yet tell if a client is set to Advanced mode, so nothing
// here looks for it. A server uses Advanced mode only when its operator
// says so.

// AdvancedDOID is the Destination/Origin ID that the Advanced session uses
// unless the caller sets another. It is the display port (0003) of the
// Port query reply (B3) that PCOMM sends. This value is an estimate.
const AdvancedDOID uint16 = 0x0003

// AdvancedMaxMessage is the most bytes of one Advanced message: the 10 13
// header and every field after it. The WSF command and the
// Destination/Origin field are not counted. PCOMM reads a message into a
// buffer of this size.
const AdvancedMaxMessage = 0xe00

// AdvancedMaxSegment is the most bytes of drawing orders in one graphics
// segment in Advanced mode. Give it as PictureOptions.MaxSegment.
const AdvancedMaxSegment = 0xfc00

// The Advanced header's flags (byte 9, host to client).
const (
	advEndPicture byte = 0x40 // finish the picture; no acknowledgement
	advRepaint    byte = 0x08 // repaint after this message; no acknowledgement
	advNoAck      byte = 0x04 // no acknowledgement
)

// advHeaderLen is the length of the 10 13 header, its length included.
const advHeaderLen = 15

// advFieldHeader is the length of an Object Picture field's header, its
// length included: LL LL 0F 10 PID flags 00.
const advFieldHeader = 7

// The names of the DDM files that tell the client what to do with the
// data that Transfer sends.
const (
	DDMSavePIF = "PCXFD001" // save the picture as a GDDM PIF file
	DDMPrint   = "PCXFD002" // print the picture
)

var (
	// ErrAdvancedRejected is the error when the client refuses a message
	// with an Exception/Status field (0F22).
	ErrAdvancedRejected = errors.New("tn3270: the client rejected the Advanced graphics message")
	// ErrAdvancedProtocol is the error when a reply is not as the
	// Advanced protocol says.
	ErrAdvancedProtocol = errors.New("tn3270: Advanced graphics protocol error")
	// ErrAdvancedInterrupted is the error when the client sends an AID
	// that is not a structured field (for example, the user pressed a key)
	// while the server waits for a reply.
	ErrAdvancedInterrupted = errors.New("tn3270: a key came while waiting for the Advanced graphics reply")
	// ErrAdvancedTimeout is the error when no reply comes in time. The
	// client is possibly not in Advanced mode.
	ErrAdvancedTimeout = errors.New("tn3270: no Advanced graphics reply")
)

// DDMError is the error when the client refuses a DDM request (the save
// or print of a picture). Code is the client's error code: 0x0100 unknown
// name, 0x0200 already open or not open, 0x4000 cancelled, 0x4700 write not
// complete, 0x6000 not supported.
type DDMError struct {
	Verb byte   // 0x00 Open, 0x47 Insert, 0x41 Close
	Code uint16 // the client's error code
}

// Error gives the DDM verb and the error code in words.
func (e *DDMError) Error() string {
	return fmt.Sprintf("tn3270: DDM request %02X refused, code %04X", e.Verb, e.Code)
}

// Advanced is an Advanced graphics session on a TN3270 connection. Make it
// with NewAdvanced. Do not use it from two goroutines at the same time.
type Advanced struct {
	conn net.Conn

	// DOID is the Destination/Origin ID (AdvancedDOID if 0).
	DOID uint16
	// Extended sets the extended mode bit (byte 6, 0x08) in each header.
	Extended bool
	// NoAck asks the client not to acknowledge each message of a
	// picture. With NoAck false, the server waits for an acknowledgement
	// after each message but the last.
	NoAck bool
	// Timeout is how long to wait for a reply (10 seconds if 0).
	Timeout time.Duration

	corr    byte
	seq     byte
	status  uint16
	replies map[byte][][]byte
}

// NewAdvanced returns an Advanced graphics session on conn, a connection
// that NegotiateTelnet set up. It sends nothing.
func NewAdvanced(conn net.Conn) *Advanced {
	return &Advanced{conn: conn, DOID: AdvancedDOID, corr: 0x21}
}

// Status is the status word of the last reply of the client: 0 if all was
// correct, 0x0100 if the client found a bad sequence number and started
// again with the number that the server sent.
func (a *Advanced) Status() uint16 { return a.status }

// timeout is the time to wait for a reply.
func (a *Advanced) timeout() time.Duration {
	if a.Timeout <= 0 {
		return 10 * time.Second
	}
	return a.Timeout
}

// doid is the Destination/Origin ID to use.
func (a *Advanced) doid() uint16 {
	if a.DOID == 0 {
		return AdvancedDOID
	}
	return a.DOID
}

// header is the next 10 13 header, from its ID on, with flags in byte 9.
// It adds one to the sequence number.
func (a *Advanced) header(flags byte) []byte {
	a.seq++
	b6 := byte(0x02)
	if a.Extended {
		b6 |= 0x08
	}
	return []byte{0x10, 0x13, 0x00, 0x00, b6, 0x08, 0x01, flags, 0x00, a.corr, a.seq, 0x00, 0x00}
}

// messageSize is the length of a message with these fields: the header,
// and each field with its length.
func messageSize(fields [][]byte) int {
	n := advHeaderLen
	for _, f := range fields {
		n += len(f) + 2
	}
	return n
}

// send sends one Advanced message: WSF, the Destination/Origin field, the
// header with flags, and the fields (each from its ID on).
func (a *Advanced) send(flags byte, fields ...[]byte) error {
	if n := messageSize(fields); n > AdvancedMaxMessage {
		return fmt.Errorf("tn3270: Advanced graphics message of %d bytes, the most is %d", n, AdvancedMaxMessage)
	}
	d := a.doid()
	do := []byte{0x0f, 0x02, 0x00, 0x00, byte(d >> 8), byte(d)}
	return WriteStructuredFields(a.conn, append([][]byte{do, a.header(flags)}, fields...)...)
}

// exchange sends one message and reads the reply. It returns the reply's
// fields after its header (each with its length).
func (a *Advanced) exchange(flags byte, fields ...[]byte) ([]byte, error) {
	if err := a.send(flags, fields...); err != nil {
		return nil, err
	}
	return a.readReply()
}

// readReply reads the client's next Advanced reply: AID 88, the
// Destination/Origin field, and the 10 13 header. It skips structured
// field replies without a Destination/Origin field. It returns the reply
// fields after the header.
func (a *Advanced) readReply() ([]byte, error) {
	for {
		rec, err := ReadRecord(a.conn, a.timeout())
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				return nil, ErrAdvancedTimeout
			}
			return nil, err
		}
		if len(rec) == 0 {
			continue
		}
		if rec[0] != byte(aidQueryResponse) {
			return nil, ErrAdvancedInterrupted
		}
		body, ok := a.unwrap(rec[1:])
		if !ok {
			continue // not ours
		}
		return a.parseReply(body)
	}
}

// unwrap removes the Destination/Origin field from the start of an
// inbound record (after the AID). It returns false if the record does not
// have one, or if it is for a different ID.
func (a *Advanced) unwrap(b []byte) ([]byte, bool) {
	if len(b) < 8 || b[0] != 0x00 || b[1] != 0x08 || b[2] != 0x0f || b[3] != 0x02 {
		return nil, false
	}
	if uint16(b[6])<<8|uint16(b[7]) != a.doid() {
		return nil, false
	}
	return b[8:], true
}

// parseReply checks a reply's 10 13 header against the message sent, and
// takes the client's correlator and status. It returns the fields after
// the header.
func (a *Advanced) parseReply(b []byte) ([]byte, error) {
	if len(b) >= 4 && b[2] == 0x0f && b[3] == 0x22 {
		return nil, fmt.Errorf("%w: % X", ErrAdvancedRejected, b)
	}
	if len(b) < advHeaderLen || b[2] != 0x10 || b[3] != 0x13 {
		return nil, fmt.Errorf("%w: no 10 13 header: % X", ErrAdvancedProtocol, b)
	}
	if b[12] != a.seq {
		return nil, fmt.Errorf("%w: reply to sequence %02X, sent %02X", ErrAdvancedProtocol, b[12], a.seq)
	}
	if b[11] != 0 {
		a.corr = b[11] // the client can pick its own correlator
	}
	a.status = uint16(b[13]) | uint16(b[14])<<8 // little-endian
	if b[9]&0x80 != 0 {
		return nil, nil // header only
	}
	return b[advHeaderLen:], nil
}

// ackFlags is the flags of a message that is not the last of a picture.
func (a *Advanced) ackFlags() byte {
	if a.NoAck {
		return advNoAck
	}
	return 0
}

// Query asks the client for its Advanced query replies (Read Partition,
// Query, in the envelope) and keeps them. It returns
// ErrAdvancedTimeout if no reply comes: the client is possibly not set to
// Advanced mode.
func (a *Advanced) Query() error {
	fields, err := a.exchange(0, []byte{0x01, 0xff, 0x02})
	if err != nil {
		return err
	}
	a.replies = map[byte][][]byte{}
	for len(fields) >= 4 {
		l := int(fields[0])<<8 | int(fields[1])
		if l < 4 || l > len(fields) {
			return fmt.Errorf("%w: bad query reply length %d", ErrAdvancedProtocol, l)
		}
		if fields[2] == 0x81 {
			q := fields[3]
			a.replies[q] = append(a.replies[q], append([]byte(nil), fields[3:l]...))
		}
		fields = fields[l:]
	}
	return nil
}

// QueryReply is the client's first Advanced query reply with QCODE q, from
// the QCODE on; nil if it sent none or Query was not called.
func (a *Advanced) QueryReply(q byte) []byte {
	if r := a.replies[q]; len(r) > 0 {
		return r[0]
	}
	return nil
}

// QueryReplies is every Advanced query reply with QCODE q (the client
// sends some, such as Port, more than once), each from the QCODE on.
func (a *Advanced) QueryReplies(q byte) [][]byte {
	return a.replies[q]
}

// Ports is the port IDs in the client's Port query replies (B3), in the
// order received. The display is usually port 0003. Use one as DOID.
func (a *Advanced) Ports() []uint16 {
	var out []uint16
	for _, r := range a.replies[0xb3] {
		if len(r) >= 3 {
			out = append(out, uint16(r[1])<<8|uint16(r[2]))
		}
	}
	return out
}

// GraphicColors is the client's graphics colors from its Advanced Graphic
// Color query reply (B4), or the 8 base colors if it sent none.
func (a *Advanced) GraphicColors() Palette {
	if p, ok := parseGraphicColors(a.QueryReply(0xb4)); ok {
		return p
	}
	out := Palette{}
	for i, c := range basePalette {
		out[i] = c
	}
	return out
}

// Reset sends Erase/Reset (03): each graphics instance of the session
// starts again.
func (a *Advanced) Reset() error {
	return a.message(a.ackFlags(), []byte{0x03, 0x00})
}

// message sends one message and, if flags ask for an acknowledgement,
// reads it.
func (a *Advanced) message(flags byte, fields ...[]byte) error {
	if flags&(advEndPicture|advRepaint|advNoAck) != 0 {
		return a.send(flags, fields...)
	}
	_, err := a.exchange(flags, fields...)
	return err
}

// ClearField is an Object Control structured field (0F11) that clears the
// graphics (control 0A), from its ID on. Put it in front of a picture's
// fields to draw on a clear window.
func ClearField() []byte {
	return []byte{0x0f, 0x11, 0x00, 0xc0, 0x00,
		0x30, 0x0c, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00,
		0x0a, 0x00}
}

// SplitPictureFields cuts each Object Picture field (0F10, from its ID on)
// that holds a whole element and is too long for one message into
// pieces: first (flags 80), middle (00) and last (40). Each piece fits in a
// message with the header. It returns the other fields as they are.
func SplitPictureFields(fields ...[]byte) ([][]byte, error) {
	room := AdvancedMaxMessage - advHeaderLen - advFieldHeader
	var out [][]byte
	for _, f := range fields {
		if len(f) < 5 || f[0] != 0x0f || f[1] != 0x10 {
			if messageSize([][]byte{f}) > AdvancedMaxMessage {
				return nil, fmt.Errorf("tn3270: structured field %02X%02X of %d bytes is too long for Advanced mode", f[0], f[1], len(f))
			}
			out = append(out, f)
			continue
		}
		elem := f[5:]
		if len(elem) >= 10 && elem[0] == 0x70 {
			if n := int(elem[8])<<8 | int(elem[9]); n > AdvancedMaxSegment {
				return nil, fmt.Errorf("tn3270: segment of %d bytes; the most in Advanced mode is %d (set PictureOptions.MaxSegment)", n, AdvancedMaxSegment)
			}
		}
		if len(elem) <= room {
			out = append(out, f)
			continue
		}
		if f[3] != 0xc0 {
			return nil, errors.New("tn3270: can only split an Object Picture that holds a whole element (flags C0)")
		}
		for i := 0; i < len(elem); i += room {
			j := min2(i+room, len(elem))
			flags := byte(0x00)
			switch {
			case i == 0:
				flags = 0x80
			case j == len(elem):
				flags = 0x40
			}
			piece := append([]byte{0x0f, 0x10, f[2], flags, f[4]}, elem[i:j]...)
			out = append(out, piece)
		}
	}
	return out, nil
}

// packMessages puts fields into as few messages as it can, in order, each
// message at most AdvancedMaxMessage bytes.
func packMessages(fields [][]byte) [][][]byte {
	var msgs [][][]byte
	var cur [][]byte
	for _, f := range fields {
		if len(cur) > 0 && messageSize(append(cur, f)) > AdvancedMaxMessage {
			msgs = append(msgs, cur)
			cur = nil
		}
		cur = append(cur, f)
	}
	if len(cur) > 0 {
		msgs = append(msgs, cur)
	}
	return msgs
}

// SendPicture sends structured fields (from their ID on: Object Picture
// fields from ImagePictures, Object Control, Object Data) in as few
// messages as it can. It cuts long pictures with SplitPictureFields. The
// last message asks the client to repaint. Unless NoAck is true, it waits
// for an acknowledgement of each message before the last.
func (a *Advanced) SendPicture(fields ...[]byte) error {
	split, err := SplitPictureFields(fields...)
	if err != nil {
		return err
	}
	msgs := packMessages(split)
	for i, m := range msgs {
		flags := a.ackFlags()
		if i == len(msgs)-1 {
			flags = advRepaint
		}
		if err := a.message(flags, m...); err != nil {
			return err
		}
	}
	return nil
}

// ddmReply finds the reply to DDM verb in a reply's fields. It returns a
// *DDMError if the client refused the request, and the bytes after the
// verb if not.
func ddmReply(fields []byte, verb byte) ([]byte, error) {
	for len(fields) >= 4 {
		l := int(fields[0])<<8 | int(fields[1])
		if l < 4 || l > len(fields) {
			break
		}
		f := fields[:l]
		fields = fields[l:]
		if f[2] != 0xd0 || f[3] != verb {
			continue
		}
		if len(f) >= 9 && f[4] == 0x08 {
			return nil, &DDMError{Verb: verb, Code: uint16(f[7])<<8 | uint16(f[8])}
		}
		return f[4:], nil
	}
	return nil, fmt.Errorf("%w: no reply to DDM request %02X", ErrAdvancedProtocol, verb)
}

// Transfer sends data to the client as the DDM file name: DDMSavePIF to
// save it as a GDDM PIF file, DDMPrint to print it. It opens the file,
// sends the data in as many inserts as it needs, and closes the file. Data
// is the bytes that a GDDM host sends for a picture; which form the client
// expects is not known for certain.
func (a *Advanced) Transfer(name string, data []byte) error {
	if len(name) > 8 {
		return errors.New("tn3270: DDM file name longer than 8")
	}
	open := make([]byte, 2+24+8)
	open[0], open[1] = 0xd0, 0x00
	copy(open[26:], fmt.Sprintf("%-8s", name)) // ASCII, at offset 28 with the length
	r, err := a.exchange(0, open)
	if err != nil {
		return err
	}
	if _, err := ddmReply(r, 0x00); err != nil {
		return err
	}
	// Insert: D0 47 04 C0 80 61 NN NN data, NN NN the data's length + 5
	room := AdvancedMaxMessage - advHeaderLen - 2 - 8
	for i := 0; i < len(data) || i == 0; i += room {
		j := min2(i+room, len(data))
		n := j - i + 5
		ins := append([]byte{0xd0, 0x47, 0x04, 0xc0, 0x80, 0x61, byte(n >> 8), byte(n)}, data[i:j]...)
		r, err := a.exchange(0, ins)
		if err != nil {
			return err
		}
		if _, err := ddmReply(r, 0x47); err != nil {
			return err
		}
		if j == len(data) {
			break
		}
	}
	r, err = a.exchange(0, []byte{0xd0, 0x41, 0x12})
	if err != nil {
		return err
	}
	_, err = ddmReply(r, 0x41)
	return err
}
