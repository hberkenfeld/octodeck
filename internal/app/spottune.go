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
	return ownDialKHz(rfHz) / 1000
}

// ownDialKHz chooses the dial (kHz) of a station on its own frequency:
// DXpeditions mostly announce round frequencies, so a full 5 kHz (14090)
// 200–2500 Hz below the signal wins (signal 14091.3 → 14090); otherwise the
// full kHz just below the signal.
func ownDialKHz(rfHz int64) float64 {
	top := math.Floor((float64(rfHz) - 200) / 1000)
	for d := top; float64(rfHz)-d*1000 <= 1500; d-- {
		if math.Mod(d, 5) == 0 {
			return d
		}
	}
	return top
}

// StepSlice tunes a slice up or down by steps of 100 Hz (mouse wheel on the
// frequency); the result lies on the 100 Hz grid.
func (s *Service) StepSlice(letter string, steps int) (float64, error) {
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return 0, fmt.Errorf("slice %s not found", letter)
	}
	if steps == 0 {
		return sl.FreqMHz, nil
	}
	f := stepFreq(sl.FreqMHz, steps)
	return f, s.TuneFreq(letter, f)
}

// stepFreq moves f (MHz) by steps×100 Hz, snapped to the 100 Hz grid.
func stepFreq(f float64, steps int) float64 {
	return (math.Round(f*1e4) + float64(steps)) / 1e4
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
