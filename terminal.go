// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

// Package ibmterm is a library to write servers for IBM block-mode
// terminals: the 3270 (TN3270) and the 5250 (TN5250). A program builds a
// Screen from fields and shows it with ShowScreenOpts, HandleScreen or
// RunTransactions. The Terminal from tn3270.NegotiateTelnet or
// tn5250.NegotiateTelnet changes the Screen into the data stream of its
// terminal type, so the program does not need to know which type it
// serves.
package ibmterm

import (
	"errors"
	"net"
)

// Kind is the type of block-mode terminal: a 3270 or a 5250.
type Kind int

// The terminal kinds.
const (
	Kind3270 Kind = 3270 // an IBM 3270 (TN3270)
	Kind5250 Kind = 5250 // an IBM 5250 (TN5250)
)

// String returns "3270" or "5250".
func (k Kind) String() string {
	switch k {
	case Kind3270:
		return "3270"
	case Kind5250:
		return "5250"
	}
	return "unknown"
}

// ErrNoTerminal is the error when a function gets a nil Terminal.
var ErrNoTerminal = errors.New("ibmterm: no terminal")

// ReadFunc reads the response of the client to a screen that
// Terminal.WriteScreen sent.
type ReadFunc func() (Response, error)

// Terminal is a connected block-mode terminal. The tn3270 and tn5250
// packages make the Terminal after the telnet negotiation.
type Terminal interface {
	// Kind tells if the terminal is a 3270 or a 5250.
	Kind() Kind

	// TerminalType is the terminal type that the client sent, for
	// example "IBM-3278-2-E" or "IBM-3477-FC".
	TerminalType() string

	// Size is the number of rows and columns of the screen that
	// ShowScreenOpts writes to. For a 3270 it is the alternate screen
	// size (for example 43x80 on a model 4), for a 5250 it is 24x80 or
	// 27x132. When ScreenOpts.DefaultScreen is true, ShowScreenOpts
	// writes to the default screen (see ScreenSize).
	Size() (rows, cols int)

	// Codepage is the EBCDIC code page of the client. It is nil if the
	// client did not tell its code page. Then the default code page
	// (see SetCodepage) applies.
	Codepage() Codepage

	// Color tells if the terminal shows colors. On a terminal without
	// colors, Field.Color changes only the intensity.
	Color() bool

	// WriteScreen sends the screen to the client in the data stream of
	// the terminal. When opts.NoResponse is false, the ReadFunc that it
	// returns reads the response of the client. Most programs use
	// ShowScreenOpts and not WriteScreen.
	WriteScreen(conn net.Conn, screen Screen, values map[string]string,
		opts ScreenOpts) (ReadFunc, error)
}
