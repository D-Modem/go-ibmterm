// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn3270

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"

	ibmterm "github.com/D-Modem/go-ibmterm"
)

// readerConn is a net.Conn whose reads come from a fixed byte slice and
// whose writes are dropped.
type readerConn struct{ r *bytes.Reader }

// newReaderConn returns a readerConn that reads b.
func newReaderConn(b []byte) *readerConn { return &readerConn{bytes.NewReader(b)} }

// Read reads from the fixed bytes.
func (c *readerConn) Read(p []byte) (int, error) { return c.r.Read(p) }

// Write drops p.
func (c *readerConn) Write(p []byte) (int, error) { return len(p), nil }

// Close does nothing.
func (c *readerConn) Close() error { return nil }

// LocalAddr returns an empty address.
func (c *readerConn) LocalAddr() net.Addr { return &net.TCPAddr{} }

// RemoteAddr returns an empty address.
func (c *readerConn) RemoteAddr() net.Addr { return &net.TCPAddr{} }

// SetDeadline does nothing.
func (c *readerConn) SetDeadline(time.Time) error { return nil }

// SetReadDeadline does nothing.
func (c *readerConn) SetReadDeadline(time.Time) error { return nil }

// SetWriteDeadline does nothing.
func (c *readerConn) SetWriteDeadline(time.Time) error { return nil }

// runWithin fails the test if fn does not return within a few seconds.
func runWithin(t testing.TB, data []byte, fn func()) {
	t.Helper()
	done := make(chan struct{})
	go func() { defer close(done); fn() }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatalf("no return on input % x", data)
	}
}

// TestGetCodepageIDShortDescriptor checks that a Character Sets reply with
// a descriptor length below 3 gives no code page and returns.
func TestGetCodepageIDShortDescriptor(t *testing.T) {
	inputs := [][]byte{
		{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x00},
		{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x00, 0x00, 0x00, 0x25},
		{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x01},
		{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x01, 0x00, 0x00, 0x25},
		{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x02, 0x00, 0x25},
	}
	for _, in := range inputs {
		runWithin(t, in, func() {
			cpid, ge := getCodepageID(in)
			if cpid != 0 || ge {
				t.Errorf("getCodepageID(% x) = %d, %v; want 0, false", in, cpid, ge)
			}
		})
	}
}

// TestGetCodepageIDValid checks that a normal Character Sets reply still
// gives its code page and the graphic escape flag.
func TestGetCodepageIDValid(t *testing.T) {
	in := []byte{0x81, 0x85, 0x82, 0, 7, 12, 0, 0, 0, 0, 7,
		0, 0x10, 0, 0, 0x25, 0, 0x25,
		1, 0x00, 0, 0, 0x01, 0x01, 0x36}
	cpid, ge := getCodepageID(in)
	if cpid != 37 || !ge {
		t.Errorf("getCodepageID = %d, %v; want 37, true", cpid, ge)
	}
}

// FuzzGetCodepageID checks that getCodepageID neither panics nor hangs on
// any input.
func FuzzGetCodepageID(f *testing.F) {
	f.Add([]byte{0x81, 0x85, 0x82, 0, 7, 12, 0, 0, 0, 0, 7, 0, 0x10, 0, 0, 0x25, 0, 0x25})
	f.Add([]byte{0x81, 0x85, 0x32, 0x30, 0x30, 0x30, 0x30, 0x20, 0x00, 0x00, 0x00})
	f.Fuzz(func(t *testing.T, data []byte) {
		runWithin(t, data, func() { getCodepageID(data) })
	})
}

// TestReadFieldsTooLong checks that readFields stops with ErrRecordTooLong
// when the client sends field data with no end of record.
func TestReadFieldsTooLong(t *testing.T) {
	in := []byte{0x11, 0x40, 0x50}
	in = append(in, bytes.Repeat([]byte{0xc1}, maxRecord+10)...)
	in = append(in, 0xff, 0xef)
	_, err := readFields(newReaderConn(in), fieldmap{16: "a"}, 80, ibmterm.Codepage037())
	if !errors.Is(err, ErrRecordTooLong) {
		t.Fatalf("readFields error = %v; want ErrRecordTooLong", err)
	}
}

// TestReadFieldsNormal checks that readFields still reads a short field
// stream.
func TestReadFieldsNormal(t *testing.T) {
	cp := ibmterm.Codepage037()
	in := append([]byte{0x11, 0x40, 0x50}, cp.Encode("hello")...)
	in = append(in, 0xff, 0xef)
	v, err := readFields(newReaderConn(in), fieldmap{16: "a"}, 80, cp)
	if err != nil || v["a"] != "hello" {
		t.Fatalf("readFields = %v, %v", v, err)
	}
}
