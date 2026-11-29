// SPDX-License-Identifier: AGPL-3.0-only
// Copyright (C) 2026 D-Modem Authors.

// Command tn5250test is a small TN5250 server to try the tn5250 package on
// a 5250 emulator (tn5250, tn5250j, IBM i Access Client Solutions). It
// shows the terminal type, the screen size and the code page, and a form
// with two input fields. F3 exits.
//
//	go run ./cmd/tn5250test -listen :2323
//	tn5250 env.TERM=IBM-3477-FC localhost:2323
package main

import (
	"flag"
	"fmt"
	"log"
	"net"
	"os"

	"github.com/D-Modem/go-ibmterm"
	"github.com/D-Modem/go-ibmterm/tn5250"
)

// main listens for TN5250 clients and serves each in its own goroutine.
func main() {
	addr := flag.String("listen", ":2323", "the address to listen on")
	debug := flag.Bool("debug", false, "write the data stream to stderr")
	flag.Parse()
	if *debug {
		ibmterm.Debug = os.Stderr
	}
	l, err := net.Listen("tcp", *addr)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("tn5250test: listening on %s", l.Addr())
	for {
		c, err := l.Accept()
		if err != nil {
			log.Fatal(err)
		}
		go serve(c)
	}
}

// serve negotiates TN5250 on c and runs the form until the user presses F3.
func serve(c net.Conn) {
	defer c.Close()
	dev, err := tn5250.NegotiateTelnet(c)
	if err != nil {
		log.Printf("%s: %v", c.RemoteAddr(), err)
		return
	}
	rows, cols := dev.Size()
	log.Printf("%s: %s, %dx%d, color %v, code page %s, device %q", c.RemoteAddr(),
		dev.TerminalType(), rows, cols, dev.Color(), dev.Codepage().ID(), dev.DeviceName())
	if err := ibmterm.RunTransactions(c, dev, form, nil); err != nil {
		log.Printf("%s: %v", c.RemoteAddr(), err)
	}
}

// form is the transaction that shows the test form and the last answer.
func form(conn net.Conn, term ibmterm.Terminal, data any) (ibmterm.Tx, any, error) {
	rows, cols := term.Size()
	last, _ := data.(string)
	scr := ibmterm.Screen{
		{Row: 0, Col: 0, Content: "TN5250TEST", Color: ibmterm.Blue},
		{Row: 0, Col: (cols - 26) / 2, Content: "go-ibmterm 5250 test form", Color: ibmterm.White},
		{Row: 2, Col: 1, Content: fmt.Sprintf("Terminal type . . : %s", term.TerminalType()), Color: ibmterm.Green},
		{Row: 3, Col: 1, Content: fmt.Sprintf("Screen size . . . : %d x %d", rows, cols), Color: ibmterm.Green},
		{Row: 4, Col: 1, Content: fmt.Sprintf("Colors  . . . . . : %v", term.Color()), Color: ibmterm.Green},
		{Row: 5, Col: 1, Content: fmt.Sprintf("Code page . . . . : %s", term.Codepage().ID()), Color: ibmterm.Green},
		{Row: 7, Col: 1, Content: "Your name . . . . :", Color: ibmterm.Green},
		{Row: 7, Col: 20, Write: true, Name: "name", Color: ibmterm.Green, Highlighting: ibmterm.Underscore},
		{Row: 7, Col: 51},
		{Row: 8, Col: 1, Content: "Password  . . . . :", Color: ibmterm.Green},
		{Row: 8, Col: 20, Write: true, Name: "pass", Hidden: true},
		{Row: 8, Col: 31},
		{Row: 10, Col: 1, Content: last, Color: ibmterm.Turquoise},
		{Row: 11, Col: 1, Content: "Red", Color: ibmterm.Red},
		{Row: 11, Col: 6, Content: "Pink", Color: ibmterm.Pink},
		{Row: 11, Col: 12, Content: "Yellow", Color: ibmterm.Yellow},
		{Row: 11, Col: 20, Content: "Turquoise", Color: ibmterm.Turquoise},
		{Row: 11, Col: 31, Content: "Reverse", Color: ibmterm.White, Highlighting: ibmterm.ReverseVideo},
		{Row: 11, Col: 40},
		{Row: rows - 2, Col: 1, Content: "F3=Exit   Enter=Submit", Color: ibmterm.Blue},
	}
	resp, err := ibmterm.ShowScreenOpts(scr, nil, conn, ibmterm.ScreenOpts{
		Terminal: term, CursorRow: 7, CursorCol: 21})
	if err != nil {
		return nil, nil, err
	}
	if resp.Key == ibmterm.KeyF3 {
		return nil, nil, nil
	}
	msg := fmt.Sprintf("%s at row %d, column %d: name %q, password of %d characters",
		resp.Key, resp.Row+1, resp.Col+1, resp.Values["name"], len(resp.Values["pass"]))
	return form, msg, nil
}
