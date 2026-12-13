package app

import (
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/spectrum"
)

// TestAutoSequenceInService drives a search-and-pounce QSO through the
// service: double-click answer, report, RR73, 73 and the log entry.
func TestAutoSequenceInService(t *testing.T) {
	radio := &fakeRadio{}
	var mu sync.Mutex
	var logged []QSOLogEntry
	cfgDir := t.TempDir()
	s, err := New(filepath.Join(cfgDir, "c.json"), func(name string, data any) {
		if name == EventQSOLogged {
			mu.Lock()
			logged = append(logged, data.(QSOLogEntry))
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31LK"}
	cfg.Display.LogDecodes = false
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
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

	// Band occupancy: 1500 Hz is busy in both periods, so the answer to a
	// CQ moves to a free frequency.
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

	slot := decoder.FT8.SlotStart(time.Now()) // even or odd, Answer picks the other
	err = s.Answer(decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, SNR: -8, Message: "CQ DL1ABC JO62"}, 1500)
	if err != nil {
		t.Fatal(err)
	}
	if f := s.TXState().FreqHz; f >= 1400 && f <= 1600 {
		t.Errorf("answer on busy %v Hz, want a free frequency", f)
	}
	if st := s.TXState(); st.Message != "DL1ABC DA2E JO31" || st.QSOState != "sent_grid" || st.DXCall != "DL1ABC" {
		t.Fatalf("after answer: %+v", st)
	}

	s.seqOnDecodes("A", []decoder.Decode{{Message: "DA2E DL1ABC -12", SNR: -6}})
	if st := s.TXState(); st.Message != "DL1ABC DA2E R-06" || st.QSOState != "sent_r_rpt" {
		t.Fatalf("after report: %+v", st)
	}
	s.seqOnDecodes("A", []decoder.Decode{{Message: "DA2E DL1ABC RR73", SNR: -5}})
	if st := s.TXState(); st.Message != "DL1ABC DA2E 73" || st.QSOState != "sent_73" {
		t.Fatalf("after RR73: %+v", st)
	}

	deadline = time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(logged)
		mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	mu.Lock()
	if len(logged) != 1 {
		t.Fatalf("logged = %+v", logged)
	}
	l := logged[0]
	if l.Call != "DL1ABC" || l.Grid != "JO62" || l.RSTSent != "-05" || l.RSTRcvd != "-12" || l.Band != "20m" || l.Logged {
		t.Errorf("log entry = %+v (Wavelog not configured, so Logged=false)", l)
	}
	mu.Unlock()

	if s.TXState().CQ {
		t.Error("S&P QSO reported as CQ")
	}

	// The DX did not get our 73 and the QSO completes again: no second log.
	if err := s.Answer(decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, SNR: -8, Message: "DA2E DL1ABC RR73"}, 1500); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	mu.Lock()
	if len(logged) != 2 || !logged[1].Duplicate || logged[1].Logged {
		t.Errorf("second completion: %+v", logged)
	}
	mu.Unlock()
	adi2, _ := os.ReadFile(filepath.Join(cfgDir, "octodeck.adi"))
	if strings.Count(string(adi2), "<call:6>DL1ABC") != 1 {
		t.Errorf("duplicate written to local ADIF:\n%s", adi2)
	}
	if err := s.CallCQ(1500, "even"); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); !st.CQ || st.QSOState != "cq" || st.Message != "CQ DA2E JO31" {
		t.Errorf("after CallCQ: %+v", st)
	}

	adi, err := os.ReadFile(filepath.Join(cfgDir, "octodeck.adi"))
	if err != nil || !strings.Contains(string(adi), "<eoh>") || !strings.Contains(string(adi), "<call:6>DL1ABC") ||
		!strings.Contains(string(adi), "<station_callsign:4>DA2E") {
		t.Errorf("local ADIF log: %v\n%s", err, adi)
	}

	// HALT ends the sequence.
	s.HaltTX()
	if st := s.TXState(); st.QSOState != "idle" || st.Pending || st.CQ {
		t.Errorf("after HALT: %+v", st)
	}
}
