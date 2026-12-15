package qso

import (
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func sdec(msg string, snr int) decoder.Decode { return decoder.Decode{Message: msg, SNR: snr} }

func TestStandardCall(t *testing.T) {
	for _, c := range []string{"DA2E", "K1ABC", "W9XYZ", "9A1AA", "G4ABC", "DL1T", "A33AA", "KH7Z", "3B8XX"} {
		if !StandardCall(c) {
			t.Errorf("%s should be standard", c)
		}
	}
	for _, c := range []string{"KH1/KH7Z", "DA2E/P", "DL/K1ABC", "YW18FIFA", "ABC", "K1", "<DA2E>", "DA2EXYZ"} {
		if StandardCall(c) {
			t.Errorf("%s should not be standard", c)
		}
	}
}

func TestEvenReport(t *testing.T) {
	for in, want := range map[int]int{-13: -14, -12: -12, 3: 2, 0: 0, -35: -30, 40: 30, -1: -2} {
		if g := evenReport(in); g != want {
			t.Errorf("%d: %d, want %d", in, g, want)
		}
	}
}

// A CQ with two callers: the R-report of the first is answered with
// "K1ABC RR73; W9XYZ <DA2E> -14", the QSO with K1ABC is logged and the
// one with W9XYZ continues normally.
func TestSpecialMessage(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: decoder.FT8, QueueMax: 3, Special: true}
	q.StartCQ()
	a := q.OnDecodes([]decoder.Decode{sdec("DA2E K1ABC FN42", -5), sdec("DA2E W9XYZ EN52", -13)}, now)
	if a.Message != "K1ABC DA2E -05" {
		t.Fatalf("first: %q", a.Message)
	}
	q.OnTransmitted()
	now = now.Add(30 * time.Second)
	a = q.OnDecodes([]decoder.Decode{sdec("DA2E K1ABC R-10", -6), sdec("DA2E W9XYZ EN52", -13)}, now)
	if a.Message != "K1ABC RR73; W9XYZ <DA2E> -14" {
		t.Fatalf("special: %q", a.Message)
	}
	if a.Log == nil || a.Log.Call != "K1ABC" || a.Log.RSTRcvd != "-10" {
		t.Fatalf("log: %+v", a.Log)
	}
	if q.DXCall != "W9XYZ" || q.State != SentReport {
		t.Fatalf("state %s %s", q.DXCall, q.State)
	}
	// Repeat without an answer: only the report.
	if a = q.OnTransmitted(); a.Message != "W9XYZ DA2E -14" {
		t.Fatalf("repeat: %q", a.Message)
	}
	// K1ABC did not hear the RR73 and asks again: special message again.
	now = now.Add(30 * time.Second)
	a = q.OnDecodes([]decoder.Decode{sdec("DA2E K1ABC R-10", -6)}, now)
	if a.Message != "K1ABC RR73; W9XYZ <DA2E> -14" || a.Log != nil {
		t.Fatalf("again: %q %+v", a.Message, a.Log)
	}
	q.OnTransmitted()
	// W9XYZ answers with the R-report: RR73, back to CQ afterwards.
	now = now.Add(30 * time.Second)
	a = q.OnDecodes([]decoder.Decode{sdec("DA2E W9XYZ R-08", -12)}, now)
	if a.Message != "W9XYZ DA2E RR73" || a.Log == nil || a.Log.Call != "W9XYZ" || a.Log.RSTSent != "-14" {
		t.Fatalf("end: %q %+v", a.Message, a.Log)
	}
}

func TestSpecialFallback(t *testing.T) {
	now := time.Date(2026, 12, 14, 20, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		special bool
		mode    decoder.Mode
		second  string
	}{
		{"off", false, decoder.FT8, "DA2E W9XYZ EN52"},
		{"FT4", true, decoder.FT4, "DA2E W9XYZ EN52"},
		{"compound caller", true, decoder.FT8, "DA2E DL/W9XYZ"},
		{"empty queue", true, decoder.FT8, ""},
	} {
		q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: tc.mode, QueueMax: 3, Special: tc.special}
		q.StartCQ()
		ds := []decoder.Decode{sdec("DA2E K1ABC FN42", -5)}
		if tc.second != "" {
			ds = append(ds, sdec(tc.second, -13))
		}
		q.OnDecodes(ds, now)
		q.OnTransmitted()
		a := q.OnDecodes([]decoder.Decode{sdec("DA2E K1ABC R-10", -6)}, now.Add(30*time.Second))
		if a.Message != "K1ABC DA2E RR73" || a.Log == nil {
			t.Errorf("%s: %q", tc.name, a.Message)
		}
	}
}

// The slot is decoded twice (quick pass for the QSO, then the full pass):
// the caller's grid in the second batch must not replace the special
// message (seen on the air: RC6OX got no RR73, R3TS got a plain report).
func TestSpecialQuickThenFull(t *testing.T) {
	now := time.Date(2026, 12, 15, 12, 21, 0, 0, time.UTC)
	q := &Seq{MyCall: "DF1QR", MyGrid: "JO31", Mode: decoder.FT8, QueueMax: 3, Special: true}
	q.StartCQ()
	q.OnDecodes([]decoder.Decode{sdec("DF1QR RC6OX KN88", -2)}, now)
	q.OnTransmitted()
	now = now.Add(30 * time.Second)
	// Quick pass: only the stronger signals.
	quick := []decoder.Decode{sdec("DF1QR RC6OX R-25", -6), sdec("DF1QR R3TS LO16", -10)}
	a := q.OnDecodes(quick, now)
	want := "RC6OX RR73; R3TS <DF1QR> -10"
	if a.Message != want || a.Log == nil || a.Log.Call != "RC6OX" {
		t.Fatalf("quick: %q %+v", a.Message, a.Log)
	}
	// Full pass: the same decodes plus more.
	full := append(quick, sdec("CQ CO8LY FL20", -8))
	if a = q.OnDecodes(full, now.Add(2*time.Second)); a.Message != "" && a.Message != want {
		t.Fatalf("full pass replaced the special message: %q", a.Message)
	}
	if a.Log != nil {
		t.Fatalf("logged twice: %+v", a.Log)
	}
	// After it went out: the report alone.
	if a = q.OnTransmitted(); a.Message != "R3TS DF1QR -10" {
		t.Fatalf("repeat: %q", a.Message)
	}
}

// Answering a station while calling CQ: after that QSO, CQ goes on.
func TestKeepCQAfterAnswer(t *testing.T) {
	now := time.Date(2026, 12, 15, 13, 0, 0, 0, time.UTC)
	q := &Seq{MyCall: "DF1QR", MyGrid: "JO31", Mode: decoder.FT8, QueueMax: 3}
	if _, err := q.Answer(sdec("CQ K1ABC FN42", -9), now); err != nil {
		t.Fatal(err)
	}
	q.KeepCQ()
	q.OnTransmitted()
	a := q.OnDecodes([]decoder.Decode{sdec("DF1QR K1ABC -12", -9)}, now.Add(30*time.Second))
	if a.Message != "K1ABC DF1QR R-09" {
		t.Fatalf("R-report: %q", a.Message)
	}
	q.OnTransmitted()
	a = q.OnDecodes([]decoder.Decode{sdec("DF1QR K1ABC RR73", -9)}, now.Add(60*time.Second))
	if a.Message != "K1ABC DF1QR 73" || a.Log == nil {
		t.Fatalf("73: %q %+v", a.Message, a.Log)
	}
	if a = q.OnTransmitted(); a.Stop || a.Message != "CQ DF1QR JO31" {
		t.Fatalf("after 73: %+v", a)
	}
	// Without KeepCQ the QSO ends the sequence.
	q2 := &Seq{MyCall: "DF1QR", MyGrid: "JO31", Mode: decoder.FT8}
	q2.Answer(sdec("CQ K1ABC FN42", -9), now)
	q2.OnTransmitted()
	q2.OnDecodes([]decoder.Decode{sdec("DF1QR K1ABC RR73", -9)}, now.Add(30*time.Second))
	if a = q2.OnTransmitted(); !a.Stop {
		t.Fatalf("plain answer should stop: %+v", a)
	}
}
