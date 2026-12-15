package app

import (
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestSpotDial(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cases := []struct {
		rf   int64
		mode decoder.Mode
		want float64
	}{
		{21_075_200, decoder.FT8, 21.074}, // standard FT8
		{14_081_300, decoder.FT4, 14.080}, // standard FT4
		{21_091_400, decoder.FT8, 21.091}, // own DXpedition frequency (Fox at 400 Hz)
		{21_085_600, decoder.FT8, 21.085}, // DXpedition on 21.085 (signal at 600 Hz)
		{10_131_800, decoder.FT8, 10.131}, // below the standard 10.136
	}
	for _, c := range cases {
		if got := s.spotDial("ZZ9ZZ", c.rf, c.mode); got != c.want {
			t.Errorf("%d %s: %.4f, want %.4f", c.rf, c.mode, got, c.want)
		}
	}
}
