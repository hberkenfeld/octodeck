// Package ftx decodes FT8 and FT4 using ft8_lib (https://github.com/kgoba/ft8_lib,
// MIT license), compiled in via cgo. The C sources are vendored in csrc/.
package ftx

/*
#cgo CFLAGS: -O2 -I${SRCDIR}/csrc
#cgo !windows LDFLAGS: -lm
#include "ftx_wrap.h"
*/
import "C"

import (
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
	"unsafe"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// SampleRate is the audio rate the decoder expects.
const SampleRate = 12000

const maxResults = 200

// The C side keeps a shared callsign hash table, so decodes are serialised.
var mu sync.Mutex

// Params tunes the decoder; zero values select ft8_lib's defaults.
type Params struct {
	MinScore       int // minimum sync score of a candidate (default 10)
	MaxCandidates  int // candidates examined (default 140)
	LDPCIterations int // default 25
	FreqOSR        int // frequency oversampling (default 2)
	TimeOSR        int // time oversampling (default 2)
	// Passes is the number of decode passes; after each pass the decoded
	// signals are subtracted from the audio (default 1).
	Passes int
}

// Decoder decodes one mode (FT8 or FT4).
type Decoder struct {
	mode   decoder.Mode
	Params Params
}

// DefaultParams are the settings used by OctoDeck. Measured on ft8_lib's
// busy 20 m test set (38 recordings, WSJT-X reference output): ft8_lib's
// defaults find 64 % of the WSJT-X decodes; three passes with signal
// subtraction, finer time steps and more candidates find 82 %.
var DefaultParams = Params{Passes: 3, TimeOSR: 4, MaxCandidates: 300, LDPCIterations: 50}

// New returns a decoder for FT8 or FT4 with DefaultParams.
func New(mode decoder.Mode) (*Decoder, error) {
	if mode != decoder.FT8 && mode != decoder.FT4 {
		return nil, fmt.Errorf("ftx: unsupported mode %q", mode)
	}
	return &Decoder{mode: mode, Params: DefaultParams}, nil
}

// Mode implements decoder.Decoder.
func (d *Decoder) Mode() decoder.Mode { return d.mode }

// dtOffset converts ft8_lib's candidate time to WSJT-X's DT. Measured on
// ft8_lib's 20m_busy test set against the WSJT-X reference output: ft8_lib
// reports 0.62–0.72 s more than WSJT-X (0.5 s nominal start plus the STFT
// window delay). For FT4 the offset is 0.12 s smaller, measured with a
// synthesised signal starting exactly at 0.5 s.
const (
	dtOffset    = 0.67
	dtOffsetFT4 = 0.55
)

// raw is one result of a single C decode pass.
type raw struct {
	d       decoder.Decode
	timeSec float64
	tones   []uint8
}

func (d *Decoder) decodeOnce(samples []float32, sampleRate int, slot time.Time) []raw {
	protocol := C.int(1) // FTX_PROTOCOL_FT8
	off := dtOffset
	if d.mode == decoder.FT4 {
		protocol = 0 // FTX_PROTOCOL_FT4
		off = dtOffsetFT4
	}
	var out [maxResults]C.od_ftx_result_t
	p := C.od_ftx_params_t{
		min_score:       C.int(d.Params.MinScore),
		max_candidates:  C.int(d.Params.MaxCandidates),
		ldpc_iterations: C.int(d.Params.LDPCIterations),
		freq_osr:        C.int(d.Params.FreqOSR),
		time_osr:        C.int(d.Params.TimeOSR),
	}

	mu.Lock()
	n := C.od_ftx_decode((*C.float)(unsafe.Pointer(&samples[0])), C.int(len(samples)),
		C.int(sampleRate), protocol, &p, &out[0], maxResults)
	mu.Unlock()

	res := make([]raw, 0, int(n))
	for i := 0; i < int(n); i++ {
		r := out[i]
		tones := make([]uint8, int(r.num_tones))
		for j := range tones {
			tones[j] = uint8(r.tones[j])
		}
		res = append(res, raw{
			d: decoder.Decode{
				Mode:    d.mode,
				Slot:    slot,
				SNR:     int(math.Round(float64(r.snr))),
				DT:      float64(r.time_sec) - off,
				FreqHz:  float64(r.freq_hz),
				Message: strings.TrimSpace(C.GoString(&r.text[0])),
			},
			timeSec: float64(r.time_sec),
			tones:   tones,
		})
	}
	return res
}

// Decode implements decoder.Decoder. samples must start at the slot start.
// DT is reported as in WSJT-X. With Params.Passes > 1, decoded signals are
// subtracted and the remaining audio is decoded again.
func (d *Decoder) Decode(samples []float32, sampleRate int, slot time.Time) ([]decoder.Decode, error) {
	if len(samples) == 0 {
		return nil, nil
	}
	passes := d.Params.Passes
	if passes < 1 {
		passes = 1
	}
	work := samples
	if passes > 1 {
		work = append([]float32(nil), samples...)
	}
	seen := map[string]bool{}
	var out []decoder.Decode
	for pass := 0; pass < passes; pass++ {
		var fresh []raw
		for _, r := range d.decodeOnce(work, sampleRate, slot) {
			if !seen[r.d.Message] {
				seen[r.d.Message] = true
				fresh = append(fresh, r)
				out = append(out, r.d)
			}
		}
		if len(fresh) == 0 || pass == passes-1 {
			break
		}
		for _, r := range fresh {
			if len(r.tones) > 0 {
				subtract(work, sampleRate, d.mode, r.tones, r.d.FreqHz, r.timeSec)
			}
		}
	}
	return out, nil
}
