package app

import (
	"fmt"
	"sort"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
)

// Automatic reconnect: when the connection to the radio is lost without
// the user closing it (DSL reconnect at night, VPN or SmartLink drop,
// radio reboot), OctoDeck tries again for a few minutes and then resumes
// what ran before: decoding on the same slices, TX on the same slice, a
// CQ (on the same frequency and period) and hunting. A QSO that was in
// progress is not resumed; a CQ run starts again with CQ.

const (
	defaultReconnectMin = 5
	reconnectEvery      = 15 * time.Second // between attempts
	resumeWait          = 30 * time.Second // for the slices after reconnecting
)

// reconnectFirst is the wait before the first attempt (shorter in tests).
var reconnectFirst = 5 * time.Second

// resumeState is what ran when the connection was lost.
type resumeState struct {
	decode   map[string]decoder.Mode // slice letter → mode
	txLetter string
	cq       bool
	cqFreq   float64
	cqParity string
	cqLetter string
	hunt     bool
	reasons  []string
}

func (r resumeState) empty() bool {
	return len(r.decode) == 0 && r.txLetter == "" && !r.cq && !r.hunt
}

// resumeSnapshot reads the sequence and hunting (not under s.mu: the lock
// order is seqMu before mu).
func (s *Service) resumeSnapshot() resumeState {
	var r resumeState
	s.seqMu.Lock()
	if q := s.seq; q != nil && q.q.CQMode() && q.parity != "" {
		r.cq, r.cqFreq, r.cqParity, r.cqLetter = true, q.freqHz, q.parity, q.letter
	}
	s.seqMu.Unlock()
	h := &s.hunt
	h.mu.Lock()
	if h.on {
		r.hunt = true
		for k, v := range h.reasons {
			if v {
				r.reasons = append(r.reasons, k)
			}
		}
		sort.Strings(r.reasons)
	}
	h.mu.Unlock()
	return r
}

// fromLocked adds the decoding slices and the TX slice. s.mu must be held.
func (r *resumeState) fromLocked(s *Service) {
	r.decode = map[string]decoder.Mode{}
	for _, x := range s.rx {
		r.decode[x.letter] = x.mode
	}
	if s.tx != nil {
		r.txLetter = s.tx.letter
	}
}

func (s *Service) cancelReconnect() {
	s.mu.Lock()
	s.reconnGen++
	s.mu.Unlock()
}

// reconnectActive reports whether attempt gen is still wanted.
func (s *Service) reconnectActive(gen int) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.reconnGen == gen && s.radio == nil
}

func (s *Service) autoReconnect(host string, resume resumeState) {
	rc := s.GetConfig().Radio
	if rc.NoReconnect || s.ProfileBusy() {
		return
	}
	minutes := rc.ReconnectMin
	if minutes <= 0 {
		minutes = defaultReconnectMin
	}
	s.mu.Lock()
	s.reconnGen++
	gen := s.reconnGen
	s.mu.Unlock()
	// The QSO in progress is gone with the connection; a stale sequence
	// would keep hunting from calling.
	s.stopSeq()
	until := s.clock().Add(time.Duration(minutes) * time.Minute)
	s.logf("Connection to %s lost – reconnecting for %d min", host, minutes)
	lastErr := ""
	for attempt := 1; ; attempt++ {
		wait := reconnectEvery
		if attempt == 1 {
			wait = reconnectFirst
		}
		s.setState(RadioState{Host: host, Reconnecting: true, ReconnectUntil: until, Attempt: attempt, Error: lastErr})
		select {
		case <-s.bg.Done():
			return
		case <-time.After(wait):
		}
		if !s.reconnectActive(gen) {
			return // the user connected, disconnected or closed OctoDeck
		}
		err := s.connect()
		if err == nil {
			s.logf("Reconnected to %s (attempt %d)", host, attempt)
			go s.resume(gen, resume)
			return
		}
		lastErr = err.Error()
		if !s.reconnectActive(gen) {
			return
		}
		if !s.clock().Before(until) {
			s.setState(RadioState{Host: host, Error: fmt.Sprintf("reconnect gave up after %d min: %s", minutes, lastErr)})
			s.logf("Reconnect to %s gave up after %d min: %s", host, minutes, lastErr)
			return
		}
	}
}

// resume restarts what ran before the loss, once the slices are back.
func (s *Service) resume(gen int, r resumeState) {
	if r.empty() {
		return
	}
	deadline := time.Now().Add(resumeWait)
	ready := func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for l := range r.decode {
			if !s.sliceInUseLocked(l) {
				return false
			}
		}
		return true
	}
	for !ready() {
		if time.Now().After(deadline) {
			s.logf("Resume: not all slices are back (%v)", keys(r.decode))
			break
		}
		select {
		case <-s.bg.Done():
			return
		case <-time.After(500 * time.Millisecond):
		}
	}
	s.mu.Lock()
	stale := s.reconnGen != gen || s.radio == nil
	s.mu.Unlock()
	if stale {
		return
	}
	for _, l := range keys(r.decode) {
		if s.decoding(l) {
			continue // standalone operation already reopened it
		}
		if err := s.StartDecode(l, string(r.decode[l])); err != nil {
			s.logf("Resume: decode slice %s: %v", l, err)
		}
	}
	if r.txLetter != "" {
		if err := s.EnableTX(r.txLetter); err != nil {
			s.logf("Resume: TX on slice %s: %v", r.txLetter, err)
			return
		}
	}
	if r.cq && r.cqLetter == r.txLetter {
		if err := s.CallCQ(r.cqFreq, r.cqParity); err != nil {
			s.logf("Resume: CQ: %v", err)
		} else {
			s.logf("Resume: CQ again on %.0f Hz", r.cqFreq)
		}
	}
	if r.hunt {
		s.SetAutoHunt(true, r.reasons)
		s.logf("Resume: hunting again")
	}
}

func keys(m map[string]decoder.Mode) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *Service) decoding(letter string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, r := range s.rx {
		if r.letter == letter {
			return true
		}
	}
	return false
}

// sliceInUseLocked reports whether the radio has slice letter. s.mu must
// be held.
func (s *Service) sliceInUseLocked(letter string) bool {
	for _, si := range s.slices {
		if si.Letter == letter && si.InUse {
			return true
		}
	}
	return false
}
