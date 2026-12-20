package app

import (
	"slices"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/wwa"
)

func TestWWANeededPerDayAndWindow(t *testing.T) {
	s, called, mu := newHuntService(t)
	jan := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	now := jan
	s.now = func() time.Time { return now }
	s.wwaMu.Lock()
	s.wwa.teams = wwa.NewSet([]string{"DA0WWA", "II1WWA"})
	s.wwaMu.Unlock()

	decodes := func() []decoder.Decode {
		return []decoder.Decode{
			{Slice: "A", Slot: now, Band: "20m", Message: "CQ DA0WWA JO31", Worked: true}, // worked before, not today
			{Slice: "A", Slot: now, Band: "20m", Message: "CQ II1WWA JN45"},
			{Slice: "A", Slot: now, Band: "20m", Message: "CQ DL1ABC JO40"},
		}
	}
	res := decodes()
	s.markWWA(res)
	if !slices.Contains(res[0].New, "wwa") || !slices.Contains(res[1].New, "wwa") || slices.Contains(res[2].New, "wwa") {
		t.Fatalf("marks %+v", res)
	}
	// Worked today on 20 m: not needed until the next UTC day.
	s.addWorked("DA0WWA", "20m", "FT8")
	res = decodes()
	s.markWWA(res)
	if slices.Contains(res[0].New, "wwa") {
		t.Fatal("DA0WWA worked today")
	}
	now = jan.Add(13 * time.Hour) // next day 01:00 UTC
	res = decodes()
	s.markWWA(res)
	if !slices.Contains(res[0].New, "wwa") {
		t.Fatal("DA0WWA needed again the next day")
	}
	// Hunting calls it though it is "worked" on this band.
	s.SetAutoHunt(true, []string{"wwa"})
	res[1].New = nil
	s.huntOnDecodes(res, now)
	time.Sleep(huntDecideDelay + 200*time.Millisecond)
	mu.Lock()
	got := append([]string(nil), *called...)
	mu.Unlock()
	if len(got) != 1 || got[0] != "A:CQ DA0WWA JO31" {
		t.Fatalf("hunt called %v", got)
	}
	// Outside January (and not a test build): no marks.
	if s.wwaTestBuild() {
		return
	}
	now = time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC)
	res = decodes()
	s.markWWA(res)
	if slices.Contains(res[1].New, "wwa") {
		t.Fatal("marked outside January")
	}
}

func TestWWAContestHunterAndActivator(t *testing.T) {
	s, _, _ := newHuntService(t)
	now := time.Date(2027, 1, 10, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	s.wwaMu.Lock()
	s.wwa.teams = wwa.NewSet([]string{"DA0WWA"})
	s.wwaMu.Unlock()
	v, err := s.SetContest("wwa")
	if err != nil || !v.Info.NoLog || v.WWA == nil || v.WWA.Role != "hunter" {
		t.Fatalf("%+v %v", v, err)
	}
	log := func(call string) wavelog.QSO {
		l := qso.Logged{Call: call, Mode: decoder.FT8, TimeOn: now, TimeOff: now, RSTSent: "-05", RSTRcvd: "-10"}
		q := wavelog.QSO{Call: call, FreqHz: 14074500}
		s.contestLogged(l, &q)
		return q
	}
	if q := log("DA0WWA"); q.ContestID != "" {
		t.Fatal("WWA sets no CONTEST_ID")
	}
	log("DL1ABC")
	if st := s.ContestState(); st.Score.QSOs != 1 || st.Score.Total != 2 {
		t.Fatalf("hunter %+v", st.Score)
	}
	res := []decoder.Decode{{Message: "CQ DA0WWA JO31", Band: "20m"}, {Message: "CQ DA0WWA JO31", Band: "40m"}}
	s.markContest(res)
	if !res[0].Dupe || res[1].Dupe || res[1].Pts != 2 {
		t.Fatalf("marks %+v", res)
	}
	if _, err := s.ExportCabrillo(); err == nil {
		t.Fatal("cabrillo for WWA")
	}
	// Our call is a team station: activator, every QSO 1 point.
	cfg := s.GetConfig()
	cfg.Station.Callsign = "DA0WWA"
	s.SaveConfig(cfg)
	if st := s.ContestState(); st.WWA.Role != "activator" || st.Score.QSOs != 2 || st.Score.Total != 2 {
		t.Fatalf("activator %+v %+v", st.WWA, st.Score)
	}
}
