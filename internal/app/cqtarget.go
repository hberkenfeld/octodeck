package app

import (
	"fmt"
	"strings"

	"github.com/hberkenfeld/octodeck/internal/qso"
)

// CQTarget returns the direction of our CQ calls ("" = everyone).
func (s *Service) CQTarget() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cqTarget
}

// SetCQTarget directs the following CQ calls: "" (everyone), "DX" or a
// continent ("EU", "NA", "SA", "AF", "AS", "OC"). A running CQ changes at
// once; callers that do not match are no longer queued.
func (s *Service) SetCQTarget(target string) error {
	target = strings.ToUpper(strings.TrimSpace(target))
	if !qso.ValidCQTarget(target) {
		return fmt.Errorf("unknown CQ target %q", target)
	}
	s.mu.Lock()
	s.cqTarget = target
	s.mu.Unlock()
	s.seqMu.Lock()
	msg := ""
	if s.seq != nil && s.seq.q.CQMode() {
		s.seq.q.CQTarget = target
		if s.seq.q.State == qso.CallingCQ {
			msg = s.seq.q.CQMessage()
		}
	}
	s.seqMu.Unlock()
	if msg != "" {
		if err := s.setTXMessage(msg); err != nil {
			return err
		}
	}
	s.updateSeqState()
	return nil
}

// fitsCQTarget reports whether a caller matches our directed CQ. Callers
// whose continent is unknown are taken.
func (s *Service) fitsCQTarget(call string) bool {
	s.mu.Lock()
	target := s.cqTarget
	s.mu.Unlock()
	if target == "" {
		return true
	}
	theirs := ""
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(call); ok {
			theirs = e.Continent
		}
	}
	if theirs == "" {
		return true
	}
	// The caller is the listener of our CQ.
	return !cqDirectedAway("CQ "+target+" X", theirs, s.myContinent())
}
