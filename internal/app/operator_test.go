package app

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

func TestOwnLogOperator(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Station.Callsign, cfg.Station.Operator = "DL26WWA", "DF1QR"
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	on := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	if err := s.appendADIF(wavelog.QSO{Call: "K1ABC", Mode: "FT8", FreqHz: 14_075_000, TimeOn: on}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(s.DataFolder(), "octodeck.adi"))
	if !strings.Contains(string(b), "<station_callsign:7>DL26WWA") || !strings.Contains(string(b), "<operator:5>DF1QR") {
		t.Fatalf("own log:\n%s", b)
	}
}
