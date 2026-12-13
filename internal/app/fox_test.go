package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// A Fox (seen sending DXpedition messages) is called as a Hound: above
// 1000 Hz, R-report on the Fox's frequency, no 73 after the Fox's RR73.
func TestHoundInService(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	cfg.Display.LogDecodes = false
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
	// The Fox works others with DXpedition messages.
	res := []decoder.Decode{{Message: "K1ABC RR73; W9XYZ <XX9FOX> -10", FreqHz: 360}, {Message: "CQ XX9FOX AB12", FreqHz: 300}}
	s.noteFoxes(res)
	if !res[1].Fox || !s.isFox("XX9FOX") || s.isFox("DL1ABC") {
		t.Fatalf("fox detection: %+v", res)
	}
	slot := decoder.FT8.SlotStart(time.Now())
	if err := s.Answer(decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "CQ XX9FOX AB12", SNR: -12}, 700); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); st.FreqHz < houndMinHz || st.Message != "XX9FOX DA2E JO31" {
		t.Fatalf("hound call: %+v", st)
	}
	s.seqOnDecodes("A", []decoder.Decode{{Message: "W9XYZ RR73; DA2E <XX9FOX> -08", FreqHz: 420, SNR: -11}})
	if st := s.TXState(); st.FreqHz != 420 || st.Message != "XX9FOX DA2E R-11" {
		t.Fatalf("R-report not on the Fox's frequency: %+v", st)
	}
	s.seqOnDecodes("A", []decoder.Decode{{Message: "DA2E RR73; K1ABC <XX9FOX> -09", FreqHz: 420}})
	time.Sleep(100 * time.Millisecond)
	if st := s.TXState(); st.QSOState != "idle" || st.Pending || st.Transmitting {
		t.Errorf("after Fox RR73 (no 73 for a Hound): %+v", st)
	}
}
