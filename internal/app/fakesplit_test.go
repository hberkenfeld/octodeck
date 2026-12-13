package app

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
)

func TestFakeSplitMath(t *testing.T) {
	cases := []struct {
		f     float64
		audio float64
		xit   int
	}{
		{500, 1500, -1000}, {800, 1800, -1000}, {1200, 1700, -500}, {1500, 1500, 0}, {1999, 1999, 0},
		{2000, 1500, 500}, {2700, 1700, 1000}, {250, 1750, -1500},
	}
	for _, c := range cases {
		a, x := fakeSplit(c.f, true)
		if a != c.audio || x != c.xit {
			t.Errorf("%v Hz: audio %v xit %d, want %v %d", c.f, a, x, c.audio, c.xit)
		}
		if a < 1500 || a >= 2000 {
			t.Errorf("%v Hz: audio %v outside 1500–2000", c.f, a)
		}
	}
	if a, x := fakeSplit(700, false); a != 700 || x != 0 {
		t.Errorf("off: %v %d", a, x)
	}
}

func TestFakeSplitCommands(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.TX.FakeSplit = true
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
	if err := s.Transmit("CQ DA2E JO31", 500, "even"); err != nil {
		t.Fatal(err)
	}
	if err := s.Transmit("CQ DA2E JO31", 2700, "even"); err != nil {
		t.Fatal(err)
	}
	s.DisableTX()
	cmds := strings.Join(radio.commands(), "\n")
	order := []string{
		"slice set 0 xit_freq=-1000", "slice set 0 xit_on=1", "transmit set filter_low=1400 filter_high=1650",
		"slice set 0 xit_freq=1000", "transmit set filter_low=1600 filter_high=1850",
		"slice set 0 xit_freq=0", "slice set 0 xit_on=0",
	}
	pos := 0
	for _, want := range order {
		i := strings.Index(cmds[pos:], want)
		if i < 0 {
			t.Fatalf("missing %q (in order) in\n%s", want, cmds)
		}
		pos += i + len(want)
	}
}

// If the radio never reports the XIT, OctoDeck does not transmit.
func TestFakeSplitNotConfirmed(t *testing.T) {
	old := xitConfirmWait
	xitConfirmWait = 100 * time.Millisecond
	defer func() { xitConfirmWait = old }()
	radio := &fakeRadio{noXITStatus: true}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.TX.FakeSplit = true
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
	if err := s.Transmit("CQ DA2E JO31", 700, "even"); err == nil || !strings.Contains(err.Error(), "XIT") {
		t.Fatalf("want XIT error, got %v", err)
	}
	if st := s.TXState(); st.Pending || st.Transmitting {
		t.Errorf("TX started without confirmed XIT: %+v", st)
	}
	if n := strings.Count(strings.Join(radio.commands(), "\n"), "xit_on=1"); n != 2 {
		t.Errorf("xit_on=1 sent %d times, want 2 (one retry)", n)
	}
}
