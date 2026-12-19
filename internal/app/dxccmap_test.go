package app

import (
	"testing"

	"github.com/hberkenfeld/octodeck/internal/worked"
)

func TestModeClass(t *testing.T) {
	for in, want := range map[string]string{"FT8": "FT8", "ft4": "FT4", "CW": "CW", "SSB": "PHONE", "USB": "PHONE", "FM": "PHONE", "RTTY": "DIGI", "PSK31": "DIGI", "": "DIGI"} {
		if got := modeClass(in); got != want {
			t.Errorf("modeClass(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDXCCMarks(t *testing.T) {
	d := newDXCCMarks()
	d.add(worked.QSO{Entity: "DL", Band: "20M", Mode: "FT8", Year: 2026})
	d.add(worked.QSO{Entity: "DL", Band: "20m", Mode: "FT8", Year: 2026, Confirmed: true})
	d.add(worked.QSO{Entity: "DL", Band: "20m", Mode: "FT8", Year: 2026}) // stays confirmed
	d.add(worked.QSO{Entity: "K", Band: "40m", Mode: "SSB", Year: 2025})
	d.add(worked.QSO{Entity: "", Band: "40m", Mode: "SSB", Year: 2025}) // no entity: ignored
	got := d.list()
	want := []DXCCMark{{Entity: "DL", Band: "20m", Mode: "FT8", Year: 2026, Q: true}, {Entity: "K", Band: "40m", Mode: "PHONE", Year: 2025}}
	if len(got) != len(want) {
		t.Fatalf("marks %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("mark %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}
