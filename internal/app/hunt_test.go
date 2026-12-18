package app

import (
	"path/filepath"
	"strings"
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
		{Slice: "B", Slot: slot, SNR: 0, Message: "CQ NA ZL1AB RF70", New: []string{worked.NewDXCC}, Continent: "OC", NotForMe: true},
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

func TestHuntOnlyManualOff(t *testing.T) {
	s, called, mu := newHuntService(t)
	now := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	var cmu sync.Mutex
	s.now = func() time.Time { cmu.Lock(); defer cmu.Unlock(); return now }
	s.SetAutoHunt(true, nil)
	// An hour without any operator activity: still hunting.
	cmu.Lock()
	now = now.Add(time.Hour)
	cmu.Unlock()
	s.huntOnDecodes([]decoder.Decode{{Slice: "A", Slot: now, Message: "CQ VP8ABC GD18", New: []string{worked.NewDXCC}}}, now)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 1 {
		t.Errorf("not called after an hour: %v", *called)
	}
	mu.Unlock()
	// A finished QSO does not end it either.
	s.stopSeq()
	if st := s.HuntState(); !st.Enabled {
		t.Errorf("hunting ended: %+v", st)
	}
	// HALT (manual) does.
	s.HaltTX()
	if st := s.HuntState(); st.Enabled || st.Info != "HALT" {
		t.Errorf("after HALT: %+v", st)
	}
}

// After a hunted QSO ends, hunting goes on with the next station.
func TestHuntContinuesAfterQSO(t *testing.T) {
	s, called, mu := newHuntService(t)
	slot := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	s.SetAutoHunt(true, []string{worked.NewDXCC, worked.NewDXCCMode})
	s.huntCallFn = func(d decoder.Decode) error {
		mu.Lock()
		*called = append(*called, d.Message)
		mu.Unlock()
		// Like Answer: a running sequence.
		s.seqMu.Lock()
		s.seq = &seqState{q: &qso.Seq{MyCall: "DA2E", State: qso.SentGrid}, letter: d.Slice}
		s.seqMu.Unlock()
		return nil
	}
	s.huntOnDecodes([]decoder.Decode{{Slice: "A", Slot: slot, Message: "CQ 7Z1AO LL56", New: []string{worked.NewDXCC}}}, slot)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	if st := s.HuntState(); st.Target != "7Z1AO" {
		t.Fatalf("state %+v", st)
	}
	s.huntLogged("7Z1AO")
	s.stopSeq() // the sequence ends after our 73
	if st := s.HuntState(); !st.Enabled || st.Target != "" || st.Info != "7Z1AO: QSO logged" {
		t.Errorf("after QSO: %+v", st)
	}
	slot2 := slot.Add(15 * time.Second)
	s.huntOnDecodes([]decoder.Decode{{Slice: "A", Slot: slot2, Message: "CQ EA8ABC IL18", New: []string{worked.NewDXCCMode}}}, slot2)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	if len(*called) != 2 || (*called)[1] != "CQ EA8ABC IL18" {
		t.Errorf("calls %v", *called)
	}
	mu.Unlock()
	// Changing the reasons while a call runs keeps the target.
	s.SetAutoHunt(true, []string{worked.NewDXCC})
	if st := s.HuntState(); st.Target != "EA8ABC" || len(st.Reasons) != 1 {
		t.Errorf("after reason change: %+v", st)
	}
}

// A second decision while a call is being set up must not call another
// station (TX would jump to its slice and stop the first QSO).
func TestHuntNoSecondCallWhileCalling(t *testing.T) {
	s, calls, mu := newHuntService(t)
	s.hunt.mu.Lock()
	s.hunt.on = true
	s.hunt.calling = true
	s.hunt.cands = []huntCand{{d: decoder.Decode{Slice: "C", Message: "CQ K1ABC FN42", SNR: -5}, reason: "dxcc", rank: 0}}
	s.hunt.mu.Unlock()
	s.huntDecide()
	mu.Lock()
	defer mu.Unlock()
	if len(*calls) != 0 {
		t.Fatalf("called %v while another call was being set up", *calls)
	}
}

func TestOwnDAXTX(t *testing.T) {
	m := map[uint32]daxTXStream{
		0x84000001: {client: "7DEB9C6D", tx: false},
		0x84000000: {client: "7DEB9C6D", tx: true},
		0x84000005: {client: "11111111", tx: false},
	}
	if id, ok := ownDAXTXLocked(m, "7DEB9C6D"); !ok || id != 0x84000000 {
		t.Fatalf("%v %08X", ok, id)
	}
	if _, ok := ownDAXTXLocked(m, "22222222"); ok {
		t.Fatal("foreign stream taken as own")
	}
}

func TestCQForMe(t *testing.T) {
	for _, c := range []struct {
		msg, from, my, their string
		want                 bool
	}{
		{"CQ K1ABC FN42", "K1ABC", "EU", "NA", true},
		{"CQ EU K1ABC FN42", "K1ABC", "EU", "NA", true},
		{"CQ NA DL1ABC JO31", "DL1ABC", "EU", "EU", false},
		{"CQ DX K1ABC FN42", "K1ABC", "EU", "NA", true},
		{"CQ DX DL1ABC JO31", "DL1ABC", "EU", "EU", false},
		{"CQ WI K9XYZ EN52", "K9XYZ", "EU", "NA", false},
		{"CQ POTA K1ABC FN42", "K1ABC", "EU", "NA", false},
		{"CQ TEST K1ABC FN42", "K1ABC", "EU", "NA", false},
		{"CQ <PJ4/K1ABC>", "<PJ4/K1ABC>", "EU", "SA", true},
		{"K1ABC DL1ABC JO31", "DL1ABC", "EU", "EU", false},
	} {
		if got := cqForMe(c.msg, c.from, c.my, c.their); got != c.want {
			t.Errorf("%q: got %v, want %v", c.msg, got, c.want)
		}
	}
}

func TestSortHuntCands(t *testing.T) {
	mk := func(call string, rank int, snr int, dist float64) huntCand {
		return huntCand{d: decoder.Decode{Message: "CQ " + call + " FN42", SNR: snr}, rank: rank, distKm: dist}
	}
	base := []huntCand{
		mk("NEAR", 4, 10, 800), mk("FAR", 4, -15, 9000), mk("NODIST", 4, 5, -1), mk("NEWDXCC", 0, -20, 300),
	}
	order := func(c []huntCand) string {
		var s []string
		for _, x := range c {
			p, _ := qso.Parse(x.d.Message)
			s = append(s, p.From)
		}
		return strings.Join(s, ",")
	}
	c := append([]huntCand(nil), base...)
	sortHuntCands(c, "snr")
	if got := order(c); got != "NEWDXCC,NEAR,NODIST,FAR" {
		t.Errorf("snr: %s", got)
	}
	c = append([]huntCand(nil), base...)
	sortHuntCands(c, "distance")
	if got := order(c); got != "NEWDXCC,FAR,NEAR,NODIST" {
		t.Errorf("distance: %s", got)
	}
}
