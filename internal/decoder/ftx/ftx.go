// Package ftx decodes FT8 and FT4 using ft8_lib (https://github.com/kgoba/ft8_lib,
// MIT license), compiled in via cgo. The C sources are vendored in csrc/.
package ftx

/*
#cgo CFLAGS: -O2 -I${SRCDIR}/csrc
#cgo !windows LDFLAGS: -lm
#include <stdlib.h>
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

// AP selects the a-priori hypotheses: candidates that fail the normal
// decode are tried again with the bits of these fields taken as known
// (as WSJT-X does). Empty fields switch a hypothesis off.
type AP struct {
	MyCall string // "MYCALL ..."
	DXCall string // "MYCALL DXCALL ..." (needs MyCall)
	CQ     bool   // "CQ ..."
	// MaxHard is the false-decode guard: at most this many received bits
	// may differ from the decoded codeword (0 = default 30).
	MaxHard int
	// MaxCand limits AP to the first (strongest) failed candidates
	// (0 = default 100).
	MaxCand int
}

// Decoder decodes one mode (FT8 or FT4).
type Decoder struct {
	mode   decoder.Mode
	Params Params
	AP     AP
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

func (d *Decoder) decodeOnce(samples []float32, sampleRate int, slot time.Time, ap *AP) []raw {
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
		ap_cq:           C.int(boolInt(ap != nil && ap.CQ)),
		ap_max_hard:     C.int(apInt(ap, func(a *AP) int { return a.MaxHard })),
		ap_max_cand:     C.int(apInt(ap, func(a *AP) int { return a.MaxCand })),
	}
	if ap != nil && ap.MyCall != "" {
		cs := C.CString(strings.ToUpper(ap.MyCall))
		defer C.free(unsafe.Pointer(cs))
		p.ap_mycall = cs
		if ap.DXCall != "" {
			cd := C.CString(strings.ToUpper(ap.DXCall))
			defer C.free(unsafe.Pointer(cd))
			p.ap_dxcall = cd
		}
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
				AP:      int(r.ap),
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
	return d.DecodeAP(samples, sampleRate, slot, d.AP)
}

// DecodeAP is Decode with the given a-priori hypotheses instead of d.AP,
// so one Decoder can serve concurrent slots with changing QSO partners.
func (d *Decoder) DecodeAP(samples []float32, sampleRate int, slot time.Time, ap AP) ([]decoder.Decode, error) {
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
	collect := func(rs []raw) (fresh []raw) {
		for _, r := range rs {
			if !seen[r.d.Message] {
				seen[r.d.Message] = true
				fresh = append(fresh, r)
				out = append(out, r.d)
			}
		}
		return fresh
	}
	// A-priori decoding costs time per failed candidate, so it runs only in
	// the last pass, on the audio with the strong signals subtracted.
	var app *AP
	if ap.MyCall != "" || ap.CQ {
		app = &ap
	}
	for pass := 0; pass < passes; pass++ {
		last := pass == passes-1
		fresh := collect(d.decodeOnce(work, sampleRate, slot, apIf(last, app)))
		if last {
			break
		}
		if len(fresh) == 0 {
			if app != nil {
				collect(d.decodeOnce(work, sampleRate, slot, app))
			}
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

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func apIf(on bool, ap *AP) *AP {
	if on {
		return ap
	}
	return nil
}

func apInt(ap *AP, f func(*AP) int) int {
	if ap == nil {
		return 0
	}
	return f(ap)
}
