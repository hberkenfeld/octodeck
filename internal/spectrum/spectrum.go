// Package spectrum measures band occupancy of FT8/FT4 slots and suggests a
// free transmit frequency.
package spectrum

import (
	"math"
	"math/cmplx"
	"sort"
)

// Band limits and resolution of the occupancy profile.
const (
	StartHz = 200.0
	EndHz   = 3000.0
	BinHz   = 25.0
	NumBins = int((EndHz - StartHz) / BinHz) // 112

	fftSize = 2048 // 5.86 Hz resolution at 12 kHz
)

// fft is an in-place iterative radix-2 FFT. len(a) must be a power of two.
func fft(a []complex128) {
	n := len(a)
	for i, j := 1, 0; i < n; i++ {
		bit := n >> 1
		for ; j&bit != 0; bit >>= 1 {
			j ^= bit
		}
		j ^= bit
		if i < j {
			a[i], a[j] = a[j], a[i]
		}
	}
	for size := 2; size <= n; size <<= 1 {
		w := cmplx.Exp(complex(0, -2*math.Pi/float64(size)))
		for start := 0; start < n; start += size {
			wk := complex(1, 0)
			for k := 0; k < size/2; k++ {
				u := a[start+k]
				v := a[start+k+size/2] * wk
				a[start+k] = u + v
				a[start+k+size/2] = u - v
				wk *= w
			}
		}
	}
}

// BandPower returns the mean power per 25 Hz bin between StartHz and EndHz
// in dB (Welch's method, Hann window, 50 % overlap).
func BandPower(samples []float32, sampleRate int) []float64 {
	win := make([]float64, fftSize)
	for i := range win {
		win[i] = 0.5 - 0.5*math.Cos(2*math.Pi*float64(i)/float64(fftSize-1))
	}
	acc := make([]float64, fftSize/2)
	frames := 0
	buf := make([]complex128, fftSize)
	for pos := 0; pos+fftSize <= len(samples); pos += fftSize / 2 {
		for i := range buf {
			buf[i] = complex(float64(samples[pos+i])*win[i], 0)
		}
		fft(buf)
		for i := range acc {
			acc[i] += real(buf[i])*real(buf[i]) + imag(buf[i])*imag(buf[i])
		}
		frames++
	}
	out := make([]float64, NumBins)
	if frames == 0 {
		for i := range out {
			out[i] = -200
		}
		return out
	}
	hzPerBin := float64(sampleRate) / fftSize
	sum := make([]float64, NumBins)
	cnt := make([]int, NumBins)
	for i, p := range acc {
		f := float64(i) * hzPerBin
		if f < StartHz || f >= EndHz {
			continue
		}
		b := int((f - StartHz) / BinHz)
		sum[b] += p / float64(frames)
		cnt[b]++
	}
	for b := range out {
		if cnt[b] == 0 || sum[b] <= 0 {
			out[b] = -200
			continue
		}
		out[b] = 10 * math.Log10(sum[b]/float64(cnt[b]))
	}
	return out
}

// BinOf returns the profile bin of an audio frequency, or -1.
func BinOf(hz float64) int {
	if hz < StartHz || hz >= EndHz {
		return -1
	}
	return int((hz - StartHz) / BinHz)
}

// median of a copy of v.
func median(v []float64) float64 {
	c := append([]float64(nil), v...)
	sort.Float64s(c)
	return c[len(c)/2]
}

// Occupancy keeps the band profiles of the last slots for one parity.
type Occupancy struct {
	MaxSlots int // slots to average (default 4)

	power [][]float64 // dB per bin, newest last
	used  [][]bool    // bins covered by decoded signals
}

// Add records one slot: its band power and the audio frequencies of the
// signals decoded in it. A decoded FT8/FT4 signal covers about 50/80 Hz
// above its base frequency.
func (o *Occupancy) Add(power []float64, decodedHz []float64, widthHz float64) {
	max := o.MaxSlots
	if max <= 0 {
		max = 4
	}
	used := make([]bool, NumBins)
	for _, f := range decodedHz {
		for x := f; x <= f+widthHz; x += BinHz / 2 {
			if b := BinOf(x); b >= 0 {
				used[b] = true
			}
		}
	}
	o.power = append(o.power, power)
	o.used = append(o.used, used)
	if len(o.power) > max {
		o.power = o.power[len(o.power)-max:]
		o.used = o.used[len(o.used)-max:]
	}
}

// Slots returns how many slots are recorded.
func (o *Occupancy) Slots() int { return len(o.power) }

// Profile returns the occupancy per bin in dB above the noise floor
// (median bin), using the maximum over the recorded slots: a signal in any
// of them makes the bin busy. Bins with decoded signals are at least 10 dB.
func (o *Occupancy) Profile() []float64 {
	out := make([]float64, NumBins)
	for i := range out {
		out[i] = -100
	}
	for s, p := range o.power {
		floor := median(p)
		for b := range out {
			v := p[b] - floor
			if o.used[s][b] && v < 10 {
				v = 10
			}
			if v > out[b] {
				out[b] = v
			}
		}
	}
	return out
}

// busyDB is the level above the noise floor from which a bin is occupied.
const busyDB = 3.0

// Free returns the centre of the widest free gap of at least minWidthHz
// between lowHz and highHz, as a TX base frequency for a signal of
// sigWidthHz (rounded to 10 Hz). ok is false if no data or no gap exists.
func (o *Occupancy) Free(lowHz, highHz, minWidthHz, sigWidthHz float64) (freq float64, ok bool) {
	if len(o.power) == 0 {
		return 0, false
	}
	prof := o.Profile()
	lo, hi := BinOf(lowHz), BinOf(highHz-BinHz)
	if lo < 0 || hi < 0 {
		return 0, false
	}
	bestStart, bestLen := -1, 0
	for b := lo; b <= hi; {
		if prof[b] >= busyDB {
			b++
			continue
		}
		start := b
		for b <= hi && prof[b] < busyDB {
			b++
		}
		if n := b - start; n > bestLen {
			bestStart, bestLen = start, n
		}
	}
	if bestStart < 0 || float64(bestLen)*BinHz < minWidthHz {
		return 0, false
	}
	gapLow := StartHz + float64(bestStart)*BinHz
	gapWidth := float64(bestLen) * BinHz
	f := gapLow + (gapWidth-sigWidthHz)/2
	return math.Round(f/10) * 10, true
}

// Quietest returns the start frequency of the quietest stretch of
// sigWidthHz between lowHz and highHz. It is the fallback when the band is
// too busy for a free gap: the least occupied place is still better than
// staying on top of another signal.
func (o *Occupancy) Quietest(lowHz, highHz, sigWidthHz float64) (freq float64, ok bool) {
	if len(o.power) == 0 {
		return 0, false
	}
	prof := o.Profile()
	lo, hi := BinOf(lowHz), BinOf(highHz-BinHz)
	if lo < 0 || hi < 0 {
		return 0, false
	}
	n := int(math.Ceil(sigWidthHz/BinHz)) + 1 // signal plus a guard bin
	if hi-lo+1 < n {
		return 0, false
	}
	best, bestSum := -1, math.Inf(1)
	for b := lo; b+n-1 <= hi; b++ {
		sum := 0.0
		for i := b; i < b+n; i++ {
			sum += prof[i]
		}
		if sum < bestSum {
			best, bestSum = b, sum
		}
	}
	f := StartHz + float64(best)*BinHz + (float64(n)*BinHz-sigWidthHz)/2
	return math.Round(f/10) * 10, true
}
