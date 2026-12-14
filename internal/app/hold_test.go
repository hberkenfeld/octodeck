package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/spectrum"
)

// With "Hold TX frequency" an answer and a CQ keep the TX frequency even
// where it is busy and the auto-free settings are on.
func TestHoldTXFrequency(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31LK"}
	cfg.Display.LogDecodes = false
	cfg.TX.AutoFreeCQ, cfg.TX.AutoFreeAnswer = true, true
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.SetHoldFreq(true); err != nil || !s.GetConfig().TX.HoldFreq {
		t.Fatalf("SetHoldFreq: %v", err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	deadline := time.Now().Add(2 * time.Second)
	for len(s.Slices()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT8"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	r := s.rx[0]
	s.mu.Unlock()
	r.mu.Lock()
	for p := range r.occ {
		power := make([]float64, spectrum.NumBins)
		for i := range power {
			power[i] = -100
		}
		r.occ[p].Add(power, []float64{1400, 1450, 1500, 1550}, 50)
	}
	r.mu.Unlock()

	slot := decoder.FT8.SlotStart(time.Now())
	if err := s.Answer(decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, SNR: -8, Message: "CQ DL1ABC JO62"}, 1500); err != nil {
		t.Fatal(err)
	}
	if f := s.TXState().FreqHz; f != 1500 {
		t.Errorf("answer with hold on %v Hz, want 1500", f)
	}
	s.HaltTX()
	if err := s.CallCQ(1500, "even"); err != nil {
		t.Fatal(err)
	}
	if f := s.TXState().FreqHz; f != 1500 {
		t.Errorf("CQ with hold on %v Hz, want 1500", f)
	}
}
