// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn5250

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"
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

// TestReadEventSkipsCommands checks that readEvent skips a long run of
// telnet commands with no effect (IAC NOP) and returns the data after it.
func TestReadEventSkipsCommands(t *testing.T) {
	in := bytes.Repeat([]byte{tnIAC, 241}, 1<<20)
	in = append(in, 'x')
	ev, err := readEvent(newReaderConn(in))
	if err != nil || ev.kind != evData || ev.data != 'x' {
		t.Fatalf("readEvent = %+v, %v; want data 'x'", ev, err)
	}
}

// TestReadRecordTooLong checks that readRecord stops with ErrRecordTooLong
// when the client sends more than maxRecord bytes with no end of record.
func TestReadRecordTooLong(t *testing.T) {
	in := bytes.Repeat([]byte{0x40}, maxRecord+10)
	in = append(in, tnIAC, tnEOR)
	if _, err := readRecord(newReaderConn(in)); !errors.Is(err, ErrRecordTooLong) {
		t.Fatalf("readRecord error = %v; want ErrRecordTooLong", err)
	}
}

// TestReadRecordMax checks that readRecord accepts a record of exactly
// maxRecord bytes.
func TestReadRecordMax(t *testing.T) {
	in := bytes.Repeat([]byte{0x40}, maxRecord)
	in = append(in, tnIAC, tnEOR)
	rec, err := readRecord(newReaderConn(in))
	if err != nil || len(rec) != maxRecord {
		t.Fatalf("readRecord = %d bytes, %v", len(rec), err)
	}
}
