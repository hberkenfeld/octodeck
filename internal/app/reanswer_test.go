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

	// Two DXpeditions (Hound): the second click replaces the first.
	s.noteFoxes([]decoder.Decode{{Message: "K1ABC RR73; W9XYZ <VP2MAA> -12"}, {Message: "N1AA RR73; K2BB <A33AA> -08"}})
	f1 := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "CQ VP2MAA FK86", SNR: -12, FreqHz: 400}
	f2 := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "N1AA RR73; K2BB <A33AA> -08", SNR: -15, FreqHz: 600}
	if err := s.Answer(f1, 1500); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); st.DXCall != "VP2MAA" {
		t.Fatalf("hound 1: %+v", st)
	}
	if err := s.Answer(f2, 1500); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); st.DXCall != "A33AA" || st.Message != "A33AA DF1QR JO31" {
		t.Fatalf("hound 2 did not replace: %+v", st)
	}
	s.seqMu.Lock()
	dx := s.seq.q.DXCall
	s.seqMu.Unlock()
	if dx != "A33AA" {
		t.Fatalf("sequence still on %s", dx)
	}

	// Calling CQ: answering a caller keeps CQ mode for afterwards.
	if err := s.CallCQ(1500, "even"); err != nil {
		t.Fatal(err)
	}
	c := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "DF1QR K2BB EN52", SNR: -7, FreqHz: 1500}
	if err := s.Answer(c, 1500); err != nil {
		t.Fatal(err)
	}
	s.seqMu.Lock()
	cq := s.seq.q.CQMode()
	s.seqMu.Unlock()
	if !cq {
		t.Fatal("CQ mode lost after answering a caller")
	}

	// Hunting survives moving TX (EnableTX); "TX off" ends it.
	s.SetAutoHunt(true, []string{"dxcc"})
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	if !s.HuntState().Enabled {
		t.Fatal("EnableTX ended hunting")
	}
	s.DisableTX()
	if s.HuntState().Enabled {
		t.Fatal("DisableTX should end hunting")
	}
}
