package app

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

func newHuntService(t *testing.T) (*Service, *[]string, *sync.Mutex) {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Close(s) })
	var mu sync.Mutex
	var called []string
	s.huntCallFn = func(d decoder.Decode) error {
		mu.Lock()
		called = append(called, d.Slice+":"+d.Message)
		mu.Unlock()
		return nil
	}
	return s, &called, &mu
}

func TestHuntPicksMostNeeded(t *testing.T) {
	s, called, mu := newHuntService(t)
	slot := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s.SetAutoHunt(true, nil)
	s.huntOnDecodes([]decoder.Decode{
		{Slice: "A", Slot: slot, SNR: 10, Message: "CQ K1ABC FN42", New: []string{worked.NewDXCCBand}, Continent: "NA"},
		{Slice: "A", Slot: slot, SNR: 20, Message: "CQ DL1XX JO31", New: []string{worked.NewCall}, Continent: "EU"},
		{Slice: "A", Slot: slot, SNR: 5, Message: "DA2E VP8AA -10", New: []string{worked.NewDXCC}},
	}, slot)
	s.huntOnDecodes([]decoder.Decode{
		{Slice: "B", Slot: slot, SNR: -15, Message: "CQ VP8ABC GD18", New: []string{worked.NewDXCC, worked.NewZone}, Continent: "SA"},
		{Slice: "B", Slot: slot, SNR: 0, Message: "CQ NA ZL1AB RF70", New: []string{worked.NewDXCC}, Continent: "OC"},
	}, slot)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 1 || (*called)[0] != "B:CQ VP8ABC GD18" {
		t.Errorf("called %v", *called)
	}
	mu.Unlock()
	if st := s.HuntState(); st.Target != "VP8ABC" || st.Reason != worked.NewDXCC || st.Slice != "B" {
		t.Errorf("state %+v", st)
	}

	// The same station is not called again right away.
	slot2 := slot.Add(30 * time.Second)
	s.huntOnDecodes([]decoder.Decode{
		{Slice: "B", Slot: slot2, SNR: -15, Message: "CQ VP8ABC GD18", New: []string{worked.NewDXCC}, Continent: "SA"},
		{Slice: "A", Slot: slot2, SNR: 10, Message: "CQ K1ABC FN42", New: []string{worked.NewDXCCBand}, Continent: "NA"},
	}, slot2)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 2 || (*called)[1] != "A:CQ K1ABC FN42" {
		t.Errorf("second call %v", *called)
	}
	mu.Unlock()
}

func TestHuntWaitsWhileBusy(t *testing.T) {
	s, called, mu := newHuntService(t)
	slot := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s.SetAutoHunt(true, []string{worked.NewDXCC})
	s.seqMu.Lock()
	s.seq = &seqState{q: &qso.Seq{MyCall: "DA2E", State: qso.SentGrid}, letter: "A"}
	s.seqMu.Unlock()
	s.huntOnDecodes([]decoder.Decode{
		{Slice: "A", Slot: slot, Message: "CQ VP8ABC GD18", New: []string{worked.NewDXCC}},
		{Slice: "A", Slot: slot, Message: "CQ K1ABC FN42", New: []string{worked.NewDXCCBand}}, // reason not selected
	}, slot)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 0 {
		t.Errorf("called while a QSO runs: %v", *called)
	}
	mu.Unlock()
}

func TestHuntStopsWithoutOperator(t *testing.T) {
	s, called, mu := newHuntService(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	var cmu sync.Mutex
	s.now = func() time.Time { cmu.Lock(); defer cmu.Unlock(); return now }
	s.SetAutoHunt(true, nil)
	cmu.Lock()
	now = now.Add(16 * time.Minute)
	cmu.Unlock()
	s.huntOnDecodes([]decoder.Decode{{Slice: "A", Slot: now, Message: "CQ VP8ABC GD18", New: []string{worked.NewDXCC}}}, now)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 0 {
		t.Errorf("called without operator: %v", *called)
	}
	mu.Unlock()
	if st := s.HuntState(); st.Enabled || st.Info == "" {
		t.Errorf("state %+v", st)
	}

	// HALT also ends hunting.
	s.SetAutoHunt(true, nil)
	s.HaltTX()
	if st := s.HuntState(); st.Enabled || st.Info != "HALT" {
		t.Errorf("after HALT: %+v", st)
	}
}

func TestCQDirectedAway(t *testing.T) {
	cases := []struct {
		msg, mine, theirs string
		away              bool
	}{
		{"CQ DX K1ABC FN42", "EU", "NA", false},
		{"CQ DX DL1ABC JO31", "EU", "EU", true},
		{"CQ NA K1ABC FN42", "EU", "NA", true},
		{"CQ EU K1ABC FN42", "EU", "NA", false},
		{"CQ POTA K1ABC FN42", "EU", "NA", false},
		{"CQ K1ABC FN42", "EU", "NA", false},
	}
	for _, c := range cases {
		if got := cqDirectedAway(c.msg, c.mine, c.theirs); got != c.away {
			t.Errorf("%s (%s→%s): %v", c.msg, c.mine, c.theirs, got)
		}
	}
}
