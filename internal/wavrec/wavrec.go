// Package wavrec saves the audio of decoded slots as WAV files, for
// testing the decoder against other decoders (e.g. WSJT-X's jt9) on the
// same audio.
//
// Files: <Dir>/YYYY-MM-DD/<slice>-<band>-<mode>-HHMMSS.wav (UTC slot start),
// 12000 Hz, 16 bit, mono, peak-normalised per slot (FT8/FT4 decoding does
// not depend on the level). The oldest files are deleted when the folder
// grows beyond MaxBytes.
package wavrec

import (
	"encoding/binary"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Recorder writes slots to Dir.
type Recorder struct {
	Dir string

	mu       sync.Mutex
	maxBytes int64
	writes   int
}

// SetMax limits the folder to n bytes (0: no limit).
func (r *Recorder) SetMax(n int64) {
	r.mu.Lock()
	r.maxBytes = n
	r.mu.Unlock()
}

// Name returns the file path for a slot.
func (r *Recorder) Name(slice, band, mode string, start time.Time) string {
	t := start.UTC()
	if band == "" {
		band = "unknown"
	}
	name := fmt.Sprintf("%s-%s-%s-%s.wav", slice, band, strings.ToUpper(mode), t.Format("150405"))
	return filepath.Join(r.Dir, t.Format("2006-01-02"), name)
}

// Write saves one slot and returns the file path.
func (r *Recorder) Write(slice, band, mode string, start time.Time, samples []float32, rate int) (string, error) {
	path := r.Name(slice, band, mode, start)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, Encode(samples, rate), 0o644); err != nil {
		return "", err
	}
	r.mu.Lock()
	r.writes++
	prune := r.writes%20 == 1 && r.maxBytes > 0
	r.mu.Unlock()
	if prune {
		r.Prune()
	}
	return path, nil
}

// Encode returns a 16-bit mono WAV file of samples, peak-normalised to
// 90 % of full scale.
func Encode(samples []float32, rate int) []byte {
	peak := float32(0)
	for _, v := range samples {
		if a := float32(math.Abs(float64(v))); a > peak {
			peak = a
		}
	}
	gain := float32(1)
	if peak > 0 {
		gain = 0.9 / peak
	}
	n := len(samples)
	b := make([]byte, 0, 44+2*n)
	b = append(b, "RIFF"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(36+2*n))
	b = append(b, "WAVEfmt "...)
	b = binary.LittleEndian.AppendUint32(b, 16)
	b = binary.LittleEndian.AppendUint16(b, 1) // PCM
	b = binary.LittleEndian.AppendUint16(b, 1) // mono
	b = binary.LittleEndian.AppendUint32(b, uint32(rate))
	b = binary.LittleEndian.AppendUint32(b, uint32(rate*2))
	b = binary.LittleEndian.AppendUint16(b, 2)
	b = binary.LittleEndian.AppendUint16(b, 16)
	b = append(b, "data"...)
	b = binary.LittleEndian.AppendUint32(b, uint32(2*n))
	for _, v := range samples {
		x := math.Round(float64(v*gain) * 32767)
		x = math.Max(-32768, math.Min(32767, x))
		b = binary.LittleEndian.AppendUint16(b, uint16(int16(x)))
	}
	return b
}

// Prune deletes the oldest WAV files until the folder holds at most the
// limit, and removes day folders that became empty.
func (r *Recorder) Prune() {
	r.mu.Lock()
	limit := r.maxBytes
	r.mu.Unlock()
	type file struct {
		path string
		size int64
		mod  time.Time
	}
	var files []file
	var total int64
	_ = filepath.WalkDir(r.Dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".wav") {
			return nil
		}
		if info, err := d.Info(); err == nil {
			files = append(files, file{p, info.Size(), info.ModTime()})
			total += info.Size()
		}
		return nil
	})
	if total <= limit {
		return
	}
	sort.Slice(files, func(i, j int) bool { return files[i].mod.Before(files[j].mod) })
	dirs := map[string]bool{}
	for _, f := range files {
		if total <= limit {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
			dirs[filepath.Dir(f.path)] = true
		}
	}
	for d := range dirs {
		_ = os.Remove(d) // only succeeds when empty
	}
}
