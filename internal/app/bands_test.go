package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestBandPlan(t *testing.T) {
	if b, ok := standardBand(14.074, decoder.FT8); !ok || b.Band != "20m" {
		t.Errorf("14.074 FT8: %+v %v", b, ok)
	}
	if b, ok := standardBand(7.0475, decoder.FT4); !ok || b.Band != "40m" {
		t.Errorf("7.0475 FT4: %+v %v", b, ok)
	}
	if _, ok := standardBand(14.090, decoder.FT8); ok {
		t.Error("14.090 is not a standard FT8 frequency")
	}
	if b, ok := findBand("160M"); !ok || b.FT4 != 0 {
		t.Errorf("160m: %+v", b)
	}
}

func TestTuneBand(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := s.sliceByLetter("A"); ok {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	if err := s.TuneBand("A", "40m", "FT4"); err != nil {
		t.Fatal(err)
	}
	if err := s.TuneBand("A", "160m", "FT4"); err == nil {
		t.Error("160 m FT4 must fail")
	}
	if err := s.TuneBand("Z", "40m", "FT8"); err == nil {
		t.Error("unknown slice must fail")
	}
	// The fake slice stays on 14.074 (FT8): switching to FT4 moves it to 14.080.
	if err := s.SetSliceMode("A", "FT4"); err != nil {
		t.Fatal(err)
	}
	cmds := strings.Join(radio.commands(), "\n")
	for _, want := range []string{"slice tune 0 7.047500", "slice tune 0 14.080000"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("missing %q in\n%s", want, cmds)
		}
	}
	if strings.Contains(cmds, "mode=DIGU") {
		t.Error("slice is already DIGU; mode must not be set")
	}
}
