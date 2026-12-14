package config

import (
	"os"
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

func TestHuntBlockMigration(t *testing.T) {
	path := filepath.Join(t.TempDir(), "c.json")
	if err := os.WriteFile(path, []byte(`{"hunt":{"blockMin":10,"idleMin":15}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil || cfg.Hunt.BlockMin != 5 {
		t.Errorf("blockMin = %d, %v", cfg.Hunt.BlockMin, err)
	}
	if Default().Hunt.BlockMin != 5 {
		t.Error("default must be 5 min")
	}
}

func TestProfiles(t *testing.T) {
	for _, n := range []string{"flex2", "FLEX-6700", "a", "remote_1"} {
		if !ValidProfile(n) {
			t.Errorf("%q should be valid", n)
		}
	}
	for _, n := range []string{"", "-x", "../x", "a b", "a/b", "ä", "abcdefghijabcdefghijabcdefghijabc"} {
		if ValidProfile(n) {
			t.Errorf("%q should be invalid", n)
		}
	}
	def, _ := Path()
	p, err := ProfilePath("flex2")
	if err != nil || p != filepath.Join(filepath.Dir(def), "profiles", "flex2", "config.json") {
		t.Fatalf("%s %v", p, err)
	}
	if _, err := ProfilePath("../x"); err == nil {
		t.Fatal("bad name accepted")
	}
	cases := map[string][]string{
		"flex2": {"octodeck.exe", "--profile", "flex2"},
		"f2":    {"x", "--profile=f2"},
		"r":     {"x", "-profile", "r", "--other"},
		"":      {"x", "--other"},
	}
	for want, args := range cases {
		if got, err := ProfileArg(args[1:]); err != nil || got != want {
			t.Errorf("%v: %q %v", args, got, err)
		}
	}
	if _, err := ProfileArg([]string{"--profile"}); err == nil {
		t.Error("missing name accepted")
	}
}
