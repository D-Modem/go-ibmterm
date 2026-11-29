<img src=".github/banner.png" alt="D-Modem/go-ibmterm: Go servers for 3270 and 5250 terminals" width="100%">

# go-ibmterm

A Go library to write servers for IBM block-mode terminals: TN3270 and
TN5250. A program builds a screen from fields once. The library sends it as a
3270 or a 5250 data stream, and reads back the key and the values that the
user typed.

go-ibmterm is the next version of D-Modem/go3270, which started as a fork of
[racingmars/go3270](https://github.com/racingmars/go3270) by Matthew R.
Wilson. [bbs](https://github.com/D-Modem/bbs) uses it for its 3270 and 5250
callers.

- One screen model (`ibmterm`): `ShowScreenOpts()`, `HandleScreen()`, `RunTransactions()` and keys by name
- `tn3270`: telnet negotiation, screens larger than 24x80, query replies, programmed symbols, vector graphics (Native and, experimental, Advanced), images and IND$FILE
- `tn5250`: telnet negotiation with NEW-ENVIRON, 24x80 and 27x132 screens, colors and the 5250 keys
- 31 EBCDIC code pages, detected from the client
- `cmd/gfxtest` and `cmd/tn5250test`, servers to try the library on an emulator

## Quick start

    go get github.com/D-Modem/go-ibmterm

```go
import (
    "github.com/D-Modem/go-ibmterm"
    "github.com/D-Modem/go-ibmterm/tn5250"
)
```

Then refer to `example1` to `example5` and `cmd/tn5250test`. To change a
program from go3270, refer to [docs/migration.md](docs/migration.md).

## Documentation

The documentation is also a website, [d-modem.github.io/go-ibmterm](https://d-modem.github.io/go-ibmterm/), with reference pages made from the code.

- [docs/](docs/README.md): usage, TN5250, code pages, graphics and IND$FILE, Advanced graphics, references
- [API reference](https://pkg.go.dev/github.com/D-Modem/go-ibmterm)
- [Documentation style](docs/STYLE.md): the rules for ASD-STE100 Simplified Technical English

## The D-Modem suite

| Repository | What it is |
| --- | --- |
| [D-Modem](https://github.com/D-Modem/D-Modem) | The open V.92 softmodem: dmodemd, libdmodem and the Asterisk, FreeSWITCH and ARI modules |
| [app](https://github.com/D-Modem/app) | The D-Modem app for Android and iOS: a dial-up modem on a SIP call |
| [gui](https://github.com/D-Modem/gui) | D-Modem on the desktop: native apps for Windows, macOS and Linux |
| [hardware](https://github.com/D-Modem/hardware) | pico-serial: RP2040 serial adapters and phone-line USB sticks |
| [login](https://github.com/D-Modem/login) | dmodem-login: the login, menu and LDAP provider for dial-up callers |
| [bbs](https://github.com/D-Modem/bbs) | A bulletin board for telnet, SSH, TN3270, TN5250 and modem callers |
| [go-ibmterm](https://github.com/D-Modem/go-ibmterm) | A Go library for 3270 and 5250 terminal servers, used by bbs |
| [brand](https://github.com/D-Modem/brand) | Logos, colours, type and the naming guide |

## Licence

AGPL-3.0-only ([LICENSE](LICENSE)), or a commercial licence from the D-Modem Authors ([COMMERCIAL-LICENSE.md](COMMERCIAL-LICENSE.md)). The code from upstream stays under its MIT licence ([LICENSE-MIT](LICENSE-MIT)) as well. The `SPDX-License-Identifier` line of each file tells which licence applies to it. Contributions come with a contributor agreement ([CONTRIBUTING.md](CONTRIBUTING.md)).
