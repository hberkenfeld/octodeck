package rx

import (
	"math"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestDecimatorKeepsTone(t *testing.T) {
	d := NewDecimator(24000)
	in := make([]float32, 24000)
	for i := range in {
		in[i] = float32(math.Sin(2 * math.Pi * 1500 * float64(i) / 24000))
	}
	var out []float32
	for i := 0; i < len(in); i += 128 { // packet-sized chunks
		out = d.Process(out, in[i:min(i+128, len(in))])
	}
	if len(out) < 11990 || len(out) > 12000 {
		t.Fatalf("len = %d", len(out))
	}
	var rms float64
	for _, v := range out[1000:] {
		rms += float64(v * v)
	}
	rms = math.Sqrt(rms / float64(len(out)-1000))
	if rms < 0.65 || rms > 0.76 { // 1/sqrt(2) for an unattenuated sine
		t.Errorf("1500 Hz tone rms = %.3f", rms)
	}

	// A 9 kHz tone must be suppressed (it would alias to 3 kHz).
	d = NewDecimator(24000)
	for i := range in {
		in[i] = float32(math.Sin(2 * math.Pi * 9000 * float64(i) / 24000))
	}
	out = d.Process(nil, in)
	rms = 0
	for _, v := range out[1000:] {
		rms += float64(v * v)
	}
	rms = math.Sqrt(rms / float64(len(out)-1000))
	if rms > 0.01 {
		t.Errorf("9 kHz tone rms after decimation = %.4f", rms)
	}
}

func TestCollectorSlots(t *testing.T) {
	c := NewCollector(decoder.FT8)
	// Stream starts 3 s into a slot; first slot must be skipped (too much missing),
	// the following slots emitted with 14.5 s each.
	t0 := time.Date(2026, 12, 13, 12, 0, 3, 0, time.UTC)
	chunk := make([]float32, 64) // 64 samples at 12 kHz ≈ 5.33 ms
	var slots []Slot
	now := t0
	for i := 0; i < 12000*50/64; i++ {
		now = now.Add(time.Duration(64) * time.Second / OutRate)
		slots = append(slots, c.Add(chunk, now)...)
	}
	if len(slots) != 2 {
		t.Fatalf("got %d slots, want 2", len(slots))
	}
	want := []time.Time{t0.Add(12 * time.Second), t0.Add(27 * time.Second)}
	for i, s := range slots {
		if !s.Start.Equal(want[i]) {
			t.Errorf("slot %d start = %v, want %v", i, s.Start, want[i])
		}
		if len(s.Samples) != int(14.5*OutRate) {
			t.Errorf("slot %d has %d samples", i, len(s.Samples))
		}
	}
}

func TestCollectorSmallGapIsPadded(t *testing.T) {
	c := NewCollector(decoder.FT4)
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 500_000_000, time.UTC) // 0.5 s late
	chunk := make([]float32, 120)
	now := t0
	var slots []Slot
	for i := 0; i < 12000*8/120; i++ {
		now = now.Add(10 * time.Millisecond)
		slots = append(slots, c.Add(chunk, now)...)
	}
	if len(slots) != 1 || !slots[0].Start.Equal(time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("slots = %d %v", len(slots), slots)
	}
}

func TestCollectorShift(t *testing.T) {
	c := NewCollector(decoder.FT8)
	c.Shift(time.Second) // before the first samples: no effect
	if !c.ref.IsZero() {
		t.Fatal("ref set by Shift")
	}
	now := time.Date(2026, 12, 14, 9, 0, 1, 0, time.UTC)
	c.Add(make([]float32, 1200), now)
	ref := c.ref
	c.Shift(-400 * time.Millisecond)
	if c.ref.Sub(ref) != -400*time.Millisecond {
		t.Fatalf("shift %v", c.ref.Sub(ref))
	}
}
