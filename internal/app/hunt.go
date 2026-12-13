package app

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

// EventHuntState carries a HuntState whenever auto-hunt changes.
const EventHuntState = "hunt:state"

// HuntState is the state of the automatic hunting mode.
type HuntState struct {
	Enabled bool     `json:"enabled"`
	Reasons []string `json:"reasons"`          // reasons that trigger a call
	Target  string   `json:"target,omitempty"` // station being called
	Reason  string   `json:"reason,omitempty"` // why it is called
	Slice   string   `json:"slice,omitempty"`
	Info    string   `json:"info,omitempty"` // last event, e.g. why hunting stopped
}

// Auto-hunt calls needed stations only while the operator is present: the
// UI reports activity (HuntPresence); without it hunting stops.
const huntDecideDelay = 300 * time.Millisecond // wait for the other slices' decodes

// huntRank orders the reasons; lower is more important.
var huntRank = map[string]int{
	worked.NewDXCC: 0, worked.NewZone: 1, worked.NewDXCCYear: 2, worked.NewZoneYear: 3,
	worked.NewDXCCBand: 4, worked.NewDXCCMode: 5,
}

type huntCand struct {
	d      decoder.Decode
	reason string
	rank   int
}

type huntCtl struct {
	mu       sync.Mutex
	on       bool
	reasons  map[string]bool
	presence time.Time
	blocked  map[string]time.Time // call → until
	slot     time.Time            // slot of the buffered candidates
	cands    []huntCand
	timer    *time.Timer
	state    HuntState
}

// SetAutoHunt switches automatic hunting on or off. Reasons selects what
// counts as needed (worked.NewDXCC, ...); empty uses the settings.
func (s *Service) SetAutoHunt(on bool, reasons []string) HuntState {
	if len(reasons) == 0 {
		reasons = s.GetConfig().Hunt.Reasons
	}
	h := &s.hunt
	h.mu.Lock()
	h.on = on
	h.reasons = map[string]bool{}
	var list []string
	for _, r := range reasons {
		if _, ok := huntRank[r]; ok && !h.reasons[r] {
			h.reasons[r] = true
			list = append(list, r)
		}
	}
	h.presence = s.clock()
	h.cands = nil
	h.state = HuntState{Enabled: on, Reasons: list}
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
	return st
}

// HuntPresence tells OctoDeck that the operator is at the station (the UI
// calls it on mouse or keyboard activity).
func (s *Service) HuntPresence() {
	s.hunt.mu.Lock()
	s.hunt.presence = s.clock()
	s.hunt.mu.Unlock()
}

// HuntState returns the auto-hunt state.
func (s *Service) HuntState() HuntState {
	s.hunt.mu.Lock()
	defer s.hunt.mu.Unlock()
	return s.hunt.state
}

// stopHunt switches hunting off and tells the UI why.
func (s *Service) stopHunt(why string) {
	h := &s.hunt
	h.mu.Lock()
	if !h.on {
		h.mu.Unlock()
		return
	}
	h.on = false
	h.cands = nil
	h.state.Enabled, h.state.Target, h.state.Reason, h.state.Slice = false, "", "", ""
	h.state.Info = why
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
}

func (s *Service) emitHunt(st HuntState) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventHuntState, st)
}

// huntOnDecodes collects needed stations from one slice's decodes. The
// decision is taken shortly after the first slice of a slot reports, so
// all slices' candidates compete.
func (s *Service) huntOnDecodes(res []decoder.Decode, slot time.Time) {
	h := &s.hunt
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.on {
		return
	}
	if !slot.Equal(h.slot) {
		h.slot, h.cands = slot, nil
	}
	for _, d := range res {
		if d.Worked || !huntable(d) {
			continue
		}
		best, rank := "", 99
		for _, r := range d.New {
			if k, ok := huntRank[r]; ok && h.reasons[r] && k < rank {
				best, rank = r, k
			}
		}
		if best != "" {
			h.cands = append(h.cands, huntCand{d: d, reason: best, rank: rank})
		}
	}
	if len(h.cands) > 0 && h.timer == nil {
		h.timer = time.AfterFunc(huntDecideDelay, s.huntDecide)
	}
}

// huntable reports whether a station may be called: it calls CQ (not
// directed elsewhere) or has just ended a QSO with 73/RR73.
func huntable(d decoder.Decode) bool {
	p, ok := qso.Parse(d.Message)
	if !ok || strings.HasPrefix(p.From, "<") {
		return false
	}
	if p.CQ {
		return true
	}
	return p.Extra == "73" || p.Extra == "RR73"
}

// cqDirectedAway reports whether a CQ is directed at others ("CQ NA" when
// we are in EU, "CQ DX" from our own continent).
func cqDirectedAway(msg, myCont, theirCont string) bool {
	f := strings.Fields(msg)
	if len(f) < 3 || f[0] != "CQ" {
		return false
	}
	dir := f[1]
	switch dir {
	case "DX":
		return myCont != "" && myCont == theirCont
	case "EU", "NA", "SA", "AF", "AS", "OC", "AN":
		return myCont != "" && dir != myCont
	}
	return false
}

// huntDecide calls the best candidate if no QSO is running.
func (s *Service) huntDecide() {
	h := &s.hunt
	h.mu.Lock()
	h.timer = nil
	cands := h.cands
	h.cands = nil
	on := h.on
	idle := s.clock().Sub(h.presence)
	h.mu.Unlock()
	if !on || len(cands) == 0 {
		return
	}
	cfg := s.GetConfig()
	if max := time.Duration(cfg.Hunt.IdleMin) * time.Minute; max > 0 && idle > max {
		s.stopHunt(fmt.Sprintf("no activity at the station for %d min", cfg.Hunt.IdleMin))
		return
	}
	if s.qsoBusy() {
		return
	}
	myCont := ""
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(cfg.Station.Callsign); ok {
			myCont = e.Continent
		}
	}
	now := s.clock()
	sort.SliceStable(cands, func(i, j int) bool {
		if cands[i].rank != cands[j].rank {
			return cands[i].rank < cands[j].rank
		}
		return cands[i].d.SNR > cands[j].d.SNR
	})
	h.mu.Lock()
	if h.blocked == nil {
		h.blocked = map[string]time.Time{}
	}
	var pick *huntCand
	for i := range cands {
		c := &cands[i]
		p, _ := qso.Parse(c.d.Message)
		if strings.EqualFold(p.To, cfg.Station.Callsign) || strings.EqualFold(p.From, cfg.Station.Callsign) {
			continue // our own QSO; the auto-sequence handles it
		}
		if until, ok := h.blocked[p.From]; ok && now.Before(until) {
			continue
		}
		if cqDirectedAway(c.d.Message, myCont, c.d.Continent) {
			continue
		}
		pick = c
		h.blocked[p.From] = now.Add(time.Duration(cfg.Hunt.BlockMin) * time.Minute)
		break
	}
	h.mu.Unlock()
	if pick == nil {
		return
	}
	p, _ := qso.Parse(pick.d.Message)
	call := s.huntCall
	if s.huntCallFn != nil {
		call = s.huntCallFn
	}
	if err := call(pick.d); err != nil {
		h.mu.Lock()
		h.state.Info = p.From + ": " + err.Error()
		st := h.state
		h.mu.Unlock()
		s.emitHunt(st)
		return
	}
	h.mu.Lock()
	h.state.Target, h.state.Reason, h.state.Slice = p.From, pick.reason, pick.d.Slice
	h.state.Info = ""
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
}

// qsoBusy reports whether a QSO, a CQ or a manual transmission is running.
func (s *Service) qsoBusy() bool {
	s.seqMu.Lock()
	sq := s.seq
	busy := sq != nil && sq.q.State != qso.Idle
	s.seqMu.Unlock()
	if busy {
		return true
	}
	st := s.TXState()
	return st.Transmitting || st.Pending
}

// huntCall moves TX to the decode's slice if needed and answers it on a
// free frequency.
func (s *Service) huntCall(d decoder.Decode) error {
	if st := s.TXState(); !st.Enabled || st.Slice != d.Slice {
		if err := s.EnableTX(d.Slice); err != nil {
			return err
		}
	}
	freq := d.FreqHz
	if f, err := s.FreeFrequency(d.Slice, oppositeParity(d.Mode, d.Slot)); err == nil {
		freq = f
	}
	return s.Answer(d, freq)
}
