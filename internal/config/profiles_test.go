package config

import (
	"errors"
	"os"
	"reflect"
	"testing"
)

func tempConfigDir(t *testing.T) string {
	d := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", d)
	t.Setenv("HOME", d)
	t.Setenv("AppData", d)
	return d
}

func TestProfileLock(t *testing.T) {
	tempConfigDir(t)
	release, err := LockProfile("dx")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := LockProfile("dx"); !errors.Is(err, ErrProfileInUse) {
		t.Fatalf("second lock: %v", err)
	}
	if !ProfileInUse("dx") || ProfileInUse("") {
		t.Fatal("ProfileInUse")
	}
	if err := DeleteProfile("dx"); !errors.Is(err, ErrProfileInUse) {
		t.Fatalf("delete open profile: %v", err)
	}
	release()
	if ProfileInUse("dx") {
		t.Fatal("still in use after release")
	}
}

func TestProfileManagement(t *testing.T) {
	tempConfigDir(t)
	cfg := Default()
	cfg.Station.Callsign = "DA2E"
	cfg.Radio = Radio{Host: "10.0.0.5", ClientID: "abc", ClientHost: "pc", Slices: []SavedSlice{{FreqMHz: 14.074, Mode: "FT8"}}}
	if err := CreateProfile("contest", cfg); err != nil {
		t.Fatal(err)
	}
	if err := CreateProfile("contest", cfg); err == nil {
		t.Fatal("duplicate created")
	}
	if err := CreateProfile("bad name", cfg); err == nil {
		t.Fatal("invalid name accepted")
	}
	p, _ := ProfilePath("contest")
	got, err := Load(p)
	if err != nil {
		t.Fatal(err)
	}
	if got.Station.Callsign != "DA2E" || got.Radio.Host != "10.0.0.5" || got.Radio.ClientID != "" || got.Radio.ClientHost != "" || len(got.Radio.Slices) != 0 {
		t.Fatalf("copied config %+v", got.Radio)
	}
	if err := RenameProfile("contest", "da2e"); err != nil {
		t.Fatal(err)
	}
	if l, _ := Profiles(); !reflect.DeepEqual(l, []string{"da2e"}) {
		t.Fatalf("profiles %v", l)
	}
	if err := RenameProfile("", "x"); err == nil {
		t.Fatal("default profile renamed")
	}
	if err := DeleteProfile("da2e"); err != nil {
		t.Fatal(err)
	}
	dir, _ := profileDir("da2e")
	if _, err := os.Stat(dir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("not deleted: %v", err)
	}
	if l, _ := Profiles(); len(l) != 0 {
		t.Fatalf("profiles %v", l)
	}
}

func TestRenameDefaultProfile(t *testing.T) {
	tempConfigDir(t)
	p, _ := ProfilePath("")
	cfg := Default()
	cfg.Station.Callsign = "DF1QR"
	if err := Save(p, cfg); err != nil {
		t.Fatal(err)
	}
	if err := RenameDefaultProfile(" Heimstation "); err != nil {
		t.Fatal(err)
	}
	got, _ := Load(p)
	if got.ProfileName != "Heimstation" || got.Station.Callsign != "DF1QR" {
		t.Fatalf("%q %q", got.ProfileName, got.Station.Callsign)
	}
	if err := CreateProfile("x", got); err != nil {
		t.Fatal(err)
	}
	xp, _ := ProfilePath("x")
	if x, _ := Load(xp); x.ProfileName != "" {
		t.Fatalf("copied name %q", x.ProfileName)
	}
	release, _ := LockProfile("")
	defer release()
	if err := RenameDefaultProfile("y"); err == nil {
		t.Fatal("renamed open default profile")
	}
}
