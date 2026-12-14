package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/lotw"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

func TestBlockMatch(t *testing.T) {
	for _, c := range []struct {
		e, call string
		want    bool
	}{
		{"k1abc", "K1ABC", true}, {"K1ABC", "K1ABD", false}, {"K1*", "K1XYZ", true},
		{"*/QRP", "DL1AB/QRP", true}, {"*/QRP", "DL1AB", false}, {"", "K1ABC", false},
	} {
		if got := blockMatch(c.e, c.call); got != c.want {
			t.Errorf("blockMatch(%q,%q) = %v", c.e, c.call, got)
		}
	}
}

func TestBlockList(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Station.Callsign = "DA2E"
	_ = s.SaveConfig(cfg)
	if err := s.BlockCall(" k1abc "); err != nil {
		t.Fatal(err)
	}
	_ = s.BlockCall("JA*")
	_ = s.BlockCall("K1ABC")
	if got := s.GetConfig().BlockList; len(got) != 2 || got[0] != "JA*" || got[1] != "K1ABC" {
		t.Fatalf("list %v", got)
	}
	res := []decoder.Decode{{Message: "CQ K1ABC FN42"}, {Message: "CQ JA1XY PM95"}, {Message: "CQ W9XYZ EN52"}}
	s.markBlocked(res)
	if !res[0].Blocked || !res[1].Blocked || res[2].Blocked {
		t.Fatalf("flags %+v", res)
	}
	// The CQ sequence does not queue a blocked caller.
	q, err := s.newSeq(decoder.FT8)
	if err != nil {
		t.Fatal(err)
	}
	q.StartCQ()
	now := time.Now()
	q.OnDecodes([]decoder.Decode{{Message: "DA2E K1ABC FN42", SNR: -3}}, now)
	if q.State != qso.CallingCQ || len(q.Queue) != 0 {
		t.Fatalf("blocked caller worked: state %s queue %v", q.State, q.Queue)
	}
	if err := s.UnblockCall("k1abc"); err != nil || s.isBlocked("K1ABC") {
		t.Fatalf("unblock: %v", err)
	}
}

func TestMarkLoTW(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	u := lotw.Users{"K1ABC": time.Now().AddDate(0, -1, 0), "W9XYZ": time.Now().AddDate(-3, 0, 0)}
	s.lotwUsers.Store(&u)
	res := []decoder.Decode{{Message: "CQ K1ABC FN42"}, {Message: "CQ W9XYZ EN52"}, {Message: "DA2E K1ABC -05"}}
	s.markLoTW(res)
	if !res[0].LoTW || res[1].LoTW || !res[2].LoTW {
		t.Fatalf("%+v", res)
	}
}
