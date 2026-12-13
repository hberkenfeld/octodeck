package app

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

func TestWorkedFromADIF(t *testing.T) {
	path := filepath.Join(t.TempDir(), "octodeck.adi")
	q1 := wavelog.QSO{Call: "TA2ANK", Mode: "FT8", FreqHz: 21_075_872}
	q2 := wavelog.QSO{Call: "DL1ABC", Mode: "FT4", FreqHz: 14_081_000}
	data := "OctoDeck ADIF log\n<adif_ver:5>3.1.4 <programid:8>OctoDeck <eoh>\n" + q1.ADIF() + "\n" + q2.ADIF() + "\n"
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	s := &Service{}
	w := &s.worked
	if err := w.load(path); err != nil {
		t.Fatal(err)
	}
	if !w.has("TA2ANK", "15m", "FT8") || !w.has("dl1abc", "20m", "FT4") {
		t.Errorf("worked set = %v", w.m)
	}
	if w.has("TA2ANK", "20m", "FT8") || w.has("TA2ANK", "15m", "FT4") {
		t.Error("other band/mode must not count")
	}

	res := []decoder.Decode{
		{Message: "CQ TA2ANK KM69", Mode: decoder.FT8},
		{Message: "CQ RC7LL KN97", Mode: decoder.FT8},
		{Message: "DF1QR TA2ANK RR73", Mode: decoder.FT8},
	}
	s.markWorked(res, 21.074)
	if !res[0].Worked || res[1].Worked || res[2].Worked {
		t.Errorf("marks = %v %v %v", res[0].Worked, res[1].Worked, res[2].Worked)
	}
}
