package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/decoder/ftx"
	"github.com/hberkenfeld/octodeck/internal/flex"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// EventTXState carries a TXState whenever transmit state changes.
const EventTXState = "tx:state"

// EventTXSent carries a TXSent when a transmission starts, so the UI can
// show own messages in the slice's history.
const EventTXSent = "tx:sent"

// TXSent is one own transmission.
type TXSent struct {
	Slice   string    `json:"slice"`
	Mode    string    `json:"mode"`
	Slot    time.Time `json:"slot"`
	FreqHz  float64   `json:"freqHz"`
	Message string    `json:"message"`
}

// recordTX reports the transmission that starts in slot to the UI and the
// decode log.
func (s *Service) recordTX(slot time.Time) {
	s.mu.Lock()
	if s.tx == nil {
		s.mu.Unlock()
		return
	}
	st := s.tx.state
	dial := s.slices[s.tx.index].FreqMHz
	r := s.rx[s.tx.index]
	emit := s.emit
	logIt := s.cfg.Display.LogDecodes
	s.mu.Unlock()
	if r != nil {
		r.mu.Lock()
		r.lastTXSlot = slot
		r.mu.Unlock()
	}
	sent := TXSent{Slice: st.Slice, Mode: st.Mode, Slot: slot, FreqHz: st.FreqHz, Message: st.Message}
	emit(EventTXSent, sent)
	if logIt {
		if err := s.decLog.WriteTX(st.Slice, st.Mode, slot, dial, st.FreqHz, st.Message); err != nil {
			emit(EventRadioStatus, "decode log: "+err.Error())
		}
	}
}

// minTXHz is the lowest TX audio frequency: below it audio harmonics and
// the radio's filter edge get in the way.
const minTXHz = 500

const (
	txRate = 24000 // DAX TX sample rate (reduced bandwidth)
	// txKeyAt is when PTT is keyed and the audio stream starts, relative to
	// the slot start. The FT8/FT4 signal itself starts at 0.5 s.
	txKeyAt = 200 * time.Millisecond
	// txSignalAt is the nominal signal start within the slot.
	txSignalAt = 500 * time.Millisecond
	// txLead sends audio packets slightly ahead of real time so the
	// radio's buffer does not run dry.
	txLead = 40 * time.Millisecond
)

// TXState is the transmit state shown in the UI.
type TXState struct {
	Enabled      bool    `json:"enabled"`
	Slice        string  `json:"slice"`
	Transmitting bool    `json:"transmitting"`
	Pending      bool    `json:"pending"` // waiting for the slot
	Message      string  `json:"message"`
	FreqHz       float64 `json:"freqHz"`
	Mode         string  `json:"mode"`
	Slot         string  `json:"slot"`  // RFC 3339 start of the next/current TX slot
	Count        int     `json:"count"` // transmissions of this message so far
	Error        string  `json:"error"`
	Warning      string  `json:"warning"` // e.g. another program's DAX TX stream
	TxAnt        string  `json:"txAnt"`   // TX antenna of the TX slice

	// Multi-answer: second QSO on its own stream.
	Multi    bool   `json:"multi"`    // multi-answer is active (2 streams, -6 dB each)
	Message2 string `json:"message2"` // message of the second stream
	DXCall2  string `json:"dxCall2"`

	// Auto-sequence
	QSOState string `json:"qsoState"` // qso.State, "idle" when off
	DXCall   string `json:"dxCall"`
	CQ       bool   `json:"cq"` // auto-sequence started with CQ
	// Queue lists callers waiting while we work someone (CQ mode).
	Queue []qso.Caller `json:"queue"`
}

// txCtl is the transmit set-up for one slice. Guarded by Service.mu.
type txCtl struct {
	letter      string
	index       int
	streamID    uint32
	prevDax     string  // "transmit dax" before OctoDeck changed it ("" = unknown)
	filterAt    float64 // TX frequency the narrow filter is set for, 0 = not set
	audioHz     float64 // audio frequency the signal is synthesized at (fake split)
	sigGen      int     // incremented whenever signal changes
	xitSet      bool    // OctoDeck has set the slice's XIT (fake split)
	xitAt       int     // XIT OctoDeck set, Hz
	xitPrevOn   bool    // user's XIT before OctoDeck changed it
	xitPrevFreq int

	cancel   context.CancelFunc // current or pending transmission
	gen      int                // incremented per Transmit; stale loops do not touch state
	signal   []float32          // audio of the current message (stream 1)
	signal2  []float32          // audio of the second stream (multi-answer), nil = none
	sigGen2  int                // incremented whenever signal2 changes
	audio2   float64            // audio frequency of the second stream
	filterHi float64            // highest audio frequency the narrow filter covers
	changed  time.Time          // last message change (TX watchdog)
	state    TXState
}

// TXState returns the current transmit state.
func (s *Service) TXState() TXState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return TXState{}
	}
	return s.tx.state
}

func (s *Service) emitTX() {
	s.mu.Lock()
	st := TXState{}
	if s.tx != nil {
		st = s.tx.state
	}
	emit := s.emit
	s.mu.Unlock()
	emit(EventTXState, st)
}

// EnableTX prepares the slice with the given letter for transmitting: makes
// it the TX slice, switches the TX audio source to DAX and opens a DAX TX
// stream. The slice must be decoding (it then has a DAX channel) and be in
// DIGU mode.
func (s *Service) EnableTX(letter string) error {
	// Moving TX to another slice keeps the hunting mode running (it moves
	// TX itself); only the user's HALT or "TX off" ends it.
	s.disableTX(false)

	s.mu.Lock()
	c := s.radio
	var r *rxSlice
	for _, v := range s.rx {
		if v.letter == letter {
			r = v
		}
	}
	var mode string
	if r != nil {
		mode = s.slices[r.index].Mode
	}
	prevDax := s.transmit["dax"]
	s.mu.Unlock()

	switch {
	case c == nil:
		return errors.New("not connected")
	case r == nil:
		return fmt.Errorf("slice %s is not decoding; start decoding first", letter)
	case mode != "DIGU":
		return fmt.Errorf("slice %s is in %s mode; FT8/FT4 transmit needs DIGU", letter, mode)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	idx := strconv.Itoa(r.index)
	if _, err := cmd(ctx, c, "slice set "+idx+" tx=1"); err != nil {
		return err
	}
	if prevDax != "1" {
		if _, err := cmd(ctx, c, "transmit set dax=1"); err != nil {
			return err
		}
	}
	// Same as nDAX: mark the slice's DAX channel for TX.
	_, _ = cmd(ctx, c, fmt.Sprintf("dax audio set %d slice=%s tx=1", r.daxCh, idx))
	// A DAX TX stream of OctoDeck's own client may still exist (e.g. kept
	// by the radio for the GUI client ID). The radio transmits from only
	// one; a second one would get no audio through. Reuse it.
	id, reuse := s.ownDAXTX(handleKey(c.Handle()))
	for _, old := range s.ownDAXTXExtra(handleKey(c.Handle()), id) {
		_, _ = cmd(ctx, c, fmt.Sprintf("stream remove 0x%08X", old))
	}
	if !reuse {
		idText, err := cmd(ctx, c, "stream create type=dax_tx")
		if err != nil {
			s.restoreTXDax(c, prevDax)
			return err
		}
		n, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(idText), "0x"), 16, 32)
		if err != nil {
			s.restoreTXDax(c, prevDax)
			return fmt.Errorf("stream create dax_tx: bad stream id %q", idText)
		}
		id = uint32(n)
	}

	warn := ""
	if others, _ := s.otherDAXTX(id); others != "" {
		warn = "other DAX TX streams on the radio: " + others
		s.logf("TX: %s", warn)
	}
	s.mu.Lock()
	s.tx = &txCtl{letter: letter, index: r.index, streamID: id, prevDax: prevDax,
		state: TXState{Enabled: true, Slice: letter, Mode: string(r.mode), Warning: warn,
			TxAnt: s.slices[r.index].TxAnt}}
	s.mu.Unlock()
	s.emitTX()
	return nil
}

func (s *Service) restoreTXDax(c *flex.Client, prev string) {
	if prev == "" || prev == "1" {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = cmd(ctx, c, "transmit set dax="+prev)
}

// DisableTX stops any transmission, removes the DAX TX stream and restores
// the TX audio source.
func (s *Service) DisableTX() { s.disableTX(true) }

func (s *Service) disableTX(stopHunt bool) {
	if stopHunt {
		s.HaltTX()
	} else {
		s.forgetLateReply()
		s.stopSeq()
		s.haltTX()
	}
	s.mu.Lock()
	t := s.tx
	s.tx = nil
	c := s.radio
	s.mu.Unlock()
	if t == nil {
		return
	}
	if c != nil {
		// Moving TX to another slice keeps the DAX TX stream: EnableTX reuses
		// it (the radio transmits from one stream per client).
		if stopHunt {
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			_, _ = cmd(ctx, c, fmt.Sprintf("stream remove 0x%08X", t.streamID))
			cancel()
			s.mu.Lock()
			delete(s.daxTX, t.streamID) // gone, even before the radio's status
			s.mu.Unlock()
		}
		s.restoreTXDax(c, t.prevDax)
		s.restoreTXFilter(c, t)
		s.restoreXIT(c, t)
	}
	s.emitTX()
}

// txFilterStatus returns the TX filter edges from the "transmit" status.
func txFilterStatus(st map[string]string) (lo, hi string) {
	lo, hi = st["lo"], st["hi"]
	if lo == "" || hi == "" {
		lo, hi = st["filter_low"], st["filter_high"]
	}
	return lo, hi
}

// txFilterFor returns the narrow TX filter around a TX audio frequency: the
// FT8 tones span 44 Hz, FT4 63 Hz above the base tone, plus a margin.
func txFilterFor(freqHz float64) (lo, hi int) {
	lo = int(freqHz) - 100
	if lo < 0 {
		lo = 0
	}
	return lo, int(freqHz) + 150
}

// applyTXFilter narrows the radio's TX filter around freqHz, if enabled in
// the settings and not already set for this frequency.
func (s *Service) applyTXFilter(c *flex.Client, t *txCtl, freqHz float64) {
	s.applyTXFilterSpan(c, t, freqHz, freqHz)
}

// applyTXFilterSpan narrows the TX filter to signals from freqHz up to
// topHz (multi-answer: the second stream above the first).
func (s *Service) applyTXFilterSpan(c *flex.Client, t *txCtl, freqHz, topHz float64) {
	if !s.GetConfig().TX.NarrowFilter {
		return
	}
	s.mu.Lock()
	done := t.filterAt == freqHz && t.filterHi == topHz
	s.mu.Unlock()
	if done {
		return
	}
	lo, _ := txFilterFor(freqHz)
	_, hi := txFilterFor(topHz)
	// Remember the user's filter once; status values that are our own
	// narrow setting (possibly not yet updated after a restore) are ignored.
	s.mu.Lock()
	curLo, curHi := txFilterStatus(s.transmit)
	if s.txFiltOrig == "" && curLo != "" && curHi != "" && curLo+","+curHi != s.txFiltLast {
		s.txFiltOrig = curLo + "," + curHi
		if orig, leftover := s.originalTXFilter(s.txFiltOrig); leftover {
			s.txFiltOrig = orig
		}
	}
	orig := s.txFiltOrig
	s.mu.Unlock()
	if orig != "" {
		s.saveTXFilterRecord(orig, fmt.Sprintf("%d,%d", lo, hi))
	}

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := cmd(ctx, c, fmt.Sprintf("transmit set filter_low=%d filter_high=%d", lo, hi)); err != nil {
		s.emit(EventRadioStatus, "TX filter: "+err.Error())
		return
	}
	s.mu.Lock()
	t.filterAt, t.filterHi = freqHz, topHz
	s.txFiltLast = fmt.Sprintf("%d,%d", lo, hi)
	s.mu.Unlock()
}

// restoreTXFilter puts back the TX filter that was set before OctoDeck
// narrowed it.
func (s *Service) restoreTXFilter(c *flex.Client, t *txCtl) {
	s.mu.Lock()
	set := t.filterAt != 0
	orig := s.txFiltOrig
	s.mu.Unlock()
	if !set {
		return
	}
	lo, hi, ok := strings.Cut(orig, ",")
	if !ok {
		s.emit(EventRadioStatus, "TX filter: previous width unknown, not restored")
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if _, err := cmd(ctx, c, "transmit set filter_low="+lo+" filter_high="+hi); err == nil {
		s.dropTXFilterRecord()
		s.mu.Lock()
		s.txFiltOrig = ""
		s.mu.Unlock()
	}
}

// HaltTX stops the current or pending transmission immediately and ends
// the auto-sequence.
func (s *Service) HaltTX() {
	s.stopHunt("HALT")
	s.forgetLateReply()
	s.stopSeq()
	s.haltTX()
}

func (s *Service) haltTX() {
	s.mu.Lock()
	var cancel context.CancelFunc
	if s.tx != nil {
		cancel = s.tx.cancel
		s.tx.cancel = nil
		// Update the state now; the TX loop ends asynchronously.
		s.tx.gen++
		s.tx.state.Pending, s.tx.state.Transmitting = false, false
	}
	c := s.radio
	s.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if c != nil {
		ctx, cc := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = c.Command(ctx, "xmit 0")
		cc()
	}
	s.emitTX()
}

// nextSlot returns the start of the next slot with the given parity
// ("even": first slot of each pair, "odd": second) that begins after
// earliest.
func nextSlot(m decoder.Mode, parity string, earliest time.Time) time.Time {
	p := m.Period()
	start := m.SlotStart(earliest)
	if start.Before(earliest) {
		start = start.Add(p)
	}
	day := time.Date(start.Year(), start.Month(), start.Day(), 0, 0, 0, 0, time.UTC)
	idx := int64(start.Sub(day) / p)
	wantOdd := parity == "odd"
	if (idx%2 == 1) != wantOdd {
		start = start.Add(p)
	}
	return start
}

// lateStartLimit is how far into a slot a transmission may still start
// (WSJT-X also starts late). The signal then arrives with a positive DT; up
// to about 2 s is decoded fine by WSJT-X and ft8_lib.
func lateStartLimit(m decoder.Mode) time.Duration {
	if m == decoder.FT4 {
		return 1000 * time.Millisecond
	}
	return 2000 * time.Millisecond
}

// truncStartLimit is how far into a slot a transmission may still start
// time-aligned with its first part cut off, as WSJT-X does (its modulator
// skips the symbols that are already due). FT8 measured with ft8_lib: up to
// 3 s cut off decodes at -15 dB in 9 of 10 cases, 4 s in 1 of 10. FT4 does
// not survive cutting, so it only gets the late start.
func truncStartLimit(m decoder.Mode) time.Duration {
	if m == decoder.FT4 {
		return lateStartLimit(m)
	}
	return txSignalAt + 3000*time.Millisecond
}

// txStartSlot returns the slot to transmit in: the current slot if it has
// the wanted parity and started at most truncStartLimit ago, otherwise the
// next slot with that parity.
func txStartSlot(m decoder.Mode, parity string, now time.Time) time.Time {
	cur := m.SlotStart(now)
	if nextSlot(m, parity, cur).Equal(cur) && now.Sub(cur) <= truncStartLimit(m) {
		return cur
	}
	return nextSlot(m, parity, now.Add(-txKeyAt+100*time.Millisecond))
}

// Transmit sends a manual message on audio frequency freqHz in every slot
// of the given parity ("even" or "odd"), starting with the next one, until
// HaltTX or the TX watchdog stops it (as WSJT-X does with "Enable Tx").
// It ends any running auto-sequence.
func (s *Service) Transmit(message string, freqHz float64, parity string) error {
	s.stopSeq()
	return s.startTX(message, freqHz, parity)
}

func (s *Service) txMode() (*txCtl, *flex.Client, decoder.Mode, error) {
	s.mu.Lock()
	t := s.tx
	c := s.radio
	var mode decoder.Mode
	if t != nil {
		if r := s.rx[t.index]; r != nil {
			mode = r.mode
		}
	}
	s.mu.Unlock()
	if t == nil || c == nil {
		return nil, nil, "", errors.New("TX is not enabled")
	}
	if mode == "" {
		return nil, nil, "", errors.New("TX slice is no longer decoding")
	}
	return t, c, mode, nil
}

func (s *Service) startTX(message string, freqHz float64, parity string) error {
	if freqHz < minTXHz || freqHz > 3000 {
		return fmt.Errorf("TX frequency %.0f Hz outside %d–3000 Hz", freqHz, minTXHz)
	}
	t, c, mode, err := s.txMode()
	if err != nil {
		return err
	}
	// Station group: only one instance transmits per band.
	if p, band, blocked := s.peerBandBlock(); blocked {
		return errPeerBand(p, band)
	}
	message = strings.ToUpper(strings.TrimSpace(message))
	tones, err := ftx.Encode(mode, message)
	if err != nil {
		return err
	}
	audio, xit := fakeSplit(freqHz, s.GetConfig().TX.FakeSplit)
	signal := ftx.Synthesize(mode, tones, audio, txRate)

	now := s.clock()
	slot := txStartSlot(mode, parity, now)

	s.haltTX()
	// The XIT is set before the TX loop starts, so it is in place before
	// keying even for a late start.
	if err := s.applyXIT(c, t, xit); err != nil {
		return err
	}
	s.applyTXFilter(c, t, audio)
	ctx, cancel := context.WithCancel(context.Background())
	s.mu.Lock()
	if s.tx != t {
		s.mu.Unlock()
		cancel()
		return errors.New("TX was disabled")
	}
	t.cancel = cancel
	t.gen++
	gen := t.gen
	t.signal, t.changed = signal, slot
	t.sigGen++
	t.audioHz = audio
	t.signal2, t.state.Message2, t.state.DXCall2 = nil, "", ""
	t.sigGen2++
	t.state.Pending, t.state.Transmitting, t.state.Count = true, false, 0
	t.state.Message, t.state.FreqHz, t.state.Mode = message, freqHz, string(mode)
	t.state.Slot, t.state.Error = slot.UTC().Format(time.RFC3339), ""
	streamID := t.streamID
	s.mu.Unlock()
	s.emitTX()

	watchdog := time.Duration(s.GetConfig().TX.WatchdogMin) * time.Minute
	upd := func(f func(st *TXState)) { s.setTXStateGen(t, gen, f) }
	go s.runTXLoop(ctx, c, t, gen, upd, streamID, mode, slot, watchdog)
	return nil
}

// setTXMessage changes the message of the running transmission from the
// next slot on.
func (s *Service) setTXMessage(message string) error {
	t, _, mode, err := s.txMode()
	if err != nil {
		return err
	}
	message = strings.ToUpper(strings.TrimSpace(message))
	s.mu.Lock()
	same := s.tx == t && t.state.Message == message
	s.mu.Unlock()
	if same {
		// The same answer again (e.g. from the quick and the full decode):
		// changing the signal would restart it in the middle of a slot.
		return nil
	}
	tones, err := ftx.Encode(mode, message)
	if err != nil {
		return err
	}
	s.mu.Lock()
	freq := t.audioHz
	if freq == 0 {
		freq = t.state.FreqHz
	}
	s.mu.Unlock()
	signal := ftx.Synthesize(mode, tones, freq, txRate)
	s.mu.Lock()
	if s.tx == t {
		t.signal = signal
		t.sigGen++
		t.changed = s.clock()
		t.state.Message = message
		t.state.Count = 0
	}
	s.mu.Unlock()
	s.emitTX()
	return nil
}

// txStreams is the audio of the TX streams: [0] the main QSO or CQ, [1] the
// second QSO of multi-answer (nil when unused). gen counts changes per
// stream.
type txStreams struct {
	sig [2][]float32
	gen [2]int
}

// runTXLoop transmits in every second slot until ctx ends, the
// auto-sequence stops, or the message has not changed for the watchdog time.
func (s *Service) runTXLoop(ctx context.Context, c *flex.Client, t *txCtl, gen int, upd func(func(*TXState)), streamID uint32,
	mode decoder.Mode, slot time.Time, watchdog time.Duration) {
	defer upd(func(st *TXState) { st.Pending, st.Transmitting = false, false })
	// The audio is taken right before keying, so a message changed by the
	// auto-sequence after the other station's slot is sent in this slot.
	current := func() txStreams {
		s.mu.Lock()
		defer s.mu.Unlock()
		return txStreams{sig: [2][]float32{t.signal, t.signal2}, gen: [2]int{t.sigGen, t.sigGen2}}
	}
	for {
		ok, sent := s.runTX(ctx, c, upd, streamID, slot, mode, current)
		if !ok {
			return
		}
		upd(func(st *TXState) { st.Count++ })
		// If a message changed after keying and too late to switch, the
		// slot went out with the old message: the new one has not been sent
		// yet, so the auto-sequence must not count this transmission.
		cur := current()
		if s.afterTransmit(t, gen, cur.gen[0] != sent.gen[0], cur.gen[1] != sent.gen[1]) {
			return
		}
		slot = slot.Add(2 * mode.Period())
		s.mu.Lock()
		changed := t.changed
		s.mu.Unlock()
		if watchdog > 0 && slot.Sub(changed) >= watchdog {
			upd(func(st *TXState) { st.Error = "watchdog" })
			s.stopSeq()
			return
		}
		upd(func(st *TXState) {
			st.Pending, st.Transmitting = true, false
			st.Slot = slot.UTC().Format(time.RFC3339)
		})
	}
}

// setTXStateGen updates the TX state if t is still the active set-up and
// gen is its current transmission.
func (s *Service) setTXStateGen(t *txCtl, gen int, f func(st *TXState)) {
	s.mu.Lock()
	ok := s.tx == t && t.gen == gen
	if ok {
		f(&t.state)
	}
	s.mu.Unlock()
	if ok {
		s.emitTX()
	}
}

// runTX keys the radio at the slot and streams the audio in real time. It
// returns false if the transmission was cancelled or failed.
func (s *Service) runTX(ctx context.Context, c *flex.Client, upd func(func(*TXState)), streamID uint32, slot time.Time,
	mode decoder.Mode, current func() txStreams) (bool, txStreams) {
	keyAt := slot.Add(txKeyAt)
	if now := s.clock(); now.After(keyAt) {
		keyAt = now.Add(20 * time.Millisecond) // late start: key right away
	}
	if !sleepUntil(ctx, s.clock, keyAt) {
		return false, txStreams{}
	}
	sent := current()
	// Audio timeline starts at keyAt: silence until the signal start.
	// TX audio level from the settings: the FLEX's output power follows the
	// DAX audio level, so 100 % gives the power set in SmartSDR. With two
	// streams each gets half the amplitude (-6 dB), so the peak stays the
	// same.
	// The TX level is applied per packet (txLevel), so moving the slider
	// acts during the transmission; the timeline carries only the split.
	level := float32(1)
	if s.multiActive() {
		level /= 2
	}
	tl, lead := txTimeline(sent.sig, slot, keyAt, mode, level)

	// Safety: only key while the TX slice's receive audio is flowing. If the
	// network to the radio is disturbed (e.g. RF in the LAN), stop instead
	// of keying blind.
	if err := s.checkRXAlive(); err != nil {
		upd(func(st *TXState) { st.Error = err.Error() })
		s.stopSeq()
		return false, sent
	}
	// Another instance of the station group took this band first (e.g.
	// both started at once, or the network between them came back).
	if p, band, blocked := s.peerBandBlock(); blocked {
		upd(func(st *TXState) { st.Error = errPeerBand(p, band).Error() })
		s.stopSeq()
		return false, sent
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 2*time.Second)
	_, err := cmd(cmdCtx, c, "xmit 1")
	cancel()
	if err != nil {
		upd(func(st *TXState) { st.Error = err.Error() })
		return false, sent
	}
	upd(func(st *TXState) { st.Pending, st.Transmitting = false, true })
	s.recordTX(slot)
	defer func() {
		ctx2, cancel2 := context.WithTimeout(context.Background(), 2*time.Second)
		_, _ = c.Command(ctx2, "xmit 0")
		cancel2()
	}()

	per := flex.DAXTXSamplesPerPacket
	pktDur := time.Duration(per) * time.Second / txRate
	var buf []byte
	chunk := make([]float32, per)
	checked := false
	for k := 0; k*per < len(tl[0]); k++ {
		if !sleepUntil(ctx, s.clock, keyAt.Add(time.Duration(k)*pktDur-txLead)) {
			return false, sent
		}
		// The decodes of the other station's slot can arrive just after we
		// keyed (several slices, slow PC). If the auto-sequence changed a
		// stream's message while a late start is still possible, switch
		// that stream to the new message now instead of sending the old one
		// for a whole slot. The other stream goes on unchanged.
		if cur := current(); s.clock().Before(slot.Add(lateStartLimit(mode))) {
			for j := range tl {
				if cur.gen[j] == sent.gen[j] {
					continue
				}
				sent.gen[j], sent.sig[j] = cur.gen[j], cur.sig[j]
				// Before the nominal signal start the new message keeps its
				// normal timing; later it starts right away (positive DT).
				at := max(k*per, lead)
				if need := at + len(cur.sig[j]) + txRate/10; need > len(tl[0]) {
					for m := range tl {
						tl[m] = append(tl[m], make([]float32, need-len(tl[m]))...)
					}
				}
				clear(tl[j][k*per:])
				for i, v := range cur.sig[j] {
					tl[j][at+i] = v * level
				}
				if j == 0 {
					s.recordTX(slot)
				}
			}
		}
		lv := s.txLevel()
		for i := range chunk {
			chunk[i] = 0
			if idx := k*per + i; idx < len(tl[0]) {
				chunk[i] = (tl[0][idx] + tl[1][idx]) * lv
			}
		}
		if !checked && s.clock().Sub(keyAt) >= daxTXCheckAfter {
			checked = true
			if err := s.checkDAXTXSource(streamID); err != nil {
				upd(func(st *TXState) { st.Error = err.Error() })
				s.stopSeq()
				return false, sent
			}
			if active, known := s.daxTXActive(streamID); known && !active {
				s.logf("TX: radio reports tx=0 for OctoDeck's DAX TX stream 0x%08X while keyed", streamID)
			}
		}
		buf = flex.BuildDAXTXPacket(buf, streamID, uint8(k), chunk)
		if err := c.SendVita(buf); err != nil {
			upd(func(st *TXState) { st.Error = err.Error() })
			return false, sent
		}
	}
	// Let the radio play out its buffer before unkeying.
	return sleepUntil(ctx, s.clock, keyAt.Add(time.Duration(len(tl[0]))*time.Second/txRate)), sent
}

// rxAliveWithin is how recent the TX slice's receive audio must be for
// keying. DAX audio arrives about 190 times per second.
const rxAliveWithin = 2 * time.Second

// errRXLost is reported when TX stops because receive audio is missing.
var errRXLost = errors.New("rx audio lost")

func (s *Service) checkRXAlive() error {
	s.mu.Lock()
	var r *rxSlice
	if s.tx != nil {
		r = s.rx[s.tx.index]
	}
	s.mu.Unlock()
	if r == nil || !r.rxAlive(s.clock(), rxAliveWithin) {
		return errRXLost
	}
	return nil
}

// sleepUntil waits until clock() reaches t. It returns false if ctx ends.
func sleepUntil(ctx context.Context, clock func() time.Time, t time.Time) bool {
	for {
		d := t.Sub(clock())
		if d <= 0 {
			return ctx.Err() == nil
		}
		if d > 50*time.Millisecond {
			d = 50 * time.Millisecond
		}
		select {
		case <-ctx.Done():
			return false
		case <-time.After(d):
		}
	}
}

// txLevel is the TX audio level from the settings (0.01–1), read for each
// packet so that a change acts at once.
func (s *Service) txLevel() float32 {
	s.mu.Lock()
	pct := s.cfg.TX.LevelPct
	s.mu.Unlock()
	if pct <= 0 || pct > 100 {
		pct = 100
	}
	return float32(pct) / 100
}

// SetTXLevel sets the TX audio level in percent (1–100) and saves it. It
// acts at once, also during a transmission.
func (s *Service) SetTXLevel(pct int) error {
	if pct < 1 || pct > 100 {
		return fmt.Errorf("TX level %d %% outside 1–100", pct)
	}
	cfg := s.GetConfig()
	cfg.TX.LevelPct = pct
	return s.SaveConfig(cfg)
}

// fakeSplit returns the audio frequency to synthesize and the XIT for a TX
// offset freqHz. With fake split the audio stays in 1500–2000 Hz, as WSJT-X
// does: XIT = 500·⌊f/500⌋ − 1500, audio = f − XIT.
func fakeSplit(freqHz float64, on bool) (audio float64, xit int) {
	if !on {
		return freqHz, 0
	}
	xit = int(math.Floor(freqHz/500))*500 - 1500
	return freqHz - float64(xit), xit
}

// applyXIT sets the TX slice's XIT for fake split (xit != 0 or fake split
// on) or puts back the user's XIT when fake split is off. The user's own
// XIT is overwritten while OctoDeck transmits and restored on DisableTX.
func (s *Service) applyXIT(c *flex.Client, t *txCtl, xit int) error {
	fake := s.GetConfig().TX.FakeSplit
	s.mu.Lock()
	sl := s.slices[t.index]
	set, at := t.xitSet, t.xitAt
	s.mu.Unlock()
	if !fake {
		if set {
			s.restoreXIT(c, t)
		}
		return nil
	}
	if set && at == xit {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if !set {
		s.mu.Lock()
		t.xitPrevOn, t.xitPrevFreq = sl.XITOn, sl.XITFreq
		s.mu.Unlock()
	}
	if _, err := cmd(ctx, c, fmt.Sprintf("slice set %d xit_freq=%d", t.index, xit)); err != nil {
		return fmt.Errorf("fake split: %w", err)
	}
	if !set || !sl.XITOn {
		if _, err := cmd(ctx, c, fmt.Sprintf("slice set %d xit_on=1", t.index)); err != nil {
			return fmt.Errorf("fake split: %w", err)
		}
	}
	s.mu.Lock()
	t.xitSet, t.xitAt = true, xit
	s.mu.Unlock()
	// Do not key with a wrong offset: the radio must report the XIT.
	if err := s.waitXIT(t.index, xit); err != nil {
		_, _ = cmd(ctx, c, fmt.Sprintf("slice set %d xit_freq=%d", t.index, xit))
		_, _ = cmd(ctx, c, fmt.Sprintf("slice set %d xit_on=1", t.index))
		if err := s.waitXIT(t.index, xit); err != nil {
			return fmt.Errorf("fake split: %w", err)
		}
	}
	return nil
}

// xitConfirmWait is how long the radio may take to report a new XIT.
var xitConfirmWait = time.Second

// waitXIT waits until the slice status reports XIT on with offset xit.
func (s *Service) waitXIT(index, xit int) error {
	deadline := time.Now().Add(xitConfirmWait)
	for {
		s.mu.Lock()
		sl := s.slices[index]
		s.mu.Unlock()
		if sl.XITOn && sl.XITFreq == xit {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("radio reports XIT %v/%d Hz, want on/%d Hz", sl.XITOn, sl.XITFreq, xit)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// restoreXIT puts back the XIT the slice had before fake split.
func (s *Service) restoreXIT(c *flex.Client, t *txCtl) {
	s.mu.Lock()
	set, on, freq := t.xitSet, t.xitPrevOn, t.xitPrevFreq
	s.mu.Unlock()
	if !set {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = cmd(ctx, c, fmt.Sprintf("slice set %d xit_freq=%d", t.index, freq))
	onv := 0
	if on {
		onv = 1
	}
	_, _ = cmd(ctx, c, fmt.Sprintf("slice set %d xit_on=%d", t.index, onv))
	s.mu.Lock()
	t.xitSet, t.xitAt = false, 0
	s.mu.Unlock()
}

// setTXFreq moves the running transmission to another TX offset from the
// next slot on (Hound: to the Fox's frequency).
func (s *Service) setTXFreq(freqHz float64) error {
	if freqHz < 200 || freqHz > 3000 {
		return fmt.Errorf("TX frequency %.0f Hz outside 200–3000 Hz", freqHz)
	}
	t, c, mode, err := s.txMode()
	if err != nil {
		return err
	}
	s.mu.Lock()
	msg := t.state.Message
	same := t.state.FreqHz == freqHz
	s.mu.Unlock()
	if same || msg == "" {
		return nil
	}
	tones, err := ftx.Encode(mode, msg)
	if err != nil {
		return err
	}
	audio, xit := fakeSplit(freqHz, s.GetConfig().TX.FakeSplit)
	if err := s.applyXIT(c, t, xit); err != nil {
		return err
	}
	s.applyTXFilter(c, t, audio)
	signal := ftx.Synthesize(mode, tones, audio, txRate)
	s.mu.Lock()
	if s.tx == t {
		t.signal, t.audioHz = signal, audio
		t.sigGen++
		t.state.FreqHz = freqHz
	}
	s.mu.Unlock()
	s.emitTX()
	return nil
}

// maxTXHz is the highest TX audio frequency that can be chosen by hand (the
// signal of up to 83 Hz must fit below 3000 Hz).
const maxTXHz = 2900

// SetTXFrequency sets the TX audio frequency (click in the band strip or
// the TX field). A running transmission (CQ or QSO) moves there from its
// next transmission on; the QSO is logged with the new frequency. Returns
// the frequency set (rounded to 1 Hz).
func (s *Service) SetTXFrequency(freqHz float64) (float64, error) {
	freqHz = math.Round(freqHz)
	if freqHz < minTXHz || freqHz > maxTXHz {
		return 0, fmt.Errorf("TX frequency %.0f Hz outside %d–%d Hz", freqHz, minTXHz, maxTXHz)
	}
	s.mu.Lock()
	t := s.tx
	var msg2 string
	if t != nil {
		msg2 = t.state.Message2
	}
	s.mu.Unlock()
	if t == nil {
		return freqHz, nil // TX off: only the TX field changes
	}
	if err := s.setTXFreq(freqHz); err != nil {
		return 0, err
	}
	s.mu.Lock()
	if s.tx == t && t.state.Message == "" {
		t.state.FreqHz = freqHz // nothing to send yet: used by the next start
	}
	s.mu.Unlock()
	s.seqMu.Lock()
	if s.seq != nil {
		s.seq.freqHz = freqHz
	}
	s.seqMu.Unlock()
	if msg2 != "" {
		// Multi-answer: the second stream follows the first.
		s.mu.Lock()
		t.state.Message2 = ""
		s.mu.Unlock()
		if err := s.setTXMessage2(msg2); err != nil {
			return freqHz, err
		}
	}
	s.emitTX()
	return freqHz, nil
}

// txTimeline lays out the audio of both streams from keyAt on and returns
// it with the number of silent samples before the signal. Keyed before the
// nominal signal start, the signal starts there; keyed up to
// lateStartLimit into the slot, the whole message starts at once (positive
// DT); keyed later, it is sent time-aligned with the part that is already
// due left out (as WSJT-X does).
func txTimeline(sig [2][]float32, slot, keyAt time.Time, mode decoder.Mode, level float32) ([2][]float32, int) {
	lead, skip := 0, 0
	if d := slot.Add(txSignalAt).Sub(keyAt); d > 0 {
		lead = int(d.Seconds() * txRate)
	} else if keyAt.Sub(slot) > lateStartLimit(mode) {
		skip = int(-d.Seconds() * txRate)
	}
	n := max(lead+max(len(sig[0]), len(sig[1]))-skip, 0) + txRate/10
	var tl [2][]float32
	for j := range tl {
		tl[j] = make([]float32, n)
		for i, v := range sig[j] {
			if i >= skip {
				tl[j][lead+i-skip] = v * level
			}
		}
	}
	return tl, lead
}
