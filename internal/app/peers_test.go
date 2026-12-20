package app

import (
	"fmt"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

func newPeerService(t *testing.T, name string, port, partner int) *Service {
	t.Helper()
	dir := t.TempDir()
	cfg := config.Default()
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	cfg.ProfileName = name
	cfg.Peers = config.Peers{Enabled: true, Group: "DA2E-Test", Key: "k", Port: port, NoMcast: true,
		Partners: fmt.Sprintf("127.0.0.1:%d", partner)}
	if err := config.Save(filepath.Join(dir, "config.json"), cfg); err != nil {
		t.Fatal(err)
	}
	s, err := New(filepath.Join(dir, "config.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Close(s) })
	return s
}

func waitUntil(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 250; i++ {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func TestPeersShareWorkedContestAndBand(t *testing.T) {
	a := newPeerService(t, "Radio A", 52301, 52302)
	b := newPeerService(t, "Radio B", 52302, 52301)
	var bandA, bandB atomic.Value
	bandA.Store("20m")
	bandB.Store("")
	a.txBandFn = func() string { return bandA.Load().(string) }
	b.txBandFn = func() string { return bandB.Load().(string) }
	a.SetContest("ww-digi")
	b.SetContest("ww-digi")
	StartPeers(a)
	StartPeers(b)
	if st := a.PeerState(); !st.Running {
		t.Skipf("peers not running: %+v", st)
	}
	waitUntil(t, "peers see each other", func() bool { return len(a.PeerState().Peers) == 1 && len(b.PeerState().Peers) == 1 })

	// A logs a contest QSO on 20 m: B counts it as worked and as a dupe.
	now := time.Now().UTC()
	l := qso.Logged{Call: "K1ABC", Grid: "FN42", Mode: decoder.FT8, TimeOn: now, TimeOff: now, MyGrid: "JO31"}
	q := wavelog.QSO{Call: "K1ABC", FreqHz: 14074500}
	a.contestLogged(l, &q)
	a.publishPeerQSO(l, q, "20m")
	waitUntil(t, "worked at B", func() bool {
		w := b.wlog.Load()
		return w != nil && w.Check(worked.Query{Call: "K1ABC", Band: "20m", Mode: "FT8", Year: now.Year()}).Worked
	})
	waitUntil(t, "dupe at B", func() bool { return b.contestIsDupe("K1ABC", "20m") })
	if b.ContestState().Score.QSOs != 1 {
		t.Fatal("contest log of B")
	}

	// B moves to 20 m, which A holds: B is blocked, A is not.
	time.Sleep(10 * time.Millisecond)
	bandB.Store("20m")
	waitUntil(t, "B blocked", func() bool {
		_, _, blocked := b.peerBandBlock()
		return blocked
	})
	if _, _, blocked := a.peerBandBlock(); blocked {
		t.Fatal("A holds the band first and must not be blocked")
	}
	if st := b.PeerState(); st.BlockedBand != "20m" || st.BlockedBy != a.peerLabel() {
		t.Fatalf("state %+v", st)
	}
	if !b.peerBandHeld("20m") || b.peerBandHeld("40m") {
		t.Fatal("band held")
	}
	// A leaves 20 m: B is free.
	bandA.Store("40m")
	waitUntil(t, "B free", func() bool {
		_, _, blocked := b.peerBandBlock()
		return !blocked
	})

	// After a restart B still knows A's QSO from its store.
	b.loadPeers()
	if len(b.peerQSOsForWorked()) != 1 {
		t.Fatal("store not kept")
	}
}
