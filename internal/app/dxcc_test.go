package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/config"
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

func TestDirectedCQ(t *testing.T) {
	cases := []struct {
		msg, mine, theirs string
		away              bool
	}{
		{"CQ DX K1ABC FN42", "EU", "NA", false},
		{"CQ DX DL1ABC JO31", "EU", "EU", true},
		{"CQ DX DL1ABC JO31", "", "EU", false},
		{"CQ NA K1ABC FN42", "EU", "NA", true},
		{"CQ SA PY1AB GG87", "EU", "SA", true},
		{"CQ OC VK2AB QF56", "EU", "OC", true},
		{"CQ AS JA1AB PM95", "EU", "AS", true},
		{"CQ EU K1ABC FN42", "EU", "NA", false},
		{"CQ NA K1ABC FN42", "NA", "NA", false},
		{"CQ POTA K1ABC FN42", "EU", "NA", false},
		{"CQ K1ABC FN42", "EU", "NA", false},
		{"DA2E K1ABC FN42", "EU", "NA", false},
	}
	for _, c := range cases {
		if got := cqDirectedAway(c.msg, c.mine, c.theirs); got != c.away {
			t.Errorf("%s (%s→%s): %v", c.msg, c.mine, c.theirs, got)
		}
	}

	dir := t.TempDir()
	cfg := config.Default()
	cfg.Station.Callsign = "DA2E"
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	res := []decoder.Decode{
		{Message: "CQ DX DL1ABC JO31"},
		{Message: "CQ DX K1ABC FN42"},
		{Message: "CQ NA W1AW FN31"},
	}
	s.markDXCC(res)
	if !res[0].NotForMe || res[1].NotForMe || !res[2].NotForMe {
		t.Errorf("NotForMe = %v %v %v", res[0].NotForMe, res[1].NotForMe, res[2].NotForMe)
	}
	// Portable in North America: the setting overrides the call.
	cfg.Station.Continent = "NA"
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if s.notForMe("CQ NA W1AW FN31") || !s.notForMe("CQ DX K1ABC FN42") {
		t.Error("continent setting ignored")
	}
}
