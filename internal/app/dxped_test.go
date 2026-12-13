package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestDXpedMark(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	s.now = func() time.Time { return time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC) }
	res := []decoder.Decode{{Message: "CQ A33AA AG28"}, {Message: "CQ C21GD RI49"}, {Message: "CQ DL1ABC JO31"}}
	s.markDXCC(res)
	if !res[0].DXped || res[1].DXped || res[2].DXped {
		t.Errorf("marks: %v %v %v (A33AA on, C21GD over, DL1ABC none)", res[0].DXped, res[1].DXped, res[2].DXped)
	}
	act := s.DXpeditions()
	found := false
	for _, e := range act {
		if e.Call == "A33AA" && len(e.Frequencies) > 0 {
			found = true
		}
	}
	if !found {
		t.Errorf("A33AA with frequencies not active: %+v", act)
	}
}
