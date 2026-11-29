// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors

package tn3270

import (
	"bytes"
	"errors"
	"net"
	"testing"
	"time"
)

// fakePC is a client that answers Advanced messages as the protocol study
// says PCOMM does. It records each message it gets (after the
// Destination/Origin field).
type fakePC struct {
	conn     net.Conn
	msgs     [][]byte
	ddmData  []byte
	ddmName  string
	reject   bool // answer with Exception/Status 0F22
	badSeq   bool // answer with the wrong sequence number
	keyFirst bool // send an Enter before the first reply
}

// fixedReplies is the Advanced query replies the fake client sends: the
// fixed ones from the study, two ports and a 16-color B4.
func fixedReplies() []byte {
	b := []byte{0x00, 0x0d, 0x81, 0x9d, 0x00, 0x02, 0x00, 0x00, 0x00, 0x00, 0x03, 0x01, 0x00}
	b4 := []byte{0x00, 0x00, 0x81, 0xb4, 0x00, 0x04, 0x00, 0xff, 0xff, 0x00, 0x10, 0x00, 0x10}
	for i := 0; i < 16; i++ {
		b4 = append(b4, 0x00, byte(i), byte(i*16), byte(i*8), byte(i*4), 0x00)
	}
	b4[1] = byte(len(b4))
	b = append(b, b4...)
	b = append(b, 0x00, 0x11, 0x81, 0xb3, 0x00, 0x03, 0x02, 0x90, 0x09, 0x01, 0x00, 0x03, 0x02, 0x80, 0x00, 0x7f, 0xff)
	b = append(b, 0x00, 0x0f, 0x81, 0xb3, 0x00, 0x07, 0x08, 0x40, 0x07, 0x03, 0x00, 0x01, 0x00, 0x00, 0x1c)
	return b
}

// run answers messages until the connection closes.
func (p *fakePC) run() {
	for {
		rec, err := ReadRecord(p.conn, 5*time.Second)
		if err != nil {
			return
		}
		if len(rec) < 9+15 || rec[0] != 0xf3 || !bytes.Equal(rec[1:5], []byte{0x00, 0x08, 0x0f, 0x02}) {
			continue
		}
		do, m := rec[1:9], rec[9:]
		p.msgs = append(p.msgs, m)
		corr, seq, b9 := m[11], m[12], m[9]
		if p.badSeq {
			seq++
		}
		var body []byte
		for f := m[15:]; len(f) >= 4; {
			l := int(f[0])<<8 | int(f[1])
			sf := f[:l]
			f = f[l:]
			switch {
			case sf[2] == 0x01:
				body = append(body, fixedReplies()...)
			case sf[2] == 0xd0 && sf[3] == 0x00:
				p.ddmName = string(sf[28:36])
				body = append(body, 0x00, 0x05, 0xd0, 0x00, 0x09)
			case sf[2] == 0xd0 && sf[3] == 0x47:
				p.ddmData = append(p.ddmData, sf[10:]...)
				body = append(body, 0x00, 0x0b, 0xd0, 0x47, 0x05, 0x63, 0x06, 0x00, 0x00, 0x00, 0x01)
			case sf[2] == 0xd0 && sf[3] == 0x41:
				body = append(body, 0x00, 0x05, 0xd0, 0x41, 0x09)
			}
		}
		var reply []byte
		switch {
		case p.reject:
			reply = []byte{0x00, 0x0d, 0x0f, 0x22, 0xff, 0x80, 0x00, 0x06, 0x01, 0x00, 0x00, 0x10, 0x03}
		case len(body) > 0:
			reply = append([]byte{0x00, 0x0f, 0x10, 0x13, 0, 0, 0x03, 0x08, 0x01, 0x18, 0, corr, seq, 0, 0}, body...)
		case b9&0x4c == 0:
			reply = []byte{0x00, 0x0f, 0x10, 0x13, 0, 0, 0x03, 0x08, 0x01, 0x98, 0, corr, seq, 0, 0}
		default:
			continue
		}
		if p.keyFirst {
			p.keyFirst = false
			p.conn.Write([]byte{0x7d, 0x40, 0x40, 0xff, 0xef})
		}
		out := append([]byte{0x88}, do...)
		out = append(telnetEscape(append(out, reply...)), 0xff, 0xef)
		p.conn.Write(out)
	}
}

// startPC starts a fake client and returns the server's side.
func startPC(t *testing.T, p *fakePC) (*Advanced, func()) {
	t.Helper()
	srv, cli := net.Pipe()
	p.conn = cli
	done := make(chan struct{})
	go func() { p.run(); close(done) }()
	a := NewAdvanced(srv)
	a.Timeout = 2 * time.Second
	return a, func() { srv.Close(); <-done; cli.Close() }
}

// TestAdvancedQueryBytes checks the query message byte for byte against
// the example of the protocol study.
func TestAdvancedQueryBytes(t *testing.T) {
	srv, cli := net.Pipe()
	defer srv.Close()
	defer cli.Close()
	got := make(chan []byte)
	go func() {
		b := make([]byte, 64)
		n, _ := cli.Read(b)
		got <- b[:n]
	}()
	a := NewAdvanced(srv)
	go a.send(0, []byte{0x01, 0xff, 0x02})
	want := []byte{0xf3, 0x00, 0x08, 0x0f, 0x02, 0x00, 0x00, 0x00, 0x03,
		0x00, 0x0f, 0x10, 0x13, 0x00, 0x00, 0x02, 0x08, 0x01, 0x00, 0x00, 0x21, 0x01, 0x00, 0x00,
		0x00, 0x05, 0x01, 0xff, 0xff, 0x02, 0xff, 0xef} // FF is doubled
	if b := <-got; !bytes.Equal(b, want) {
		t.Errorf("query message\n got % X\nwant % X", b, want)
	}
}

// TestAdvancedQuery checks that Query keeps the replies, the ports and the
// colors.
func TestAdvancedQuery(t *testing.T) {
	p := &fakePC{}
	a, stop := startPC(t, p)
	defer stop()
	if err := a.Query(); err != nil {
		t.Fatal(err)
	}
	if r := a.QueryReply(0x9d); len(r) != 10 || r[0] != 0x9d {
		t.Errorf("9D reply % X", r)
	}
	if ports := a.Ports(); len(ports) != 2 || ports[0] != 3 || ports[1] != 7 {
		t.Errorf("ports %v", ports)
	}
	if n := len(a.QueryReplies(0xb3)); n != 2 {
		t.Errorf("%d B3 replies", n)
	}
	if pal := a.GraphicColors(); len(pal) != 16 || pal[1].R != 16 || pal[1].G != 4 || pal[1].B != 8 {
		t.Errorf("palette %v", pal)
	}
}

// TestAdvancedPicture checks that a long picture is cut into pieces that
// fit in messages, with the right flags and sequence numbers, and that
// the pieces put together are the picture.
func TestAdvancedPicture(t *testing.T) {
	p := &fakePC{}
	a, stop := startPC(t, p)
	rows := make([]string, 200)
	for i := range rows {
		rows[i] = string(bytes.Repeat([]byte("#."), 150))
	}
	sfs, _, err := ImagePictures(0, 0, PictureOptions{MaxSegment: AdvancedMaxSegment}, Bitmap{Color: 0xf7, Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.SendPicture(append([][]byte{ClearField()}, sfs...)...); err != nil {
		t.Fatal(err)
	}
	stop()
	if len(p.msgs) < 3 {
		t.Fatalf("%d messages", len(p.msgs))
	}
	var elem, flags []byte
	for i, m := range p.msgs {
		if len(m) > AdvancedMaxMessage {
			t.Errorf("message %d: %d bytes", i, len(m))
		}
		if m[12] != byte(i+1) {
			t.Errorf("message %d: sequence %d", i, m[12])
		}
		last := i == len(p.msgs)-1
		if want := map[bool]byte{false: 0x00, true: 0x08}[last]; m[9] != want {
			t.Errorf("message %d: flags %02X, want %02X", i, m[9], want)
		}
		for f := m[15:]; len(f) >= 4; {
			l := int(f[0])<<8 | int(f[1])
			sf := f[:l]
			f = f[l:]
			if sf[2] == 0x0f && sf[3] == 0x10 {
				flags = append(flags, sf[5])
				elem = append(elem, sf[7:]...)
			}
		}
	}
	for i, f := range flags {
		want := byte(0x00)
		switch i {
		case 0:
			want = 0x80
		case len(flags) - 1:
			want = 0x40
		}
		if f != want {
			t.Errorf("piece %d: flags %02X, want %02X", i, f, want)
		}
	}
	if !bytes.Equal(elem, sfs[0][5:]) {
		t.Errorf("pieces put together: %d bytes, the picture has %d", len(elem), len(sfs[0])-5)
	}
}

// TestAdvancedSegmentTooLong checks that a segment longer than Advanced
// mode takes is refused.
func TestAdvancedSegmentTooLong(t *testing.T) {
	rows := make([]string, 1000)
	for i := range rows {
		rows[i] = string(bytes.Repeat([]byte("#"), 512))
	}
	sfs, _, err := ImagePictures(0, 0, PictureOptions{}, Bitmap{Color: 0xf7, Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SplitPictureFields(sfs...); err == nil {
		t.Error("a segment over 0xFC00 bytes was taken")
	}
	sfs, _, err = ImagePictures(0, 0, PictureOptions{MaxSegment: AdvancedMaxSegment}, Bitmap{Color: 0xf7, Rows: rows})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := SplitPictureFields(sfs...); err != nil {
		t.Error(err)
	}
}

// TestAdvancedNoAck checks that with NoAck every message but the last has
// flags 04, and the last 08.
func TestAdvancedNoAck(t *testing.T) {
	p := &fakePC{}
	a, stop := startPC(t, p)
	a.NoAck = true
	big := append([]byte{0x0f, 0x10, 0x00, 0xc0, 0x00}, make([]byte, 3*AdvancedMaxMessage)...)
	if err := a.SendPicture(big); err != nil {
		t.Fatal(err)
	}
	time.Sleep(50 * time.Millisecond)
	stop()
	for i, m := range p.msgs {
		want := byte(0x04)
		if i == len(p.msgs)-1 {
			want = 0x08
		}
		if m[9] != want {
			t.Errorf("message %d: flags %02X, want %02X", i, m[9], want)
		}
	}
}

// TestAdvancedTransfer checks the DDM open, inserts and close.
func TestAdvancedTransfer(t *testing.T) {
	p := &fakePC{}
	a, stop := startPC(t, p)
	data := bytes.Repeat([]byte("PIF DATA "), 1000)
	if err := a.Transfer(DDMSavePIF, data); err != nil {
		t.Fatal(err)
	}
	stop()
	if p.ddmName != "PCXFD001" {
		t.Errorf("name %q", p.ddmName)
	}
	if !bytes.Equal(p.ddmData, data) {
		t.Errorf("data: %d bytes, sent %d", len(p.ddmData), len(data))
	}
}

// TestAdvancedErrors checks the rejection, a bad sequence number and a
// key that comes while the server waits.
func TestAdvancedErrors(t *testing.T) {
	for _, c := range []struct {
		pc   fakePC
		want error
	}{
		{fakePC{reject: true}, ErrAdvancedRejected},
		{fakePC{badSeq: true}, ErrAdvancedProtocol},
		{fakePC{keyFirst: true}, ErrAdvancedInterrupted},
	} {
		p := c.pc
		a, stop := startPC(t, &p)
		err := a.Query()
		stop()
		if !errors.Is(err, c.want) {
			t.Errorf("got %v, want %v", err, c.want)
		}
	}
}

// TestDDMReplyError checks that a DDM error reply becomes a DDMError.
func TestDDMReplyError(t *testing.T) {
	_, err := ddmReply([]byte{0x00, 0x09, 0xd0, 0x00, 0x08, 0x69, 0x04, 0x01, 0x00}, 0x00)
	var de *DDMError
	if !errors.As(err, &de) || de.Code != 0x0100 || de.Verb != 0 {
		t.Errorf("got %v", err)
	}
}
