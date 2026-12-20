package app

import (
	"slices"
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

// The hunting mode is switched on and off only by the operator (button,
// HALT); nothing else ends it.
const huntDecideDelay = 300 * time.Millisecond // wait for the other slices' decodes

// huntRank orders the reasons; lower is more important.
var huntRank = map[string]int{
	// Contest (only while a contest runs): new multiplier, then points.
	huntContestMult: -2, huntContestPts: -1,
	worked.NewDXCC: 0, worked.NewZone: 1, worked.NewDXCCYear: 2, worked.NewZoneYear: 3,
	worked.NewDXCCBand: 4, worked.NewDXCCMode: 5, wwaNeedReason: 6, worked.AnyCQ: 9,
}

// Hunt reasons while a contest runs (they replace the DXCC reasons).
const (
	huntContestMult = "contestMult"
	huntContestPts  = "contestPts"
)

type huntCand struct {
	pts    int // contest points
	d      decoder.Decode
	reason string
	rank   int
	distKm float64 // -1 = unknown
}

type huntCtl struct {
	mu      sync.Mutex
	on      bool
	reasons map[string]bool
	blocked map[string]time.Time // call → until
	slot    time.Time            // slot of the buffered candidates
	cands   []huntCand
	timer   *time.Timer
	state   HuntState
	logged  bool // the QSO with state.Target / lastTarget was logged
	last    string
	// calling is set while huntDecide moves TX and answers a station: a
	// second decision (e.g. from the next decode pass of another slice)
	// would not see the QSO yet and call a second station.
	calling bool
}

// SetAutoHunt switches automatic hunting on or off. Reasons selects what
// counts as needed (worked.NewDXCC, ...); empty uses the settings.
func (s *Service) SetAutoHunt(on bool, reasons []string) HuntState {
	if len(reasons) == 0 {
		reasons = s.GetConfig().Hunt.Reasons
	}
	h := &s.hunt
	h.mu.Lock()
	keep := h.on && on // only the reasons change: keep the running call
	prev := h.state
	h.on = on
	h.reasons = map[string]bool{}
	var list []string
	for _, r := range reasons {
		if _, ok := huntRank[r]; ok && !h.reasons[r] {
			h.reasons[r] = true
			list = append(list, r)
		}
	}
	h.cands = nil
	h.state = HuntState{Enabled: on, Reasons: list}
	if keep {
		h.state.Target, h.state.Reason, h.state.Slice, h.state.Info = prev.Target, prev.Reason, prev.Slice, prev.Info
	}
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
	return st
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
	myCont := s.myContinent() // before h.mu: it takes s.mu
	myLat, myLon, myOK := qso.GridLatLon(s.GetConfig().Station.Grid)
	inContest := s.contestActive()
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
		if inContest {
			// Contest: every station that is no dupe on this band counts;
			// new multipliers first, then the most points.
			if d.Dupe || d.Pts == 0 || d.NotForMe || !huntable(d) {
				continue // NotForMe: markContest clears it for "CQ TEST"/"CQ WW"
			}
			p, _ := qso.Parse(d.Message)
			c := huntCand{d: d, reason: huntContestPts, rank: huntRank[huntContestPts], pts: d.Pts, distKm: s.huntDistance(p, myLat, myLon, myOK)}
			if d.Mult {
				c.reason, c.rank = huntContestMult, huntRank[huntContestMult]
			}
			h.cands = append(h.cands, c)
			continue
		}
		// A WWA team station counts again every UTC day, though it was
		// worked on this band before.
		if (d.Worked && !slices.Contains(d.New, wwaNeedReason)) || !huntable(d) {
			continue
		}
		p, _ := qso.Parse(d.Message)
		if p.CQ && !cqForMe(d.Message, p.From, myCont, s.continentOf(p.From)) {
			continue // CQ directed at others (CQ NA from Europe, CQ WI, …)
		}
		best, rank := "", 99
		for _, r := range d.New {
			if k, ok := huntRank[r]; ok && h.reasons[r] && k < rank {
				best, rank = r, k
			}
		}
		// Any CQ that invites us, from a station not worked on this band
		// and mode.
		if best == "" && h.reasons[worked.AnyCQ] && p.CQ {
			best, rank = worked.AnyCQ, huntRank[worked.AnyCQ]
		}
		if best != "" {
			h.cands = append(h.cands, huntCand{d: d, reason: best, rank: rank, distKm: s.huntDistance(p, myLat, myLon, myOK)})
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

// huntDecide calls the best candidate if no QSO is running.
func (s *Service) huntDecide() {
	h := &s.hunt
	h.mu.Lock()
	h.timer = nil
	if h.calling {
		h.mu.Unlock()
		return // a call is being set up; its QSO makes qsoBusy true
	}
	cands := h.cands
	h.cands = nil
	on := h.on
	if on && len(cands) > 0 {
		h.calling = true
	}
	h.mu.Unlock()
	if !on || len(cands) == 0 {
		return
	}
	defer func() {
		h.mu.Lock()
		h.calling = false
		h.mu.Unlock()
	}()
	cfg := s.GetConfig()
	if s.qsoBusy() {
		return
	}
	now := s.clock()
	sortHuntCands(cands, cfg.Hunt.Prefer)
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
		if s.peerWorking(p.From) || s.peerBandHeld(c.d.Band) {
			continue // another instance of the group works it or holds the band
		}
		if c.d.NotForMe || c.d.Blocked {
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
	h.last, h.logged = p.From, false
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

// huntCall moves TX to the decode's slice if needed and answers it; Answer
// picks a free frequency (setting tx.autoFreeAnswer).
func (s *Service) huntCall(d decoder.Decode) error {
	if st := s.TXState(); !st.Enabled || st.Slice != d.Slice {
		if err := s.EnableTX(d.Slice); err != nil {
			return err
		}
	}
	freq := s.TXState().FreqHz
	if freq <= 0 {
		freq = 1500
	}
	return s.Answer(d, freq)
}

// huntQSOEnded is called when the auto-sequence stops. Hunting goes on: the
// target is cleared so the next needed station can be called.
func (s *Service) huntQSOEnded() {
	h := &s.hunt
	h.mu.Lock()
	if h.state.Target == "" {
		h.mu.Unlock()
		return
	}
	if !h.logged {
		h.state.Info = h.state.Target + ": no QSO"
	}
	h.state.Target, h.state.Reason, h.state.Slice = "", "", ""
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
}

// huntLogged notes a logged QSO with the last hunted station.
func (s *Service) huntLogged(call string) {
	h := &s.hunt
	h.mu.Lock()
	if !strings.EqualFold(call, h.last) {
		h.mu.Unlock()
		return
	}
	h.logged = true
	h.state.Info = h.last + ": QSO logged"
	st := h.state
	h.mu.Unlock()
	s.emitHunt(st)
}

// continentOf returns the continent of a call (cty), "" if unknown.
func (s *Service) continentOf(call string) string {
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(call); ok {
			return e.Continent
		}
	}
	return ""
}

// sortHuntCands orders candidates by reason; within a reason by the
// strongest signal, or with prefer "distance" by the farthest station
// (unknown distance last, then signal).
func sortHuntCands(cands []huntCand, prefer string) {
	byDist := prefer == "distance"
	sort.SliceStable(cands, func(i, j int) bool {
		a, b := cands[i], cands[j]
		if a.rank != b.rank {
			return a.rank < b.rank
		}
		if a.pts != b.pts {
			return a.pts > b.pts
		}
		if byDist && a.distKm != b.distKm {
			return a.distKm > b.distKm
		}
		return a.d.SNR > b.d.SNR
	})
}

// huntDistance returns the distance (km) to the sender of a message: from
// the grid in the message, else from the country's centre (cty); -1 if
// unknown.
func (s *Service) huntDistance(p qso.Parsed, myLat, myLon float64, myOK bool) float64 {
	if !myOK {
		return -1
	}
	if lat, lon, ok := qso.GridLatLon(p.Extra); ok {
		return qso.DistanceKm(myLat, myLon, lat, lon)
	}
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(p.From); ok {
			return qso.DistanceKm(myLat, myLon, e.Lat, e.Lon)
		}
	}
	return -1
}
