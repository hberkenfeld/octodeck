package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// The station we gave up on answers late: OctoDeck goes on by itself,
// unless another QSO runs.
func TestLateReplyPickedUp(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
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

	// Busy with a CQ: the late answer is left alone.
	q := &qso.Seq{MyCall: "DA2E", Mode: decoder.FT8}
	q.StartCQ()
	s.seqMu.Lock()
	s.seq = &seqState{q: q, letter: "A"}
	s.seqMu.Unlock()
	s.late = lateReply{call: "DL1ABC", letter: "A", freqHz: 1400, at: s.clock()}
	late := []decoder.Decode{{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "DA2E DL1ABC -12", SNR: -9}}
	s.pickUpLateReply("A", late)
	if st := s.TXState(); st.DXCall == "DL1ABC" {
		t.Fatalf("picked up while busy: %+v", st)
	}

	// Idle: picked up.
	s.stopSeq()
	s.pickUpLateReply("A", late)
	st := s.TXState()
	if st.DXCall != "DL1ABC" || st.Message != "DL1ABC DA2E R-09" || st.FreqHz != 1400 {
		t.Fatalf("not picked up: %+v", st)
	}
	if s.late.call != "" {
		t.Error("late call not cleared")
	}

	// Too late (after 3 minutes): ignored.
	s.HaltTX()
	s.late = lateReply{call: "K1ABC", letter: "A", freqHz: 1400, at: s.clock().Add(-4 * time.Minute)}
	s.pickUpLateReply("A", []decoder.Decode{{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "DA2E K1ABC -12"}})
	if st := s.TXState(); st.DXCall == "K1ABC" {
		t.Errorf("picked up after the window: %+v", st)
	}
}

func TestGaveUpRecorded(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	q := &qso.Seq{MyCall: "DA2E", Mode: decoder.FT8}
	q.Answer(decoder.Decode{Message: "CQ DL1ABC JO62"}, s.clock())
	s.seq = &seqState{q: q, letter: "B", freqHz: 1700}
	for i := 0; i < qso.MaxRepeats; i++ {
		s.afterTransmit(nil, 0, false, false)
	}
	if s.late.call != "DL1ABC" || s.late.letter != "B" || s.late.freqHz != 1700 {
		t.Errorf("give-up not recorded: %+v", s.late)
	}
}
