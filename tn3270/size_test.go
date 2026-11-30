// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn3270

import (
	"io"
	"net"
	"testing"
	"time"

	"github.com/D-Modem/go-ibmterm"
)

// TestModelSizes checks the screen sizes of each 3270 model.
func TestModelSizes(t *testing.T) {
	cases := []struct {
		ttype    string
		model    int
		def, alt ScreenSize
	}{
		{"IBM-3277-1", 1, ScreenSize{12, 40}, ScreenSize{12, 40}},
		{"IBM-3278-1", 1, ScreenSize{12, 80}, ScreenSize{12, 80}},
		{"IBM-3278-2", 2, ScreenSize{24, 80}, ScreenSize{24, 80}},
		{"IBM-3278-2-E", 2, ScreenSize{24, 80}, ScreenSize{24, 80}},
		{"IBM-3279-3-E", 3, ScreenSize{24, 80}, ScreenSize{32, 80}},
		{"ibm-3278-4-e", 4, ScreenSize{24, 80}, ScreenSize{43, 80}},
		{"IBM-3278-5", 5, ScreenSize{24, 80}, ScreenSize{27, 132}},
	}
	for _, c := range cases {
		if m := ModelOf(c.ttype); m != c.model {
			t.Errorf("ModelOf(%q) = %d, want %d", c.ttype, m, c.model)
		}
		def, alt, ok := ModelSizes(c.ttype)
		if !ok || def != c.def || alt != c.alt {
			t.Errorf("ModelSizes(%q) = %v %v %v, want %v %v", c.ttype, def, alt, ok, c.def, c.alt)
		}
	}
	for _, tt := range []string{"IBM-DYNAMIC", "IBM-3278-6", "IBM-3477-FC", "xterm", ""} {
		if _, _, ok := ModelSizes(tt); ok || ModelOf(tt) != 0 {
			t.Errorf("ModelSizes(%q) has a size", tt)
		}
	}
}

// TestImplicitPartition checks the parse of the Implicit Partition query
// reply that x3270 sends for a model 4.
func TestImplicitPartition(t *testing.T) {
	r := []byte{0xa6, 0, 0, 0x0b, 0x01, 0x00, 0, 0x50, 0, 0x18, 0, 0x50, 0, 0x2b}
	def, alt, ok := getImplicitPartition(r)
	if !ok || def != (ScreenSize{24, 80}) || alt != (ScreenSize{43, 80}) {
		t.Errorf("got %v %v %v", def, alt, ok)
	}
	// a cell size parameter (0x02) first, then the sizes
	r2 := []byte{0xa6, 0, 0, 0x04, 0x02, 9, 12, 0x0b, 0x01, 0x00, 0, 0x84, 0, 0x1b, 0, 0x84, 0, 0x1b}
	if _, alt, ok := getImplicitPartition(r2); !ok || alt != (ScreenSize{27, 132}) {
		t.Errorf("after another parameter: got %v %v", alt, ok)
	}
	for _, bad := range [][]byte{nil, {0xa6}, {0xa6, 0, 0, 0x0b, 0x01}, {0xa6, 0, 0, 0x00},
		{0xa6, 0, 0, 0x0b, 0x01, 0, 0, 0, 0, 0, 0, 0, 0, 0}} {
		if _, _, ok := getImplicitPartition(bad); ok {
			t.Errorf("%x: got a size", bad)
		}
	}
	// a screen too large for 14-bit addresses loses rows
	big := []byte{0xa6, 0, 0, 0x0b, 0x01, 0x00, 0, 0x50, 0, 0x18, 0, 0xc8, 0, 0xc8}
	if _, alt, ok := getImplicitPartition(big); !ok || alt.Rows*alt.Cols >= maxCells || alt.Cols != 200 {
		t.Errorf("200x200: got %v %v", alt, ok)
	}
}

// TestResolveSizes checks which source gives the screen sizes.
func TestResolveSizes(t *testing.T) {
	ip := []byte{0xa6, 0, 0, 0x0b, 0x01, 0x00, 0, 0x50, 0, 0x18, 0, 0x50, 0, 0x2b}
	ua := func(cols, rows byte) []byte {
		return []byte{0x81, 0x01, 0x00, 0, cols, 0, rows, 0x01, 0, 0x0a, 0x02, 0xe5, 0, 0x02, 0, 0x6f, 0x09, 0x0c, 0x0d, 0x70}
	}
	cases := []struct {
		name     string
		ttype    string
		replies  map[byte][]byte
		def, alt ScreenSize
	}{
		{"model only", "IBM-3278-5-E", nil, ScreenSize{24, 80}, ScreenSize{27, 132}},
		{"unknown", "IBM-DYNAMIC", nil, ScreenSize{24, 80}, ScreenSize{24, 80}},
		{"implicit partition wins", "IBM-3278-2-E", map[byte][]byte{0xa6: ip, 0x81: ua(80, 24)},
			ScreenSize{24, 80}, ScreenSize{43, 80}},
		{"usable area", "IBM-DYNAMIC", map[byte][]byte{0x81: ua(100, 40)}, ScreenSize{24, 80}, ScreenSize{40, 100}},
		{"small usable area", "IBM-DYNAMIC", map[byte][]byte{0x81: ua(64, 16)}, ScreenSize{16, 64}, ScreenSize{16, 64}},
		{"bad usable area", "IBM-3278-3", map[byte][]byte{0x81: {0x81, 1}}, ScreenSize{24, 80}, ScreenSize{32, 80}},
	}
	for _, c := range cases {
		def, alt := resolveSizes(c.ttype, c.replies)
		if def != c.def || alt != c.alt {
			t.Errorf("%s: got %v %v, want %v %v", c.name, def, alt, c.def, c.alt)
		}
	}
}

// writeAndCapture calls WriteScreen with opts on one end of a pipe and
// returns the record that the other end got. If key is not 0, the client
// then answers with that AID and its read function is called.
func writeAndCapture(t *testing.T, d *deviceInfo, opts ibmterm.ScreenOpts, key byte) []byte {
	t.Helper()
	srv, cli := net.Pipe()
	defer srv.Close()
	defer cli.Close()
	opts.Terminal = d
	opts.NoResponse = key == 0
	got := make(chan []byte, 1)
	go func() {
		buf := make([]byte, 4096)
		var rec []byte
		for {
			n, err := cli.Read(buf)
			rec = append(rec, buf[:n]...)
			if err != nil || (len(rec) >= 2 && rec[len(rec)-2] == 0xff && rec[len(rec)-1] == 0xef) {
				break
			}
		}
		got <- rec
		if key != 0 {
			cli.Write([]byte{key, 0xff, 0xef})
		}
	}()
	scr := ibmterm.Screen{{Row: 0, Col: 0, Content: "X"}}
	read, err := d.WriteScreen(srv, scr, nil, opts)
	if err != nil {
		t.Fatal(err)
	}
	rec := <-got
	if read != nil {
		srv.SetReadDeadline(time.Now().Add(2 * time.Second))
		if _, err := read(); err != nil && err != io.EOF {
			t.Fatal(err)
		}
	}
	return rec
}

// TestWriteScreenSizes checks the write command for the default and the
// alternate screens, and that NoClear erases the screen after Clear or
// after a change of size.
func TestWriteScreenSizes(t *testing.T) {
	const ew, ewa, w = 0xf5, 0x7e, 0xf1

	m2 := newDeviceInfo("IBM-3278-2-E", nil)
	if c := writeAndCapture(t, m2, ibmterm.ScreenOpts{}, 0)[0]; c != ew {
		t.Errorf("model 2: command %x, want Erase/Write", c)
	}

	m4 := newDeviceInfo("IBM-3278-4-E", nil)
	if r, c := m4.DefaultSize(); r != 24 || c != 80 || m4.Model() != 4 {
		t.Errorf("model 4: default %dx%d model %d", r, c, m4.Model())
	}
	if c := writeAndCapture(t, m4, ibmterm.ScreenOpts{}, 0)[0]; c != ewa {
		t.Errorf("model 4: command %x, want Erase/Write Alternate", c)
	}
	if c := writeAndCapture(t, m4, ibmterm.ScreenOpts{NoClear: true}, 0)[0]; c != w {
		t.Errorf("model 4, NoClear: command %x, want Write", c)
	}
	// the default screen: Erase/Write, also with NoClear (a change of size)
	if c := writeAndCapture(t, m4, ibmterm.ScreenOpts{DefaultScreen: true, NoClear: true}, 0)[0]; c != ew {
		t.Errorf("model 4, default screen: command %x, want Erase/Write", c)
	}
	if r, c := ibmterm.ScreenSize(ibmterm.ScreenOpts{Terminal: m4, DefaultScreen: true}); r != 24 || c != 80 {
		t.Errorf("ScreenSize of the default screen: %dx%d", r, c)
	}
	// back to the alternate screen, then the operator presses Clear: the
	// next NoClear write erases the screen
	writeAndCapture(t, m4, ibmterm.ScreenOpts{}, byte(aidClear))
	if !m4.cleared {
		t.Fatal("Clear is not kept")
	}
	if c := writeAndCapture(t, m4, ibmterm.ScreenOpts{NoClear: true}, 0)[0]; c != ewa {
		t.Errorf("NoClear after Clear: command %x, want Erase/Write Alternate", c)
	}
	if m4.cleared {
		t.Error("Clear is kept after the write")
	}
}
