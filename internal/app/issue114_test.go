package app

import (
	"path/filepath"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Issue #114: VP2MAA (DXpedition, called as Hound from the Needed table)
// answers "DF1QR VP2MAA +03" at 816 Hz in a busy slot (recording
// A-30m-FT8-073215). OctoDeck must send the R-report next, also when the
// slot is processed twice (quick and full decode pass).
func TestIssue114HoundReplyInBusySlot(t *testing.T) {
	for _, fox := range []bool{true, false} {
		name := map[bool]string{true: "hound", false: "normal"}[fox]
		t.Run(name, func(t *testing.T) { issue114(t, fox) })
	}
}

func issue114(t *testing.T, fox bool) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Station = config.Station{Callsign: "DF1QR", Grid: "JO31"}
	cfg.Display.LogDecodes = false
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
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
	slot := decoder.FT8.SlotStart(time.Now())
	// From the Needed table: the DXpedition's CQ, flagged as Fox.
	if err := s.Answer(decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot.Add(-15 * time.Second),
		Message: "CQ VP2MAA FK88", SNR: -18, FreqHz: 816, Fox: fox}, 1664); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); st.Message != "VP2MAA DF1QR JO31" {
		t.Fatalf("call: %+v", st)
	}
	msgs := []string{"CQ YO4GIY KN43", "ON4DS SV1PLR KM17", "CQ SV2GJV KN10", "CQ S55X JN76", "IW1FZR EB5R 73",
		"DS2MGT JE7ETY 73", "A33AA SP9AWP JO90", "HI3QMT 9A3J R-15", "CQ EC3A JN00", "CQ R7YZ LN04",
		"PA3P SP9TBT -13", "A33AA IU5RBX R-26", "A33AA CT1FIU IN50", "FK8HC IK4LZH JN54", "CU8MD SP4MPH RR73",
		"4O7CC IW0BMC JN61", "JH4AWD IV3VBM -14", "<FK8HC> II2XMAS", "IW1FZR EA5IXH IM98", "CU8MD 5B4ASY -21",
		"YO3KWJ HA7LJ 73", "CQ OM7SX JN98", "CQ SV9MBH KM25", "CQ 9A5ZD JN75", "IW1FZR EA5JFO R-03"}
	var res []decoder.Decode
	for i, m := range msgs {
		res = append(res, decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: m, SNR: -10, FreqHz: float64(400 + 90*i)})
	}
	reply := decoder.Decode{Slice: "A", Mode: decoder.FT8, Slot: slot, Message: "DF1QR VP2MAA +03", SNR: -20, FreqHz: 816}
	quick := append([]decoder.Decode(nil), res[:10]...)
	full := append(res, reply)
	s.seqOnDecodes("A", quick) // quick pass: reply not yet decoded
	s.seqOnDecodes("A", full)  // full pass
	if st := s.TXState(); st.Message != "VP2MAA DF1QR R-20" {
		t.Fatalf("after the reply: %+v", st)
	}
	s.seqOnDecodes("A", full) // the same slot again must not undo it
	if st := s.TXState(); st.Message != "VP2MAA DF1QR R-20" {
		t.Fatalf("after the slot again: %+v", st)
	}
}
