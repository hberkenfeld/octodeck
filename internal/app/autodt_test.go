package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func decodesWithDT(dts ...float64) []decoder.Decode {
	out := make([]decoder.Decode, len(dts))
	for i, d := range dts {
		out[i] = decoder.Decode{DT: d, Message: "CQ K1ABC FN42"}
	}
	return out
}

func TestMedianDT(t *testing.T) {
	if _, ok := medianDT(decodesWithDT(0.5, 0.6, 0.7)); ok {
		t.Fatal("median from 3 decodes")
	}
	m, ok := medianDT(decodesWithDT(0.8, 0.9, 1.0, 1.1, 0.9, 0.8, 1.0, 2.9, -0.2))
	if !ok || m < 0.85 || m > 0.95 {
		t.Fatalf("median %v %v", m, ok)
	}
}

func TestAutoDT(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	// Signals 1 s late in our window: the clock is ahead, correct back.
	s.autoDT(decodesWithDT(1, 1, 1, 1, 1, 1, 1, 1, 1))
	if got := s.TimeCorrectionMs(); got != -500 {
		t.Fatalf("correction %v ms, want -500", got)
	}
	// Held for a while after a step.
	s.autoDT(decodesWithDT(1, 1, 1, 1, 1, 1, 1, 1, 1))
	if got := s.TimeCorrectionMs(); got != -500 {
		t.Fatalf("second step too early: %v", got)
	}
	s.mu.Lock()
	s.timeCorrAt = time.Now().Add(-time.Minute)
	s.mu.Unlock()
	// Inside the dead band: nothing changes.
	s.autoDT(decodesWithDT(0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1, 0.1))
	if got := s.TimeCorrectionMs(); got != -500 {
		t.Fatalf("dead band changed it: %v", got)
	}
	// Off in the settings: nothing changes.
	cfg := s.GetConfig()
	cfg.Clock.AutoDT = false
	_ = s.SaveConfig(cfg)
	s.autoDT(decodesWithDT(1, 1, 1, 1, 1, 1, 1, 1, 1))
	if got := s.TimeCorrectionMs(); got != -500 {
		t.Fatalf("off but changed: %v", got)
	}
	s.ResetTimeCorrection()
	if s.TimeCorrectionMs() != 0 {
		t.Fatal("reset")
	}
	if d := s.clock().Sub(time.Now()); d > 50*time.Millisecond || d < -50*time.Millisecond {
		t.Fatalf("clock off by %v after reset", d)
	}
}
