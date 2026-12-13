package qso

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

var t0 = time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)

func dec(msg string, snr int) []decoder.Decode {
	return []decoder.Decode{{Message: msg, SNR: snr, Mode: decoder.FT8}}
}

func newSeq() *Seq { return &Seq{MyCall: "DA2E", MyGrid: "JO31LK", Mode: decoder.FT8} }

func TestSearchAndPounce(t *testing.T) {
	q := newSeq()
	a, err := q.Answer(decoder.Decode{Message: "CQ DL1ABC JO62", SNR: -8}, t0)
	if err != nil || a.Message != "DL1ABC DA2E JO31" {
		t.Fatalf("answer: %+v %v", a, err)
	}
	if a := q.OnTransmitted(); a.Message != "" || a.Stop {
		t.Fatalf("after 1st TX: %+v", a)
	}
	// Someone else's traffic is ignored.
	if a := q.OnDecodes(dec("DF1QR DL1ABC -10", -5), t0); a.Message != "" {
		t.Fatalf("reacted to other station: %+v", a)
	}
	a = q.OnDecodes(dec("DA2E DL1ABC -12", -7), t0.Add(30*time.Second))
	if a.Message != "DL1ABC DA2E R-07" {
		t.Fatalf("report reply: %+v", a)
	}
	q.OnTransmitted()
	a = q.OnDecodes(dec("DA2E DL1ABC RR73", -6), t0.Add(60*time.Second))
	if a.Message != "DL1ABC DA2E 73" || a.Log == nil {
		t.Fatalf("RR73 reply: %+v", a)
	}
	l := a.Log
	if l.Call != "DL1ABC" || l.Grid != "JO62" || l.RSTSent != "-07" || l.RSTRcvd != "-12" || !l.TimeOn.Equal(t0) {
		t.Errorf("log = %+v", l)
	}
	if a := q.OnTransmitted(); !a.Stop || q.State != Idle {
		t.Errorf("after 73: %+v state %s", a, q.State)
	}
}

func TestCallCQ(t *testing.T) {
	q := newSeq()
	if m := q.StartCQ(); m != "CQ DA2E JO31" {
		t.Fatalf("CQ = %q", m)
	}
	q.OnTransmitted()
	// Two callers: the stronger one is answered.
	a := q.OnDecodes([]decoder.Decode{
		{Message: "DA2E SP6AXW JO81", SNR: -15},
		{Message: "DA2E G4IFX IO91", SNR: -3},
		{Message: "CQ EA9ACD IM75", SNR: 5},
	}, t0)
	if a.Message != "G4IFX DA2E -03" {
		t.Fatalf("answer caller: %+v", a)
	}
	q.OnTransmitted()
	a = q.OnDecodes(dec("DA2E G4IFX R-11", -4), t0.Add(30*time.Second))
	if a.Message != "G4IFX DA2E RR73" || a.Log == nil || a.Log.RSTRcvd != "-11" || a.Log.Grid != "IO91" {
		t.Fatalf("R-report: %+v %+v", a, a.Log)
	}
	// They ask again: RR73 again, but no second log entry.
	a = q.OnDecodes(dec("DA2E G4IFX R-11", -4), t0.Add(60*time.Second))
	if a.Message != "G4IFX DA2E RR73" || a.Log != nil {
		t.Fatalf("repeat R-report: %+v", a)
	}
	// After RR73 went out: back to CQ.
	if a := q.OnTransmitted(); a.Message != "CQ DA2E JO31" || q.State != CallingCQ {
		t.Fatalf("back to CQ: %+v %s", a, q.State)
	}
}

func TestGiveUpAfterRepeats(t *testing.T) {
	q := newSeq()
	q.Answer(decoder.Decode{Message: "CQ DL1ABC JO62"}, t0)
	var a Action
	for i := 0; i < MaxRepeats; i++ {
		a = q.OnTransmitted()
	}
	if !a.Stop || q.State != Idle {
		t.Errorf("did not give up: %+v %s", a, q.State)
	}
}

func TestDoubleClickOnReplyToMe(t *testing.T) {
	q := newSeq()
	// They answered our (earlier) CQ: double-click sends the report.
	a, err := q.Answer(decoder.Decode{Message: "DA2E DL1ABC JO62", SNR: -9}, t0)
	if err != nil || a.Message != "DL1ABC DA2E -09" || q.State != SentReport {
		t.Fatalf("got %+v %v state %s", a, err, q.State)
	}
}

func TestParse(t *testing.T) {
	cases := map[string]Parsed{
		"CQ DX K1ABC FN42":  {CQ: true, To: "CQ", From: "K1ABC", Extra: "FN42"},
		"CQ PD2EN":          {CQ: true, To: "CQ", From: "PD2EN"},
		"DA2E <PA2RO> RR73": {To: "DA2E", From: "PA2RO", Extra: "RR73"},
		"DL1ABC DA2E R+05":  {To: "DL1ABC", From: "DA2E", Extra: "R+05"},
	}
	for in, want := range cases {
		got, ok := Parse(in)
		if !ok || got != want {
			t.Errorf("Parse(%q) = %+v", in, got)
		}
	}
	if isGrid("RR73") || !isReport("-05") || !isRReport("R+12") || isReport("R-05") {
		t.Error("field classification")
	}
}
