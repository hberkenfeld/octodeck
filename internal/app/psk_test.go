package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/pskreporter"
)

func TestReportSpots(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Station.Callsign, cfg.Station.Grid = "DA2E", "JO31LK"
	_ = s.SaveConfig(cfg)
	r := pskreporter.New("127.0.0.1:9") // never flushed here
	s.psk = r
	slot := time.Now().Truncate(15 * time.Second)
	s.reportSpots([]decoder.Decode{
		{Message: "CQ K1ABC FN42", FreqHz: 1500, SNR: -10, Mode: decoder.FT8, Slot: slot},
		{Message: "DA2E W9XYZ -05", FreqHz: 800, SNR: -3, Mode: decoder.FT8, Slot: slot},
		{Message: "W9XYZ DA2E R-07", FreqHz: 900, Mode: decoder.FT8, Slot: slot}, // our own: not reported
	}, 14.074)
	got := pskreporter.Pending(r)
	if len(got) != 2 {
		t.Fatalf("pending %+v", got)
	}
	for _, sp := range got {
		switch sp.Call {
		case "K1ABC":
			if sp.Locator != "FN42" || sp.FreqHz != 14075500 || sp.Mode != "FT8" {
				t.Errorf("K1ABC %+v", sp)
			}
		case "W9XYZ":
			if sp.Locator != "" || sp.FreqHz != 14074800 {
				t.Errorf("W9XYZ %+v", sp)
			}
		default:
			t.Errorf("unexpected %+v", sp)
		}
	}
	// Off: nothing queued.
	cfg.PSK.Enabled = false
	_ = s.SaveConfig(cfg)
	s.reportSpots([]decoder.Decode{{Message: "CQ JA1XY PM95", FreqHz: 1000, Mode: decoder.FT8, Slot: slot}}, 14.074)
	if len(pskreporter.Pending(r)) != 2 {
		t.Fatal("reported while disabled")
	}
}
