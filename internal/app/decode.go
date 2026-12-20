package app

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/decoder/ftx"
	"github.com/hberkenfeld/octodeck/internal/flex"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/rx"
	"github.com/hberkenfeld/octodeck/internal/spectrum"
)

// EventOccupancy carries an Occupancy profile after each decoded slot.
const EventOccupancy = "slice:occupancy"

// Occupancy is the band occupancy of one slice and slot parity: dB above
// the noise floor per 25 Hz bin from 200 to 3000 Hz.
type Occupancy struct {
	Slice   string    `json:"slice"`
	Parity  string    `json:"parity"` // "even" / "odd"
	StartHz float64   `json:"startHz"`
	BinHz   float64   `json:"binHz"`
	Profile []float64 `json:"profile"`
	Slots   int       `json:"slots"`
}

// slotParity returns 0 for even and 1 for odd slots.
func slotParity(m decoder.Mode, slot time.Time) int {
	slot = slot.UTC()
	day := time.Date(slot.Year(), slot.Month(), slot.Day(), 0, 0, 0, 0, time.UTC)
	return int(int64(slot.Sub(day)/m.Period()) % 2)
}

func parityName(p int) string {
	if p == 1 {
		return "odd"
	}
	return "even"
}

// signalWidth is the bandwidth of a signal above its base frequency.
func signalWidth(m decoder.Mode) float64 {
	if m == decoder.FT4 {
		return 85
	}
	return 50
}

// daxGain is the DAX audio level (0–100), as nDAX uses by default.
const daxGain = 50

// maxDaxChannel is the highest DAX channel OctoDeck assigns.
const maxDaxChannel = 8

// rxSlice is one slice that OctoDeck decodes.
type rxSlice struct {
	index    int
	letter   string
	mode     decoder.Mode
	streamID uint32
	daxCh    int
	setDax   bool // OctoDeck assigned the DAX channel and resets it on stop

	mu      sync.Mutex // guards the fields below (UDP goroutine)
	lastRX  time.Time  // arrival of the last audio packet
	inRate  int
	dec     *rx.Decimator
	col     *rx.Collector
	scratch []float32
	pcm     []float32
	decoder decoder.Decoder
	quick   decoder.Decoder // single pass for the running QSO (fast answer)

	occ        [2]spectrum.Occupancy // band occupancy per slot parity (0 even, 1 odd)
	lastTXSlot time.Time             // last slot we transmitted in (excluded from occupancy)
}

// streamTable maps stream IDs to slices for the UDP goroutine.
type streamTable struct {
	mu sync.RWMutex
	m  map[uint32]*rxSlice
}

func (t *streamTable) get(id uint32) *rxSlice {
	t.mu.RLock()
	defer t.mu.RUnlock()
	return t.m[id]
}

func (t *streamTable) set(id uint32, r *rxSlice) {
	t.mu.Lock()
	if t.m == nil {
		t.m = map[uint32]*rxSlice{}
	}
	if r == nil {
		delete(t.m, id)
	} else {
		t.m[id] = r
	}
	t.mu.Unlock()
}

// sliceViewLocked adds OctoDeck's decode state to a slice. s.mu must be held.
func (s *Service) sliceViewLocked(v SliceInfo) SliceInfo {
	if r := s.rx[v.Index]; r != nil {
		v.Decoding = true
		v.DecodeMode = string(r.mode)
	}
	return v
}

func (s *Service) emitSlice(idx int) {
	s.mu.Lock()
	v, ok := s.slices[idx]
	if ok {
		v = s.sliceViewLocked(v)
	}
	emit := s.emit
	s.mu.Unlock()
	if ok {
		emit(EventSliceUpdate, v)
	}
}

// applyClientStatus records "client 0x… connected client_id=… station=…" lines.
func (s *Service) applyClientStatusLocked(body string) {
	obj, kv := flex.ParseStatus(body)
	if len(obj) < 2 || obj[0] != "client" || !strings.HasPrefix(obj[1], "0x") {
		return
	}
	h := strings.ToUpper(strings.TrimPrefix(obj[1], "0x"))
	if len(obj) >= 3 && obj[2] == "disconnected" {
		delete(s.clients, h)
		return
	}
	c := s.clients[h]
	if c == nil {
		c = map[string]string{}
		s.clients[h] = c
	}
	for k, v := range kv {
		c[k] = v
	}
}

func handleKey(h string) string {
	return strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(h, "0x"), "0X"))
}

// cmd sends a command and turns a radio error code into an error.
func cmd(ctx context.Context, c *flex.Client, command string) (string, error) {
	r, err := c.Command(ctx, command)
	if err != nil {
		return "", err
	}
	if !r.OK() {
		return r.Text, fmt.Errorf("%q: radio error %08X %s", command, r.Code, r.Text)
	}
	return r.Text, nil
}

// StartDecode starts decoding the slice with the given letter in mode
// "FT8" or "FT4". It binds OctoDeck to the GUI client that owns the slice,
// assigns a DAX channel if the slice has none and opens a DAX RX stream.
func (s *Service) StartDecode(letter, mode string) error {
	m := decoder.Mode(strings.ToUpper(mode))
	dec, err := ftx.New(m)
	if err != nil {
		return err
	}

	s.mu.Lock()
	c := s.radio
	var sl SliceInfo
	found := false
	for _, v := range s.slices {
		if v.Letter == letter && v.InUse {
			sl, found = v, true
		}
	}
	used := map[int]bool{}
	for _, v := range s.slices {
		if v.InUse && v.Dax > 0 {
			used[v.Dax] = true
		}
	}
	already := s.rx[sl.Index] != nil
	client := s.clients[handleKey(sl.ClientHandle)]
	bound := s.boundTo
	gui := s.gui
	s.mu.Unlock()

	switch {
	case c == nil:
		return errors.New("not connected")
	case !found:
		return fmt.Errorf("slice %s is not in use", letter)
	case already:
		s.stopDecode(letter)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	// Bind to the GUI client that owns the slice, so DAX commands refer
	// to its slices.
	// Standalone OctoDeck owns its slices and binds to nobody.
	if !gui && bound != handleKey(sl.ClientHandle) {
		if err := s.bindClient(ctx, c, sl.ClientHandle, client["client_id"]); err != nil {
			return err
		}
	}

	quick, _ := ftx.New(m)
	quick.Params = ftx.Params{Passes: 1}
	r := &rxSlice{index: sl.Index, letter: sl.Letter, mode: m, decoder: dec, quick: quick, daxCh: sl.Dax}
	idx := strconv.Itoa(sl.Index)
	if r.daxCh == 0 {
		for ch := 1; ch <= maxDaxChannel; ch++ {
			if !used[ch] {
				r.daxCh = ch
				break
			}
		}
		if r.daxCh == 0 {
			return errors.New("no free DAX channel")
		}
		if _, err := cmd(ctx, c, fmt.Sprintf("slice set %s dax=%d", idx, r.daxCh)); err != nil {
			return err
		}
		r.setDax = true
	}
	ch := strconv.Itoa(r.daxCh)
	// Same sequence as nDAX (github.com/kc2g-flex-tools/nDAX).
	_, _ = cmd(ctx, c, "dax audio set "+ch+" slice="+idx)
	idText, err := cmd(ctx, c, "stream create type=dax_rx dax_channel="+ch)
	if err != nil {
		s.undoDax(c, r)
		return err
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(strings.TrimSpace(idText), "0x"), 16, 32)
	if err != nil {
		s.undoDax(c, r)
		return fmt.Errorf("stream create: bad stream id %q", idText)
	}
	r.streamID = uint32(id)
	_, _ = cmd(ctx, c, fmt.Sprintf("audio stream 0x%08X slice %s gain %d", r.streamID, idx, daxGain))

	s.mu.Lock()
	s.rx[r.index] = r
	s.mu.Unlock()
	s.streams.set(r.streamID, r)
	s.emitSlice(r.index)
	s.persistSlicesSoon()
	return nil
}

func (s *Service) undoDax(c *flex.Client, r *rxSlice) {
	if !r.setDax {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	_, _ = cmd(ctx, c, fmt.Sprintf("slice set %d dax=0", r.index))
}

// StopDecode stops decoding the slice with the given letter (user action:
// the list of decoded slices is saved). If it is the TX slice, TX is
// disabled first.
func (s *Service) StopDecode(letter string) error {
	err := s.stopDecode(letter)
	s.persistSlicesSoon()
	return err
}

// stopDecode stops decoding without saving the list of decoded slices
// (disconnect, slice gone, restart).
func (s *Service) stopDecode(letter string) error {
	s.mu.Lock()
	isTX := s.tx != nil && s.tx.letter == letter
	s.mu.Unlock()
	if isTX {
		s.DisableTX()
	}
	s.mu.Lock()
	var r *rxSlice
	for i, v := range s.rx {
		if v.letter == letter {
			r = v
			delete(s.rx, i)
		}
	}
	c := s.radio
	s.mu.Unlock()
	if r == nil {
		return nil
	}
	s.streams.set(r.streamID, nil)
	if c != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, _ = cmd(ctx, c, fmt.Sprintf("stream remove 0x%08X", r.streamID))
		cancel()
		s.undoDax(c, r)
	}
	s.emitSlice(r.index)
	return nil
}

// handleVita runs on the UDP goroutine for every packet.
func (s *Service) handleVita(p flex.VitaPacket) {
	if p.HasClass && p.PacketClass == flex.ClassMeter {
		s.handleMeters(p)
		return
	}
	r := s.streams.get(p.StreamID)
	if r == nil {
		return
	}
	now := s.clock()
	r.mu.Lock()
	var ok bool
	var rate int
	r.pcm, rate, ok = p.AudioSamples(r.pcm)
	if !ok {
		r.mu.Unlock()
		return
	}
	r.lastRX = now
	if r.dec == nil || rate != r.inRate {
		r.inRate = rate
		r.dec = rx.NewDecimator(rate)
		r.col = rx.NewCollector(r.mode)
	}
	r.scratch = r.dec.Process(r.scratch[:0], r.pcm)
	slots := r.col.Add(r.scratch, now)
	r.mu.Unlock()

	for _, slot := range slots {
		go s.decodeSlot(r, slot)
	}
}

// slowDecode is when a decode is reported as too slow: answers can then
// miss the next slot.
const slowDecode = 1500 * time.Millisecond

func (s *Service) decodeSlot(r *rxSlice, slot rx.Slot) {
	// A running QSO or CQ on this slice gets a quick single-pass decode
	// first, so the answer is ready before our slot starts; the full
	// multi-pass decode follows for the list.
	ap := s.apFor(r.letter)
	if r.quick != nil && s.seqOn(r.letter) {
		if q, err := decodeAP(r.quick, slot.Samples, slot.Start, ap); err == nil {
			for i := range q {
				q[i].Slice = r.letter
			}
			s.seqOnDecodes(r.letter, q)
		}
	}
	started := time.Now()
	res, err := decodeAP(r.decoder, slot.Samples, slot.Start, ap)
	if d := time.Since(started); d > slowDecode {
		s.mu.Lock()
		emit := s.emit
		s.mu.Unlock()
		emit(EventRadioStatus, fmt.Sprintf("decode %s took %.1f s (slow PC or many slices?)", r.letter, d.Seconds()))
	}
	s.mu.Lock()
	emit := s.emit
	active := s.rx[r.index] == r
	dial := s.slices[r.index].FreqMHz
	logDecodes := s.cfg.Display.LogDecodes
	saveWAV, wavMax := s.cfg.Display.SaveWAV, s.cfg.Display.WAVMaxMB
	s.mu.Unlock()
	if !active {
		return
	}
	if saveWAV {
		s.saveSlotWAV(r, slot, dial, wavMax)
	}
	if err != nil {
		emit(EventRadioStatus, fmt.Sprintf("decode %s: %v", r.letter, err))
		return
	}
	s.noteFoxes(res)
	s.markDXCC(res)
	s.markBlocked(res)
	s.markLoTW(res)
	s.markWorked(res, dial)
	s.markWWA(res)
	s.markContest(res)
	s.reportSpots(res, dial)
	for i := range res {
		res[i].Slice = r.letter
		emit(EventDecode, res[i])
	}
	s.seqOnDecodes(r.letter, res)
	s.pickUpLateReply(r.letter, res)
	s.huntOnDecodes(res, slot.Start)
	s.updateOccupancy(r, slot, res)
	s.autoDT(res)
	if logDecodes {
		if err := s.decLog.Write(res, dial); err != nil {
			emit(EventRadioStatus, "decode log: "+err.Error())
		}
	}
}

// rxAlive reports whether the slice's DAX RX audio arrived recently.
func (r *rxSlice) rxAlive(now time.Time, within time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.lastRX.IsZero() && now.Sub(r.lastRX) <= within
}

// updateOccupancy adds a decoded slot to the slice's band occupancy and
// sends the profile to the UI. Slots in which we transmitted are skipped:
// our own signal would make our TX frequency look busy.
func (s *Service) updateOccupancy(r *rxSlice, slot rx.Slot, res []decoder.Decode) {
	power := spectrum.BandPower(slot.Samples, rx.OutRate)
	freqs := make([]float64, len(res))
	for i, d := range res {
		freqs[i] = d.FreqHz
	}
	p := slotParity(r.mode, slot.Start)
	r.mu.Lock()
	if r.lastTXSlot.Equal(slot.Start) {
		r.mu.Unlock()
		return
	}
	r.occ[p].Add(power, freqs, signalWidth(r.mode))
	o := Occupancy{Slice: r.letter, Parity: parityName(p), StartHz: spectrum.StartHz, BinHz: spectrum.BinHz,
		Profile: r.occ[p].Profile(), Slots: r.occ[p].Slots()}
	r.mu.Unlock()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventOccupancy, o)
}

// FreeFrequency suggests a free TX audio frequency on the slice for
// transmitting in the given period ("even"/"odd"), based on the last slots
// of that period. It looks between 300 and 2800 Hz for the widest gap of at
// least 100 Hz.
func (s *Service) FreeFrequency(letter, parity string) (float64, error) {
	return s.freeFrequencyIn(letter, parity, minTXHz, 2800)
}

// freeFrequencyIn finds a free TX frequency between lo and hi Hz.
func (s *Service) freeFrequencyIn(letter, parity string, lo, hi float64) (float64, error) {
	s.mu.Lock()
	var r *rxSlice
	for _, v := range s.rx {
		if v.letter == letter {
			r = v
		}
	}
	s.mu.Unlock()
	if r == nil {
		return 0, fmt.Errorf("slice %s is not decoding", letter)
	}
	p := 0
	if parity == "odd" {
		p = 1
	}
	r.mu.Lock()
	f, ok := r.occ[p].Free(lo, hi, 100, signalWidth(r.mode))
	n := r.occ[p].Slots()
	r.mu.Unlock()
	if n == 0 {
		return 0, errors.New("no data for this period yet")
	}
	if !ok {
		// Busy band: no 100 Hz gap. Take the quietest place instead of
		// failing (CQ and answers would otherwise stay where they are).
		r.mu.Lock()
		f, ok = r.occ[p].Quietest(lo, hi, signalWidth(r.mode))
		r.mu.Unlock()
		if !ok {
			return 0, errors.New("no free gap of 100 Hz found")
		}
	}
	return f, nil
}

// apFor returns the a-priori hypotheses for the next decode of a slice: the
// own call (answers to us) and, while a QSO runs on that slice, its partner.
// Only these: a CQ hypothesis gave false decodes in the bench test.
func (s *Service) apFor(letter string) ftx.AP {
	cfg := s.GetConfig()
	if cfg.Display.NoAP {
		return ftx.AP{}
	}
	ap := ftx.AP{MyCall: strings.ToUpper(strings.TrimSpace(cfg.Station.Callsign))}
	if ap.MyCall == "" {
		return ftx.AP{}
	}
	s.seqMu.Lock()
	if s.seq != nil && s.seq.letter == letter && s.seq.q.State != qso.Idle {
		ap.DXCall = s.seq.q.DXCall
	}
	s.seqMu.Unlock()
	return ap
}

// apDecoder is a decoder that takes a-priori hypotheses (ftx.Decoder).
type apDecoder interface {
	DecodeAP(samples []float32, sampleRate int, slot time.Time, ap ftx.AP) ([]decoder.Decode, error)
}

func decodeAP(d decoder.Decoder, samples []float32, slot time.Time, ap ftx.AP) ([]decoder.Decode, error) {
	if a, ok := d.(apDecoder); ok {
		return a.DecodeAP(samples, rx.OutRate, slot, ap)
	}
	return d.Decode(samples, rx.OutRate, slot)
}
