package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestCQTarget(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Station.Callsign, cfg.Station.Grid = "DA2E", "JO31LK"
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.SetCQTarget("xx"); err == nil {
		t.Fatal("bad target accepted")
	}
	cases := []struct {
		target string
		fits   map[string]bool
	}{
		{"", map[string]bool{"K1ABC": true, "DL1ABC": true}},
		{"DX", map[string]bool{"K1ABC": true, "JA1ABC": true, "DL1ABC": false, "G4ABC": false}},
		{"NA", map[string]bool{"K1ABC": true, "JA1ABC": false, "DL1ABC": false}},
		{"EU", map[string]bool{"DL1ABC": true, "K1ABC": false}},
	}
	for _, c := range cases {
		if err := s.SetCQTarget(c.target); err != nil {
			t.Fatal(err)
		}
		for call, want := range c.fits {
			if got := s.fitsCQTarget(call); got != want {
				t.Errorf("CQ %s: %s fits=%v, want %v", c.target, call, got, want)
			}
		}
	}

	// The sequencer sends the directed CQ and queues only matching callers.
	if err := s.SetCQTarget("dx"); err != nil {
		t.Fatal(err)
	}
	q, err := s.newSeq(decoder.FT8)
	if err != nil {
		t.Fatal(err)
	}
	if m := q.StartCQ(); m != "CQ DX DA2E JO31" {
		t.Fatalf("CQ message %q", m)
	}
	now := time.Date(2026, 12, 15, 1, 0, 0, 0, time.UTC)
	a := q.OnDecodes([]decoder.Decode{{Message: "DA2E DL1ABC JO40", SNR: 0}, {Message: "DA2E K1ABC FN42", SNR: -10}}, now)
	if a.Message != "K1ABC DA2E -10" {
		t.Fatalf("answer %q (queue %+v)", a.Message, q.Queue)
	}
}
