package app

import (
	"path/filepath"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// A slot that went out with an older message (the answer was decoded too
// late to switch) must not count: NF3R sent R-15, we logged, but our slot
// still carried the report; RR73 has to follow in the next slot.
func TestStaleTransmissionNotCounted(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	q := &qso.Seq{MyCall: "DF1QR", MyGrid: "JO31", Mode: decoder.FT8}
	q.StartCQ()
	s.seq = &seqState{q: q, letter: "A"}
	// Caller, our report goes out, then their R-report arrives late.
	q.OnDecodes([]decoder.Decode{{Message: "DF1QR NF3R FN20", SNR: -4}}, s.clock())
	q.OnTransmitted()
	a := q.OnDecodes([]decoder.Decode{{Message: "DF1QR NF3R R-13"}}, s.clock())
	if a.Message != "NF3R DF1QR RR73" || q.State != qso.SentRR73 {
		t.Fatalf("after R-report: %+v %s", a, q.State)
	}
	// The slot that just ended still carried the report.
	if s.afterTransmit(nil, 0, true, false) {
		t.Fatal("stale slot stopped TX")
	}
	if q.State != qso.SentRR73 {
		t.Fatalf("stale slot counted: state %s", q.State)
	}
	// Now RR73 really went out: back to CQ.
	s.afterTransmit(nil, 0, false, false)
	if q.State != qso.CallingCQ {
		t.Errorf("after RR73 sent: %s", q.State)
	}
}
