// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

// Package tn5250 is the IBM 5250 data stream for the ibmterm library: a
// TN5250 server (RFC 1205, RFC 2877, RFC 4777). NegotiateTelnet does the
// telnet negotiation on a new connection and returns a DevInfo, which is an
// ibmterm.Terminal. Programs then show ibmterm screens on it with
// ibmterm.ShowScreenOpts, ibmterm.HandleScreen or ibmterm.RunTransactions.
package tn5250

import (
	"errors"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/D-Modem/go-ibmterm"
)

// ErrNo5250 is the error when the client does not agree to the telnet
// options of TN5250 (TERMINAL-TYPE, END-OF-RECORD and BINARY).
var ErrNo5250 = errors.New("tn5250: the client does not do TN5250")

// ErrUnknownTerminal is the error when the terminal type of the client is
// not a 5250 type (see Is5250).
var ErrUnknownTerminal = errors.New("tn5250: not a 5250 terminal type")

// Model is the data of one 5250 terminal type.
type Model struct {
	Type       string // the telnet terminal type, for example "IBM-3477-FC"
	Rows, Cols int    // the screen size: 24x80 or 27x132
	Color      bool   // true if the terminal shows colors
}

// Models are the 5250 terminal types that the package knows (RFC 1205,
// RFC 2877).
var Models = []Model{
	{"IBM-5251-11", 24, 80, false},
	{"IBM-5291-1", 24, 80, false},
	{"IBM-5292-2", 24, 80, true},
	{"IBM-5555-B01", 24, 80, false},
	{"IBM-5555-C01", 24, 80, true},
	{"IBM-3179-2", 24, 80, true},
	{"IBM-3196-A1", 24, 80, false},
	{"IBM-3180-2", 27, 132, false},
	{"IBM-3477-FC", 27, 132, true},
	{"IBM-3477-FG", 27, 132, false},
	{"IBM-3486-BA", 24, 80, false},
	{"IBM-3487-HA", 24, 80, false},
	{"IBM-3487-HC", 24, 80, true},
}

// ModelOf returns the Model of the terminal type ttype (the case of the
// letters is not important), and false if the type is not a 5250 type.
func ModelOf(ttype string) (Model, bool) {
	t := strings.ToUpper(strings.TrimSpace(ttype))
	for _, m := range Models {
		if m.Type == t {
			return m, true
		}
	}
	return Model{}, false
}

// Is5250 tells if ttype is a 5250 terminal type of Models.
func Is5250(ttype string) bool {
	_, ok := ModelOf(ttype)
	return ok
}

// DevInfo is a connected 5250. It is an ibmterm.Terminal, with the data
// that only TN5250 has.
type DevInfo interface {
	ibmterm.Terminal

	// DeviceName is the device name that the client asked for (the
	// DEVNAME variable of NEW-ENVIRON), or "".
	DeviceName() string

	// Environ returns the NEW-ENVIRON variables of the client, by name
	// (for example "DEVNAME", "KBDTYPE", "CODEPAGE", "CHARSET", "USER").
	// The map is a copy.
	Environ() map[string]string
}

// deviceInfo is the DevInfo of a 5250.
type deviceInfo struct {
	model    Model
	ttype    string
	codepage ibmterm.Codepage
	environ  map[string]string
	curRows  int // the screen of the last clear write; 0 before it
	curCols  int
}

// DefaultSize returns 24, 80: the screen of Clear Unit.
func (d *deviceInfo) DefaultSize() (rows, cols int) { return 24, 80 }

// Kind returns ibmterm.Kind5250.
func (d *deviceInfo) Kind() ibmterm.Kind { return ibmterm.Kind5250 }

// TerminalType returns the terminal type that the client sent.
func (d *deviceInfo) TerminalType() string { return d.ttype }

// Size returns 24, 80 or 27, 132.
func (d *deviceInfo) Size() (rows, cols int) { return d.model.Rows, d.model.Cols }

// Color tells if the terminal shows colors.
func (d *deviceInfo) Color() bool { return d.model.Color }

// Codepage returns the code page of the client: from the CODEPAGE
// variable of NEW-ENVIRON, else CP 037.
func (d *deviceInfo) Codepage() ibmterm.Codepage { return d.codepage }

// DeviceName returns the DEVNAME variable of the client, or "".
func (d *deviceInfo) DeviceName() string { return d.environ["DEVNAME"] }

// Environ returns a copy of the NEW-ENVIRON variables of the client.
func (d *deviceInfo) Environ() map[string]string {
	m := make(map[string]string, len(d.environ))
	for k, v := range d.environ {
		m[k] = v
	}
	return m
}

// NewDevInfo makes a DevInfo for the terminal type ttype with no telnet
// negotiation, for tests and for a connection that was negotiated before.
// env can be nil. It returns ErrUnknownTerminal if ttype is not a 5250
// type.
func NewDevInfo(ttype string, env map[string]string) (DevInfo, error) {
	m, ok := ModelOf(ttype)
	if !ok {
		return nil, ErrUnknownTerminal
	}
	e := map[string]string{}
	for k, v := range env {
		e[k] = v
	}
	cp := ibmterm.Codepage037()
	if id, err := strconv.Atoi(strings.TrimSpace(e["CODEPAGE"])); err == nil {
		if c := ibmterm.CodepageByID(id); c != nil {
			cp = c
		}
	}
	return &deviceInfo{model: m, ttype: ttype, codepage: cp, environ: e}, nil
}

// The times that NegotiateTelnet waits for each answer of the client.
const (
	optionWait  = 5 * time.Second
	environWait = 2 * time.Second
)

// NegotiateTelnet does the telnet negotiation of TN5250 on a new
// connection: TERMINAL-TYPE, NEW-ENVIRON (if the client has it),
// END-OF-RECORD and BINARY in the two directions. It returns ErrNo5250 if
// the client refuses an option that TN5250 must have, and
// ErrUnknownTerminal (with the DevInfo nil) if the terminal type is not a
// 5250 type.
func NegotiateTelnet(conn net.Conn) (DevInfo, error) {
	n := newNegotiator(conn)

	if err := n.doHim(optTermType); err != nil {
		return nil, err
	}
	if err := n.doHim(optNewEnviron); err != nil {
		return nil, err
	}
	err := n.waitFor(optionWait, func() bool {
		return n.himKnown[optTermType] && n.himKnown[optNewEnviron]
	})
	if err != nil && !(errors.Is(err, errTimeout) && n.himKnown[optTermType]) {
		if errors.Is(err, errTimeout) {
			return nil, ErrNo5250
		}
		return nil, err
	}
	if !n.him[optTermType] {
		return nil, ErrNo5250
	}

	// NEW-ENVIRON (RFC 1572, RFC 2877): ask for all the variables.
	if n.him[optNewEnviron] {
		if _, err := conn.Write([]byte{tnIAC, tnSB, optNewEnviron, envSEND,
			envVAR, envUSERVAR, tnIAC, tnSE}); err != nil {
			return nil, err
		}
		if err := n.waitFor(environWait, func() bool { return n.gotEnv }); err != nil &&
			!errors.Is(err, errTimeout) {
			return nil, err
		}
	}

	// The terminal type.
	if _, err := conn.Write([]byte{tnIAC, tnSB, optTermType, ttSEND,
		tnIAC, tnSE}); err != nil {
		return nil, err
	}
	if err := n.waitFor(optionWait, func() bool { return n.termType != "" }); err != nil {
		if errors.Is(err, errTimeout) {
			return nil, ErrNo5250
		}
		return nil, err
	}

	if !Is5250(n.termType) {
		return nil, ErrUnknownTerminal
	}

	// END-OF-RECORD and BINARY, in the two directions.
	for _, o := range []byte{optEOR, optBinary} {
		if err := n.doHim(o); err != nil {
			return nil, err
		}
		if err := n.willUs(o); err != nil {
			return nil, err
		}
	}
	err = n.waitFor(optionWait, func() bool {
		return n.himKnown[optEOR] && n.himKnown[optBinary] &&
			n.usKnown[optEOR] && n.usKnown[optBinary]
	})
	if err != nil {
		if errors.Is(err, errTimeout) {
			return nil, ErrNo5250
		}
		return nil, err
	}
	if !(n.him[optEOR] && n.him[optBinary] && n.us[optEOR] && n.us[optBinary]) {
		return nil, ErrNo5250
	}

	return NewDevInfo(n.termType, n.environ)
}
