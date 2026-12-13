package qso

import (
	"reflect"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func TestParseAllCompound(t *testing.T) {
	got := ParseAll("K1ABC RR73; DA2E <A33AA> -08")
	want := []Parsed{{To: "K1ABC", From: "A33AA", Extra: "RR73"}, {To: "DA2E", From: "A33AA", Extra: "-08"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%+v", got)
	}
	if p, _ := Parse("K1ABC RR73; DA2E <A33AA> -08"); p.To != "DA2E" || p.From != "A33AA" {
		t.Errorf("Parse: %+v", p)
	}
	if got := ParseAll("K1ABC RR73; DA2E <...> -08"); got[0].From != "..." {
		t.Errorf("unresolved hash: %+v", got)
	}
	if got := ParseAll("garbage; x"); got != nil {
		t.Errorf("garbage: %+v", got)
	}
}

// Fox/Hound: call the Fox; the Fox answers in a compound message; the
// R-report goes out on the Fox's frequency; the Fox's RR73 (again in a
// compound message) completes the QSO without a 73.
func TestHoundQSO(t *testing.T) {
	q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: decoder.FT8, Hound: true}
	t0 := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	a, err := q.Answer(decoder.Decode{Message: "CQ A33AA AG28", SNR: -10}, t0)
	if err != nil || a.Message != "A33AA DA2E JO31" {
		t.Fatalf("call: %+v %v", a, err)
	}
	a = q.OnDecodes([]decoder.Decode{{Message: "W9XYZ RR73; DA2E <A33AA> -08", SNR: -12, FreqHz: 420}}, t0.Add(15*time.Second))
	if a.Message != "A33AA DA2E R-12" || a.FreqHz != 420 || q.State != SentRRpt {
		t.Fatalf("after report: %+v %s", a, q.State)
	}
	a = q.OnDecodes([]decoder.Decode{{Message: "DA2E RR73; K1ABC <A33AA> -10", FreqHz: 420}}, t0.Add(45*time.Second))
	if a.Log == nil || !a.Stop || a.Message != "" || q.State != Idle {
		t.Fatalf("after RR73: %+v %s", a, q.State)
	}
	if a.Log.Call != "A33AA" || a.Log.RSTRcvd != "-08" || a.Log.RSTSent != "-12" {
		t.Errorf("log %+v", a.Log)
	}
}

// MSHV multi-stream (not Hound): the compound answer is handled like a
// normal one, on our own frequency, with a 73 at the end.
func TestCompoundNormalMode(t *testing.T) {
	q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: decoder.FT8}
	t0 := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	q.Answer(decoder.Decode{Message: "CQ 5H1RK KI94"}, t0)
	a := q.OnDecodes([]decoder.Decode{{Message: "OK1AB RR73; DA2E <5H1RK> -05", FreqHz: 1100}}, t0)
	if a.Message != "5H1RK DA2E R+00" || a.FreqHz != 0 {
		t.Fatalf("report: %+v", a)
	}
	a = q.OnDecodes([]decoder.Decode{{Message: "DA2E RR73; SP1XX <...> -11"}}, t0)
	if a.Message != "5H1RK DA2E 73" || a.Log == nil {
		t.Fatalf("RR73 with unknown hash: %+v", a)
	}
}
