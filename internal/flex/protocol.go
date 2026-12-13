// Package flex implements the FlexRadio SmartSDR TCP/IP command protocol.
//
// Reference: https://github.com/flexradio/smartsdr-api-docs/wiki/SmartSDR-TCPIP-API
//
// Lines from the radio:
//
//	V<version>                 protocol version (first line after connect)
//	H<handle>                  client handle, 32-bit hex
//	R<seq>|<hex code>|<msg>    response to command <seq>
//	S<handle>|<status>         status message
//	M<hex code>|<msg>          general message
//
// Commands to the radio: C<seq>|<command>\n
package flex

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Kind is the type of a line received from the radio.
type Kind int

const (
	KindUnknown Kind = iota
	KindVersion
	KindHandle
	KindResponse
	KindStatus
	KindMessage
)

// Line is one parsed line received from the radio.
type Line struct {
	Kind Kind
	// Seq is the command sequence number (KindResponse).
	Seq uint32
	// Code is the hex result code (KindResponse, KindMessage). 0 means OK.
	Code uint32
	// Handle is the client handle (KindHandle, KindStatus).
	Handle string
	// Text is the payload: version string, status body or message text.
	Text string
}

// ErrEmptyLine is returned for empty input.
var ErrEmptyLine = errors.New("flex: empty line")

// ParseLine parses one line from the radio. Trailing CR/LF is ignored.
func ParseLine(raw string) (Line, error) {
	s := strings.TrimRight(raw, "\r\n")
	if s == "" {
		return Line{}, ErrEmptyLine
	}
	body := s[1:]
	switch s[0] {
	case 'V':
		return Line{Kind: KindVersion, Text: body}, nil
	case 'H':
		return Line{Kind: KindHandle, Handle: body}, nil
	case 'R':
		parts := strings.SplitN(body, "|", 3)
		if len(parts) < 2 {
			return Line{}, fmt.Errorf("flex: malformed response %q", s)
		}
		seq, err := strconv.ParseUint(parts[0], 10, 32)
		if err != nil {
			return Line{}, fmt.Errorf("flex: bad sequence in %q: %w", s, err)
		}
		code, err := strconv.ParseUint(parts[1], 16, 32)
		if err != nil {
			return Line{}, fmt.Errorf("flex: bad result code in %q: %w", s, err)
		}
		l := Line{Kind: KindResponse, Seq: uint32(seq), Code: uint32(code)}
		if len(parts) == 3 {
			l.Text = parts[2]
		}
		return l, nil
	case 'S':
		h, text, ok := strings.Cut(body, "|")
		if !ok {
			return Line{}, fmt.Errorf("flex: malformed status %q", s)
		}
		return Line{Kind: KindStatus, Handle: h, Text: text}, nil
	case 'M':
		c, text, ok := strings.Cut(body, "|")
		if !ok {
			return Line{}, fmt.Errorf("flex: malformed message %q", s)
		}
		code, err := strconv.ParseUint(c, 16, 32)
		if err != nil {
			return Line{}, fmt.Errorf("flex: bad message code in %q: %w", s, err)
		}
		return Line{Kind: KindMessage, Code: uint32(code), Text: text}, nil
	}
	return Line{Kind: KindUnknown, Text: s}, nil
}

// FormatCommand builds a command line for the radio.
func FormatCommand(seq uint32, cmd string) string {
	return "C" + strconv.FormatUint(uint64(seq), 10) + "|" + cmd + "\n"
}

// ParseStatus splits a status body such as
// "slice 0 RF_frequency=14.074000 mode=DIGU" into its object words
// ("slice", "0") and its key=value pairs.
func ParseStatus(body string) (object []string, kv map[string]string) {
	kv = make(map[string]string)
	for _, f := range strings.Fields(body) {
		if k, v, ok := strings.Cut(f, "="); ok {
			kv[k] = v
			continue
		}
		object = append(object, f)
	}
	return object, kv
}
