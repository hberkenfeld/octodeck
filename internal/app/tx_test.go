package app

import (
	"context"
	"encoding/binary"
	"net"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/decoder/ftx"
	"github.com/hberkenfeld/octodeck/internal/flex"
	"github.com/hberkenfeld/octodeck/internal/rx"
)

func TestNextSlot(t *testing.T) {
	at := time.Date(2026, 12, 13, 12, 0, 7, 0, time.UTC)
	if got := nextSlot(decoder.FT8, "odd", at); !got.Equal(time.Date(2026, 12, 13, 12, 0, 15, 0, time.UTC)) {
		t.Errorf("FT8 odd = %v", got)
	}
	if got := nextSlot(decoder.FT8, "even", at); !got.Equal(time.Date(2026, 12, 13, 12, 0, 30, 0, time.UTC)) {
		t.Errorf("FT8 even = %v", got)
	}
	if got := nextSlot(decoder.FT4, "even", at); !got.Equal(time.Date(2026, 12, 13, 12, 0, 15, 0, time.UTC)) {
		t.Errorf("FT4 even = %v", got)
	}
	exact := time.Date(2026, 12, 13, 12, 0, 30, 0, time.UTC)
	if got := nextSlot(decoder.FT8, "even", exact); !got.Equal(exact) {
		t.Errorf("FT8 even at boundary = %v", got)
	}
}

func TestTxStartSlotLate(t *testing.T) {
	odd := time.Date(2026, 12, 13, 12, 0, 15, 0, time.UTC)
	// 1.5 s into an odd slot: start now (late) in the same slot.
	if got := txStartSlot(decoder.FT8, "odd", odd.Add(1500*time.Millisecond)); !got.Equal(odd) {
		t.Errorf("late start: %v", got)
	}
	// 3 s into the slot: still this slot, sent time-aligned and cut.
	if got := txStartSlot(decoder.FT8, "odd", odd.Add(3*time.Second)); !got.Equal(odd) {
		t.Errorf("cut start: %v", got)
	}
	// 4 s into the slot: too late, wait for the next odd slot.
	if got := txStartSlot(decoder.FT8, "odd", odd.Add(4*time.Second)); !got.Equal(odd.Add(30 * time.Second)) {
		t.Errorf("too late: %v", got)
	}
	// FT4 cannot be cut: 1.5 s into the slot waits.
	if got := txStartSlot(decoder.FT4, "odd", odd.Add(1500*time.Millisecond)); got.Equal(odd) {
		t.Errorf("FT4 late: %v", got)
	}
	// Wrong parity: next odd slot.
	if got := txStartSlot(decoder.FT8, "even", odd.Add(time.Second)); !got.Equal(odd.Add(15 * time.Second)) {
		t.Errorf("even: %v", got)
	}
}

// TestTransmitFT4 keys a fake radio, captures the DAX TX packets on UDP
// port 4991 and decodes the received audio.
func TestTransmitFT4(t *testing.T) { testTransmitFT4(t, 0, false) }

// feedRX simulates the TX slice's DAX RX stream (silence) until ctx ends,
// so the "receive audio alive" check passes.
func feedRX(ctx context.Context, s *Service) {
	silence := make([]int16, 128)
	for k := 0; ; k++ {
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Millisecond):
		}
		if p, err := flex.ParseVita(daxPacket(0x04000008, k, silence)); err == nil {
			s.handleVita(p)
		}
	}
}

// TestNoKeyWithoutRX: without receive audio OctoDeck must not key.
func TestNoKeyWithoutRX(t *testing.T) {
	radio := &fakeRadio{}
	s, err := New(filepath.Join(t.TempDir(), "c.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Display.LogDecodes = false
	s.SaveConfig(cfg)
	var clockOffset atomic.Int64
	s.now = func() time.Time { return time.Now().Add(time.Duration(clockOffset.Load())) }
	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	deadline := time.Now().Add(2 * time.Second)
	for len(s.Slices()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT4"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	// Put the clock 0.3 s into a slot so the transmission starts at once.
	real := time.Now()
	clockOffset.Store(int64(decoder.FT4.SlotStart(real).Add(decoder.FT4.Period()).Sub(real) + 300*time.Millisecond))
	slot := decoder.FT4.SlotStart(s.clock())
	if err := s.Transmit("CQ DA2E JO31", 1200, oppositeParity(decoder.FT4, slot.Add(-decoder.FT4.Period()))); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && s.TXState().Error == "" {
		time.Sleep(20 * time.Millisecond)
	}
	if st := s.TXState(); st.Error != errRXLost.Error() || st.Transmitting {
		t.Errorf("state = %+v, want error %q", st, errRXLost)
	}
	if strings.Contains(strings.Join(radio.commands(), "\n"), "xmit 1") {
		t.Error("keyed without receive audio")
	}
}

// TestTransmitFT4Late starts 0.6 s into the own slot: transmission begins
// immediately instead of waiting for the next slot.
func TestTransmitFT4Late(t *testing.T) { testTransmitFT4(t, 600*time.Millisecond, false) }

// The message changes 0.3 s after keying (decodes of the other slot came
// late): the new message goes out in the same slot.
func TestTransmitFT4SwitchAfterKeying(t *testing.T) { testTransmitFT4(t, 0, true) }

func testTransmitFT4(t *testing.T, late time.Duration, switchLate bool) {
	udp, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: flex.VitaPort})
	if err != nil {
		t.Skipf("UDP port %d not available: %v", flex.VitaPort, err)
	}
	// macOS has a small default UDP receive buffer; a slow test goroutine
	// (race detector, busy CI runner) would otherwise lose packets.
	_ = udp.SetReadBuffer(8 << 20)
	defer udp.Close()

	var pmu sync.Mutex
	var packets [][]byte
	var arrivals []time.Time
	go func() {
		buf := make([]byte, 2048)
		for {
			n, _, err := udp.ReadFromUDP(buf)
			if err != nil {
				return
			}
			pmu.Lock()
			packets = append(packets, append([]byte(nil), buf[:n]...))
			arrivals = append(arrivals, time.Now())
			pmu.Unlock()
		}
	}()

	radio := &fakeRadio{}
	var emu sync.Mutex
	var states []TXState
	var sent []TXSent
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(name string, data any) {
		emu.Lock()
		defer emu.Unlock()
		switch name {
		case EventTXState:
			states = append(states, data.(TXState))
		case EventTXSent:
			sent = append(sent, data.(TXSent))
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	cfg.Display.LogDecodes = false
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	var clockOffset atomic.Int64
	s.now = func() time.Time { return time.Now().Add(time.Duration(clockOffset.Load())) }

	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	defer Close(s)
	deadline := time.Now().Add(2 * time.Second)
	for len(s.Slices()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT4"); err != nil {
		t.Fatal(err)
	}
	if err := s.EnableTX("A"); err != nil {
		t.Fatal(err)
	}
	// Shift the clock so that the next FT4 slot starts in 0.4 s, or (late)
	// so that the current slot started `late` ago.
	real := time.Now()
	slotLen := decoder.FT4.Period()
	next := decoder.FT4.SlotStart(real).Add(slotLen)
	offset := next.Sub(real) - 400*time.Millisecond
	if late > 0 {
		offset = next.Sub(real) + late
	}
	clockOffset.Store(int64(offset))
	slotStart := decoder.FT4.SlotStart(s.clock().Add(time.Second))
	if late > 0 {
		slotStart = decoder.FT4.SlotStart(s.clock())
	}
	// Simulated receive audio, started after the clock shift so that its
	// timestamps fit; wait until some has arrived.
	rxCtx, rxStop := context.WithCancel(context.Background())
	defer rxStop()
	go feedRX(rxCtx, s)
	time.Sleep(120 * time.Millisecond)
	sendStart := s.clock()
	day := time.Date(slotStart.Year(), slotStart.Month(), slotStart.Day(), 0, 0, 0, 0, time.UTC)
	parity := "even"
	if int64(slotStart.Sub(day)/slotLen)%2 == 1 {
		parity = "odd"
	}
	if err := s.Transmit("CQ DA2E JO31", 1200, parity); err != nil {
		t.Fatal(err)
	}
	want := "CQ DA2E JO31"
	if switchLate {
		want = "CQ DA2E JO32"
		deadline := time.Now().Add(3 * time.Second)
		for time.Now().Before(deadline) && !s.TXState().Transmitting {
			time.Sleep(10 * time.Millisecond)
		}
		time.Sleep(300 * time.Millisecond)
		if err := s.setTXMessage(want); err != nil {
			t.Fatal(err)
		}
	}

	// Wait for the first transmission, then stop the repetition.
	deadline = time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) && s.TXState().Count < 1 {
		time.Sleep(50 * time.Millisecond)
	}
	if st := s.TXState(); st.Count != 1 || !st.Pending {
		t.Errorf("after first transmission: %+v (want count 1, pending next)", st)
	}
	if late == 0 && !switchLate {
		// A message changed while waiting for the next own slot (as the
		// auto-sequence does) must go out in that slot.
		if err := s.setTXMessage("CQ DA2E JO32"); err != nil {
			t.Fatal(err)
		}
		deadline = time.Now().Add(20 * time.Second)
		for time.Now().Before(deadline) {
			emu.Lock()
			n := len(sent)
			emu.Unlock()
			if n >= 2 {
				break
			}
			time.Sleep(50 * time.Millisecond)
		}
		emu.Lock()
		if len(sent) < 2 || sent[1].Message != "CQ DA2E JO32" {
			t.Errorf("second transmission: %+v", sent)
		}
		sent = sent[:1]
		emu.Unlock()
	}
	s.HaltTX()
	time.Sleep(200 * time.Millisecond)
	if st := s.TXState(); st.Pending || st.Transmitting {
		t.Errorf("after HALT: %+v", st)
	}

	cmds := strings.Join(radio.commands(), "\n")
	for _, want := range []string{"slice set 0 tx=1", "transmit set dax=1", "stream create type=dax_tx", "xmit 1", "xmit 0",
		"transmit set filter_low=1100 filter_high=1350"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("command %q not sent", want)
		}
	}
	if i1, i0 := strings.Index(cmds, "xmit 1"), strings.LastIndex(cmds, "xmit 0"); i1 < 0 || i0 < i1 {
		t.Errorf("xmit order wrong:\n%s", cmds)
	}
	if strings.Index(cmds, "filter_low=1100") > strings.Index(cmds, "xmit 1") {
		t.Errorf("TX filter must be set before keying:\n%s", cmds)
	}
	s.DisableTX()
	cmds = strings.Join(radio.commands(), "\n")
	if !strings.Contains(cmds, "transmit set filter_low=100 filter_high=2900") {
		t.Errorf("TX filter not restored:\n%s", cmds)
	}

	pmu.Lock()
	defer pmu.Unlock()
	// Check only the first transmission: packets up to the first pause
	// (FT4 sends ~5 s and pauses ~2.5 s).
	for i := 1; i < len(arrivals); i++ {
		if arrivals[i].Sub(arrivals[i-1]) > time.Second {
			packets = packets[:i]
			break
		}
	}
	if late == 0 && len(packets) < 900 || len(packets) < 700 { // ~5.3 s at 187.5 packets/s
		t.Fatalf("only %d TX packets", len(packets))
	}
	var pcm24 []float32
	for i, raw := range packets {
		p, err := flex.ParseVita(raw)
		if err != nil || p.StreamID != 0x84000001 || p.PacketClass != flex.ClassDAXReduced {
			t.Fatalf("packet %d: %+v %v", i, p, err)
		}
		if int(p.Count) != i%16 {
			t.Fatalf("packet %d has count %d", i, p.Count)
		}
		for j := 0; j+2 <= len(p.Payload); j += 2 {
			pcm24 = append(pcm24, float32(int16(binary.BigEndian.Uint16(p.Payload[j:])))/32768)
		}
	}
	var peak float32
	for _, v := range pcm24 {
		if v > peak {
			peak = v
		}
	}
	if peak < 0.85 || peak > 0.95 { // default TX level 90 %
		t.Errorf("TX audio peak %.2f, want about 0.90", peak)
	}

	// Audio starts at slot+0.2 s (late: right after Transmit); rebuild the
	// slot for the decoder.
	pcm12 := rx.NewDecimator(24000).Process(nil, pcm24)
	slot := make([]float32, int(rx.Window(decoder.FT4).Seconds()*rx.OutRate))
	audioAt := 0.2
	if late > 0 {
		audioAt = sendStart.Sub(slotStart).Seconds()
	}
	copy(slot[int(audioAt*rx.OutRate):], pcm12)
	d, _ := ftx.New(decoder.FT4)
	res, _ := d.Decode(slot, rx.OutRate, slotStart)
	found := false
	for _, r := range res {
		if switchLate && r.Message == "CQ DA2E JO31" {
			t.Errorf("old message still decodable after the switch")
		}
		if r.Message == want {
			found = true
			if r.FreqHz < 1195 || r.FreqHz > 1205 {
				t.Errorf("freq %.1f", r.FreqHz)
			}
			t.Logf("decoded with DT %.2f", r.DT)
			if switchLate {
				// Switched at slot+0.5 s, i.e. at the nominal start: DT ≈ 0.
				if r.DT < -0.15 || r.DT > 0.6 {
					t.Errorf("switched message DT %.2f, want 0…+0.6", r.DT)
				}
			} else if late > 0 && r.DT < 0.05 || late == 0 && (r.DT < -0.15 || r.DT > 0.15) {
				t.Errorf("unexpected DT %.2f (late=%v)", r.DT, late)
			}
		}
	}
	if !found {
		t.Errorf("transmitted audio did not decode: %+v", res)
	}

	emu.Lock()
	sawTX := false
	for _, st := range states {
		if st.Transmitting {
			sawTX = true
		}
	}
	emu.Unlock()
	if !sawTX {
		t.Error("no transmitting state emitted")
	}
	// A switch reports the slot again with the new message (the UI replaces
	// the line).
	if len(sent) == 0 || sent[len(sent)-1].Message != want || sent[0].Slice != "A" || !sent[0].Slot.Equal(slotStart) ||
		!switchLate && len(sent) != 1 {
		t.Errorf("tx:sent events = %+v (slot %v)", sent, slotStart)
	}
}

func TestTxTimeline(t *testing.T) {
	slot := time.Date(2026, 12, 13, 12, 0, 15, 0, time.UTC)
	sig := make([]float32, 12*txRate)
	for i := range sig {
		sig[i] = float32(i + 1)
	}
	in := [2][]float32{sig, nil}
	// On time: silence until the nominal start.
	tl, lead := txTimeline(in, slot, slot.Add(txKeyAt), decoder.FT8, 1)
	if want := int((txSignalAt - txKeyAt).Seconds() * txRate); lead != want || tl[0][lead] != 1 {
		t.Errorf("on time: lead %d (want %d), first %v", lead, want, tl[0][lead])
	}
	// 1.5 s late: whole message right away.
	tl, lead = txTimeline(in, slot, slot.Add(1500*time.Millisecond), decoder.FT8, 1)
	if lead != 0 || tl[0][0] != 1 {
		t.Errorf("late: lead %d, first %v", lead, tl[0][0])
	}
	// 3 s late: time-aligned, the first 2.5 s are left out.
	tl, lead = txTimeline(in, slot, slot.Add(3*time.Second), decoder.FT8, 1)
	if want := float32(int(2.5*txRate) + 1); lead != 0 || tl[0][0] != want {
		t.Errorf("cut: lead %d, first %v want %v", lead, tl[0][0], want)
	}
	if n := len(tl[0]); n != len(sig)-int(2.5*txRate)+txRate/10 {
		t.Errorf("cut: length %d", n)
	}
}
