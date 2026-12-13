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

const maxResults = 100

// The C side keeps a shared callsign hash table, so decodes are serialised.
var mu sync.Mutex

// Decoder decodes one mode (FT8 or FT4).
type Decoder struct {
	mode decoder.Mode
}

// New returns a decoder for FT8 or FT4.
func New(mode decoder.Mode) (*Decoder, error) {
	if mode != decoder.FT8 && mode != decoder.FT4 {
		return nil, fmt.Errorf("ftx: unsupported mode %q", mode)
	}
	return &Decoder{mode: mode}, nil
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

// Decode implements decoder.Decoder. samples must start at the slot start.
// DT is reported as in WSJT-X.
func (d *Decoder) Decode(samples []float32, sampleRate int, slot time.Time) ([]decoder.Decode, error) {
	if len(samples) == 0 {
		return nil, nil
	}
	protocol := C.int(1) // FTX_PROTOCOL_FT8
	if d.mode == decoder.FT4 {
		protocol = 0 // FTX_PROTOCOL_FT4
	}
	var out [maxResults]C.od_ftx_result_t

	mu.Lock()
	n := C.od_ftx_decode((*C.float)(unsafe.Pointer(&samples[0])), C.int(len(samples)),
		C.int(sampleRate), protocol, &out[0], maxResults)
	mu.Unlock()

	off := dtOffset
	if d.mode == decoder.FT4 {
		off = dtOffsetFT4
	}
	res := make([]decoder.Decode, 0, int(n))
	for i := 0; i < int(n); i++ {
		r := out[i]
		res = append(res, decoder.Decode{
			Mode:    d.mode,
			Slot:    slot,
			SNR:     int(math.Round(float64(r.snr))),
			DT:      float64(r.time_sec) - off,
			FreqHz:  float64(r.freq_hz),
			Message: strings.TrimSpace(C.GoString(&r.text[0])),
		})
	}
	return res, nil
}
