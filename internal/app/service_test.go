package app

import (
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/config"
)

func TestConfigRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "config.json")
	s, err := New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Language = "xx" // invalid, falls back to English
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	s2, err := New(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := s2.GetConfig()
	if got.Language != "en" || got.Station.Callsign != "DA2E" {
		t.Errorf("got %+v", got)
	}
}

func TestConnectWithoutHost(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err == nil {
		t.Error("expected error without radio host")
	}
}
