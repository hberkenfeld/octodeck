package app

import (
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// EventQSOLogged carries a QSOLogEntry after a completed QSO.
const EventQSOLogged = "qso:logged"

// QSOLogEntry reports a completed QSO and whether Wavelog accepted it.
type QSOLogEntry struct {
	Call      string `json:"call"`
	Grid      string `json:"grid"`
	Mode      string `json:"mode"`
	Band      string `json:"band"`
	RSTSent   string `json:"rstSent"`
	RSTRcvd   string `json:"rstRcvd"`
	TimeOff   string `json:"timeOff"`
	Logged    bool   `json:"logged"`    // sent to Wavelog successfully
	Duplicate bool   `json:"duplicate"` // same QSO completed again shortly after; not logged again
	Error     string `json:"error"`
}

// dupWindow is how long a logged QSO (call, band, mode) blocks logging the
// same QSO again.
const dupWindow = 15 * time.Minute

// recentlyLogged reports whether call/band/mode was logged within dupWindow
// before t, and otherwise records it.
func (s *Service) recentlyLogged(call, band, mode string, t time.Time) bool {
	key := strings.ToUpper(call) + "|" + band + "|" + strings.ToUpper(mode)
	s.adifMu.Lock()
	defer s.adifMu.Unlock()
	if s.recentLog == nil {
		s.recentLog = map[string]time.Time{}
	}
	if last, ok := s.recentLog[key]; ok && t.Sub(last) < dupWindow && t.Sub(last) >= -dupWindow {
		return true
	}
	s.recentLog[key] = t
	return false
}

// seqState is the auto-sequence of the TX slice. Guarded by Service.seqMu.
type seqState struct {
	q      *qso.Seq
	letter string
	freqHz float64
	parity string   // TX period of a CQ ("even"/"odd"), for resuming
	aux    *qso.Seq // second QSO (multi-answer), nil when none
}

func (s *Service) newSeq(mode decoder.Mode) (*qso.Seq, error) {
	st := s.GetConfig().Station
	if strings.TrimSpace(st.Callsign) == "" {
		return nil, errors.New("own callsign is not set")
	}
	q := &qso.Seq{MyCall: strings.ToUpper(st.Callsign), MyGrid: st.Grid, Mode: mode}
	s.configureQueue(q)
	s.applyContest(q)
	return q, nil
}

// configureQueue applies the caller-queue settings to a sequence.
func (s *Service) configureQueue(q *qso.Seq) {
	cfg := s.GetConfig()
	q.Rule = qso.AnswerRule(cfg.TX.AnswerRule)
	q.QueueMax = cfg.TX.QueueMax
	if q.QueueMax > 3 {
		q.QueueMax = 3
	}
	q.QueueExpiry = time.Duration(cfg.TX.QueueExpiryMin) * time.Minute
	q.Blocked = func(call string) bool {
		if s.isBlocked(call) {
			return true
		}
		// Contest: callers already worked on this band count no points.
		return !s.GetConfig().Contest.AnswerDupes && s.contestIsDupe(call, s.txBand())
	}
	q.Special = cfg.TX.SpecialMessages
	s.mu.Lock()
	q.CQTarget = s.cqTarget
	s.mu.Unlock()
	q.Fits = s.fitsCQTarget
	myLat, myLon, myOK := qso.GridLatLon(cfg.Station.Grid)
	q.Distance = func(call, grid string) float64 {
		if !myOK {
			return 0
		}
		if lat, lon, ok := qso.GridLatLon(grid); ok {
			return qso.DistanceKm(myLat, myLon, lat, lon)
		}
		// No locator (direct report): use the DXCC entity's position.
		if db := s.cty.Load(); db != nil {
			if e, ok := db.Lookup(call); ok {
				return qso.DistanceKm(myLat, myLon, e.Lat, e.Lon)
			}
		}
		return 0
	}
}

// SetAnswerRule sets which caller is worked first ("first", "distance",
// "strongest"), saves it and applies it to a running CQ.
func (s *Service) SetAnswerRule(rule string) error {
	switch qso.AnswerRule(rule) {
	case qso.AnswerFirst, qso.AnswerDistance, qso.AnswerStrongest:
	default:
		return fmt.Errorf("unknown answer rule %q", rule)
	}
	cfg := s.GetConfig()
	cfg.TX.AnswerRule = rule
	if err := s.SaveConfig(cfg); err != nil {
		return err
	}
	s.seqMu.Lock()
	if s.seq != nil {
		s.seq.q.Rule = qso.AnswerRule(rule)
	}
	s.seqMu.Unlock()
	s.updateSeqState()
	return nil
}

// QueueRemove takes a caller out of the queue.
func (s *Service) QueueRemove(call string) {
	s.seqMu.Lock()
	if s.seq != nil {
		s.seq.q.RemoveCaller(call)
	}
	s.seqMu.Unlock()
	s.updateSeqState()
}

// QueuePromote makes a queued caller the next one to be worked.
func (s *Service) QueuePromote(call string) error {
	s.seqMu.Lock()
	ok := s.seq != nil && s.seq.q.PromoteCaller(call)
	s.seqMu.Unlock()
	if !ok {
		return fmt.Errorf("%s is not in the queue", call)
	}
	s.updateSeqState()
	return nil
}

func oppositeParity(m decoder.Mode, slot time.Time) string {
	slot = slot.UTC()
	day := time.Date(slot.Year(), slot.Month(), slot.Day(), 0, 0, 0, 0, time.UTC)
	if int64(slot.Sub(day)/m.Period())%2 == 0 {
		return "odd"
	}
	return "even"
}

// Answer starts an auto-sequenced QSO with the station of a decoded
// message (double-click). TX must be enabled on the decode's slice.
func (s *Service) Answer(d decoder.Decode, freqHz float64) error {
	t, _, mode, err := s.txMode()
	if err != nil {
		return err
	}
	if t.letter != d.Slice {
		return fmt.Errorf("TX is enabled on slice %s, not %s", t.letter, d.Slice)
	}
	// Checked here from the message itself, so no way of answering skips it.
	if p, ok := qso.Parse(d.Message); ok && s.isBlocked(p.From) {
		return fmt.Errorf("%s is on the block list; not answering", p.From)
	}
	if s.notForMe(d.Message) {
		return fmt.Errorf("%q is directed at other stations (we are in %s); not answering", d.Message, s.myContinent())
	}
	q, err := s.newSeq(mode)
	if err != nil {
		return err
	}
	if d.Mode == "" {
		d.Mode = mode
	}
	// Fox/Hound: a station seen sending DXpedition messages (or listed as
	// Fox/Hound) is called as a Hound.
	if p, ok := qso.Parse(d.Message); ok {
		q.Hound = s.isFox(p.From)
	}
	// A new QSO (answer to a CQ or a 73/RR73, not a message to us) starts
	// on a free frequency of our period, as a CQ does. A Hound calls above
	// 1000 Hz (the Fox ignores calls below).
	lo, hi := float64(minTXHz), 2800.0
	if q.Hound {
		lo = houndMinHz
		if freqHz < houndMinHz {
			freqHz = 1500
		}
	}
	cfgTX := s.GetConfig().TX
	if p, ok := qso.Parse(d.Message); ok && !strings.EqualFold(p.To, q.MyCall) && !cfgTX.HoldFreq && (cfgTX.AutoFreeAnswer || q.Hound) {
		if f, err := s.freeFrequencyIn(d.Slice, oppositeParity(mode, d.Slot), lo, hi); err == nil {
			freqHz = f
		} else {
			s.emit(EventRadioStatus, "answer: "+err.Error()+"; keeping "+fmt.Sprintf("%.0f Hz", freqHz))
		}
	}
	// Calling CQ on this slice: answering a station (a caller or anyone
	// else) interrupts the CQ only for that QSO; afterwards CQ goes on
	// until HALT, the CQ button or the TX watchdog ends it.
	s.seqMu.Lock()
	wasCQ := s.seq != nil && s.seq.letter == d.Slice && s.seq.q.CQMode()
	keepTarget := ""
	if wasCQ {
		keepTarget = s.seq.q.CQTarget
	}
	s.seqMu.Unlock()
	a, err := q.Answer(d, s.clock())
	if err != nil {
		return err
	}
	if wasCQ {
		q.KeepCQ()
		q.CQTarget = keepTarget
	}
	sq := &seqState{q: q, letter: d.Slice, freqHz: freqHz}
	s.seqMu.Lock()
	s.seq = sq
	s.seqMu.Unlock()
	if a.Log != nil {
		// Double-click on a final message (e.g. "ME DX RR73") completes the QSO.
		go s.logCompleted(sq, sq.freqHz, *a.Log)
	}
	if err := s.startTX(a.Message, freqHz, oppositeParity(mode, d.Slot)); err != nil {
		s.stopSeq()
		return err
	}
	s.updateSeqState()
	return nil
}

// CallCQ calls CQ in the given period and answers callers automatically.
// With the "auto free frequency" setting, it first moves freqHz to the
// widest free gap of that period on the TX slice (if occupancy data exists).
func (s *Service) CallCQ(freqHz float64, parity string) error {
	t, _, mode, err := s.txMode()
	if err != nil {
		return err
	}
	if cfg := s.GetConfig().TX; cfg.AutoFreeCQ && !cfg.HoldFreq {
		if f, err := s.FreeFrequency(t.letter, parity); err == nil {
			freqHz = f
		} else {
			s.emit(EventRadioStatus, "CQ: "+err.Error()+"; keeping "+fmt.Sprintf("%.0f Hz", freqHz))
		}
	}
	q, err := s.newSeq(mode)
	if err != nil {
		return err
	}
	msg := q.StartCQ()
	s.seqMu.Lock()
	s.seq = &seqState{q: q, letter: t.letter, freqHz: freqHz, parity: parity}
	s.seqMu.Unlock()
	if err := s.startTX(msg, freqHz, parity); err != nil {
		s.stopSeq()
		return err
	}
	s.updateSeqState()
	return nil
}

func (s *Service) stopSeq() {
	s.seqMu.Lock()
	had := s.seq != nil
	hadAux := had && s.seq.aux != nil
	s.seq = nil
	s.seqMu.Unlock()
	if hadAux {
		// The second QSO (multi-answer) ends with the sequence.
		_ = s.setTXMessage2("")
	}
	if had {
		s.updateSeqState()
		s.huntQSOEnded()
	}
}

// updateSeqState copies the sequence state into the TX state for the UI.
func (s *Service) updateSeqState() {
	state, dx, dx2, cq := string(qso.Idle), "", "", false
	var queue []qso.Caller
	s.seqMu.Lock()
	if s.seq != nil {
		state, dx, cq = string(s.seq.q.State), s.seq.q.DXCall, s.seq.q.CQMode()
		queue = append(queue, s.seq.q.Queue...)
		if s.seq.aux != nil {
			dx2 = s.seq.aux.DXCall
		}
	}
	s.seqMu.Unlock()
	multi := s.multiActive()
	s.mu.Lock()
	if s.tx != nil {
		s.tx.state.QSOState, s.tx.state.DXCall, s.tx.state.CQ = state, dx, cq
		s.tx.state.Queue = queue
		s.tx.state.DXCall2, s.tx.state.Multi = dx2, multi
	}
	s.mu.Unlock()
	s.emitTX()
}

// seqOn reports whether an auto-sequence runs on the slice.
func (s *Service) seqOn(letter string) bool {
	s.seqMu.Lock()
	defer s.seqMu.Unlock()
	return s.seq != nil && s.seq.letter == letter && s.seq.q.State != qso.Idle
}

// seqOnDecodes feeds the decodes of the TX slice into the auto-sequence.
func (s *Service) seqOnDecodes(letter string, decodes []decoder.Decode) {
	multiOK := s.multiAllowed() == nil
	now := s.clock()
	s.seqMu.Lock()
	sq := s.seq
	var a, a2 qso.Action
	var aux *qso.Seq
	if sq != nil && sq.letter == letter {
		a = sq.q.OnDecodes(decodes, now)
		if sq.aux != nil {
			aux = sq.aux
			a2 = aux.OnDecodes(decodes, now)
		} else if multiOK {
			if x, act, ok := sq.q.TakeSecond(now); ok {
				sq.aux, aux, a2 = x, x, act
			}
		}
	}
	s.seqMu.Unlock()
	if sq == nil || sq.letter != letter {
		return
	}
	s.applySeq(sq, a, false)
	if aux != nil {
		s.applyAux(sq, aux, a2)
	}
}

// applyAux carries out an action of the second QSO (multi-answer).
func (s *Service) applyAux(sq *seqState, aux *qso.Seq, a qso.Action) {
	if a.Log != nil {
		s.mu.Lock()
		f := sq.freqHz
		if s.tx != nil && s.tx.audio2 > 0 {
			f += s.tx.audio2 - s.tx.audioHz
		}
		s.mu.Unlock()
		go s.logCompleted(sq, f, *a.Log)
	}
	if a.Message != "" {
		if err := s.setTXMessage2(a.Message); err != nil {
			s.emit(EventRadioStatus, "multi-answer: "+err.Error())
		}
	}
	if a.Stop {
		s.seqMu.Lock()
		if sq.aux == aux {
			sq.aux = nil
			sq.q.Other = ""
		}
		s.seqMu.Unlock()
		if err := s.setTXMessage2(""); err != nil {
			s.emit(EventRadioStatus, "multi-answer: "+err.Error())
		}
	}
	s.updateSeqState()
}

// afterTransmit is called by the TX loop after each transmission. It
// returns true if transmitting should stop. stale means the slot went out
// with an older message than the sequence now wants; it is not counted.
func (s *Service) afterTransmit(t *txCtl, gen int, stale, stale2 bool) bool {
	s.seqMu.Lock()
	sq := s.seq
	var a, a2 qso.Action
	var aux *qso.Seq
	if sq != nil && sq.aux != nil && !stale2 {
		aux = sq.aux
		a2 = aux.OnTransmitted()
	}
	if stale {
		s.seqMu.Unlock()
		if aux != nil {
			s.applyAux(sq, aux, a2)
		}
		return false
	}
	if sq != nil {
		sq.q.GaveUp = ""
		a = sq.q.OnTransmitted()
		if g := sq.q.GaveUp; g != "" && !sq.q.CQMode() {
			s.lateMu.Lock()
			s.late = lateReply{call: g, letter: sq.letter, freqHz: sq.freqHz, at: s.clock()}
			s.lateMu.Unlock()
		}
	}
	s.seqMu.Unlock()
	if sq == nil {
		return false
	}
	if aux != nil {
		s.applyAux(sq, aux, a2)
	}
	s.applySeq(sq, a, true)
	return a.Stop
}

func (s *Service) applySeq(sq *seqState, a qso.Action, fromTXLoop bool) {
	if a.Log != nil {
		go s.logCompleted(sq, sq.freqHz, *a.Log)
	}
	if a.FreqHz > 0 {
		// Hound: the R-report goes out where the Fox called us.
		if err := s.setTXFreq(a.FreqHz); err != nil {
			s.emit(EventRadioStatus, "auto-sequence: "+err.Error())
		} else {
			s.seqMu.Lock()
			sq.freqHz = a.FreqHz // logged where the QSO ended
			s.seqMu.Unlock()
		}
	}
	if a.Message != "" {
		if err := s.setTXMessage(a.Message); err != nil {
			s.emit(EventRadioStatus, "auto-sequence: "+err.Error())
		}
	}
	if a.Stop {
		s.stopSeq()
		if !fromTXLoop {
			s.haltTX()
		}
	}
	s.updateSeqState()
}

func (s *Service) logCompleted(sq *seqState, freqHz float64, l qso.Logged) {
	s.mu.Lock()
	var dial float64
	if s.tx != nil {
		dial = s.slices[s.tx.index].FreqMHz
	}
	emit := s.emit
	s.mu.Unlock()

	freq := int64(math.Round(dial*1e6 + freqHz))
	entry := QSOLogEntry{
		Call: l.Call, Grid: l.Grid, Mode: string(l.Mode), Band: wavelog.BandForHz(freq),
		RSTSent: l.RSTSent, RSTRcvd: l.RSTRcvd, TimeOff: l.TimeOff.UTC().Format(time.RFC3339),
	}
	q := wavelog.QSO{
		Call: l.Call, Gridsquare: l.Grid, Mode: string(l.Mode), FreqHz: freq,
		TimeOn: l.TimeOn, TimeOff: l.TimeOff, RSTSent: l.RSTSent, RSTRcvd: l.RSTRcvd,
	}
	// The DX may miss our RR73 and send the R-report again; we answer with
	// RR73 again, but the QSO must not be logged twice.
	if s.recentlyLogged(l.Call, entry.Band, string(l.Mode), l.TimeOff) {
		entry.Duplicate = true
		emit(EventQSOLogged, entry)
		return
	}
	// Every QSO is also kept in a local ADIF file, so none is lost if
	// Wavelog is unreachable or rejects it.
	s.contestLogged(l, &q)
	if err := s.appendADIF(q); err != nil {
		emit(EventRadioStatus, "local ADIF log: "+err.Error())
	}
	s.publishPeerQSO(l, q, entry.Band)
	s.addWorked(l.Call, entry.Band, string(l.Mode))
	s.huntLogged(l.Call)
	go s.sendUDPLog(q)
	if s.GetConfig().Wavelog.URL == "" {
		entry.Error = "Wavelog is not configured"
	} else {
		err := s.LogQSO(q)
		if err != nil {
			entry.Error = err.Error()
		} else {
			entry.Logged = true
		}
	}
	emit(EventQSOLogged, entry)
}

// appendADIF adds a QSO to octodeck.adi in the settings directory.
func (s *Service) appendADIF(q wavelog.QSO) error {
	cfg := s.GetConfig()
	if q.StationCallsign == "" {
		q.StationCallsign = cfg.Station.Callsign
	}
	if q.Operator == "" {
		q.Operator = cfg.Station.Operator
	}
	if q.MyGridsquare == "" {
		q.MyGridsquare = cfg.Station.Grid
	}
	path := filepath.Join(filepath.Dir(s.configPath), "octodeck.adi")
	s.adifMu.Lock()
	defer s.adifMu.Unlock()
	_, statErr := os.Stat(path)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if os.IsNotExist(statErr) {
		if _, err := f.WriteString("OctoDeck ADIF log\n<adif_ver:5>3.1.4 <programid:8>OctoDeck <eoh>\n"); err != nil {
			return err
		}
	}
	_, err = f.WriteString(q.ADIF() + "\n")
	return err
}

// lateReply remembers the station a search-and-pounce call gave up on.
type lateReply struct {
	call   string
	letter string
	freqHz float64
	at     time.Time
}

// lateReplyWindow is how long after giving up a late answer is picked up.
const lateReplyWindow = 3 * time.Minute

// pickUpLateReply continues a QSO when the station we gave up on answers
// after all, unless another QSO runs or is being started.
func (s *Service) pickUpLateReply(letter string, res []decoder.Decode) {
	s.lateMu.Lock()
	l := s.late
	s.lateMu.Unlock()
	if l.call == "" || l.letter != letter || s.clock().Sub(l.at) > lateReplyWindow {
		return
	}
	me := strings.ToUpper(s.GetConfig().Station.Callsign)
	for _, d := range res {
		p, ok := qso.Parse(d.Message)
		if !ok || p.CQ || p.To != me || p.From != l.call {
			continue
		}
		if s.qsoBusy() {
			return
		}
		s.lateMu.Lock()
		s.late = lateReply{}
		s.lateMu.Unlock()
		if st := s.TXState(); !st.Enabled || st.Slice != letter {
			if err := s.EnableTX(letter); err != nil {
				s.emit(EventRadioStatus, "late answer from "+l.call+": "+err.Error())
				return
			}
		}
		if err := s.Answer(d, l.freqHz); err != nil {
			s.emit(EventRadioStatus, "late answer from "+l.call+": "+err.Error())
		}
		return
	}
}

// forgetLateReply drops a remembered call (HALT).
func (s *Service) forgetLateReply() {
	s.lateMu.Lock()
	s.late = lateReply{}
	s.lateMu.Unlock()
}

// SetHoldFreq switches "Hold TX frequency" on or off and saves it.
func (s *Service) SetHoldFreq(on bool) error {
	cfg := s.GetConfig()
	cfg.TX.HoldFreq = on
	return s.SaveConfig(cfg)
}

// SetTheme sets the UI theme ("dark", "light" or "system") and saves it.
func (s *Service) SetTheme(theme string) error {
	switch theme {
	case "dark", "light", "system":
	default:
		return fmt.Errorf("unknown theme %q", theme)
	}
	cfg := s.GetConfig()
	cfg.Display.Theme = theme
	return s.SaveConfig(cfg)
}
