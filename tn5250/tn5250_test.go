// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn5250

import (
	"bytes"
	"net"
	"testing"
	"time"

	"github.com/D-Modem/go-ibmterm"
)

// fakeClient is the client side of a TN5250 negotiation: it agrees to all
// the options, sends ttype and the NEW-ENVIRON variables in env.
func fakeClient(t *testing.T, c net.Conn, ttype string, env map[string]string) {
	t.Helper()
	for {
		ev, err := readEvent(c)
		if err != nil {
			return
		}
		switch ev.kind {
		case evOption:
			switch ev.cmd {
			case tnDO:
				c.Write([]byte{tnIAC, tnWILL, ev.opt})
			case tnWILL:
				c.Write([]byte{tnIAC, tnDO, ev.opt})
			}
		case evSub:
			switch ev.opt {
			case optTermType:
				out := append([]byte{tnIAC, tnSB, optTermType, ttIS}, ttype...)
				c.Write(append(out, tnIAC, tnSE))
				if ttype != "" && !Is5250(ttype) {
					return
				}
			case optNewEnviron:
				out := []byte{tnIAC, tnSB, optNewEnviron, envIS}
				for k, v := range env {
					out = append(out, envUSERVAR)
					out = append(out, k...)
					out = append(out, envVALUE)
					out = append(out, v...)
				}
				c.Write(append(out, tnIAC, tnSE))
			}
		}
		if ev.kind == evOption && ev.cmd == tnWILL && ev.opt == optBinary {
			return // the last request of the server
		}
	}
}

// tcpPair returns the two ends of a loopback TCP connection. The tests do
// not use net.Pipe, because a pipe has no buffer and the two sides of the
// negotiation write at the same time.
func tcpPair(t *testing.T) (srv, cli net.Conn) {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ch := make(chan net.Conn, 1)
	go func() {
		c, _ := l.Accept()
		ch <- c
	}()
	cli, err = net.Dial("tcp", l.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	srv = <-ch
	t.Cleanup(func() { srv.Close(); cli.Close() })
	return srv, cli
}

// negotiate runs NegotiateTelnet against fakeClient.
func negotiate(t *testing.T, ttype string, env map[string]string) (DevInfo, net.Conn, net.Conn, error) {
	t.Helper()
	srv, cli := tcpPair(t)
	done := make(chan struct{})
	go func() { fakeClient(t, cli, ttype, env); close(done) }()
	d, err := NegotiateTelnet(srv)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("the fake client did not stop")
	}
	return d, srv, cli, err
}

// TestNegotiate: the terminal type gives the size and colors, and
// NEW-ENVIRON gives the device name and the code page.
func TestNegotiate(t *testing.T) {
	d, _, _, err := negotiate(t, "IBM-3477-FC",
		map[string]string{"DEVNAME": "QPADEV0001", "CODEPAGE": "285"})
	if err != nil {
		t.Fatal(err)
	}
	if r, c := d.Size(); r != 27 || c != 132 {
		t.Errorf("size %dx%d, want 27x132", r, c)
	}
	if !d.Color() || d.Kind() != ibmterm.Kind5250 {
		t.Errorf("color %v kind %v", d.Color(), d.Kind())
	}
	if d.DeviceName() != "QPADEV0001" || d.Codepage().ID() != "285" {
		t.Errorf("device %q code page %q", d.DeviceName(), d.Codepage().ID())
	}

	d, _, _, err = negotiate(t, "IBM-5251-11", nil)
	if err != nil {
		t.Fatal(err)
	}
	if r, c := d.Size(); r != 24 || c != 80 || d.Color() {
		t.Errorf("5251: %dx%d color %v", r, c, d.Color())
	}
	if d.Codepage().ID() != "037" {
		t.Errorf("default code page %q, want 037", d.Codepage().ID())
	}

	if _, _, _, err := negotiate(t, "IBM-3278-2", nil); err != ErrUnknownTerminal {
		t.Errorf("3278: %v, want ErrUnknownTerminal", err)
	}
}

// TestAttribute: colors, intensity and highlights become 5250 attributes.
func TestAttribute(t *testing.T) {
	for _, c := range []struct {
		f     ibmterm.Field
		color bool
		want  byte
	}{
		{ibmterm.Field{}, true, 0x20},
		{ibmterm.Field{Intense: true}, true, 0x22},
		{ibmterm.Field{Color: ibmterm.Blue}, true, 0x3a},
		{ibmterm.Field{Color: ibmterm.Pink, Highlighting: ibmterm.Underscore}, true, 0x3c},
		{ibmterm.Field{Color: ibmterm.White, Highlighting: ibmterm.ReverseVideo}, true, 0x23},
		{ibmterm.Field{Color: ibmterm.White, Highlighting: ibmterm.Underscore}, true, 0x26},
		{ibmterm.Field{Hidden: true, Color: ibmterm.Red}, true, 0x27},
		{ibmterm.Field{Color: ibmterm.Red}, false, 0x22},
		{ibmterm.Field{Color: ibmterm.Green, Highlighting: ibmterm.Underscore}, false, 0x24},
	} {
		if got := attribute(c.f, c.color); got != c.want {
			t.Errorf("%+v color %v: %#x, want %#x", c.f, c.color, got, c.want)
		}
	}
}

// TestBuildScreen: text is an attribute and EBCDIC, an input field is an SF
// order with its length to the next attribute, and the cursor is an IC.
func TestBuildScreen(t *testing.T) {
	d, _ := NewDevInfo("IBM-3179-2", nil)
	scr := ibmterm.Screen{
		{Row: 0, Col: 0, Content: "Hi", Color: ibmterm.White},
		{Row: 1, Col: 4, Write: true, Name: "name"},
		{Row: 1, Col: 15},
	}
	got, fm := d.(*deviceInfo).buildScreen(scr, nil, ibmterm.Codepage037(), true, true, 1, 5, 24, 80)
	want := []byte{esc, cmdClearUnit, esc, cmdWriteToDisplay, 0x00, cc2Unlock,
		ordSBA, 1, 1, 0x22, 0xc8, 0x89, // "Hi"
		ordSBA, 2, 5, ordSF, 0x48, 0x00, 0x20, 0x00, 10,
		ordSBA, 2, 16, 0x20,
		ordIC, 2, 6}
	if !bytes.Equal(got, want) {
		t.Errorf("stream\n got %x\nwant %x", got, want)
	}
	if fm[85] != "name" {
		t.Errorf("field map %v", fm)
	}

	wide, _ := NewDevInfo("IBM-3477-FC", nil)
	got, _ = wide.(*deviceInfo).buildScreen(nil, nil, ibmterm.Codepage037(), true, false, 0, 0, 27, 132)
	if !bytes.HasPrefix(got, []byte{esc, cmdClearUnitAlternate, 0x00}) {
		t.Errorf("27x132 starts %x, want Clear Unit Alternate", got)
	}
}

// TestShowScreen: a screen goes out as one Put/Get record and the response
// gives the key, the cursor and the field values.
func TestShowScreen(t *testing.T) {
	d, _ := NewDevInfo("IBM-3179-2", nil)
	srv, cli := tcpPair(t)

	scr := ibmterm.Screen{
		{Row: 2, Col: 1, Write: true, Name: "user"},
		{Row: 2, Col: 12},
		{Row: 3, Col: 1, Write: true, Name: "pass", Hidden: true},
		{Row: 3, Col: 12},
	}
	go func() {
		rec, err := readRecord(cli)
		if err != nil || len(rec) < 10 || rec[9] != opPutGet ||
			!bytes.HasSuffix(rec, []byte{esc, cmdReadMDTFields, 0, 0}) {
			t.Errorf("record %x %v", rec, err)
			return
		}
		cp := ibmterm.Codepage037()
		in := []byte{3, 3, 0xf1, ordSBA, 3, 3}
		in = append(in, cp.Encode("sydney")...)
		in = append(in, ordSBA, 4, 3)
		in = append(in, cp.Encode("se")...)
		in = append(in, 0x00, 0x00)
		cli.Write(append(escape(append(header(len(in), 0, opPutGet), in...)), tnIAC, tnEOR))
	}()
	resp, err := ibmterm.ShowScreenOpts(scr, nil, srv, ibmterm.ScreenOpts{Terminal: d})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Key != ibmterm.KeyEnter || resp.Row != 2 || resp.Col != 2 {
		t.Errorf("key %v at %d,%d", resp.Key, resp.Row, resp.Col)
	}
	if resp.Values["user"] != "sydney" || resp.Values["pass"] != "se" {
		t.Errorf("values %q", resp.Values)
	}
}

// TestKeys: the AID bytes and header flags become ibmterm keys.
func TestKeys(t *testing.T) {
	for aid, want := range map[byte]ibmterm.Key{0x31: ibmterm.KeyF1, 0x3c: ibmterm.KeyF12,
		0xb1: ibmterm.KeyF13, 0xbc: ibmterm.KeyF24, 0xf4: ibmterm.KeyPageUp,
		0xf5: ibmterm.KeyPageDown, 0xbd: ibmterm.KeyClear} {
		if got := keyOf(aid); got != want {
			t.Errorf("AID %#x: %v, want %v", aid, got, want)
		}
	}
	rec := header(0, flagATN, opNoOp)
	if p, ok, err := parseInput(rec, 80); err != nil || !ok || p.key != ibmterm.KeyAttn {
		t.Errorf("attention: %+v %v %v", p, ok, err)
	}
	if _, _, err := parseInput([]byte{0, 10, 0, 0, 0, 0, 4, 0, 0, 0}, 80); err != ErrBadRecord {
		t.Errorf("bad record type: %v", err)
	}
}

// TestEnviron: VAR and USERVAR variables, with ESC.
func TestEnviron(t *testing.T) {
	env := map[string]string{}
	parseEnviron([]byte{envVAR, 'U', 'S', 'E', 'R', envVALUE, 'S', 'Y', 'D',
		envUSERVAR, 'K', 'B', 'D', 'T', 'Y', 'P', 'E', envVALUE, 'U', 'S', 'B',
		envUSERVAR, 'X', envVALUE, envESC, envVAR}, env)
	if env["USER"] != "SYD" || env["KBDTYPE"] != "USB" || env["X"] != "\x00" {
		t.Errorf("env %q", env)
	}
}
