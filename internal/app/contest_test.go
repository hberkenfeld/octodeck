package app

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

func TestContestLogDupeAndADIF(t *testing.T) {
	s, _, _ := newHuntService(t)
	if _, err := s.SetContest("nope"); err == nil {
		t.Fatal("unknown contest accepted")
	}
	v, err := s.SetContest("ww-digi")
	if err != nil || !v.Active || v.Info.CQ != "WW" {
		t.Fatalf("%+v %v", v, err)
	}
	now := time.Date(2026, 8, 29, 12, 5, 0, 0, time.UTC)
	l := qso.Logged{Call: "K1ABC", Grid: "FN42", Mode: decoder.FT8, TimeOn: now, TimeOff: now, MyGrid: "JO31"}
	q := wavelog.QSO{Call: "K1ABC", FreqHz: 14074500}
	if !s.contestLogged(l, &q) {
		t.Fatal("not logged in contest")
	}
	if q.ContestID != "WW-DIGI" || q.STXString != "JO31" || q.SRXString != "FN42" {
		t.Fatalf("adif fields %+v", q)
	}
	if !strings.Contains(q.ADIF(), "<contest_id:7>WW-DIGI") {
		t.Fatal(q.ADIF())
	}
	if !s.contestIsDupe("k1abc", "20m") || s.contestIsDupe("K1ABC", "40m") {
		t.Fatal("dupe check")
	}
	st := s.ContestState()
	if st.Score.QSOs != 1 || st.Score.Mults != 1 || len(st.Recent) != 1 || !st.Recent[0].Mult {
		t.Fatalf("state %+v", st)
	}
	// Decode marks.
	res := []decoder.Decode{
		{Message: "CQ WW K1ABC FN42", Band: "20m", NotForMe: true},
		{Message: "CQ WW JA1XYZ PM95", Band: "20m"},
		{Message: "CQ WW W1AW FN31", Band: "20m"},
	}
	s.markContest(res)
	if res[0].NotForMe || !res[0].Dupe || res[1].Dupe || !res[1].Mult || res[1].Pts < 3 || res[2].Mult || res[2].Pts != 2 {
		t.Fatalf("marks %+v", res)
	}
	// The log survives a restart; a new log keeps the old one.
	s.loadContest()
	if s.ContestState().Score.QSOs != 1 {
		t.Fatal("not reloaded")
	}
	if v, err := s.ContestNewLog(); err != nil || v.Score.QSOs != 0 {
		t.Fatalf("new log %+v %v", v, err)
	}
	files, _ := os.ReadDir(s.settingsFile("."))
	n := 0
	for _, f := range files {
		if strings.HasPrefix(f.Name(), "contest-ww-digi-") {
			n++
		}
	}
	if n != 1 {
		t.Fatalf("archived logs: %d", n)
	}
	if _, err := s.SetContest(""); err != nil || s.contestActive() {
		t.Fatal("contest not ended")
	}
}

func TestContestSequence(t *testing.T) {
	s, _, _ := newHuntService(t)
	if _, err := s.SetContest("arrl-digi"); err != nil {
		t.Fatal(err)
	}
	q, err := s.newSeq(decoder.FT8)
	if err != nil {
		t.Fatal(err)
	}
	if m := q.StartCQ(); m != "CQ TEST DA2E JO31" || !q.GridExchange {
		t.Fatalf("cq %q", m)
	}
	s.SetContest("rsgb-ft4")
	q, _ = s.newSeq(decoder.FT4)
	if m := q.StartCQ(); m != "CQ DA2E JO31" || q.GridExchange {
		t.Fatalf("rsgb cq %q", m)
	}
}

func TestContestHuntPrefersMults(t *testing.T) {
	s, called, mu := newHuntService(t)
	s.SetContest("ww-digi")
	slot := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC)
	s.SetAutoHunt(true, nil)
	s.huntOnDecodes([]decoder.Decode{
		{Slice: "A", Slot: slot, SNR: 10, Message: "CQ WW K1ABC FN42", Band: "20m", Pts: 2, Mult: false},
		{Slice: "A", Slot: slot, SNR: -5, Message: "CQ WW DL1XX JO40", Band: "20m", Pts: 1, Mult: true},
		{Slice: "A", Slot: slot, SNR: 20, Message: "CQ WW W1AW FN31", Band: "20m", Dupe: true},
	}, slot)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(*called) != 1 || (*called)[0] != "A:CQ WW DL1XX JO40" {
		t.Fatalf("called %v", *called)
	}
}
