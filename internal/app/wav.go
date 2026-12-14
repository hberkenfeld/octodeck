package app

import (
	"errors"
	"os"
	"os/exec"
	"runtime"

	"github.com/hberkenfeld/octodeck/internal/rx"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// saveSlotWAV writes the slot audio in the background (Display.SaveWAV).
func (s *Service) saveSlotWAV(r *rxSlice, slot rx.Slot, dialMHz float64, maxMB int) {
	if s.wavRec == nil || len(slot.Samples) == 0 {
		return
	}
	samples := append([]float32(nil), slot.Samples...)
	band := wavelog.BandForHz(int64(dialMHz*1e6) + 1500)
	mode := string(r.mode)
	go func() {
		if maxMB <= 0 {
			maxMB = 2000
		}
		s.wavRec.SetMax(int64(maxMB) << 20)
		if _, err := s.wavRec.Write(r.letter, band, mode, slot.Start, samples, rx.OutRate); err != nil {
			s.logf("WAV: %v", err)
		}
	}()
}

// WAVFolder returns the folder of the saved slot recordings.
func (s *Service) WAVFolder() string {
	if s.wavRec == nil {
		return ""
	}
	return s.wavRec.Dir
}

// OpenWAVFolder opens the recordings folder in the file manager.
func (s *Service) OpenWAVFolder() error {
	dir := s.WAVFolder()
	if dir == "" {
		return errors.New("no folder")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	return cmd.Start()
}
