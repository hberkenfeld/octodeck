package qso

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestTakeSecond(t *testing.T) {
	now := time.Date(2026, 12, 13, 18, 0, 0, 0, time.UTC)
	q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: decoder.FT8, QueueMax: 3}
	q.StartCQ()
	if _, _, ok := q.TakeSecond(now); ok {
		t.Fatal("second QSO while calling CQ")
	}
	a := q.OnDecodes([]decoder.Decode{
		{Message: "DA2E K1ABC FN42", SNR: -10},
		{Message: "DA2E W9XYZ EN52", SNR: -5},
	}, now)
	if a.Message == "" || q.State != SentReport {
		t.Fatalf("main: %+v state %s", a, q.State)
	}
	first := q.DXCall
	aux, a2, ok := q.TakeSecond(now)
	if !ok || aux.DXCall == first || a2.Message != aux.DXCall+" DA2E "+report(aux.myRpt) {
		t.Fatalf("second: ok=%v %+v", ok, a2)
	}
	if q.Other != aux.DXCall || len(q.Queue) != 0 {
		t.Fatalf("Other=%q queue=%v", q.Other, q.Queue)
	}
	// The second station's replies are not queued by the main sequence.
	now = now.Add(30 * time.Second)
	dec := []decoder.Decode{{Message: "DA2E " + aux.DXCall + " R-07", SNR: -6}}
	q.OnDecodes(dec, now)
	if len(q.Queue) != 0 {
		t.Fatalf("queued the second station: %v", q.Queue)
	}
	a2 = aux.OnDecodes(dec, now)
	if a2.Message != aux.DXCall+" DA2E RR73" || a2.Log == nil {
		t.Fatalf("second RR73: %+v", a2)
	}
	if a2 = aux.OnTransmitted(); !a2.Stop {
		t.Fatalf("second ends after RR73: %+v", a2)
	}
	if _, _, ok := q.TakeSecond(now); ok {
		t.Fatal("TakeSecond while Other is still set")
	}
}
