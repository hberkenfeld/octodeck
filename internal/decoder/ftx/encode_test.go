package ftx

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// TestEncodeDecodeRoundTrip synthesises messages and decodes them again.
func TestEncodeDecodeRoundTrip(t *testing.T) {
	cases := []struct {
		mode decoder.Mode
		text string
		f0   float64
	}{
		{decoder.FT8, "CQ DA2E JO31", 1500},
		{decoder.FT8, "DL1ABC DF1QR R-12", 800},
		{decoder.FT4, "CQ TEST DA2E JO31", 1200},
		// Fox/Hound DXpedition message (i3=0 n3=1); the Fox call comes from
		// the 10-bit hash table.
		{decoder.FT8, "K1ABC RR73; DA2E <A33AA> -08", 540},
		{decoder.FT8, "W9XYZ RR73; DL1ABC <KH1/KH7Z> +02", 360},
		// Directed CQ.
		{decoder.FT8, "CQ DX DA2E JO31", 900},
		{decoder.FT4, "CQ NA DA2E JO31", 1300},
		// MSHV-style special message from a normal station (own call hashed).
		{decoder.FT8, "K1ABC RR73; W9XYZ <DA2E> -14", 1700},
		{decoder.FT8, "K1ABC RR73; W9XYZ <DA2E/P> -30", 1100},
	}
	for _, c := range cases {
		tones, err := Encode(c.mode, c.text)
		if err != nil {
			t.Fatalf("%s: %v", c.text, err)
		}
		want := 79
		if c.mode == decoder.FT4 {
			want = 105
		}
		if len(tones) != want {
			t.Fatalf("%s: %d tones", c.text, len(tones))
		}

		// Place the signal 0.5 s into the slot, like a real transmission.
		sig := Synthesize(c.mode, tones, c.f0, SampleRate)
		slot := make([]float32, int((c.mode.Period()-500*time.Millisecond).Seconds()*SampleRate))
		off := SampleRate / 2
		for i, v := range sig {
			if off+i < len(slot) {
				slot[off+i] = 0.3 * v
			}
		}

		d, _ := New(c.mode)
		res, err := d.Decode(slot, SampleRate, time.Now())
		if err != nil {
			t.Fatal(err)
		}
		ok := false
		for _, r := range res {
			if r.Message == c.text {
				ok = true
				if r.FreqHz < c.f0-5 || r.FreqHz > c.f0+5 {
					t.Errorf("%s: freq %.1f, want %.0f", c.text, r.FreqHz, c.f0)
				}
				if r.DT < -0.2 || r.DT > 0.2 {
					t.Errorf("%s: DT %.2f, want about 0", c.text, r.DT)
				}
			}
		}
		if !ok {
			t.Errorf("%s (%s): not decoded back; got %+v", c.text, c.mode, res)
		}
	}
}

func TestEncodeRejectsGarbage(t *testing.T) {
	if _, err := Encode(decoder.FT8, "THIS MESSAGE IS FAR TOO LONG FOR FT8"); err == nil {
		t.Error("expected error")
	}
}
