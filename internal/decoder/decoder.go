// Package decoder defines the interface between OctoDeck and the mode
// decoders. FT8 and FT4 are decoded by ft8_lib via cgo (package ftx).
package decoder

import (
	"time"
)

// Mode is a digital mode.
type Mode string

const (
	FT8 Mode = "FT8"
	FT4 Mode = "FT4"
)

// Period returns the T/R period of a mode.
func (m Mode) Period() time.Duration {
	switch m {
	case FT4:
		return 7500 * time.Millisecond
	case FT8:
		return 15 * time.Second
	}
	return 0
}

// SlotStart returns the start of the T/R slot that contains t.
func (m Mode) SlotStart(t time.Time) time.Time {
	p := m.Period()
	if p == 0 {
		return t
	}
	t = t.UTC()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	since := t.Sub(day)
	return day.Add(since - since%p)
}

// Decode is one decoded message.
type Decode struct {
	Slice   string    `json:"slice"`          // slice letter, "A".."H"
	Band    string    `json:"band,omitempty"` // e.g. "20m", set by the app
	Mode    Mode      `json:"mode"`
	Slot    time.Time `json:"slot"`   // slot start (UTC)
	SNR     int       `json:"snr"`    // dB
	DT      float64   `json:"dt"`     // time offset in seconds
	FreqHz  float64   `json:"freqHz"` // audio offset in Hz
	Message string    `json:"message"`
	// Worked is set by the app for a station already worked on this band
	// and mode.
	Worked bool `json:"worked,omitempty"`
	// New lists why the caller is new for us (worked.NewDXCC, ...), most
	// important first. Set for CQ and 73/RR73 messages.
	New []string `json:"new,omitempty"`
	// DXCC entity of the calling station, set by the app for CQ calls.
	Country   string `json:"country,omitempty"`
	DXCC      string `json:"dxcc,omitempty"` // primary prefix
	Continent string `json:"continent,omitempty"`
	CQZone    int    `json:"cqZone,omitempty"`
	ITUZone   int    `json:"ituZone,omitempty"`
	// NotForMe marks a CQ directed at others ("CQ NA" when we are in EU,
	// "CQ DX" from our own continent). OctoDeck does not answer it.
	NotForMe bool `json:"notForMe,omitempty"`
	// LoTW: the sender uploaded to LoTW recently.
	LoTW bool `json:"lotw,omitempty"`
	// Contest marks (set by the app while a contest runs): Dupe = worked
	// on this band in the contest; Pts = QSO points; Mult = new multiplier.
	Dupe bool `json:"dupe,omitempty"`
	Pts  int  `json:"pts,omitempty"`
	Mult bool `json:"mult,omitempty"`
	// Blocked: the sender is on the block list.
	Blocked bool `json:"blocked,omitempty"`
	// Spotters: receivers in our DXCC entity that reported this station to
	// PSK Reporter (only for entries built from spots, not for decodes).
	Spotters []string `json:"spotters,omitempty"`
	// RFHz is the spotted RF frequency (entries built from spots).
	RFHz int64 `json:"rfHz,omitempty"`
	// DXped is set for a station of a DXpedition running today.
	DXped bool `json:"dxped,omitempty"`
	// Fox is set for a station working Fox/Hound (DXpedition messages).
	Fox bool `json:"fox,omitempty"`
	// AP is set when the message was decoded with a-priori knowledge
	// (1 = CQ, 2 = own call, 3 = own call and QSO partner), as WSJT-X's
	// "a1"…"a3" marks.
	AP int `json:"ap,omitempty"`
}

// Decoder decodes one slot of audio.
type Decoder interface {
	Mode() Mode
	// Decode processes mono samples covering one slot, starting at slot.
	Decode(samples []float32, sampleRate int, slot time.Time) ([]Decode, error)
}
