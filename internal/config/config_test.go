package config

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestLoadSave(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "config.json")

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Language != "de" || cfg.Clock.NTPServer == "" {
		t.Fatalf("defaults = %+v", cfg)
	}

	cfg.Language = "en"
	cfg.Radio.Host = "192.168.1.50"
	cfg.Wavelog = Wavelog{URL: "https://log.example.org", APIKey: "k", StationProfileID: "1"}
	if err := Save(path, cfg); err != nil {
		t.Fatal(err)
	}
	got, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, cfg) {
		t.Errorf("got %+v, want %+v", got, cfg)
	}
}
