package ftx

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// loadWAV reads a 16-bit mono PCM WAV file.
func loadWAV(t testing.TB, path string) ([]float32, int) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[0:4]) != "RIFF" || string(data[8:12]) != "WAVE" {
		t.Fatal("not a WAV file")
	}
	var rate int
	pos := 12
	for pos+8 <= len(data) {
		id := string(data[pos : pos+4])
		size := int(binary.LittleEndian.Uint32(data[pos+4 : pos+8]))
		body := data[pos+8:]
		switch id {
		case "fmt ":
			if binary.LittleEndian.Uint16(body[0:2]) != 1 || binary.LittleEndian.Uint16(body[2:4]) != 1 ||
				binary.LittleEndian.Uint16(body[14:16]) != 16 {
				t.Fatal("need 16-bit mono PCM")
			}
			rate = int(binary.LittleEndian.Uint32(body[4:8]))
		case "data":
			n := size / 2
			out := make([]float32, n)
			for i := range out {
				out[i] = float32(int16(binary.LittleEndian.Uint16(body[2*i:]))) / 32768
			}
			return out, rate
		}
		pos += 8 + size + size%2
	}
	t.Fatal("no data chunk")
	return nil, 0
}

func TestDecodeFT8WAV(t *testing.T) {
	// Busy 20 m recording from ft8_lib's test set; test_01.txt holds the
	// WSJT-X reference output (24 messages).
	samples, rate := loadWAV(t, "testdata/bench/test_01.wav")
	d, err := New(decoder.FT8)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Decode(samples, rate, time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range res {
		t.Logf("%+3d %+4.1f %4.0f %s", r.SNR, r.DT, r.FreqHz, r.Message)
		if r.Message == "CQ HB9CUZ JN47" { // WSJT-X: DT 0.8, 1124 Hz
			found = true
			if r.FreqHz < 1115 || r.FreqHz > 1135 {
				t.Errorf("freq = %.1f, want about 1124", r.FreqHz)
			}
			if r.DT < 0.6 || r.DT > 1.0 {
				t.Errorf("DT = %.2f, want about 0.8", r.DT)
			}
		}
	}
	if !found {
		t.Error("CQ HB9CUZ JN47 not decoded")
	}
	if len(res) < 15 {
		t.Errorf("only %d decodes, want at least 15 (ft8_lib demo: 18, WSJT-X: 24)", len(res))
	}
	for _, r := range res {
		if strings.Contains(r.Message, "Error") {
			t.Errorf("unpack error: %q", r.Message)
		}
	}
}

func TestUnsupportedMode(t *testing.T) {
	if _, err := New(decoder.Mode("JT65")); err == nil {
		t.Error("expected error for an unsupported mode")
	}
}

// TestSNRAgainstWSJTX compares the SNR estimate with the WSJT-X reference
// output for the same recording.
func TestSNRAgainstWSJTX(t *testing.T) {
	ref := map[string]int{}
	data, err := os.ReadFile("testdata/bench/test_01.txt")
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		f := strings.Fields(line)
		if len(f) < 6 {
			continue
		}
		var snr int
		fmt.Sscan(f[1], &snr)
		msg := strings.Join(f[5:], " ")
		if i := strings.Index(line, "~"); i >= 0 {
			msg = strings.TrimSpace(line[i+1:])
		}
		ref[msg] = snr
	}
	samples, rate := loadWAV(t, "testdata/bench/test_01.wav")
	d, _ := New(decoder.FT8)
	res, _ := d.Decode(samples, rate, time.Now())
	var sum, sumAbs float64
	n := 0
	for _, r := range res {
		want, ok := ref[r.Message]
		if !ok {
			continue
		}
		diff := float64(r.SNR - want)
		t.Logf("%-22s ours %+3d  wsjt-x %+3d  diff %+3.0f", r.Message, r.SNR, want, diff)
		sum += diff
		sumAbs += math.Abs(diff)
		n++
	}
	if n < 10 {
		t.Fatalf("only %d matched messages", n)
	}
	t.Logf("mean diff %+.1f dB, mean abs diff %.1f dB over %d", sum/float64(n), sumAbs/float64(n), n)
	if math.Abs(sum/float64(n)) > 2 || sumAbs/float64(n) > 4 {
		t.Errorf("SNR estimate off: mean %+.1f, mean abs %.1f dB", sum/float64(n), sumAbs/float64(n))
	}
}
