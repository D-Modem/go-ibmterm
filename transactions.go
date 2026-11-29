// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2025 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package ibmterm

import "net"

// Tx is one transaction of an application. RunTransactions calls it with
// the connection to the client, the Terminal that the telnet negotiation
// returned, and the data from the previous transaction. A Tx returns the
// next transaction (nil to stop), the data for the next transaction, and an
// error. A non-nil error stops RunTransactions, and RunTransactions returns
// it.
type Tx func(conn net.Conn, term Terminal, data any) (
	next Tx, newdata any, err error)

// RunTransactions runs the transactions, starting with initial, until a
// transaction returns a nil next transaction or a non-nil error. data is
// the data for the initial transaction (it can be nil). term is the
// Terminal from tn3270.NegotiateTelnet or tn5250.NegotiateTelnet. It must
// not be nil.
func RunTransactions(conn net.Conn, term Terminal, initial Tx,
	data any) error {

	if term == nil {
		return ErrNoTerminal
	}

	next := initial
	var err error
	for {
		next, data, err = next(conn, term, data)
		if err != nil {
			return err
		}
		if next == nil {
			return nil
		}
	}
}
