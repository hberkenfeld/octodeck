// Package rx turns a slice's audio stream into decoder input: it resamples
// to 12 kHz and cuts the stream into T/R slots.
package rx

import (
	"math"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// OutRate is the sample rate delivered to the decoders.
const OutRate = 12000

// Decimator low-pass filters and decimates by an integer factor.
type Decimator struct {
	factor int
	taps   []float32
	hist   []float32 // last len(taps)-1 input samples
	phase  int
}

// NewDecimator returns a decimator from inRate to OutRate. inRate must be
// an integer multiple of OutRate.
func NewDecimator(inRate int) *Decimator {
	f := inRate / OutRate
	if f < 1 {
		f = 1
	}
	d := &Decimator{factor: f}
	if f == 1 {
		return d
	}
	// Windowed-sinc low-pass, cutoff 5 kHz (FT8/FT4 live below 3 kHz).
	const n = 63
	cutoff := 5000.0 / float64(inRate)
	d.taps = make([]float32, n)
	var sum float64
	for i := 0; i < n; i++ {
		x := float64(i - (n-1)/2)
		v := 2 * cutoff
		if x != 0 {
			v = math.Sin(2*math.Pi*cutoff*x) / (math.Pi * x)
		}
		w := 0.54 - 0.46*math.Cos(2*math.Pi*float64(i)/float64(n-1)) // Hamming
		d.taps[i] = float32(v * w)
		sum += v * w
	}
	for i := range d.taps {
		d.taps[i] /= float32(sum)
	}
	d.hist = make([]float32, n-1)
	return d
}

// Process filters in and appends the decimated samples to dst.
func (d *Decimator) Process(dst, in []float32) []float32 {
	if d.factor == 1 {
		return append(dst, in...)
	}
	n := len(d.taps)
	buf := append(d.hist, in...)
	for i := n - 1; i < len(buf); i++ {
		if d.phase == 0 {
			var acc float32
			for k, t := range d.taps {
				acc += t * buf[i-k]
			}
			dst = append(dst, acc)
		}
		d.phase = (d.phase + 1) % d.factor
	}
	d.hist = append(d.hist[:0], buf[len(buf)-(n-1):]...)
	return dst
}

// Window returns the length of audio handed to the decoder per slot.
// It ends 0.5 s before the slot boundary so that decoding finishes in time
// to answer in the next slot.
func Window(m decoder.Mode) time.Duration {
	return m.Period() - 500*time.Millisecond
}

// maxMissing is the largest gap at the start of a slot that is padded with
// silence instead of skipping the slot.
const maxMissing = 1500 * time.Millisecond

// maxDrift is the clock difference between sample count and wall clock at
// which the collector re-aligns.
const maxDrift = 300 * time.Millisecond

// Slot is one slot of 12 kHz audio, starting at Start.
type Slot struct {
	Start   time.Time
	Samples []float32
}

// Collector cuts a continuous 12 kHz stream into slots. Sample times are
// derived from the arrival time of the first packet plus the sample count,
// and re-aligned when they drift from the wall clock (packet loss).
type Collector struct {
	mode decoder.Mode

	ref     time.Time // wall-clock time of stream sample 0
	total   int64     // samples received
	bufIdx0 int64     // stream index of buf[0]
	buf     []float32
	slot    time.Time // start of the next slot to emit
}

// NewCollector returns a collector for the mode's slot timing.
func NewCollector(m decoder.Mode) *Collector { return &Collector{mode: m} }

func samplesFor(d time.Duration) int64 {
	return int64(d.Seconds()*OutRate + 0.5)
}

// Shift moves the collector's time reference by d, for a correction of the
// clock it is fed with (automatic DT correction).
func (c *Collector) Shift(d time.Duration) {
	if !c.ref.IsZero() {
		c.ref = c.ref.Add(d)
	}
}

// Add appends samples that arrived at now and returns completed slots.
func (c *Collector) Add(samples []float32, now time.Time) []Slot {
	if len(samples) == 0 {
		return nil
	}
	n := int64(len(samples))
	if c.ref.IsZero() {
		c.ref = now.Add(-time.Duration(float64(n) / OutRate * float64(time.Second)))
		c.slot = c.mode.SlotStart(c.ref)
	} else {
		expected := c.ref.Add(time.Duration(float64(c.total+n) / OutRate * float64(time.Second)))
		if drift := now.Sub(expected); drift > maxDrift || drift < -maxDrift {
			c.ref = c.ref.Add(drift)
		}
	}
	c.buf = append(c.buf, samples...)
	c.total += n

	var out []Slot
	win := samplesFor(Window(c.mode))
	for {
		start := samplesFor(c.slot.Sub(c.ref))
		end := start + win
		if c.total < end {
			break
		}
		missing := c.bufIdx0 - start
		if missing <= samplesFor(maxMissing) {
			s := make([]float32, win)
			from := start - c.bufIdx0
			pad := int64(0)
			if from < 0 {
				pad, from = -from, 0
			}
			copy(s[pad:], c.buf[from:end-c.bufIdx0])
			out = append(out, Slot{Start: c.slot, Samples: s})
		}
		c.slot = c.slot.Add(c.mode.Period())
		// Drop samples before the next slot.
		next := samplesFor(c.slot.Sub(c.ref))
		if drop := next - c.bufIdx0; drop > 0 {
			if drop > int64(len(c.buf)) {
				drop = int64(len(c.buf))
			}
			c.buf = append(c.buf[:0], c.buf[drop:]...)
			c.bufIdx0 += drop
		}
	}
	return out
}
