package ftx

import (
	"math"
	"math/cmplx"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Signal subtraction for multi-pass decoding: a decoded signal is
// re-synthesised from its tones, aligned in time and frequency, its
// per-symbol amplitude and phase are estimated from the audio, and it is
// subtracted. Signals hidden under it can then be decoded in the next pass.
//
// The fit runs on a complex baseband copy around the signal (mixed down by
// f0 and decimated to sampleRate/decim) to keep the alignment search cheap.

const decim = 32 // 12 kHz → 375 Hz baseband

// startDelay is how much later ft8_lib reports a candidate than the actual
// signal start (STFT window delay), see dtOffset.
func startDelay(mode decoder.Mode) float64 {
	if mode == decoder.FT4 {
		return dtOffsetFT4 - 0.5
	}
	return dtOffset - 0.5
}

// baseband mixes x[from:to] down by f0 and decimates it (two cascaded
// boxcars). Sample m of the result is centred at full-rate index
// from + m*decim + decim/2.
func baseband(x []float32, from, to int, f0 float64, rate int) []complex128 {
	if from < 0 {
		from = 0
	}
	if to > len(x) {
		to = len(x)
	}
	n := (to - from) / decim
	if n <= 0 {
		return nil
	}
	out := make([]complex128, n)
	w := -2 * math.Pi * f0 / float64(rate)
	step := cmplx.Rect(1, w)
	for m := 0; m < n; m++ {
		var acc complex128
		base := from + m*decim
		rot := cmplx.Rect(1, w*float64(base)) // exact at each block start
		for j := 0; j < decim; j++ {
			acc += complex(float64(x[base+j]), 0) * rot
			rot *= step
		}
		out[m] = acc / decim
	}
	// Second boxcar stage ([1 2 1]/4) for better suppression of neighbours.
	sm := make([]complex128, n)
	for m := range out {
		a, b, c := out[m], out[m], out[m]
		if m > 0 {
			a = out[m-1]
		}
		if m+1 < n {
			c = out[m+1]
		}
		sm[m] = (a + 2*b + c) / 4
	}
	return sm
}

// fitSymbols returns the per-symbol complex amplitudes of the reference
// (phase trajectory without f0, starting at full-rate index start, with
// frequency offset df) in the baseband signal bb that begins at full-rate
// index from. It also returns the total energy.
//
// conjRef[rel] must hold exp(-i*phase[rel]).
func fitSymbols(bb []complex128, from int, conjRef []complex128, nSps, nSym, start int, df float64, rate int) ([]complex128, float64) {
	c := make([]complex128, nSym)
	cnt := make([]int, nSym)
	wd := 2 * math.Pi * df / float64(rate)
	// exp(-i*wd*rel), advanced by decim samples per baseband step.
	m0 := 0
	if d := start - (from + decim/2); d > 0 {
		m0 = d / decim
	}
	rel0 := from + m0*decim + decim/2 - start
	rot := cmplx.Rect(1, -wd*float64(rel0))
	step := cmplx.Rect(1, -wd*decim)
	for m := m0; m < len(bb); m++ {
		rel := from + m*decim + decim/2 - start
		if rel >= len(conjRef) {
			break
		}
		if rel >= 0 {
			k := rel / nSps
			c[k] += bb[m] * conjRef[rel] * rot
			cnt[k]++
		}
		rot *= step
	}
	var e float64
	for k := range c {
		if cnt[k] > 0 {
			c[k] /= complex(float64(cnt[k]), 0)
			e += real(c[k])*real(c[k]) + imag(c[k])*imag(c[k])
		}
	}
	return c, e
}

// subtract removes one decoded signal (tones, base frequency f0, start in
// seconds as reported by the decoder) from x in place.
func subtract(x []float32, rate int, mode decoder.Mode, tones []uint8, f0, timeSec float64) {
	// Phase trajectory without the f0 term; f0 is applied by the mixing.
	phase, nSps := gfskPhase(mode, tones, 0, rate)
	nSym := len(tones)
	nWave := len(phase)
	conjRef := make([]complex128, nWave)
	for i, p := range phase {
		conjRef[i] = cmplx.Rect(1, -p)
	}
	start0 := int((timeSec - startDelay(mode)) * float64(rate))

	margin := rate / 5 // search ±0.12 s, plus slack
	from := start0 - margin
	if from < 0 {
		from = 0
	}
	bb := baseband(x, from, start0+nWave+margin, f0, rate)
	if len(bb) == 0 {
		return
	}

	// Coarse-to-fine search for start and frequency offset.
	best := func(starts []int, dfs []float64) (int, float64) {
		bs, bd, be := starts[0], dfs[0], -1.0
		for _, st := range starts {
			for _, df := range dfs {
				if _, e := fitSymbols(bb, from, conjRef, nSps, nSym, st, df, rate); e > be {
					bs, bd, be = st, df, e
				}
			}
		}
		return bs, bd
	}
	span := func(c, step, n int) []int {
		var v []int
		for i := -n; i <= n; i++ {
			v = append(v, c+i*step)
		}
		return v
	}
	fspan := func(c, step float64, n int) []float64 {
		var v []float64
		for i := -n; i <= n; i++ {
			v = append(v, c+float64(i)*step)
		}
		return v
	}
	// Time first (±0.12 s), then frequency (±2 Hz), then both finer.
	st, df := best(span(start0, 4*decim, 11), []float64{0})
	st, df = best([]int{st}, fspan(0, 0.4, 5))
	st, df = best(span(st, decim, 2), fspan(df, 0.1, 2))
	st, df = best(span(st, decim/4, 2), fspan(df, 0.025, 2))

	c, _ := fitSymbols(bb, from, conjRef, nSps, nSym, st, df, rate)
	// Smooth amplitudes over neighbouring symbols to reduce noise.
	sm := make([]complex128, nSym)
	for k := range c {
		a, b, d := c[k], c[k], c[k]
		if k > 0 {
			a = c[k-1]
		}
		if k+1 < nSym {
			d = c[k+1]
		}
		sm[k] = (a + 2*b + d) / 4
	}

	// Subtract with amplitudes interpolated between symbol centres.
	w0 := 2 * math.Pi * f0 / float64(rate)
	wd := 2 * math.Pi * df / float64(rate)
	carrier := cmplx.Rect(1, (w0+wd)*float64(st)) // exp(i*(w0*n + wd*rel)) at rel = 0
	cstep := cmplx.Rect(1, w0+wd)
	for rel := 0; rel < nWave; rel, carrier = rel+1, carrier*cstep {
		if rel&1023 == 0 { // renormalise to avoid drift of the recursion
			carrier = cmplx.Rect(1, w0*float64(st+rel)+wd*float64(rel))
		}
		n := st + rel
		if n < 0 || n >= len(x) {
			continue
		}
		pos := float64(rel)/float64(nSps) - 0.5
		k := int(math.Floor(pos))
		frac := pos - float64(k)
		var amp complex128
		switch {
		case k < 0:
			amp = sm[0]
		case k >= nSym-1:
			amp = sm[nSym-1]
		default:
			amp = sm[k]*complex(1-frac, 0) + sm[k+1]*complex(frac, 0)
		}
		x[n] -= float32(2 * real(amp*carrier*cmplx.Conj(conjRef[rel])))
	}
}
