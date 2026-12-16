package app

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/flex"
)

// Radio controls needed for FT8/FT4 without SmartSDR: TX power, tune
// power, Tune, ATU, antennas, AGC, RF gain, and the meters (forward power,
// SWR, PA temperature) with an SWR stop. They work in both modes: when
// OctoDeck follows SmartSDR they change the same settings SmartSDR shows.

// EventRigState carries a RigState whenever it changes (meters: at most
// eight times a second).
const EventRigState = "rig:state"

// RigState is the TX side of the radio as shown in the UI.
type RigState struct {
	RFPower   int  `json:"rfPower"`   // 0–100 %
	TunePower int  `json:"tunePower"` // 0–100 %
	Tune      bool `json:"tune"`

	ATU        bool   `json:"atu"`        // the radio has an ATU
	ATUStatus  string `json:"atuStatus"`  // TUNE_SUCCESSFUL, TUNE_BYPASS, …
	ATUEnabled bool   `json:"atuEnabled"` // ATU in line

	Interlock string `json:"interlock"` // READY, TRANSMITTING, NOT_READY, …
	TXAllowed bool   `json:"txAllowed"`
	Reason    string `json:"reason"` // why TX is not allowed

	Amp AmpState `json:"amp"` // power amplifier (PGXL), if the radio reports one

	Meters  bool    `json:"meters"` // meter values arrive
	FwdW    float64 `json:"fwdW"`
	ALC     float64 `json:"alc"` // dBFS, -20 … 0
	HasALC  bool    `json:"hasALC"`
	SWR     float64 `json:"swr"`
	PATempC float64 `json:"paTempC"`
}

// AmpState is a power amplifier (Power Genius XL) the radio reports.
type AmpState struct {
	Present  bool    `json:"present"`
	Model    string  `json:"model"`
	State    string  `json:"state"`   // STANDBY, IDLE, OPERATE, TRANSMIT_A, FAULT, …
	Operate  bool    `json:"operate"` // not in standby
	Meters   bool    `json:"meters"`  // amplifier meter values arrive
	FwdW     float64 `json:"fwdW"`
	SWR      float64 `json:"swr"`
	DriveW   float64 `json:"driveW"`
	TempC    float64 `json:"tempC"`
	CurrentA float64 `json:"currentA"`
}

// meterDef is a meter of the radio ("meter" status). num is the source
// index; for amplifier meters (src=AMP) it is the amplifier's handle.
type meterDef struct {
	src, num, name, unit string
}

// meterTable holds the meter definitions and the values OctoDeck uses. It
// is read by the UDP goroutine.
type meterTable struct {
	mu     sync.Mutex
	defs   map[uint16]meterDef
	fwdW   float64
	swr    float64
	paTemp float64
	alc    float64
	hasALC bool
	// Amplifier (PGXL) meters, matched by the amplifier's handle.
	ampHandle string
	ampSeen   bool
	ampFwdW   float64
	ampSWR    float64
	ampDrvW   float64
	ampTemp   float64
	ampCur    float64
	seen      bool
	swrHigh   time.Time // first sample of a high SWR in a row, zero = none
	emitted   time.Time
	buf       []flex.MeterValue
}

const (
	rigEmitEvery = 125 * time.Millisecond // smooth LED bars
	swrHoldTime  = time.Second
	swrMinWatts  = 3 // below this the SWR reading is unreliable
)

// applyMeterStatus records "meter 1.src=TX-#1.num=1#1.nam=FWDPWR#…" and
// "meter 7 removed".
func (m *meterTable) applyMeterStatus(body string) bool {
	rest, ok := strings.CutPrefix(body, "meter ")
	if !ok {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.defs == nil {
		m.defs = map[uint16]meterDef{}
	}
	if f := strings.Fields(rest); len(f) >= 2 && f[1] == "removed" {
		if id, err := strconv.ParseUint(f[0], 10, 16); err == nil {
			delete(m.defs, uint16(id))
		}
		return true
	}
	for _, tok := range strings.Split(rest, "#") {
		dot := strings.IndexByte(tok, '.')
		eq := strings.IndexByte(tok, '=')
		if dot < 0 || eq < dot {
			continue
		}
		id, err := strconv.ParseUint(strings.TrimSpace(tok[:dot]), 10, 16)
		if err != nil {
			continue
		}
		d := m.defs[uint16(id)]
		switch tok[dot+1 : eq] {
		case "src":
			d.src = tok[eq+1:]
		case "num":
			d.num = tok[eq+1:]
		case "nam":
			d.name = tok[eq+1:]
		case "unit":
			d.unit = tok[eq+1:]
		}
		m.defs[uint16(id)] = d
	}
	return true
}

// meterScale converts a raw meter value by its unit (FlexLib scaling).
func meterScale(unit string, raw int16) float64 {
	switch strings.ToLower(unit) {
	case "dbm", "db", "dbfs", "swr":
		return float64(raw) / 128
	case "volts", "amps":
		return float64(raw) / 256
	case "degc", "degf":
		return float64(raw) / 64
	}
	return float64(raw)
}

// dBmToWatts converts a forward power reading; 0 dBm means no carrier.
func dBmToWatts(dbm float64) float64 {
	w := math.Pow(10, dbm/10) / 1000
	if w < 0.01 {
		return 0
	}
	return w
}

// update applies meter values; it reports whether the state should be
// emitted now.
func (m *meterTable) update(vals []flex.MeterValue, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, v := range vals {
		d, ok := m.defs[v.ID]
		if !ok {
			continue
		}
		x := meterScale(d.unit, v.Raw)
		if d.src == "AMP" {
			// Only the power amplifier's meters; the tuner (TGXL) reports
			// FWD and RL too.
			if m.ampHandle != "" && handleKey(d.num) == m.ampHandle {
				m.applyAmpMeter(d, x)
			}
			continue
		}
		switch d.name {
		case "FWDPWR":
			if strings.EqualFold(d.unit, "watts") {
				m.fwdW = x
			} else {
				m.fwdW = dBmToWatts(x)
			}
			m.seen = true
		case "SWR":
			m.swr = x
			m.seen = true
		case "ALC":
			if strings.EqualFold(d.unit, "percent") {
				x = -20 * (1 - min(1, max(0, x/100)))
			}
			m.alc = x
			m.hasALC = true
		case "PATEMP":
			if strings.EqualFold(d.unit, "degF") {
				x = (x - 32) * 5 / 9
			}
			m.paTemp = x
			m.seen = true
		}
	}
	if now.Sub(m.emitted) < rigEmitEvery {
		return false
	}
	m.emitted = now
	return true
}

// applyAmpMeter stores an amplifier meter value (FlexLib/PGXL: FWD and
// DRV in dBm, RL return loss in dB, TEMP in °C, ID drain current in A).
// m.mu must be held.
func (m *meterTable) applyAmpMeter(d meterDef, x float64) {
	switch d.name {
	case "FWD":
		m.ampFwdW = dBmToWatts(x)
	case "RL":
		m.ampSWR = returnLossToSWR(x)
	case "DRV":
		m.ampDrvW = dBmToWatts(x)
	case "TEMP":
		m.ampTemp = x
	case "ID":
		m.ampCur = x
	default:
		return
	}
	m.ampSeen = true
}

// returnLossToSWR converts a return loss in dB to SWR.
func returnLossToSWR(rl float64) float64 {
	if rl >= 60 {
		return 1
	}
	rho := math.Pow(10, -rl/20)
	if rho >= 0.999 {
		return 99.9
	}
	return (1 + rho) / (1 - rho)
}

// swrTrip reports whether a high SWR has lasted long enough to stop the
// transmission. transmitting: the radio sends OctoDeck's signal (not Tune).
func (m *meterTable) swrTrip(maxSWR float64, transmitting bool, now time.Time) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	high := m.fwdW >= swrMinWatts && m.swr > maxSWR
	if m.ampSeen && m.ampFwdW >= swrMinWatts && m.ampSWR > maxSWR {
		high = true // at the amplifier's output
	}
	if maxSWR <= 0 || !transmitting || !high {
		m.swrHigh = time.Time{}
		return false
	}
	if m.swrHigh.IsZero() {
		m.swrHigh = now
		return false
	}
	if now.Sub(m.swrHigh) < swrHoldTime {
		return false
	}
	m.swrHigh = time.Time{}
	return true
}

// handleMeters processes a meter packet (UDP goroutine).
func (s *Service) handleMeters(p flex.VitaPacket) {
	m := &s.meters
	m.mu.Lock()
	vals, _ := p.MeterValues(m.buf[:0])
	m.buf = vals
	m.mu.Unlock()
	now := time.Now()
	emit := m.update(vals, now)

	s.mu.Lock()
	maxSWR := s.cfg.TX.MaxSWR
	sending := s.transmit["tune"] != "1" &&
		(strings.EqualFold(s.interlock["state"], "TRANSMITTING") || (s.tx != nil && s.tx.state.Transmitting))
	s.mu.Unlock()
	if m.swrTrip(maxSWR, sending, now) {
		m.mu.Lock()
		swr := m.swr
		m.mu.Unlock()
		s.logf("SWR %.1f above %.1f – transmission stopped", swr, maxSWR)
		go func() {
			s.stopSeq()
			s.haltTX()
		}()
		emit = true
	}
	if emit {
		s.emitRig()
	}
}

// RigState returns the current TX state.
func (s *Service) RigState() RigState {
	s.mu.Lock()
	st := RigState{
		RFPower:    atoiDef(s.transmit["rfpower"], 0),
		TunePower:  atoiDef(s.transmit["tunepower"], 0),
		Tune:       s.transmit["tune"] == "1",
		ATU:        s.atu["status"] != "",
		ATUStatus:  s.atu["status"],
		ATUEnabled: s.atu["atu_enabled"] == "1",
		Interlock:  strings.ToUpper(s.interlock["state"]),
		TXAllowed:  s.interlock["tx_allowed"] == "1",
		Reason:     s.interlock["reason"],
	}
	if h, a := s.ampLocked(); h != "" {
		st.Amp = AmpState{Present: true, Model: a["model"], State: strings.ToUpper(a["state"])}
		st.Amp.Operate = ampOperating(st.Amp.State)
	}
	s.mu.Unlock()
	m := &s.meters
	m.mu.Lock()
	st.Meters = m.seen
	st.FwdW = m.fwdW
	st.SWR = m.swr
	st.PATempC = m.paTemp
	st.ALC = m.alc
	st.HasALC = m.hasALC
	if st.Amp.Present {
		st.Amp.Meters = m.ampSeen
		st.Amp.FwdW = m.ampFwdW
		st.Amp.SWR = m.ampSWR
		st.Amp.DriveW = m.ampDrvW
		st.Amp.TempC = m.ampTemp
		st.Amp.CurrentA = m.ampCur
	}
	m.mu.Unlock()
	return st
}

func (s *Service) emitRig() {
	st := s.RigState()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventRigState, st)
}

func atoiDef(v string, def int) int {
	if n, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
		return n
	}
	return def
}

// applyRigStatusLocked records "atu …", "interlock …" and pan status; it
// reports whether the rig state changed. s.mu must be held.
func (s *Service) applyRigStatusLocked(body string) bool {
	obj, kv := flex.ParseStatus(body)
	if len(obj) == 0 {
		return false
	}
	switch {
	case obj[0] == "atu" && len(obj) == 1:
		for k, v := range kv {
			s.atu[k] = v
		}
		return true
	case obj[0] == "interlock" && len(obj) == 1:
		for k, v := range kv {
			s.interlock[k] = v
		}
		return true
	case obj[0] == "transmit" && len(obj) == 1:
		return true // values stored by forwardStatus
	case obj[0] == "amplifier" && len(obj) >= 2:
		h := handleKey(obj[1])
		if (len(obj) >= 3 && obj[2] == "removed") || kv["removed"] != "" {
			delete(s.amps, h)
		} else if h != "00000000" {
			a := s.amps[h]
			if a == nil {
				a = map[string]string{}
				s.amps[h] = a
			}
			for k, v := range kv {
				a[k] = v
			}
		}
		amp, _ := s.ampLocked()
		s.meters.mu.Lock()
		if s.meters.ampHandle != amp {
			s.meters.ampHandle = amp
			s.meters.ampSeen = false
		}
		s.meters.mu.Unlock()
		return true
	case obj[0] == "display" && len(obj) >= 3 && obj[1] == "waterfall":
		w := s.waterfalls[obj[2]]
		if w == nil {
			w = map[string]string{}
			s.waterfalls[obj[2]] = w
		}
		for k, v := range kv {
			w[k] = v
		}
	case obj[0] == "display" && len(obj) >= 3 && obj[1] == "pan":
		p := s.pans[obj[2]]
		if p == nil {
			p = map[string]string{}
			s.pans[obj[2]] = p
		}
		for k, v := range kv {
			p[k] = v
		}
	}
	return false
}

// rigCmd sends a command to the radio.
func (s *Service) rigCmd(command string) error {
	s.mu.Lock()
	c := s.radio
	s.mu.Unlock()
	if c == nil {
		return errors.New("not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := cmd(ctx, c, command)
	return err
}

func clampPct(p int) int {
	return max(0, min(100, p))
}

// SetRFPower sets the TX power in percent (radio setting for the band).
func (s *Service) SetRFPower(pct int) error {
	return s.rigCmd(fmt.Sprintf("transmit set rfpower=%d", clampPct(pct)))
}

// SetTunePower sets the power for Tune in percent.
func (s *Service) SetTunePower(pct int) error {
	return s.rigCmd(fmt.Sprintf("transmit set tunepower=%d", clampPct(pct)))
}

// Tune switches the tune carrier on or off. A running OctoDeck
// transmission is stopped first; Tune ends by itself after TX.TuneSec.
func (s *Service) Tune(on bool) error {
	if on {
		s.stopSeq()
		s.haltTX()
	}
	if err := s.rigCmd(fmt.Sprintf("transmit tune %d", boolInt(on))); err != nil {
		return err
	}
	s.mu.Lock()
	if s.tuneT != nil {
		s.tuneT.Stop()
		s.tuneT = nil
	}
	if sec := s.cfg.TX.TuneSec; on && sec > 0 {
		s.tuneT = time.AfterFunc(time.Duration(sec)*time.Second, func() {
			if err := s.rigCmd("transmit tune 0"); err == nil {
				s.logf("Tune off after %d s", sec)
			}
		})
	}
	s.mu.Unlock()
	return nil
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// ATUStart starts a tuning cycle of the radio's ATU.
func (s *Service) ATUStart() error { return s.rigCmd("atu start") }

// ATUBypass takes the ATU out of line.
func (s *Service) ATUBypass() error { return s.rigCmd("atu bypass") }

// SetRXAntenna sets the RX antenna of a slice.
func (s *Service) SetRXAntenna(letter, ant string) error {
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	if !contains(sl.RxAntList, ant) {
		return fmt.Errorf("unknown RX antenna %q", ant)
	}
	return s.rigCmd(fmt.Sprintf("slice set %d rxant=%s", sl.Index, ant))
}

// SetTXAntenna sets the TX antenna of a slice.
func (s *Service) SetTXAntenna(letter, ant string) error {
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	if !contains(sl.TxAntList, ant) {
		return fmt.Errorf("unknown TX antenna %q", ant)
	}
	return s.rigCmd(fmt.Sprintf("slice set %d txant=%s", sl.Index, ant))
}

// SetAGC sets the AGC of a slice: off, slow, med or fast.
func (s *Service) SetAGC(letter, mode string) error {
	mode = strings.ToLower(mode)
	if !contains([]string{"off", "slow", "med", "fast"}, mode) {
		return fmt.Errorf("unknown AGC mode %q", mode)
	}
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	return s.rigCmd(fmt.Sprintf("slice set %d agc_mode=%s", sl.Index, mode))
}

// RFGain is the preamp/attenuator setting of a slice's panadapter.
type RFGain struct {
	Low   int `json:"low"`
	High  int `json:"high"`
	Step  int `json:"step"`
	Value int `json:"value"`
}

// RFGainInfo returns the RF gain range and value of the slice's
// panadapter ("display pan rfgain_info": "low,high,step").
func (s *Service) RFGainInfo(letter string) (RFGain, error) {
	sl, ok := s.sliceByLetter(letter)
	if !ok || sl.Pan == "" {
		return RFGain{}, fmt.Errorf("slice %s has no panadapter", letter)
	}
	s.mu.Lock()
	c := s.radio
	cur := atoiDef(s.pans[sl.Pan]["rfgain"], 0)
	s.mu.Unlock()
	if c == nil {
		return RFGain{}, errors.New("not connected")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	text, err := cmd(ctx, c, "display pan rfgain_info "+sl.Pan)
	if err != nil {
		return RFGain{}, err
	}
	g, ok := parseRFGainInfo(text)
	if !ok {
		return RFGain{}, fmt.Errorf("rfgain_info: unexpected answer %q", text)
	}
	g.Value = cur
	return g, nil
}

func parseRFGainInfo(text string) (RFGain, bool) {
	p := strings.Split(strings.TrimSpace(text), ",")
	if len(p) < 3 {
		return RFGain{}, false
	}
	lo, e1 := strconv.Atoi(strings.TrimSpace(p[0]))
	hi, e2 := strconv.Atoi(strings.TrimSpace(p[1]))
	st, e3 := strconv.Atoi(strings.TrimSpace(p[2]))
	if e1 != nil || e2 != nil || e3 != nil || lo > hi || st <= 0 {
		return RFGain{}, false
	}
	return RFGain{Low: lo, High: hi, Step: st}, true
}

// SetRFGain sets the preamp/attenuator of the slice's panadapter in dB.
func (s *Service) SetRFGain(letter string, gain int) error {
	sl, ok := s.sliceByLetter(letter)
	if !ok || sl.Pan == "" {
		return fmt.Errorf("slice %s has no panadapter", letter)
	}
	return s.rigCmd(fmt.Sprintf("display pan set %s rfgain=%d", sl.Pan, gain))
}

func contains(list []string, v string) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// SetTXSlice makes a slice the radio's TX slice, e.g. to tune before
// transmitting. If OctoDeck's TX is on another slice, it moves along when
// the new slice is decoding in DIGU; otherwise OctoDeck's TX is switched
// off, because it would no longer reach the radio.
func (s *Service) SetTXSlice(letter string) error {
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	s.mu.Lock()
	txOn := s.tx != nil
	txOther := txOn && s.tx.letter != letter
	decoding := s.rx[sl.Index] != nil
	s.mu.Unlock()
	if txOther {
		if decoding && sl.Mode == "DIGU" {
			return s.EnableTX(letter)
		}
		s.DisableTX()
	}
	if txOn && !txOther {
		return nil // already OctoDeck's TX slice
	}
	return s.rigCmd(fmt.Sprintf("slice set %d tx=1", sl.Index))
}

// waterfallOfLocked returns the waterfall belonging to a panadapter.
// s.mu must be held.
func (s *Service) waterfallOfLocked(pan string) string {
	for id, w := range s.waterfalls {
		if strings.EqualFold(w["panadapter"], pan) {
			return id
		}
	}
	return ""
}

// ampLocked returns the handle (normalized) and status of the power
// amplifier; the Tuner Genius XL also reports as "amplifier" and is
// skipped. s.mu must be held.
func (s *Service) ampLocked() (string, map[string]string) {
	best := ""
	for h, a := range s.amps {
		if a["model"] == "" || strings.EqualFold(a["model"], "TunerGeniusXL") {
			continue
		}
		if best == "" || h < best {
			best = h
		}
	}
	if best == "" {
		return "", nil
	}
	return best, s.amps[best]
}

// ampOperating: IDLE, OPERATE and TRANSMIT… are operate; STANDBY, FAULT
// and the rest are not (FlexLib).
func ampOperating(state string) bool {
	return state == "IDLE" || state == "OPERATE" || strings.HasPrefix(state, "TRANSMIT")
}

// SetAmpOperate switches the power amplifier between operate and standby
// (relayed by the radio: "amplifier set <handle> operate=0|1").
func (s *Service) SetAmpOperate(on bool) error {
	s.mu.Lock()
	h, _ := s.ampLocked()
	s.mu.Unlock()
	if h == "" {
		return errors.New("no amplifier")
	}
	return s.rigCmd(fmt.Sprintf("amplifier set 0x%s operate=%d", h, boolInt(on)))
}
