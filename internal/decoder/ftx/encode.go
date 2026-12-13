package ftx

/*
#include "ftx_wrap.h"
#include <stdlib.h>
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"unsafe"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Symbol timing and GFSK shaping per mode (ft8_lib demo/gen_ft8.c).
const (
	ft8SymbolPeriod = 0.160
	ft4SymbolPeriod = 0.048
	ft8SymbolBT     = 2.0
	ft4SymbolBT     = 1.0
	gfskConstK      = 5.336446 // pi * sqrt(2 / ln 2)
)

// Encode packs a message text (e.g. "CQ DA2E JO31") into channel tones.
func Encode(mode decoder.Mode, text string) ([]uint8, error) {
	protocol := C.int(1)
	switch mode {
	case decoder.FT8:
	case decoder.FT4:
		protocol = 0
	default:
		return nil, fmt.Errorf("ftx: unsupported mode %q", mode)
	}
	text = strings.ToUpper(strings.TrimSpace(text))
	ctext := C.CString(text)
	defer C.free(unsafe.Pointer(ctext))
	var tones [128]C.uchar

	mu.Lock() // shares the callsign hash table with the decoder
	n := C.od_ftx_encode(ctext, protocol, &tones[0], C.int(len(tones)))
	mu.Unlock()

	if n < 0 {
		return nil, fmt.Errorf("ftx: cannot encode %q (code %d)", text, int(n))
	}
	out := make([]uint8, int(n))
	for i := range out {
		out[i] = uint8(tones[i])
	}
	return out, nil
}

// SymbolPeriod returns the symbol duration in seconds.
func SymbolPeriod(mode decoder.Mode) float64 {
	if mode == decoder.FT4 {
		return ft4SymbolPeriod
	}
	return ft8SymbolPeriod
}

// gfskPhase returns the phase trajectory of the GFSK signal for tones with
// base frequency f0 (Hz) at sampleRate, and the samples per symbol. Port of
// synth_gfsk() from ft8_lib's demo/gen_ft8.c.
func gfskPhase(mode decoder.Mode, tones []uint8, f0 float64, sampleRate int) ([]float64, int) {
	period := SymbolPeriod(mode)
	bt := ft8SymbolBT
	if mode == decoder.FT4 {
		bt = ft4SymbolBT
	}
	nSym := len(tones)
	nSps := int(0.5 + float64(sampleRate)*period)
	nWave := nSym * nSps

	pulse := make([]float64, 3*nSps)
	for i := range pulse {
		t := float64(i)/float64(nSps) - 1.5
		a1 := gfskConstK * bt * (t + 0.5)
		a2 := gfskConstK * bt * (t - 0.5)
		pulse[i] = (math.Erf(a1) - math.Erf(a2)) / 2
	}

	dphiPeak := 2 * math.Pi / float64(nSps) // modulation index h = 1
	dphi := make([]float64, nWave+2*nSps)
	for i := range dphi {
		dphi[i] = 2 * math.Pi * f0 / float64(sampleRate)
	}
	for i, s := range tones {
		ib := i * nSps
		for j := 0; j < 3*nSps; j++ {
			dphi[j+ib] += dphiPeak * float64(s) * pulse[j]
		}
	}
	// Dummy symbols before the first and after the last tone.
	for j := 0; j < 2*nSps; j++ {
		dphi[j] += dphiPeak * pulse[j+nSps] * float64(tones[0])
		dphi[j+nSym*nSps] += dphiPeak * pulse[j] * float64(tones[nSym-1])
	}

	phase := make([]float64, nWave)
	phi := 0.0
	for k := 0; k < nWave; k++ {
		phase[k] = phi
		phi = math.Mod(phi+dphi[k+nSps], 2*math.Pi)
	}
	return phase, nSps
}

// Synthesize turns tones into a GFSK audio waveform with base tone f0 (Hz)
// at sampleRate.
func Synthesize(mode decoder.Mode, tones []uint8, f0 float64, sampleRate int) []float32 {
	phase, nSps := gfskPhase(mode, tones, f0, sampleRate)
	nWave := len(phase)
	out := make([]float32, nWave)
	for k, p := range phase {
		out[k] = float32(math.Sin(p))
	}
	// Raised-cosine ramp on the first and last 1/8 symbol.
	nRamp := nSps / 8
	for i := 0; i < nRamp; i++ {
		env := float32((1 - math.Cos(2*math.Pi*float64(i)/float64(2*nRamp))) / 2)
		out[i] *= env
		out[nWave-1-i] *= env
	}
	return out
}
