package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
)

func TestAutoReconnectResumes(t *testing.T) {
	old := reconnectFirst
	reconnectFirst = 100 * time.Millisecond
	defer func() { reconnectFirst = old }()

	radio := &fakeRadio{}
	var states []RadioState
	emit := func(name string, data any) {
		if name == EventRadioState {
			states = append(states, data.(RadioState))
		}
	}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), emit)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	cfg.TX.AutoFreeCQ = false
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	waitUntil(t, "slice A", func() bool { return len(s.Slices()) > 0 })
	if err := s.StartDecode("A", "FT8"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	s.SetAutoHunt(true, []string{"dxcc"})
	// A CQ run on 1200 Hz, odd period.
	q, err := s.newSeq("FT8")
	if err != nil {
		t.Fatal(err)
	}
	q.StartCQ()
	s.seqMu.Lock()
	s.seq = &seqState{q: q, letter: "A", freqHz: 1200, parity: "odd"}
	s.seqMu.Unlock()

	radio.drop() // DSL reconnect
	waitUntil(t, "reconnected", func() bool {
		radio.mu.Lock()
		defer radio.mu.Unlock()
		return radio.accepted >= 2 && s.RadioState().Connected
	})
	waitUntil(t, "decoding again", func() bool { return s.decoding("A") })
	waitUntil(t, "TX again", func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.tx != nil && s.tx.letter == "A"
	})
	waitUntil(t, "hunting again", func() bool { return s.HuntState().Enabled })
	waitUntil(t, "CQ again", func() bool {
		s.seqMu.Lock()
		defer s.seqMu.Unlock()
		return s.seq != nil && s.seq.q.CQMode() && s.seq.freqHz == 1200 && s.seq.parity == "odd"
	})

	// A disconnect by the user is not undone.
	s.Disconnect()
	time.Sleep(400 * time.Millisecond)
	radio.mu.Lock()
	n := radio.accepted
	radio.mu.Unlock()
	if n != 2 || s.RadioState().Connected {
		t.Fatalf("reconnected after Disconnect: %d", n)
	}
}

func TestAutoReconnectOff(t *testing.T) {
	old := reconnectFirst
	reconnectFirst = 100 * time.Millisecond
	defer func() { reconnectFirst = old }()
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t), NoReconnect: true}
	s.SaveConfig(cfg)
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	radio.drop()
	time.Sleep(600 * time.Millisecond)
	radio.mu.Lock()
	n := radio.accepted
	radio.mu.Unlock()
	if n != 1 {
		t.Fatalf("reconnected although off: %d", n)
	}
}
