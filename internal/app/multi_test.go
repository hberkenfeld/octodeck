package app

import (
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

func newMultiService(t *testing.T, dialMHz float64) *Service {
	t.Helper()
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31LK"}
	cfg.Display.LogDecodes = false
	cfg.TX.MultiAnswer = true
	cfg.TX.QueueMax = 3
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { Close(s) })
	deadline := time.Now().Add(2 * time.Second)
	for len(s.Slices()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT8"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	// Keep the receive audio "alive", so a transmission started by the CQ
	// does not stop the sequence (no keying without RX audio).
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	go feedRX(ctx, s)
	s.mu.Lock()
	sl := s.slices[0]
	sl.FreqMHz = dialMHz
	s.slices[0] = sl
	s.mu.Unlock()
	if err := s.CallCQ(1500, ""); err != nil {
		t.Fatal(err)
	}
	s.seqOnDecodes("A", []decoder.Decode{
		{Slice: "A", Mode: decoder.FT8, SNR: -10, FreqHz: 800, Message: "DA2E K1ABC FN42"},
		{Slice: "A", Mode: decoder.FT8, SNR: -4, FreqHz: 900, Message: "DA2E W9XYZ EN52"},
	})
	return s
}

func TestMultiAnswerTwoStreams(t *testing.T) {
	s := newMultiService(t, 14.090)
	st := s.TXState()
	if !st.Multi || st.DXCall == "" || st.DXCall2 == "" || st.DXCall == st.DXCall2 {
		t.Fatalf("state: %+v", st)
	}
	if !strings.HasPrefix(st.Message2, st.DXCall2+" DA2E ") {
		t.Fatalf("second message %q for %s", st.Message2, st.DXCall2)
	}
	s.mu.Lock()
	a1, a2, n2 := s.tx.audioHz, s.tx.audio2, len(s.tx.signal2)
	s.mu.Unlock()
	if a2-a1 != 60 || n2 == 0 {
		t.Fatalf("streams at %v/%v Hz, signal2 %d samples", a1, a2, n2)
	}

	// Second QSO completes: RR73 on stream 2, then stream 2 ends.
	s.seqOnDecodes("A", []decoder.Decode{{Slice: "A", Mode: decoder.FT8, SNR: -5, Message: "DA2E " + st.DXCall2 + " R-08"}})
	if m := s.TXState().Message2; m != st.DXCall2+" DA2E RR73" {
		t.Fatalf("second RR73: %q", m)
	}
	s.mu.Lock()
	t0 := s.tx
	s.mu.Unlock()
	s.afterTransmit(t0, 0, false, false)
	if st := s.TXState(); st.Message2 != "" || st.DXCall2 != "" {
		t.Fatalf("second stream not removed: %+v", st)
	}
}

func TestMultiAnswerEndsWithSequence(t *testing.T) {
	s := newMultiService(t, 14.090)
	if s.TXState().Message2 == "" {
		t.Fatal("no second stream")
	}
	s.stopSeq()
	if st := s.TXState(); st.Message2 != "" || st.DXCall2 != "" {
		t.Fatalf("second stream after stop: %+v", st)
	}
}

func TestMultiAnswerNotOnStandardFrequency(t *testing.T) {
	s := newMultiService(t, 14.074)
	if st := s.TXState(); st.Multi || st.Message2 != "" || st.DXCall2 != "" {
		t.Fatalf("multi on 14.074: %+v", st)
	}
	if hint, _ := s.SetMultiAnswer(true); hint == "" {
		t.Fatal("no hint on the standard frequency")
	}
}
