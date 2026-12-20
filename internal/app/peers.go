package app

import (
	"context"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/contest"
	"github.com/hberkenfeld/octodeck/internal/peer"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// EventPeerState carries a PeerState whenever the station group changes.
const EventPeerState = "peer:state"

const peerStoreFile = "peer-qsos.jsonl"

// PeerInfo is another instance of the group for the UI.
type PeerInfo struct {
	Label   string `json:"label"`
	Call    string `json:"call"`
	Op      string `json:"op,omitempty"`
	TXBand  string `json:"txBand,omitempty"`
	Working string `json:"working,omitempty"`
	Addr    string `json:"addr"`
	AgeS    int    `json:"ageS"`
}

// PeerState is the state of the station group.
type PeerState struct {
	Enabled   bool       `json:"enabled"`
	Running   bool       `json:"running"`
	Multicast bool       `json:"multicast"`
	Error     string     `json:"error,omitempty"`
	Label     string     `json:"label"` // this instance
	Peers     []PeerInfo `json:"peers"`
	QSOs      int        `json:"qsos"` // QSOs in the shared store
	// Band lock: our TX band is held by another instance.
	BlockedBand string `json:"blockedBand,omitempty"`
	BlockedBy   string `json:"blockedBy,omitempty"` // label of the holder
	BlockedCall string `json:"blockedCall,omitempty"`
	// Diagnostics.
	Stats peer.Stats `json:"stats"`
}

// peerCtl is the running group connection. Guarded by Service.peerMu.
type peerCtl struct {
	node      *peer.Node
	cancel    context.CancelFunc
	multicast bool
	err       string
	claimBand string
	claimAt   int64 // unix ms since we hold claimBand
	lastState string
}

// loadPeers opens the store of shared QSOs (no network): its QSOs count
// for worked-before from the start.
func (s *Service) loadPeers() {
	st := peer.OpenStore(s.settingsFile(peerStoreFile), time.Now())
	s.peerMu.Lock()
	s.peerStore = st
	s.peerMu.Unlock()
}

// peerQSOsForWorked returns the shared QSOs made under our station call.
func (s *Service) peerQSOsForWorked() []logQSO {
	s.peerMu.Lock()
	st := s.peerStore
	s.peerMu.Unlock()
	if st == nil {
		return nil
	}
	call := strings.ToUpper(strings.TrimSpace(s.GetConfig().Station.Callsign))
	var out []logQSO
	for _, q := range st.All() {
		if strings.EqualFold(q.Station, call) {
			out = append(out, peerLogQSO(q))
		}
	}
	return out
}

func peerLogQSO(q peer.QSO) logQSO {
	return logQSO{Call: strings.ToUpper(q.Call), Band: q.Band, Mode: q.Mode, Year: time.Unix(q.Time, 0).UTC().Year()}
}

// peerLabel names this instance in the group: computer and profile.
func (s *Service) peerLabel() string {
	host, _ := os.Hostname()
	if host == "" {
		host = "?"
	}
	p := s.ProfileLabel()
	if p == "" {
		p = "Standard"
	}
	return host + " / " + p
}

// StartPeers connects to the station group if it is enabled. It is a
// function, not a method, so it is not exposed to the UI.
func StartPeers(s *Service) { s.restartPeers() }

// restartPeers (re)connects with the current settings.
func (s *Service) restartPeers() {
	s.stopPeers()
	cfg := s.GetConfig().Peers
	if !cfg.Enabled || strings.TrimSpace(cfg.Group) == "" {
		s.emitPeers()
		return
	}
	tr, err := peer.ListenUDP(cfg.Port, !cfg.NoMcast, strings.FieldsFunc(cfg.Partners, func(r rune) bool {
		return r == '\n' || r == ',' || r == ';' || r == ' ' || r == '\r'
	}))
	s.peerMu.Lock()
	if err != nil {
		s.peer = &peerCtl{err: err.Error()}
		s.peerMu.Unlock()
		s.emitPeers()
		return
	}
	n := peer.NewNode(peer.Config{Group: cfg.Group, Key: cfg.Key}, tr, s.peerStore)
	ctx, cancel := context.WithCancel(s.bg)
	ctl := &peerCtl{node: n, cancel: cancel, multicast: tr.Multicast}
	s.peer = ctl
	s.peerMu.Unlock()
	n.OnQSO = s.onPeerQSO
	n.OnPeers = s.emitPeers
	n.SetHello(s.peerHello())
	go n.Run(ctx)
	go s.peerLoop(ctx, n)
	s.emitPeers()
}

func (s *Service) stopPeers() {
	s.peerMu.Lock()
	p := s.peer
	s.peer = nil
	s.peerMu.Unlock()
	if p != nil && p.cancel != nil {
		p.cancel()
	}
}

// peerLoop keeps the announcement (TX band, running QSO) current and
// reports a change of the band lock.
func (s *Service) peerLoop(ctx context.Context, n *peer.Node) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			n.SetHello(s.peerHello())
			st := s.PeerState()
			key := st.BlockedBand + "|" + st.BlockedBy + "|" + fmt.Sprint(len(st.Peers), st.Stats.Received/10, st.Stats.BadKey, st.Stats.OtherGrp, st.Stats.Clock, st.Stats.Invalid)
			s.peerMu.Lock()
			changed := s.peer != nil && s.peer.lastState != key
			if changed {
				s.peer.lastState = key
			}
			s.peerMu.Unlock()
			if changed {
				s.emitPeers()
			}
		}
	}
}

// peerClaim returns the band of our TX slice and since when we hold it.
func (s *Service) peerClaim() (string, int64) {
	band := ""
	if s.txBandFn != nil {
		band = s.txBandFn()
	} else {
		band = s.txBand()
	}
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if s.peer == nil {
		return band, 0
	}
	if band != s.peer.claimBand {
		s.peer.claimBand = band
		s.peer.claimAt = 0
		if band != "" {
			s.peer.claimAt = time.Now().UnixMilli()
		}
	}
	return band, s.peer.claimAt
}

func (s *Service) peerHello() peer.Hello {
	cfg := s.GetConfig()
	band, since := s.peerClaim()
	h := peer.Hello{Label: s.peerLabel(), Call: strings.ToUpper(cfg.Station.Callsign),
		Op: strings.ToUpper(cfg.Station.Operator), TXBand: band, TXSince: since, Version: Version}
	s.seqMu.Lock()
	if s.seq != nil && s.seq.q.State != qso.Idle && s.seq.q.State != qso.CallingCQ {
		h.Working = s.seq.q.DXCall
	}
	s.seqMu.Unlock()
	return h
}

func (s *Service) peerNode() *peer.Node {
	s.peerMu.Lock()
	defer s.peerMu.Unlock()
	if s.peer == nil {
		return nil
	}
	return s.peer.node
}

// peerBandBlock reports whether another instance holds our TX band.
func (s *Service) peerBandBlock() (peer.Peer, string, bool) {
	n := s.peerNode()
	if n == nil {
		return peer.Peer{}, "", false
	}
	band, since := s.peerClaim()
	p, ok := n.BandHolder(band, since)
	return p, band, ok
}

// peerBandHeld reports whether another instance holds band for TX (for
// our current TX band: before us).
func (s *Service) peerBandHeld(band string) bool {
	n := s.peerNode()
	if n == nil || band == "" {
		return false
	}
	my, since := s.peerClaim()
	if band != my {
		since = 0 // we would take it now: anyone holding it is first
	}
	_, ok := n.BandHolder(band, since)
	return ok
}

// errPeerBand is the error for a TX refused by the band lock.
func errPeerBand(p peer.Peer, band string) error {
	return fmt.Errorf("%s: %s (%s) is already on this band – only one station of the group per band", band, p.Call, p.Label)
}

// peerWorking reports whether another instance is in a QSO with call.
func (s *Service) peerWorking(call string) bool {
	n := s.peerNode()
	if n == nil {
		return false
	}
	_, ok := n.WorkingElsewhere(call)
	return ok
}

// PeerState returns the state of the station group.
func (s *Service) PeerState() PeerState {
	cfg := s.GetConfig().Peers
	st := PeerState{Enabled: cfg.Enabled, Label: s.peerLabel(), Peers: []PeerInfo{}}
	s.peerMu.Lock()
	ctl := s.peer
	store := s.peerStore
	s.peerMu.Unlock()
	if store != nil {
		st.QSOs = store.Len()
	}
	if ctl == nil {
		return st
	}
	st.Error = ctl.err
	if ctl.node == nil {
		return st
	}
	st.Running, st.Multicast = true, ctl.multicast
	if e := ctl.node.LastError(); e != "" {
		st.Error = e
	}
	st.Stats = ctl.node.Stats()
	now := time.Now()
	for _, p := range ctl.node.Peers() {
		st.Peers = append(st.Peers, PeerInfo{Label: p.Label, Call: p.Call, Op: p.Op, TXBand: p.TXBand,
			Working: p.Working, Addr: p.Addr, AgeS: int(now.Sub(p.SeenAt).Seconds())})
	}
	if p, band, ok := s.peerBandBlock(); ok {
		st.BlockedBand, st.BlockedBy, st.BlockedCall = band, p.Label, p.Call
	}
	return st
}

func (s *Service) emitPeers() {
	st := s.PeerState()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventPeerState, st)
}

// SavePeers saves the group settings and reconnects.
func (s *Service) SavePeers(p config.Peers) (PeerState, error) {
	cfg := s.GetConfig()
	p.Group = strings.TrimSpace(p.Group)
	if p.Port < 0 || p.Port > 65535 {
		return PeerState{}, fmt.Errorf("port %d out of range", p.Port)
	}
	if p.Enabled && p.Group == "" {
		return PeerState{}, fmt.Errorf("group name is empty")
	}
	cfg.Peers = p
	if err := s.SaveConfig(cfg); err != nil {
		return PeerState{}, err
	}
	return s.PeerState(), nil
}

// publishPeerQSO announces a QSO we just logged.
func (s *Service) publishPeerQSO(l qso.Logged, q wavelog.QSO, band string) {
	n := s.peerNode()
	cfg := s.GetConfig()
	pq := peer.QSO{
		Station: strings.ToUpper(cfg.Station.Callsign), Operator: strings.ToUpper(cfg.Station.Operator),
		Call: strings.ToUpper(l.Call), Band: band, Mode: string(l.Mode), Time: l.TimeOff.UTC().Unix(),
		FreqHz: q.FreqHz, Grid: l.Grid, MyGrid: l.MyGrid, RSTSent: l.RSTSent, RSTRcvd: l.RSTRcvd,
		Contest: q.ContestID,
	}
	if pq.Contest == "" {
		// Events without a log (WWA) set no ADIF CONTEST_ID; the other
		// instances still need to know the contest for their dupes.
		s.contestMu.Lock()
		if s.contest != nil {
			pq.Contest = s.contest.def.Cabrillo
		}
		s.contestMu.Unlock()
	}
	if n == nil {
		// Not connected: keep it, so it is offered when the group starts.
		s.peerMu.Lock()
		st := s.peerStore
		s.peerMu.Unlock()
		if st != nil && s.GetConfig().Peers.Enabled {
			pq.ID, pq.Origin = peer.NewQSOID(), s.peerLabel()
			st.Add(pq)
		}
		return
	}
	n.Publish(pq)
	s.emitPeers()
}

// onPeerQSO takes a QSO of another instance: worked-before and, in the
// same contest, the contest log. It is not logged here again (Wavelog,
// ADIF, UDP): the instance that made it did that.
func (s *Service) onPeerQSO(q peer.QSO) {
	cfg := s.GetConfig()
	if !strings.EqualFold(q.Station, strings.TrimSpace(cfg.Station.Callsign)) {
		s.emitPeers()
		return
	}
	s.addWorkedFrom(peerLogQSO(q), true)
	s.wwaWorked.Add(q.Call, q.Band, time.Unix(q.Time, 0))
	s.contestPeerQSO(q)
	s.emitPeers()
}

// contestPeerQSO adds a QSO of another instance to the running contest.
func (s *Service) contestPeerQSO(q peer.QSO) {
	s.contestMu.Lock()
	st := s.contest
	if st == nil || q.Contest == "" || q.Contest != st.def.Cabrillo {
		s.contestMu.Unlock()
		return
	}
	c := contest.QSO{Time: q.Time, FreqHz: q.FreqHz, Band: strings.ToLower(q.Band), Mode: q.Mode,
		Call: strings.ToUpper(q.Call), SentRST: q.RSTSent, RcvdRST: q.RSTRcvd,
		SentGrid: grid4(q.MyGrid), RcvdGrid: grid4(q.Grid), DXCC: s.contestEntity(q.Call)}
	added := st.log.Add(c)
	var err error
	if added {
		err = s.saveContestLocked()
	}
	s.contestMu.Unlock()
	if err != nil {
		s.logf("contest log: %v", err)
	}
	if added {
		s.emitContest()
	}
}
