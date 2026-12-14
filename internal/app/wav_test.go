package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/rx"
)

func TestSaveSlotWAV(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	start := time.Date(2026, 12, 14, 18, 30, 15, 0, time.UTC)
	s.saveSlotWAV(&rxSlice{letter: "B", mode: decoder.FT8}, rx.Slot{Start: start, Samples: make([]float32, 1200)}, 14.074, 0)
	want := filepath.Join(s.WAVFolder(), "2026-12-14", "B-20m-FT8-183015.wav")
	for i := 0; i < 50; i++ {
		if st, err := os.Stat(want); err == nil && st.Size() == 44+2400 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s not written", want)
}
