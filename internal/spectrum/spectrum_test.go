package spectrum

import (
	"math"
	"math/rand"
	"testing"
)

func noisy(n int, seed int64) []float32 {
	r := rand.New(rand.NewSource(seed))
	s := make([]float32, n)
	for i := range s {
		s[i] = float32(r.NormFloat64() * 0.01)
	}
	return s
}

func addTone(s []float32, hz, amp float64) {
	for i := range s {
		s[i] += float32(amp * math.Sin(2*math.Pi*hz*float64(i)/12000))
	}
}

func TestBandPowerFindsTone(t *testing.T) {
	s := noisy(12000*14, 1)
	addTone(s, 1012, 0.05)
	p := BandPower(s, 12000)
	if len(p) != NumBins {
		t.Fatalf("%d bins", len(p))
	}
	b := BinOf(1012)
	floor := median(p)
	if p[b]-floor < 20 {
		t.Errorf("tone bin only %.1f dB above floor", p[b]-floor)
	}
	if p[BinOf(2000)]-floor > 3 {
		t.Errorf("empty bin %.1f dB above floor", p[BinOf(2000)]-floor)
	}
}

func TestFreeFindsGap(t *testing.T) {
	var o Occupancy
	// Signals everywhere between 300 and 2800 Hz except 1600–1900 Hz.
	for slot := 0; slot < 4; slot++ {
		s := noisy(12000*14, int64(slot))
		for f := 310.0; f < 2800; f += 60 {
			if f > 1600 && f < 1900 {
				continue
			}
			addTone(s, f, 0.03)
		}
		o.Add(BandPower(s, 12000), nil, 50)
	}
	f, ok := o.Free(300, 2800, 100, 50)
	if !ok {
		t.Fatal("no gap found")
	}
	if f < 1600 || f+50 > 1900 {
		t.Errorf("suggested %.0f Hz, want a signal inside 1600–1900 Hz", f)
	}
}

func TestDecodesMarkBusy(t *testing.T) {
	var o Occupancy
	s := noisy(12000*14, 7)
	// Weak decoded signal at 1000 Hz that is not visible in the power data.
	o.Add(BandPower(s, 12000), []float64{1000}, 50)
	prof := o.Profile()
	if prof[BinOf(1010)] < 10 || prof[BinOf(1040)] < 10 {
		t.Error("decoded signal not marked busy")
	}
	if prof[BinOf(1200)] >= busyDB {
		t.Error("free bin marked busy")
	}
}

func TestOccupancyKeepsLastSlots(t *testing.T) {
	o := Occupancy{MaxSlots: 2}
	for i := 0; i < 5; i++ {
		o.Add(make([]float64, NumBins), nil, 50)
	}
	if o.Slots() != 2 {
		t.Errorf("slots = %d", o.Slots())
	}
}

func TestQuietestOnFullBand(t *testing.T) {
	var o Occupancy
	// Signals every 25 Hz from 300 to 2800 Hz; those near 2000 Hz are weaker.
	for slot := 0; slot < 4; slot++ {
		s := noisy(12000*14, int64(slot))
		for f := 305.0; f < 2800; f += 25 {
			amp := 0.03
			if f > 1960 && f < 2060 {
				amp = 0.01
			}
			addTone(s, f, amp)
		}
		o.Add(BandPower(s, 12000), nil, 50)
	}
	f, ok := o.Quietest(300, 2800, 50)
	if !ok {
		t.Fatal("no quietest place")
	}
	if f < 1930 || f > 2070 {
		t.Errorf("quietest place %.0f Hz, want near the weak signal at ~2000 Hz", f)
	}
}
