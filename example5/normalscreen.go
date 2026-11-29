// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2025 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package main

import (
	"fmt"
	"net"
	"strconv"

	"github.com/D-Modem/go-ibmterm"
)

var normallayout = ibmterm.Screen{
	{Row: 0, Col: 28, Intense: true, Content: "3270 Screen Size Example"},

	{Row: 2, Col: 0,
		Content: "This screen is using the default size that all terminals support, 24x80."},
	{Row: 3, Col: 0,
		Content: "But I know the following information about your particular terminal:"},

	{Row: 4, Col: 0, Content: "Terminal Type  . . ."},
	{Row: 4, Col: 21, Name: "termtype", Intense: true},

	{Row: 4, Col: 40, Content: "Code page . . ."},
	{Row: 4, Col: 56, Name: "codepage", Intense: true},

	{Row: 5, Col: 0, Content: "Rows . . . . . . . ."},
	{Row: 5, Col: 21, Name: "rows", Intense: true},
	{Row: 5, Col: 28, Content: "(but currently using 24)"},

	{Row: 6, Col: 0, Content: "Columns  . . . . . ."},
	{Row: 6, Col: 21, Name: "cols", Intense: true},
	{Row: 6, Col: 28, Content: "(but currently using 80)"},

	{Row: 8, Col: 0, Content: "To visit a large sized screen, press"},
	{Row: 8, Col: 37, Content: "PF1", Color: ibmterm.Yellow, Intense: true},

	{Row: 9, Col: 0, Content: "To exit and disconnect, press"},
	{Row: 9, Col: 30, Content: "PF3", Color: ibmterm.Yellow, Intense: true},

	// a blank field for error messages
	{Row: 11, Col: 0, Intense: true, Color: ibmterm.Red, Name: "errormsg"},
}

// normalscreen transaction shows a default 24x80 screen. PF1 goes back to
// bigscreen and PF3 exits.
func normalscreen(conn net.Conn, devinfo ibmterm.Terminal, data any) (
	ibmterm.Tx, any, error) {

	rows, cols := devinfo.Size()
	termtype := devinfo.TerminalType()
	codepage := "(unknown)"
	if devinfo.Codepage() != nil {
		codepage = devinfo.Codepage().ID()
	}

	// Make a local copy of the screen definition that we can append lines to.
	screen := make(ibmterm.Screen, len(normallayout))
	copy(screen, normallayout)

	// We'll start writing "data lines" at row 13 up to 24
	for i := 13; i < 24; i++ {
		newfield := ibmterm.Field{Row: i, Col: 0,
			Content: fmt.Sprintf("This is data row %d.", i-12)}
		if i == 23 {
			newfield.Content += " (The last.)"
		}
		screen = append(screen, newfield)

		newfield = ibmterm.Field{Row: i, Col: 80 - 5, Content: "<**>"}
		screen = append(screen, newfield)
	}

	fieldValues := map[string]string{
		"termtype": termtype,
		"codepage": codepage,
		"rows":     strconv.Itoa(rows),
		"cols":     strconv.Itoa(cols),
	}

	resp, err := ibmterm.HandleScreen(
		screen,      // the screen to display
		nil,         // (no) rules to enforce
		fieldValues, // pre-populated values in fields
		nil,         // keys we accept -- validating
		[]ibmterm.Key{ // keys we accept -- non-validating
			ibmterm.KeyF1,
			ibmterm.KeyF3,
		},
		"errormsg", // name of field to put error messages in
		1, 1,       // cursor coordinates
		conn,    // network connection
		devinfo, // the terminal
	)
	if err != nil {
		return nil, nil, err
	}

	switch resp.Key {
	case ibmterm.KeyF1:
		// Go to big screen size transaction
		return bigscreen, nil, nil
	case ibmterm.KeyF3:
		// Exit
		return nil, nil, nil
	default:
		// re-run current transaction
		return normalscreen, nil, nil
	}
}
