// Package decodelog writes every decode to a monthly text file, so that
// decodes removed from the UI can still be looked up later.
//
// File: <dir>/decodes-YYYY-MM.txt, one line per decode, fields separated
// by whitespace (UTC):
//
//	2026-12-13 11:23:15  B  14.074000  FT8    -7   0.1   350  SP6AXW R2AVT RRR
//	date       time      slice dial-MHz mode  dB   dt  audio-Hz message
//
// Own transmissions are marked with "TX" instead of dB and DT:
//
//	2026-12-13 11:23:30  B  14.074000  FT8   TX          1500  SP6AXW DA2E -07
//
// The layout is similar to WSJT-X's ALL.TXT but not identical.
package decodelog

import (
	"bufio"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Logger appends decodes to monthly files in Dir.
type Logger struct {
	Dir string

	mu    sync.Mutex
	month string
	f     *os.File
	w     *bufio.Writer
}

// Line formats one decode.
func Line(d decoder.Decode, dialMHz float64) string {
	t := d.Slot.UTC()
	return fmt.Sprintf("%s  %s  %10.6f  %-6s %4d %5.1f %5.0f  %s",
		t.Format("2006-01-02 15:04:05"), d.Slice, dialMHz, d.Mode, d.SNR, d.DT, d.FreqHz, d.Message)
}

// TXLine formats one own transmission.
func TXLine(slice, mode string, slot time.Time, dialMHz, freqHz float64, message string) string {
	return fmt.Sprintf("%s  %s  %10.6f  %-6s %4s %5s %5.0f  %s",
		slot.UTC().Format("2006-01-02 15:04:05"), slice, dialMHz, mode, "TX", "", freqHz, message)
}

// WriteTX appends one own transmission.
func (l *Logger) WriteTX(slice, mode string, slot time.Time, dialMHz, freqHz float64, message string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	month := slot.UTC().Format("2006-01")
	if l.f == nil || month != l.month {
		if err := l.openLocked(month); err != nil {
			return err
		}
	}
	if _, err := l.w.WriteString(TXLine(slice, mode, slot, dialMHz, freqHz, message) + "\n"); err != nil {
		return err
	}
	return l.w.Flush()
}

// Write appends a batch of decodes (one slot) and flushes the file.
func (l *Logger) Write(decodes []decoder.Decode, dialMHz float64) error {
	if len(decodes) == 0 {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	month := decodes[0].Slot.UTC().Format("2006-01")
	if l.f == nil || month != l.month {
		if err := l.openLocked(month); err != nil {
			return err
		}
	}
	for _, d := range decodes {
		if _, err := l.w.WriteString(Line(d, dialMHz) + "\n"); err != nil {
			return err
		}
	}
	return l.w.Flush()
}

func (l *Logger) openLocked(month string) error {
	l.closeLocked()
	if err := os.MkdirAll(l.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.OpenFile(filepath.Join(l.Dir, "decodes-"+month+".txt"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	l.f, l.w, l.month = f, bufio.NewWriter(f), month
	return nil
}

func (l *Logger) closeLocked() {
	if l.f != nil {
		l.w.Flush()
		l.f.Close()
		l.f, l.w = nil, nil
	}
}

// Close flushes and closes the current file.
func (l *Logger) Close() {
	l.mu.Lock()
	l.closeLocked()
	l.mu.Unlock()
}
