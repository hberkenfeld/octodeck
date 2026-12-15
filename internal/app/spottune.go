package app

import (
	"fmt"
	"math"
	"strings"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// spotDial chooses the dial frequency (MHz) for a station spotted on rfHz:
// a DXpedition frequency of that station, else the standard FT8/FT4
// frequency of the band, if the signal then lies 100–3000 Hz above the
// dial. Otherwise the station works on its own frequency (e.g. 21.085):
// the dial goes to the full kHz just below the signal, as DXpeditions
// announce it (a Fox sends 300–900 Hz above its dial, Hounds call above
// 1000 Hz on the same dial).
func (s *Service) spotDial(call string, rfHz int64, mode decoder.Mode) float64 {
	fits := func(dialMHz float64) bool {
		off := float64(rfHz) - dialMHz*1e6
		return off >= 100 && off <= 3000
	}
	call = strings.ToUpper(call)
	for _, e := range s.DXpeditions() {
		if !strings.EqualFold(e.Call, call) {
			continue
		}
		for _, f := range e.Frequencies {
			if f.KHz > 0 && (f.Mode == "" || strings.EqualFold(f.Mode, string(mode))) && fits(f.KHz/1000) {
				return f.KHz / 1000
			}
		}
	}
	for _, b := range bandPlan {
		if f := b.freq(mode); f > 0 && fits(f) {
			return f
		}
	}
	return math.Floor((float64(rfHz)-200)/1000) / 1000
}

// TuneToSpot tunes a slice to a station that is only known from spots (PSK
// Reporter), so that it can be decoded and called there.
func (s *Service) TuneToSpot(letter, call string, rfHz int64, mode string) (float64, error) {
	m := decoder.Mode(strings.ToUpper(mode))
	if m != decoder.FT8 && m != decoder.FT4 {
		m = decoder.FT8
	}
	if rfHz < 1_800_000 || rfHz > 148_000_000 {
		return 0, fmt.Errorf("spot frequency %d Hz out of range", rfHz)
	}
	dial := s.spotDial(call, rfHz, m)
	if err := s.TuneFreq(letter, dial); err != nil {
		return 0, err
	}
	if err := s.SetSliceMode(letter, string(m)); err != nil {
		return dial, err
	}
	return dial, nil
}
