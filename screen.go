// SPDX-License-Identifier: AGPL-3.0-only AND MIT
// From https://github.com/racingmars/go3270/: Copyright 2020, 2025 by
// Matthew R. Wilson, under the MIT license (LICENSE-MIT in the project
// root).  D-Modem's changes: Copyright (C) 2026 D-Modem Authors, under
// the AGPL-3.0-only (LICENSE).

package ibmterm

import (
	"net"
	"strings"
)

// Field is a field on the screen. A field starts with an attribute
// character, which takes one position on the screen. The text of the field
// starts in the next position.
type Field struct {
	// Row is the row, 0-based, that the field attribute character should
	// begin at. When using the standard screen of 24 rows, Row must be 0-23.
	// When writing to the alternate screen, Row may be up to 1 less than the
	// number of rows on the screen.
	Row int

	// Col is the column, 0-based, that the field attribute character should
	// begin at. When using the standard screen of 80 columns, Col must be
	// 0-79. When writing to the alternate screen, Col may be up to 1 less
	// than the number of columns on the screen.
	Col int

	// Text is the content of the field to display.
	Content string

	// PositionOnly will use a Set Buffer Address (SBA) command to move the
	// cursor to the position, but not insert a new attribute byte. The only
	// properties of the Field that will apply if PositionOnly is true are:
	// Row, Col, Content, Name. Others will be silently ignored.
	PositionOnly bool

	// Write allows the user to edit the value of the field.
	Write bool

	// Autoskip causes protected (Write = false) fields to automatically be
	// skipped and the cursor should move to the next field upon encountering
	// this field. Autoskip is ignored on fields with Write = true.
	Autoskip bool

	// Intense indicates this field should be displayed with high intensity.
	Intense bool

	// Hidden indicates the field content should not be displayed (e.g. a
	// password input field).
	Hidden bool

	// NumericOnly indicates that only numbers may be entered into the field.
	// Few clients obey it, so always validate the input on the server too.
	NumericOnly bool

	// Color is the field color. The default value is the default color.
	Color Color

	// Highlighting is the highlight attribute for the field. The default value
	// is the default (i.e. no) highlighting.
	Highlighting Highlight

	// AttributeOnly will cause this "field" (which won't really be a new
	// field) to use the SA (Set Attribute) 3270 command to change the color
	// and highlighting of the text WITHOUT starting a new field. You can
	// create a field at Row 5, Column 10, with AttributeOnly true, and the
	// text will start in Roe 5, Column 10 and not skip a space to column 11
	// like a new field would when AttributeOnly is false.
	//
	// If AttributeOnly is true, the Write, Autoskip, Intense, Hidden, and
	// NumericOnly properties will have no effect. Only Highlighting and Color
	// will affect the output, and will both default to Default (e.g. default
	// highlighting and default color) if not specificed in this field.
	//
	// After using AttributeOnly to change color and highlighting, you may
	// need to explicitly use another AttributeOnly "field" to reset to
	// defaults, a regular (AttributeOnly = false) field may not end the
	// attributes. (See example1.)
	//
	// A 5250 has no Set Attribute order: the tn5250 package writes only the
	// text of an AttributeOnly field, with no attribute.
	AttributeOnly bool

	// Name is the name of this field, which is used to get the user-entered
	// data. All writeable fields on a screen must have a unique name.
	// Protected fields may also have a name to populate them dynamically when
	// the screen is sent.
	Name string

	// CharSet is the local ID of the character set the field is shown in:
	// 0 for the default; a programmed symbol set's LCID (see LoadPS). It is
	// sent as an extended field attribute (SFE type 0x43), so it ends with
	// the field; with AttributeOnly, as a Set Attribute (SA type 0x43),
	// which lasts until another changes it (see DefaultCharSet).
	// A 5250 has no programmed symbols: the tn5250 package ignores CharSet.
	CharSet byte

	// DefaultCharSet, with AttributeOnly, sets the character set back to
	// the default (SA type 0x43, 0) for the characters after it.
	DefaultCharSet bool

	// Raw, if not nil, is sent as the field's content as it is, instead of
	// Content encoded in the code page: the code points of programmed
	// symbols (0x41 to 0xFE) in a CharSet field. Values in the values map do
	// not replace it. The tn5250 package does not write Raw content.
	Raw []byte

	// KeepSpaces will prevent the strings.TrimSpace() function from being
	// called on the field value. Generally you want leading and trailing
	// spaces trimmed from fields in 3270 before processing, but if you are
	// building a whitespace-sensitive application, you can ask for the
	// original, un-trimmed value for a field by setting this to true.
	KeepSpaces bool
}

// Color is the color of a field. On a 5250 the tn5250 package changes it
// to the nearest 5250 attribute.
type Color byte

// The colors
const (
	DefaultColor Color = 0
	Blue         Color = 0xf1
	Red          Color = 0xf2
	Pink         Color = 0xf3
	Green        Color = 0xf4
	Turquoise    Color = 0xf5
	Yellow       Color = 0xf6
	White        Color = 0xf7
)

// Highlight is the highlight of a field. A 5250 has ReverseVideo and
// Underscore, and Blink on red fields only.
type Highlight byte

// The highlights
const (
	DefaultHighlight Highlight = 0
	Blink            Highlight = 0xf1
	ReverseVideo     Highlight = 0xf2
	Underscore       Highlight = 0xf4
)

// Screen is the list of the Fields of a screen. No
// checking is performed for lack of overlapping fields, unique field names,
// fields out of bounds of the screen size (these will simply be omitted from
// the datastream), etc.
type Screen []Field

// ScreenOpts are the options that callers may set when sending a screen
// to the client.
type ScreenOpts struct {
	// Terminal is the terminal from the telnet negotiation. It sets the
	// data stream, the screen size and the default code page. It must not
	// be nil. Field positions must be in the screen of ScreenSize(opts):
	// Terminal.Size(), or the default screen size when DefaultScreen is
	// true.
	Terminal Terminal

	// DefaultScreen writes to the default screen and not to the
	// alternate screen. Use it for screens that you made for 24x80 when
	// the terminal is larger (for example a 3270 model 4, 43x80). On a
	// 3270 the library sends Erase/Write, on a 5250 Clear Unit. When it
	// is false, the library writes to the alternate screen (Erase/Write
	// Alternate or Clear Unit Alternate) if it is larger than the
	// default screen.
	DefaultScreen bool

	// Codepage is the code page for the text to and from the client. If
	// it is nil, the code page of the Terminal applies. If that is also
	// nil, the default code page (see SetCodepage) applies.
	Codepage Codepage

	// NoResponse will draw the screen and immediately return, without
	// waiting for any input data from the remote client.
	NoResponse bool

	// NoClear will send the data stream to the remote client without
	// clearing the screen first. Existing data will be overlayed with
	// the current screen. The library clears the screen all the same
	// when the screen size must change (DefaultScreen is not the same
	// as for the last screen) or when the operator pressed the 3270
	// Clear key: the Clear key erases the screen and can change it to
	// the default size.
	NoClear bool

	// CursorRow is the row (0-based) of the cursor after the screen, when
	// NoClear is false.
	CursorRow int

	// CursorCol is the column (0-based) of the cursor after the screen,
	// when NoClear is false.
	CursorCol int

	// PostSendCallback is a function that, if non-nil, will be called after
	// the library sends the datastream to the client, but before it blocks to
	// read the response (if NoResponse is true, the callback will still be
	// called before returning). If the function returns an error, then
	// the ShowScreenOpts() function will return the error instead of a
	// response. The value of CallbackData will be passed as the argument to
	// the function.
	PostSendCallback func(any) error

	// CallbackData is passed as the argument to the PostSendCallback
	// function.
	CallbackData any
}

// ShowScreenOpts sends the screen to the client with opts, and (unless
// opts.NoResponse is true) waits for the response of the client.
//
// The library ignores fields that are not in the screen. If a named field
// has an entry in values, the library shows that value and not the Content
// of the field. values can be nil.
//
// If opts.NoClear is false, the library clears the screen first and puts the
// cursor at opts.CursorRow and opts.CursorCol. If opts.NoClear is true, the
// new screen goes on top of the screen that the client shows now.
//
// The library removes the leading and trailing spaces from the values in
// the response, except for fields with KeepSpaces.
//
// Do not change the input fields from a different goroutine while a call
// waits for a response: the response then does not agree with the fields.
func ShowScreenOpts(screen Screen,
	values map[string]string, conn net.Conn,
	opts ScreenOpts) (Response, error) {

	var resp Response
	if opts.Terminal == nil {
		return resp, ErrNoTerminal
	}

	read, err := opts.Terminal.WriteScreen(conn, screen, values, opts)
	if err != nil {
		return resp, err
	}

	if opts.PostSendCallback != nil {
		if err := opts.PostSendCallback(opts.CallbackData); err != nil {
			return resp, err
		}
	}

	if opts.NoResponse || read == nil {
		return resp, nil
	}

	resp, err = read()
	if err != nil {
		return resp, err
	}

	for _, fld := range screen {
		if !fld.KeepSpaces {
			if v, ok := resp.Values[fld.Name]; ok {
				resp.Values[fld.Name] = strings.TrimSpace(v)
			}
		}
	}
	return resp, nil
}

// defaultSizer is a Terminal that knows the size of its default screen.
type defaultSizer interface {
	DefaultSize() (rows, cols int)
}

// ScreenSize returns the number of rows and columns of the screen that
// ShowScreenOpts writes to with opts: Terminal.Size(), or the default
// screen size when opts.DefaultScreen is true. The default screen of a
// terminal that does not tell its size is 24x80, but not larger than
// Terminal.Size(). It returns 0, 0 if opts.Terminal is nil.
func ScreenSize(opts ScreenOpts) (rows, cols int) {
	if opts.Terminal == nil {
		return 0, 0
	}
	rows, cols = opts.Terminal.Size()
	if !opts.DefaultScreen {
		return rows, cols
	}
	if d, ok := opts.Terminal.(defaultSizer); ok {
		return d.DefaultSize()
	}
	if rows > 24 {
		rows = 24
	}
	if cols > 80 {
		cols = 80
	}
	return rows, cols
}

// CodepageFor returns the code page for text to and from the client: opts.Codepage,
// else the code page of the Terminal, else the default code page. The
// tn3270 and tn5250 packages use it.
func CodepageFor(opts ScreenOpts) Codepage {
	if opts.Codepage != nil {
		return opts.Codepage
	}
	if opts.Terminal != nil {
		if cp := opts.Terminal.Codepage(); cp != nil {
			return cp
		}
	}
	return defaultCodepage
}
