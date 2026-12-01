// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

package tn5250

import (
	"errors"
	"net"
	"time"
)

// Telnet commands and options (RFC 854, RFC 855, RFC 856, RFC 885,
// RFC 1091, RFC 1572).
const (
	tnSE   = 240
	tnSB   = 250
	tnWILL = 251
	tnWONT = 252
	tnDO   = 253
	tnDONT = 254
	tnIAC  = 255
	tnEOR  = 239

	optBinary     = 0
	optTermType   = 24
	optEOR        = 25
	optNewEnviron = 39

	ttIS   = 0
	ttSEND = 1

	envIS      = 0
	envSEND    = 1
	envVAR     = 0
	envVALUE   = 1
	envESC     = 2
	envUSERVAR = 3
)

// errTimeout is the error when the client does not answer in time.
var errTimeout = errors.New("tn5250: no answer from the client")

// event is one item that the client sent: a byte of data, a command with
// an option (WILL, WONT, DO, DONT), a subnegotiation, or the end of a
// record.
type event struct {
	data   byte   // the data byte, when kind is evData
	kind   int    // evData, evOption, evSub or evEOR
	cmd    byte   // WILL, WONT, DO or DONT, when kind is evOption
	opt    byte   // the option, when kind is evOption or evSub
	params []byte // the subnegotiation bytes after the option
}

// The kinds of event.
const (
	evData = iota
	evOption
	evSub
	evEOR
)

// maxSub is the largest subnegotiation that the reader keeps.
const maxSub = 4096

// maxRecord is the longest record that readRecord accepts. The GDS header
// gives the record length in 2 bytes, so no 5250 record is longer.
const maxRecord = 0xffff

// ErrRecordTooLong is the error when the client sends more than maxRecord
// bytes before the end of a record.
var ErrRecordTooLong = errors.New("tn5250: record too long")

// readEvent reads the next event from conn. It reads one byte at a time,
// so that nothing stays in a buffer between calls.
func readEvent(conn net.Conn) (event, error) {
	var one [1]byte
	next := func() (byte, error) {
		for {
			n, err := conn.Read(one[:])
			if n == 1 {
				return one[0], nil
			}
			if err != nil {
				return 0, err
			}
		}
	}

	// Other commands (NOP, GA, and others) have no effect here, so the
	// loop reads on.
	for {
		b, err := next()
		if err != nil {
			return event{}, err
		}
		if b != tnIAC {
			return event{kind: evData, data: b}, nil
		}
		c, err := next()
		if err != nil {
			return event{}, err
		}
		switch c {
		case tnIAC:
			return event{kind: evData, data: tnIAC}, nil
		case tnEOR:
			return event{kind: evEOR}, nil
		case tnWILL, tnWONT, tnDO, tnDONT:
			o, err := next()
			if err != nil {
				return event{}, err
			}
			return event{kind: evOption, cmd: c, opt: o}, nil
		case tnSB:
			o, err := next()
			if err != nil {
				return event{}, err
			}
			var p []byte
			for {
				x, err := next()
				if err != nil {
					return event{}, err
				}
				if x == tnIAC {
					y, err := next()
					if err != nil {
						return event{}, err
					}
					if y == tnSE {
						return event{kind: evSub, opt: o, params: p}, nil
					}
					x = y // IAC IAC is one 0xFF
				}
				if len(p) < maxSub {
					p = append(p, x)
				}
			}
		}
	}
}

// escape doubles each 0xFF (IAC) in b.
func escape(b []byte) []byte {
	out := make([]byte, 0, len(b)+8)
	for _, x := range b {
		out = append(out, x)
		if x == tnIAC {
			out = append(out, tnIAC)
		}
	}
	return out
}

// readRecord reads one record to IAC EOR. It answers the option requests
// that come before or in the record (see negotiator.answer) and ignores
// subnegotiations.
func readRecord(conn net.Conn) ([]byte, error) {
	var rec []byte
	for {
		ev, err := readEvent(conn)
		if err != nil {
			return nil, err
		}
		switch ev.kind {
		case evData:
			if len(rec) >= maxRecord {
				return nil, ErrRecordTooLong
			}
			rec = append(rec, ev.data)
		case evEOR:
			return rec, nil
		case evOption:
			answerLate(conn, ev)
		}
	}
}

// answerLate answers an option request that comes after the negotiation:
// it agrees to the options of TN5250 and refuses the others. It does not
// answer a request for a mode that is already in effect.
func answerLate(conn net.Conn, ev event) {
	ok := ev.opt == optBinary || ev.opt == optEOR || ev.opt == optTermType
	switch ev.cmd {
	case tnDO:
		if !ok {
			conn.Write([]byte{tnIAC, tnWONT, ev.opt})
		}
	case tnWILL:
		if !ok {
			conn.Write([]byte{tnIAC, tnDONT, ev.opt})
		}
	}
}

// negotiator does the telnet negotiation of TN5250 (RFC 1205, RFC 2877).
type negotiator struct {
	conn net.Conn

	// The state of each option on each side: true when it is on.
	him, us map[byte]bool
	// The options for which an answer has come.
	himKnown, usKnown map[byte]bool
	// The requests that were sent and that have no answer.
	askedHim, askedUs map[byte]bool

	termType string
	environ  map[string]string
	gotEnv   bool
}

// newNegotiator makes a negotiator for conn.
func newNegotiator(conn net.Conn) *negotiator {
	return &negotiator{conn: conn,
		him: map[byte]bool{}, us: map[byte]bool{},
		himKnown: map[byte]bool{}, usKnown: map[byte]bool{},
		askedHim: map[byte]bool{}, askedUs: map[byte]bool{},
		environ: map[string]string{}}
}

// doHim asks the client to turn on opt (DO opt).
func (n *negotiator) doHim(opt byte) error {
	if n.him[opt] || n.askedHim[opt] {
		return nil
	}
	n.askedHim[opt] = true
	_, err := n.conn.Write([]byte{tnIAC, tnDO, opt})
	return err
}

// willUs tells the client that the server will turn on opt (WILL opt).
func (n *negotiator) willUs(opt byte) error {
	if n.us[opt] || n.askedUs[opt] {
		return nil
	}
	n.askedUs[opt] = true
	_, err := n.conn.Write([]byte{tnIAC, tnWILL, opt})
	return err
}

// wanted tells if the server wants opt on for TN5250.
func wanted(opt byte, client bool) bool {
	switch opt {
	case optBinary, optEOR:
		return true
	case optTermType, optNewEnviron:
		return client // only the client sends these
	}
	return false
}

// answer handles one event from the client during the negotiation.
func (n *negotiator) answer(ev event) error {
	switch ev.kind {
	case evOption:
		o := ev.opt
		switch ev.cmd {
		case tnWILL:
			n.himKnown[o] = true
			if wanted(o, true) {
				if !n.askedHim[o] && !n.him[o] {
					if _, err := n.conn.Write([]byte{tnIAC, tnDO, o}); err != nil {
						return err
					}
				}
				n.him[o] = true
			} else {
				n.conn.Write([]byte{tnIAC, tnDONT, o})
			}
			delete(n.askedHim, o)
		case tnWONT:
			n.himKnown[o] = true
			if n.him[o] && !n.askedHim[o] {
				n.conn.Write([]byte{tnIAC, tnDONT, o})
			}
			n.him[o] = false
			delete(n.askedHim, o)
		case tnDO:
			n.usKnown[o] = true
			if wanted(o, false) {
				if !n.askedUs[o] && !n.us[o] {
					if _, err := n.conn.Write([]byte{tnIAC, tnWILL, o}); err != nil {
						return err
					}
				}
				n.us[o] = true
			} else {
				n.conn.Write([]byte{tnIAC, tnWONT, o})
			}
			delete(n.askedUs, o)
		case tnDONT:
			n.usKnown[o] = true
			if n.us[o] && !n.askedUs[o] {
				n.conn.Write([]byte{tnIAC, tnWONT, o})
			}
			n.us[o] = false
			delete(n.askedUs, o)
		}
	case evSub:
		switch ev.opt {
		case optTermType:
			if len(ev.params) > 0 && ev.params[0] == ttIS {
				n.termType = string(ev.params[1:])
			}
		case optNewEnviron:
			if len(ev.params) > 0 && ev.params[0] == envIS {
				parseEnviron(ev.params[1:], n.environ)
				n.gotEnv = true
			}
		}
	}
	return nil
}

// waitFor reads events until done returns true, or until the deadline.
// Data bytes during the negotiation have no meaning, and it discards them.
func (n *negotiator) waitFor(d time.Duration, done func() bool) error {
	if done() {
		return nil
	}
	n.conn.SetReadDeadline(time.Now().Add(d))
	defer n.conn.SetReadDeadline(time.Time{})
	for !done() {
		ev, err := readEvent(n.conn)
		if err != nil {
			var ne net.Error
			if errors.As(err, &ne) && ne.Timeout() {
				return errTimeout
			}
			return err
		}
		if err := n.answer(ev); err != nil {
			return err
		}
	}
	return nil
}

// parseEnviron adds the variables of a NEW-ENVIRON IS subnegotiation
// (from the byte after IS) to env. It keeps VAR and USERVAR variables by
// name.
func parseEnviron(p []byte, env map[string]string) {
	var name, value []byte
	inValue, have := false, false
	flush := func() {
		if have && len(name) > 0 {
			env[string(name)] = string(value)
		}
		name, value, inValue, have = nil, nil, false, false
	}
	for i := 0; i < len(p); i++ {
		switch p[i] {
		case envVAR, envUSERVAR:
			flush()
			have = true
		case envVALUE:
			inValue = true
		case envESC:
			if i+1 < len(p) {
				i++
				if inValue {
					value = append(value, p[i])
				} else {
					name = append(name, p[i])
				}
			}
		default:
			if inValue {
				value = append(value, p[i])
			} else {
				name = append(name, p[i])
			}
		}
	}
	flush()
}
