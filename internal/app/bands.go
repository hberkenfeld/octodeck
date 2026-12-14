package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/spectrum"
)

// BandEntry is the usual dial frequency of a band per mode, in MHz; 0 means
// no usual frequency.
type BandEntry struct {
	Band string  `json:"band"`
	FT8  float64 `json:"ft8"`
	FT4  float64 `json:"ft4"`
}

// bandPlan follows the WSJT-X default frequency list (models/FrequencyList.cpp,
// entries valid in IARU Region 1) for the bands of a FLEX-6000.
var bandPlan = []BandEntry{
	{"160m", 1.840, 0},
	{"80m", 3.573, 3.575},
	{"60m", 5.357, 5.357},
	{"40m", 7.074, 7.0475},
	{"30m", 10.136, 10.140},
	{"20m", 14.074, 14.080},
	{"17m", 18.100, 18.104},
	{"15m", 21.074, 21.140},
	{"12m", 24.915, 24.919},
	{"10m", 28.074, 28.180},
	{"6m", 50.313, 50.318},
	{"2m", 144.174, 144.170},
}

// BandPlan returns the bands with their usual FT8/FT4 dial frequencies.
func (s *Service) BandPlan() []BandEntry { return bandPlan }

func (b BandEntry) freq(mode decoder.Mode) float64 {
	if mode == decoder.FT4 {
		return b.FT4
	}
	return b.FT8
}

func findBand(name string) (BandEntry, bool) {
	for _, b := range bandPlan {
		if strings.EqualFold(b.Band, name) {
			return b, true
		}
	}
	return BandEntry{}, false
}

// standardBand returns the band whose usual frequency for mode is within
// 1 kHz of freqMHz.
func standardBand(freqMHz float64, mode decoder.Mode) (BandEntry, bool) {
	for _, b := range bandPlan {
		if f := b.freq(mode); f > 0 && math.Abs(f-freqMHz) < 0.001 {
			return b, true
		}
	}
	return BandEntry{}, false
}

// sliceByLetter returns an in-use slice.
func (s *Service) sliceByLetter(letter string) (SliceInfo, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, v := range s.slices {
		if v.Letter == letter && v.InUse {
			return v, true
		}
	}
	return SliceInfo{}, false
}

// tuneSlice stops a transmission on the slice, tunes it and sets DIGU.
func (s *Service) tuneSlice(sl SliceInfo, freqMHz float64) error {
	s.mu.Lock()
	c := s.radio
	isTX := s.tx != nil && s.tx.index == sl.Index
	r := s.rx[sl.Index]
	s.mu.Unlock()
	if c == nil {
		return errors.New("not connected")
	}
	if isTX {
		s.stopSeq()
		s.haltTX()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if _, err := cmd(ctx, c, fmt.Sprintf("slice tune %d %.6f", sl.Index, freqMHz)); err != nil {
		return err
	}
	if sl.Mode != "DIGU" {
		if _, err := cmd(ctx, c, fmt.Sprintf("slice set %d mode=DIGU", sl.Index)); err != nil {
			return err
		}
	}
	// Ask the radio to send the state of all slices again. A band change
	// sometimes left the old frequency in the display (0.1.4: header showed
	// 5.357 MHz while the radio was on 21.074 MHz).
	go func() {
		time.Sleep(300 * time.Millisecond)
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if _, err := cmd(ctx, c, "sub slice all"); err != nil {
			s.logf("slice resync: %v", err)
		}
	}()
	if r != nil {
		// The occupancy of the old band says nothing about the new one.
		r.mu.Lock()
		r.occ = [2]spectrum.Occupancy{}
		r.mu.Unlock()
	}
	return nil
}

// TuneBand tunes a slice to the usual frequency of band for mode ("FT8",
// "FT4") and sets DIGU. A transmission on the slice is stopped first.
func (s *Service) TuneBand(letter, band, mode string) error {
	b, ok := findBand(band)
	if !ok {
		return fmt.Errorf("unknown band %q", band)
	}
	m := decoder.Mode(strings.ToUpper(mode))
	f := b.freq(m)
	if f == 0 {
		return fmt.Errorf("no usual %s frequency on %s", m, b.Band)
	}
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	return s.tuneSlice(sl, f)
}

// SetSliceMode switches a slice between FT8 and FT4. If the slice is on the
// usual frequency of the old mode, it moves to the new mode's frequency on
// the same band; a running decode restarts in the new mode.
func (s *Service) SetSliceMode(letter, mode string) error {
	m := decoder.Mode(strings.ToUpper(mode))
	if m != decoder.FT8 && m != decoder.FT4 {
		return fmt.Errorf("unknown mode %q", mode)
	}
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	s.mu.Lock()
	r := s.rx[sl.Index]
	s.mu.Unlock()
	old := decoder.FT8
	if m == decoder.FT8 {
		old = decoder.FT4
	}
	if r != nil {
		old = r.mode
		if old == m {
			return nil
		}
	}
	if b, ok := standardBand(sl.FreqMHz, old); ok && b.freq(m) > 0 {
		if err := s.tuneSlice(sl, b.freq(m)); err != nil {
			return err
		}
	}
	if r != nil {
		if err := s.StopDecode(letter); err != nil {
			return err
		}
		return s.StartDecode(letter, string(m))
	}
	return nil
}
