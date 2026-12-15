package app

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/pskreporter"
)

func TestDXpedSpots(t *testing.T) {
	var mu sync.Mutex
	var got []decoder.Decode
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(name string, v any) {
		if name == EventNeededSpot {
			mu.Lock()
			got = append(got, v.(decoder.Decode))
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return now }
	cfg := s.GetConfig()
	cfg.Station.Callsign = "DA2E"
	s.mu.Lock()
	s.cfg = cfg
	s.mu.Unlock()

	d := &dxSpots{agg: map[string]*spotAgg{}, learned: make(chan struct{}, 1)}
	topics, ok := d.wanted(s)
	if !ok || d.myPrefix != "DL" || d.myADIF != 0 {
		t.Fatalf("wanted: %v %v prefix %q adif %d", topics, ok, d.myPrefix, d.myADIF)
	}
	if !strings.Contains(strings.Join(topics, " "), "pskr/filter/v2/+/+/A33AA/#") {
		t.Fatalf("topics: %v", topics)
	}

	spot := func(rx string, ra, snr int) []byte {
		return []byte(fmt.Sprintf(`{"sq":1,"f":21075200,"md":"FT8","rp":%d,"t":%d,"sc":"A33AA","rc":%q,"ra":%d,"b":"15m"}`, snr, now.Unix()-30, rx, ra))
	}
	d.onSpot(s, spot("W1AW", 291, -3)) // not our entity: ignored
	if len(got) != 0 || d.myADIF != 0 {
		t.Fatalf("foreign receiver counted: %v adif %d", got, d.myADIF)
	}
	d.onSpot(s, spot("DL1ABC", 230, -15))
	if d.myADIF != 230 {
		t.Fatalf("ADIF not learned: %d", d.myADIF)
	}
	if b, _ := os.ReadFile(d.adifPath(s)); strings.TrimSpace(string(b)) != "DL 230" {
		t.Fatalf("adif file %q", b)
	}
	topics, _ = d.wanted(s)
	if !strings.Contains(strings.Join(topics, " "), "pskr/filter/v2/+/+/A33AA/+/+/+/+/230") {
		t.Fatalf("narrow topics: %v", topics)
	}
	d.onSpot(s, spot("DK2XY", 230, -8)) // second receiver: shown again
	d.onSpot(s, spot("DK2XY", 230, -7)) // same receiver within a minute: not
	mu.Lock()
	defer mu.Unlock()
	if len(got) != 2 {
		t.Fatalf("emits: %d %+v", len(got), got)
	}
	g := got[1]
	if !g.DXped || g.Band != "15m" || g.SNR != -8 || len(g.Spotters) != 2 || g.RFHz != 21075200 || g.FreqHz != 1200 || g.Message != "CQ A33AA" {
		t.Fatalf("%+v", g)
	}
	_ = pskreporter.SpotTopic
}

func TestPSKLive(t *testing.T) {
	var mu sync.Mutex
	events := 0
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(name string, v any) {
		if name == EventPSKLive {
			mu.Lock()
			events++
			mu.Unlock()
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Station.Callsign, cfg.Station.Grid = "DA2E", "JO31LK"
	cfg.PSK.DXpedSpots = false
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	d := &dxSpots{agg: map[string]*spotAgg{}, live: map[string]pskreporter.Report{}, learned: make(chan struct{}, 1)}
	s.dxs = d
	topics, ok := d.wanted(s)
	if !ok || len(topics) != 1 || topics[0] != "pskr/filter/v2/+/+/DA2E/#" {
		t.Fatalf("topics %v %v", topics, ok)
	}
	now := time.Now().Unix()
	d.onSpot(s, []byte(fmt.Sprintf(`{"sq":1,"f":14075500,"md":"FT8","rp":-11,"t":%d,"sc":"DA2E","rc":"K1ABC","rl":"FN42","ra":291,"b":"20m"}`, now-20)))
	d.onSpot(s, []byte(fmt.Sprintf(`{"sq":2,"f":14075500,"md":"FT8","rp":-3,"t":%d,"sc":"DA2E","rc":"G4XYZ","rl":"IO91","ra":223,"b":"20m"}`, now-600)))
	st, err := s.PSKHeard(5)
	if err != nil {
		t.Fatal(err)
	}
	if !st.LiveOnly || len(st.Reports) != 1 || st.Reports[0].Receiver != "K1ABC" || st.Reports[0].Band != "20m" || !st.Reports[0].HasPos {
		t.Fatalf("%+v", st)
	}
	mu.Lock()
	defer mu.Unlock()
	if events != 1 {
		t.Fatalf("live events %d", events)
	}
}
