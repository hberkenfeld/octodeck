package qso

import (
	"math"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func cqSeq(rule AnswerRule) *Seq {
	q := &Seq{MyCall: "DA2E", MyGrid: "JO31", Mode: decoder.FT8, Rule: rule, QueueMax: 3, QueueExpiry: 3 * time.Minute}
	q.Distance = func(call, grid string) float64 {
		lat, lon, ok := GridLatLon(grid)
		if !ok {
			return 0
		}
		mlat, mlon, _ := GridLatLon("JO31")
		return DistanceKm(mlat, mlon, lat, lon)
	}
	q.StartCQ()
	return q
}

func TestQueueFirstCaller(t *testing.T) {
	q := cqSeq(AnswerFirst)
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	// While CQ is out, nobody calls; then three call in one slot, two more later.
	a := q.OnDecodes([]decoder.Decode{
		{Message: "DA2E K1ABC FN42", SNR: -10},
		{Message: "DA2E EA8XX IL18", SNR: 5},
		{Message: "DA2E VK2AB QF56", SNR: -20},
	}, t0)
	// Same slot: tie on first-call time, strongest wins.
	if a.Message != "EA8XX DA2E +05" || len(q.Queue) != 2 {
		t.Fatalf("first answer %q, queue %+v", a.Message, q.Queue)
	}
	q.OnDecodes([]decoder.Decode{
		{Message: "DA2E JA1ZZ PM95", SNR: 0},
		{Message: "DA2E W9XYZ EN52", SNR: 1},
	}, t0.Add(15*time.Second))
	if len(q.Queue) != 3 {
		t.Fatalf("queue must hold at most 3: %+v", q.Queue)
	}
	// Finish the QSO with EA8XX: the next caller (earliest, then strongest) follows without CQ.
	a = q.OnDecodes([]decoder.Decode{{Message: "DA2E EA8XX R-08"}}, t0.Add(30*time.Second))
	if a.Message != "EA8XX DA2E RR73" || a.Log == nil {
		t.Fatalf("RR73: %+v", a)
	}
	a = q.OnTransmitted()
	if a.Message != "K1ABC DA2E -10" || q.State != SentReport || q.DXCall != "K1ABC" {
		t.Fatalf("next from queue: %+v state %s", a, q.State)
	}
}

func TestQueueDistance(t *testing.T) {
	q := cqSeq(AnswerDistance)
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	a := q.OnDecodes([]decoder.Decode{
		{Message: "DA2E DL1ABC JO62", SNR: 10},
		{Message: "DA2E K1ABC FN42", SNR: -10},
		{Message: "DA2E VK2AB QF56", SNR: -20},
	}, t0)
	if a.Message != "VK2AB DA2E -20" {
		t.Fatalf("farthest first: %q", a.Message)
	}
	if len(q.Queue) != 2 || q.Queue[0].Call != "K1ABC" || q.Queue[1].Call != "DL1ABC" {
		t.Errorf("queue order %+v", q.Queue)
	}
}

func TestQueueExpiryAndBusy(t *testing.T) {
	q := cqSeq(AnswerFirst)
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	q.OnDecodes([]decoder.Decode{
		{Message: "DA2E EA8XX IL18", SNR: 5},
		{Message: "DA2E K1ABC FN42", SNR: -10},
		{Message: "DA2E JA1ZZ PM95", SNR: -12},
	}, t0)
	// JA1ZZ goes on to work someone else: out of the queue.
	q.OnDecodes([]decoder.Decode{{Message: "OH1XX JA1ZZ -05"}}, t0.Add(15*time.Second))
	if len(q.Queue) != 1 || q.Queue[0].Call != "K1ABC" {
		t.Fatalf("after JA1ZZ left: %+v", q.Queue)
	}
	// K1ABC is not heard for more than 3 minutes: dropped, back to CQ after EA8XX.
	q.OnDecodes(nil, t0.Add(3*time.Minute+time.Second))
	if len(q.Queue) != 0 {
		t.Fatalf("not expired: %+v", q.Queue)
	}
	// Not before 3 minutes.
	q2 := cqSeq(AnswerFirst)
	q2.OnDecodes([]decoder.Decode{{Message: "DA2E EA8XX IL18"}, {Message: "DA2E K1ABC FN42"}}, t0)
	q2.OnDecodes(nil, t0.Add(2*time.Minute+59*time.Second))
	if len(q2.Queue) != 1 {
		t.Errorf("expired too early: %+v", q2.Queue)
	}
}

func TestQueuePromoteAndRepeatRR73(t *testing.T) {
	q := cqSeq(AnswerFirst)
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	q.OnDecodes([]decoder.Decode{
		{Message: "DA2E EA8XX IL18", SNR: 5},
		{Message: "DA2E K1ABC FN42", SNR: -10},
		{Message: "DA2E JA1ZZ PM95", SNR: -12},
	}, t0)
	if !q.PromoteCaller("ja1zz") {
		t.Fatal("promote failed")
	}
	q.OnDecodes([]decoder.Decode{{Message: "DA2E EA8XX R-08"}}, t0.Add(15*time.Second))
	if a := q.OnTransmitted(); a.Message != "JA1ZZ DA2E -12" {
		t.Fatalf("promoted station not next: %+v", a)
	}
	// Give up on JA1ZZ after the repeats; K1ABC is next, then CQ.
	var a Action
	for i := 0; i < MaxRepeats; i++ {
		a = q.OnTransmitted()
	}
	if a.Message != "K1ABC DA2E -10" {
		t.Fatalf("after give-up: %+v", a)
	}
	q.RemoveCaller("K1ABC")

	// Back in CQ: a station that missed our RR73 sends R-report again.
	q.State = CallingCQ
	a = q.OnDecodes([]decoder.Decode{{Message: "DA2E EA8XX R-08"}}, t0.Add(2*time.Minute))
	if a.Message != "EA8XX DA2E RR73" {
		t.Errorf("repeat RR73: %+v", a)
	}
}

func TestGridDistance(t *testing.T) {
	lat1, lon1, ok1 := GridLatLon("JO31LK")
	lat2, lon2, ok2 := GridLatLon("FN42")
	if !ok1 || !ok2 {
		t.Fatal("grid parse")
	}
	d := DistanceKm(lat1, lon1, lat2, lon2)
	if math.Abs(d-5800) > 250 {
		t.Errorf("JO31LK–FN42 = %.0f km", d)
	}
	if _, _, ok := GridLatLon("ZZ99"); ok {
		t.Error("bad grid accepted")
	}
}

func TestGridLatLonLong(t *testing.T) {
	lat6, lon6, _ := GridLatLon("JO30VF")
	for _, g := range []string{"JO30vf92", "JO30VF92AB", "in98wi31"} {
		lat, lon, ok := GridLatLon(g)
		if !ok {
			t.Fatalf("%s not accepted", g)
		}
		if g == "JO30vf92" || g == "JO30VF92AB" {
			if lat != lat6 || lon != lon6 {
				t.Errorf("%s: %.4f %.4f, want %.4f %.4f", g, lat, lon, lat6, lon6)
			}
		}
	}
	if _, _, ok := GridLatLon("JO30VF9"); ok {
		t.Error("7 characters accepted")
	}
}
