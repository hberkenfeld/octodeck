package app

import (
	"strings"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// houndMinHz is the lowest Hound TX frequency: a Fox ignores calls below
// 1000 Hz (WSJT-X FT8 DXpedition Mode).
const houndMinHz = 1000

// foxSeenFor is how long a station counts as Fox after its last DXpedition
// message.
const foxSeenFor = 30 * time.Minute

type foxTable struct {
	mu   sync.Mutex
	seen map[string]time.Time
}

// noteFoxes records stations sending DXpedition messages
// ("K1ABC RR73; W9XYZ <FOX> -08") and marks their decodes.
func (s *Service) noteFoxes(res []decoder.Decode) {
	now := s.clock()
	for i := range res {
		if !strings.Contains(res[i].Message, ";") {
			continue
		}
		parts := qso.ParseAll(res[i].Message)
		if len(parts) != 2 || parts[1].From == "..." || parts[1].From == "" {
			continue
		}
		s.foxes.mu.Lock()
		if s.foxes.seen == nil {
			s.foxes.seen = map[string]time.Time{}
		}
		s.foxes.seen[parts[1].From] = now
		s.foxes.mu.Unlock()
	}
	for i := range res {
		if p, ok := qso.Parse(res[i].Message); ok && s.isFox(p.From) {
			res[i].Fox = true
		}
	}
}

// isFox reports whether a call works as Fox: seen sending DXpedition
// messages recently, or a DXpedition running today with Fox/Hound
// frequencies in dxpeditions.json.
func (s *Service) isFox(call string) bool {
	call = strings.ToUpper(call)
	s.foxes.mu.Lock()
	t, ok := s.foxes.seen[call]
	s.foxes.mu.Unlock()
	if ok && s.clock().Sub(t) < foxSeenFor {
		return true
	}
	if e, on := s.activeDXped(call); on {
		for _, f := range e.Frequencies {
			if f.Operation == "foxhound" {
				return true
			}
		}
	}
	return false
}
