<!-- Made by tools/apiref from the package's doc comments: change the code, not this page. -->

# API reference

The exported API of package `tn3270`, from its doc comments (the same text that `go doc -all` and [pkg.go.dev](https://pkg.go.dev/github.com/D-Modem/go-ibmterm/tn3270) show).

    import "github.com/D-Modem/go-ibmterm/tn3270"

## Constants

```go
const (
	PlaneBlue  byte = 1
	PlaneRed   byte = 2
	PlaneGreen byte = 4
)
```

The planes of a triple-plane symbol set, for LoadPS.Plane.

## Variables

```go
var (
	ErrNoDFT       = errors.New("the terminal does not do DFT file transfer")
	ErrDFTProtocol = errors.New("DFT file transfer: unexpected reply")
	ErrDFTAborted  = errors.New("the transfer was cancelled at the terminal")
)
```

Errors of DFT transfers.

```go
var ErrNo3270 = errors.New("couldn't negotiate telnet options for tn3270")
```

ErrNo3270 indicates that the telnet client did not respond properly to the options negotiation that are expected for a tn3270 client.

```go
var ErrTelnetError = errors.New("telnet or 3270 protocol error")
```

ErrTelnetError indicates an unexpected response was encountered in the telnet protocol.

```go
var ErrUnknownTerminal = errors.New("unknown terminal type")
```

ErrUnknownTerminal indicates the client did not identify itself as an IBM-3277, 3278, 3279, or IBM-DYNAMIC model. All modern tn3270 clients should report as IBM-3278 models or IBM-DYNAMIC.

## Functions

### DFTBufferSize

```go
func DFTBufferSize(dev DevInfo) int
```

DFTBufferSize is the most the client takes in one DFT transmission, from its Distributed Data Management query reply; 0 if it has no DFT.

### DFTMessage

```go
func DFTMessage(conn net.Conn, timeout time.Duration, msg string) error
```

DFTMessage ends a transfer with IND$FILE's message to the user: "TRANS03 File transfer complete" for success (the emulator shows its own), or e.g. "TRANS13 Error writing file to host: file transfer canceled".  The message goes as ASCII, up to 80 characters.

### ImagePicture

```go
func ImagePicture(x, y int, planes ...Bitmap) ([]byte, error)
```

ImagePicture is an Object Picture structured field (GA23-0059 5.38), for WriteStructuredFields, that draws bitmaps with their top left corner at x, y: graphics coordinates, 0, 0 the middle of the screen, y upwards. Planes are combined by exclusive or, so a blue and a red plane make pink where both are on.

The orders inside (Begin Segment, Set Mix, Set Current Position, Set Color, Begin/Image Data/End Image) are 3270 native vector graphics as GDDM sends them; experimental: check DevInfo.SupportsVectorGraphics, and try it on your emulator.

### ImagePictures

```go
func ImagePictures(x, y int, o PictureOptions, planes ...Bitmap) ([][]byte, int, error)
```

ImagePictures is Object Picture structured fields, for WriteStructuredFields, that draw bitmaps with their top left corner at x, y (graphics coordinates, 0, 0 the middle of the screen, y upwards), and the number of the next segment, for pictures sent with these.

Unlike ImagePicture, each bitmap is cropped to its pels that are on, and a picture too large for one segment (64K) is split into several, each in its own structured field, a bitmap into bands of rows if need be.

### ReadRecord

```go
func ReadRecord(conn net.Conn, timeout time.Duration) ([]byte, error)
```

ReadRecord reads one inbound 3270 record: the bytes up to IAC EOR, IAC IAC undone, other telnet commands dropped, waiting up to timeout.

### ReceiveFileDFT

```go
func ReceiveFileDFT(conn net.Conn, dev DevInfo, w io.Writer, maxBytes int64, timeout time.Duration) (int64, error)
```

ReceiveFileDFT receives the client's file (an IND$FILE PUT) into w, taking at most max bytes.  It returns the bytes taken; the transfer is closed, but its closing message (DFTMessage) is the caller's to send.

### SendFileDFT

```go
func SendFileDFT(conn net.Conn, dev DevInfo, r io.Reader, timeout time.Duration) (int64, error)
```

SendFileDFT sends r to the client (an IND$FILE GET).  It returns the bytes sent; the closing message (DFTMessage) is the caller's to send.

### UnNegotiateTelnet

```go
func UnNegotiateTelnet(conn net.Conn, timeout time.Duration) error
```

UnNegotiateTelnet will naively (e.g. not checking client responses) attempt to restore the telnet options state to what it was before NegotiateTelnet() was called.

### WriteStructuredFields

```go
func WriteStructuredFields(conn net.Conn, fields ...[]byte) error
```

WriteStructuredFields sends a Write Structured Field command with the given structured fields. Each field is given from its SFID on; its length is put in front of it.

## Types

### Bitmap

```go
type Bitmap struct {
	Color ibmterm.Color // Blue, Red, Pink, Green, Turquoise, Yellow or White
	Rows  []string
}
```

Bitmap is one plane of an image for ImagePicture: Rows of '#' (on) and anything else (off), all of the same length, drawn in Color.

#### DitherBitmaps

```go
func DitherBitmaps(img image.Image, p Palette) []Bitmap
```

DitherBitmaps is img in the palette's colors (Floyd-Steinberg error diffusion), a Bitmap a color, each pel in one at most, black pels in none (the background shows): for ImagePictures with MixOverpaint, which draws them a pel for a pixel.

### DevInfo

```go
type DevInfo interface {
	ibmterm.Terminal

	// SupportsGE returns true if the client indicated it supports graphic
	// escape to code page 310.
	SupportsGE() bool

	// QueryReply returns the client's query reply with the given QCODE
	// (0x81 Usable Area, 0x85 Character Sets, 0xB0 Segment, ...), from the
	// QCODE byte on, or nil if the client sent none. The slice is a copy.
	QueryReply(qcode byte) []byte

	// QueryCodes lists the QCODEs of the query replies the client sent, in
	// ascending order.
	QueryCodes() []byte

	// CellSize is the size of the default character cell in pels, from the
	// Usable Area query reply (0, 0 if the client did not say).
	CellSize() (width, height int)

	// SymbolSets describes the client's character sets and its support for
	// loading programmed symbols (see LoadPS), from the Character Sets query
	// reply; nil if the client sent none.
	SymbolSets() *SymbolSets

	// SupportsVectorGraphics reports whether the client answered the query
	// with the Segment query reply (0xB0), or lists it in its Summary
	// reply, which means it takes graphics segments: vector graphics in
	// Object Picture structured fields.
	SupportsVectorGraphics() bool
}
```

DevInfo is a connected 3270. It is an ibmterm.Terminal, with the features that only a 3270 has.

A 3270 has a default screen of 24 rows and 80 columns, and an alternate screen that can be larger. Terminal.Size is the alternate screen size, and WriteScreen always writes to the alternate screen (with Erase/Write Alternate, or Erase/Write on a 24x80 screen).

#### NegotiateTelnet

```go
func NegotiateTelnet(conn net.Conn) (DevInfo, error)
```

NegotiateTelnet will negotiate the options necessary for tn3270 on a new telnet connection, conn.

### IndFile

```go
type IndFile struct {
	Get     bool     // GET: the host sends the file; PUT: the host receives it
	Name    string   // the host file name, as typed
	ASCII   bool     // ASCII (text) rather than binary
	CRLF    bool     // CR LF line ends
	Append  bool     // PUT appends to the host file
	Options []string // all the options, upper case
}
```

IndFile is an IND$FILE command.

#### ParseIndFile

```go
func ParseIndFile(s string) (*IndFile, bool)
```

ParseIndFile parses "IND$FILE GET|PUT name \[(] options" (TSO puts the options after the name; VM/CMS after a "("), case aside.  A "(" within a name (a TSO member, 'USER.DATA(MEM)') stays in it.

### LoadPS

```go
type LoadPS struct {
	RWS   byte // the store: a loadable SymbolSet's RWS
	LCID  byte // the local ID to give it, 0x40 to 0xEF
	First byte // the first symbol's code point, 0x41 to 0xFE
	Clear bool // clear the store's other symbols

	// Format is the data format: 1 (a 9 by 16 cell: 2 bytes of the left
	// column, then 16 bytes of the other 8 columns, a byte a row) or 3
	// (rows of Width pels, top to bottom). Check SymbolSets.SupportsFormat.
	Format int

	// Width and Height of a format 3 cell: the client's slot size, unless
	// Extended.
	Width, Height int

	// Extended sends the extended form of Load PS, which tells the client
	// Width and Height (SymbolSets.Extended must be true).
	Extended bool

	// Plane is the plane of a triple-plane (color) set the symbols are
	// loaded into: PlaneBlue, PlaneRed or PlaneGreen; 0, all three (or a
	// single-plane set). A plane needs the extended form, which it implies.
	// A cell shows its planes' colors, added (blue and red make pink...),
	// where its color attribute is White (neutral, X'F7'), GA23-0059 4.5.
	Plane byte

	Symbols []Symbol
}
```

LoadPS is the Load Programmed Symbols structured field (GA23-0059 5.13): Symbols loaded into the client's symbol store RWS, from code point First on, to be shown through the character set ID LCID.

#### LoadPS.StructuredField

```go
func (l LoadPS) StructuredField() ([]byte, error)
```

StructuredField is the Load PS structured field, from its SFID on, for WriteStructuredFields.

### Mix

```go
type Mix byte
```

Mix is how a picture's pels combine with what is already drawn.

```go
const (
	MixOverpaint Mix = 2 // the color drawn replaces what was there
	MixXor       Mix = 4 // exclusive or: a blue and a red plane make pink
)
```

### Palette

```go
type Palette map[int]color.RGBA
```

Palette is a terminal's graphics colors: the color of each index (1 blue, 2 red, ... 7 white, and on some 8 to 15), 0 being the background.

#### GraphicColors

```go
func GraphicColors(d DevInfo) Palette
```

GraphicColors is the terminal's graphics colors: from its Graphic Color query reply (0xB4) if it sent one (IBM Personal Communications has 16: orange, purple, dark blue, green and turquoise, mustard and grey besides the 8), else the 8 base colors.

### PictureOptions

```go
type PictureOptions struct {
	// Mix is how pels combine with what is drawn: MixOverpaint for an
	// image with a bitmap a color, each pel in one (exclusive or does not
	// combine blue with the other colors on IBM Personal Communications);
	// MixXor if 0.
	Mix Mix
	// Segment is the number of the first graphics segment (named "B001"
	// on): pictures sent together need segments of their own. 1 if 0.
	Segment int
}
```

PictureOptions are ImagePictures' options.

### Symbol

```go
type Symbol []string
```

Symbol is the picture of one programmed symbol: a row of text for each row of pels, top to bottom, '#' (or 'X', '1', '\*') for a pel that is on, anything else for one that is off.

### SymbolSet

```go
type SymbolSet struct {
	RWS      byte // device specific ID: LoadPS.RWS for a loadable set
	LCID     byte // the local ID it has now (0xFF: none)
	Loadable bool
	Triple   bool // triple plane (color) set
	DBCS     bool
	// slot size, if the client gives one per set (0: SlotWidth/Height)
	SlotWidth, SlotHeight int
	CGCSGID               uint32 // character set and code page
}
```

SymbolSet is one character set of a client.

### SymbolSets

```go
type SymbolSets struct {
	// GraphicEscape: the alternate character set is reachable by GE.
	GraphicEscape bool

	// Loadable: the client takes the Load Programmed Symbols structured
	// field. It can only be used if Sets has a Loadable set, too.
	Loadable bool

	// Extended: the extended form of Load PS (with the cell size) is
	// supported.
	Extended bool

	// SizeMatch: a Load PS cell size must match the slot size exactly.
	SizeMatch bool

	// SlotWidth, SlotHeight: the default character slot, in pels.
	SlotWidth, SlotHeight int

	// Formats: bit i (counting from the most significant bit) set when Load
	// PS format type i is supported. See SupportsFormat.
	Formats uint32

	// Sets are the character sets the client has, in the order it gave.
	Sets []SymbolSet
}
```

SymbolSets is what a client's Character Sets query reply says about its character sets.

#### SymbolSets.LoadableSets

```go
func (s *SymbolSets) LoadableSets() []SymbolSet
```

LoadableSets lists the sets that programmed symbols can be loaded into.

#### SymbolSets.SupportsFormat

```go
func (s *SymbolSets) SupportsFormat(t int) bool
```

SupportsFormat reports whether Load PS format type t is supported.