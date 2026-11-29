// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2020 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package ibmterm

import (
	"fmt"
	"io"
)

// Debug, if not nil, gets the debug output of the library and of the
// tn3270 and tn5250 packages.
var Debug io.Writer

// Debugf writes a line of debug output to Debug, if Debug is not nil.
func Debugf(format string, a ...any) {
	if Debug == nil {
		return
	}
	fmt.Fprintf(Debug, "dbg: ")
	fmt.Fprintf(Debug, format, a...)
}
