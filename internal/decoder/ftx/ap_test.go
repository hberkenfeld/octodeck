package ftx

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// TestAPGain: with the own call as a-priori knowledge, answers that the
// normal decoder misses in the bench set are found and marked as AP.
func TestAPGain(t *testing.T) {
	cases := []struct{ wav, mycall, want string }{
		{"test_05.wav", "TA1NGE", "TA1NGE RA3TPE LO25"},
		{"test_05.wav", "HB9BIN", "HB9BIN UR7HN RR73"},
		{"test_15.wav", "R1CBP", "R1CBP IZ5ILK 73"},
		{"test_30.wav", "G3WAG", "G3WAG SP4TXI KO03"},
	}
	for _, c := range cases {
		s, rate := loadWAV(t, filepath.Join("testdata", "bench", c.wav))
		d, err := New(decoder.FT8)
		if err != nil {
			t.Fatal(err)
		}
		plain, _ := d.Decode(s, rate, time.Time{})
		for _, x := range plain {
			if x.Message == c.want {
				t.Fatalf("%s: %q is decoded without AP, pick another case", c.wav, c.want)
			}
		}
		res, _ := d.DecodeAP(s, rate, time.Time{}, AP{MyCall: c.mycall})
		found := false
		for _, x := range res {
			if x.Message == c.want {
				found = true
				if x.AP != 2 {
					t.Errorf("%s: %q has AP=%d, want 2", c.wav, c.want, x.AP)
				}
			}
		}
		if !found {
			t.Errorf("%s: AP with %s does not find %q", c.wav, c.mycall, c.want)
		}
	}
}

// TestAPNoFalseDecodes: own call and QSO partner that are not on the air
// must not produce decodes over the whole bench set.
func TestAPNoFalseDecodes(t *testing.T) {
	wavs, _ := filepath.Glob(filepath.Join("testdata", "bench", "*.wav"))
	sort.Strings(wavs)
	if len(wavs) == 0 {
		t.Fatal("no bench files")
	}
	d, _ := New(decoder.FT8)
	for _, wav := range wavs {
		s, rate := loadWAV(t, wav)
		for _, ap := range []AP{{MyCall: "DF1QR"}, {MyCall: "DF1QR", DXCall: "VP2MAA"}} {
			res, _ := d.DecodeAP(s, rate, time.Time{}, ap)
			for _, x := range res {
				if x.AP > 0 || strings.Contains(x.Message, "DF1QR") {
					t.Errorf("%s %+v: false decode %q (AP%d)", filepath.Base(wav), ap, x.Message, x.AP)
				}
			}
		}
	}
}
