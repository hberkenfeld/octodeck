package qso

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// ARRL Digi / NA VHF run: CQ TEST, grid, R grid, RR73, 73.
func TestGridExchangeRun(t *testing.T) {
	now := time.Date(2026, 6, 20, 18, 0, 0, 0, time.UTC)
	q := &Seq{MyCall: "K1ABC", MyGrid: "FN42ab", Mode: decoder.FT8, QueueMax: 3, CQWord: "TEST", GridExchange: true}
	if m := q.StartCQ(); m != "CQ TEST K1ABC FN42" {
		t.Fatalf("cq: %q", m)
	}
	a := q.OnDecodes([]decoder.Decode{sdec("K1ABC W9XYZ EN37", -9)}, now)
	if a.Message != "W9XYZ K1ABC R FN42" {
		t.Fatalf("exchange: %q", a.Message)
	}
	q.OnTransmitted()
	a = q.OnDecodes([]decoder.Decode{sdec("K1ABC W9XYZ RR73", -9)}, now.Add(15*time.Second))
	if a.Message != "W9XYZ K1ABC 73" || a.Log == nil || a.Log.Grid != "EN37" || a.Log.MyGrid != "FN42" {
		t.Fatalf("end: %q %+v", a.Message, a.Log)
	}
	if a = q.OnTransmitted(); a.Message != "CQ TEST K1ABC FN42" {
		t.Fatalf("back to CQ: %q", a.Message)
	}
}

// WW Digi search & pounce: answer "CQ WW", get "R grid", send RR73.
func TestGridExchangeSP(t *testing.T) {
	now := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC)
	q := &Seq{MyCall: "S52XYZ", MyGrid: "JN76", Mode: decoder.FT8, CQWord: "WW", GridExchange: true}
	a, err := q.Answer(sdec("CQ WW K1ABC FN42", -3), now)
	if err != nil || a.Message != "K1ABC S52XYZ JN76" || q.DXGrid != "FN42" {
		t.Fatalf("answer: %q %v %q", a.Message, err, q.DXGrid)
	}
	q.OnTransmitted()
	a = q.OnDecodes([]decoder.Decode{sdec("S52XYZ K1ABC R FN42", -3)}, now.Add(15*time.Second))
	if a.Message != "K1ABC S52XYZ RR73" || a.Log == nil || a.Log.Grid != "FN42" {
		t.Fatalf("rr73: %q %+v", a.Message, a.Log)
	}
	if a = q.OnTransmitted(); !a.Stop || q.State != Idle {
		t.Fatalf("end: %+v %s", a, q.State)
	}
}

func TestParseRGrid(t *testing.T) {
	p, ok := Parse("W9XYZ K1ABC R FN42")
	if !ok || p.To != "W9XYZ" || p.From != "K1ABC" || p.Extra != "R FN42" {
		t.Fatalf("%+v", p)
	}
	p, _ = Parse("CQ TEST K1ABC FN42")
	if !p.CQ || p.From != "K1ABC" || p.Extra != "FN42" {
		t.Fatalf("%+v", p)
	}
}
