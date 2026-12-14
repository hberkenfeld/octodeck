package wavrec

import (
	"encoding/binary"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestEncode(t *testing.T) {
	b := Encode([]float32{0, 0.5, -1, 0.25}, 12000)
	if len(b) != 44+8 || string(b[:4]) != "RIFF" || string(b[8:16]) != "WAVEfmt " || string(b[36:40]) != "data" {
		t.Fatalf("header %q", b[:44])
	}
	if r := binary.LittleEndian.Uint32(b[24:]); r != 12000 {
		t.Fatalf("rate %d", r)
	}
	// Peak -1 → -0.9 full scale.
	if v := int16(binary.LittleEndian.Uint16(b[44+4:])); v != -29490 {
		t.Fatalf("peak sample %d", v)
	}
	if v := int16(binary.LittleEndian.Uint16(b[44+2:])); v != 14745 {
		t.Fatalf("half sample %d", v)
	}
}

func TestWriteAndPrune(t *testing.T) {
	dir := t.TempDir()
	r := &Recorder{Dir: dir}
	r.SetMax(3 * (44 + 2*100))
	start := time.Date(2026, 12, 14, 18, 30, 15, 0, time.UTC)
	samples := make([]float32, 100)
	for i := 0; i < 5; i++ {
		p, err := r.Write("B", "20m", "ft8", start.Add(time.Duration(i)*15*time.Second), samples, 12000)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 && p != filepath.Join(dir, "2026-12-14", "B-20m-FT8-183015.wav") {
			t.Fatalf("path %s", p)
		}
		// distinct modification times for the age order
		mt := start.Add(time.Duration(i) * time.Minute)
		_ = os.Chtimes(p, mt, mt)
	}
	r.Prune()
	ents, _ := os.ReadDir(filepath.Join(dir, "2026-12-14"))
	if len(ents) != 3 || ents[0].Name() != "B-20m-FT8-183045.wav" {
		var names []string
		for _, e := range ents {
			names = append(names, e.Name())
		}
		t.Fatalf("left: %v", names)
	}
}
