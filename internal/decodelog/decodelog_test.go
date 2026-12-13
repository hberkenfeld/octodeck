package decodelog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestWriteMonthlyFiles(t *testing.T) {
	dir := t.TempDir()
	l := &Logger{Dir: dir}
	defer l.Close()

	dec := decoder.Decode{Slice: "B", Mode: decoder.FT8, Slot: time.Date(2026, 12, 31, 23, 59, 45, 0, time.UTC),
		SNR: 12, DT: 0.1, FreqHz: 350, Message: "SP6AXW R2AVT RRR"}
	if err := l.Write([]decoder.Decode{dec}, 14.074); err != nil {
		t.Fatal(err)
	}
	dec.Slot = time.Date(2027, 1, 1, 0, 0, 0, 0, time.UTC)
	dec.Message = "CQ DA2E JO31"
	if err := l.Write([]decoder.Decode{dec}, 14.074); err != nil {
		t.Fatal(err)
	}

	dec1, err := os.ReadFile(filepath.Join(dir, "decodes-2026-12.txt"))
	if err != nil {
		t.Fatal(err)
	}
	want := "2026-12-31 23:59:45  B   14.074000  FT8      12   0.1   350  SP6AXW R2AVT RRR\n"
	if string(dec1) != want {
		t.Errorf("got  %q\nwant %q", dec1, want)
	}
	jan, err := os.ReadFile(filepath.Join(dir, "decodes-2027-01.txt"))
	if err != nil || !strings.Contains(string(jan), "CQ DA2E JO31") {
		t.Errorf("January file: %q %v", jan, err)
	}
}

func TestTXLine(t *testing.T) {
	got := TXLine("B", "FT8", time.Date(2026, 12, 13, 11, 23, 30, 0, time.UTC), 14.074, 1500, "SP6AXW DA2E -07")
	want := "2026-12-13 11:23:30  B   14.074000  FT8      TX        1500  SP6AXW DA2E -07"
	if got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}
