package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestMarkDXCC(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	res := []decoder.Decode{
		{Message: "CQ DL1T JO31"},
		{Message: "CQ DX VP2V/K1ABC"},
		{Message: "DA2E EA8ABC -10"},
		{Message: "CQ DL1T/MM"},
	}
	s.markDXCC(res)
	if res[0].DXCC != "DL" || res[0].CQZone != 14 || res[0].Continent != "EU" || res[0].Country == "" {
		t.Errorf("DL1T: %+v", res[0])
	}
	if res[1].DXCC != "VP2V" {
		t.Errorf("VP2V/K1ABC: %+v", res[1])
	}
	if res[2].Country != "" || res[3].Country != "" {
		t.Errorf("non-CQ or /MM got a country: %+v %+v", res[2], res[3])
	}
}

func TestCtyPrefersNewerDownload(t *testing.T) {
	dir := t.TempDir()
	// An old downloaded file must not replace the newer embedded copy.
	old := "Testland:                 14:  28:  EU:   50.00:    -8.00:    -1.0:  DL:\n    DL,=VER20200101;\n"
	if err := os.WriteFile(filepath.Join(dir, "cty.dat"), []byte(old), 0o644); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	if v := s.cty.Load().Version; v == "VER20200101" {
		t.Errorf("old download used: %s", v)
	}
}
