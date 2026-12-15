package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// A second double-click replaces the station being called, also while the
// first one is still pending or a Fox.
func TestReanswerReplaces(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DF1QR", Grid: "JO31"}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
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
	slot := decoder.FT8.SlotStart(time.Now())
	d1 := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "CQ K1ABC FN42", SNR: -9, FreqHz: 900}
	d2 := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "CQ W9XYZ EN52", SNR: -5, FreqHz: 1200}
	if err := s.Answer(d1, 1500); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); st.DXCall != "K1ABC" {
		t.Fatalf("first: %+v", st)
	}
	if err := s.Answer(d2, 1500); err != nil {
		t.Fatal(err)
	}
	st := s.TXState()
	if st.DXCall != "W9XYZ" || st.Message != "W9XYZ DF1QR JO31" {
		t.Fatalf("second click did not replace: %+v", st)
	}
	// K1ABC answers after all: the QSO with W9XYZ goes on.
	s.seqOnDecodes("A", []decoder.Decode{{Slice: "A", Mode: decoder.FT8, Slot: slot.Add(15 * time.Second), Message: "DF1QR K1ABC -10"}})
	if st := s.TXState(); st.DXCall != "W9XYZ" || st.Message != "W9XYZ DF1QR JO31" {
		t.Fatalf("old station took over: %+v", st)
	}
}
