package ftx

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Issue #114: field recording of slot 2026-12-15 07:32:15 (30 m, slice A,
// written by OctoDeck's WAV recorder). VP2MAA's weak reply to DF1QR must
// be decoded.
func TestIssue114Recording(t *testing.T) {
	samples, rate := loadWAV(t, "testdata/issue114/A-30m-FT8-073215.wav")
	d, err := New(decoder.FT8)
	if err != nil {
		t.Fatal(err)
	}
	res, err := d.Decode(samples, rate, time.Date(2026, 12, 15, 7, 32, 15, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range res {
		if r.Message == "DF1QR VP2MAA +03" {
			if r.FreqHz < 806 || r.FreqHz > 826 {
				t.Errorf("freq = %.0f, want about 816", r.FreqHz)
			}
			return
		}
	}
	t.Errorf("reply DF1QR VP2MAA +03 not decoded (%d decodes)", len(res))
}
