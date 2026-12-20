// Package peer connects several OctoDeck instances (one or more computers,
// several windows on one computer) to a station group ("Verbund"):
//
//   - every logged QSO is announced at once, so the others count the
//     station as worked (and as a dupe in a contest) without waiting for
//     the Wavelog sync;
//   - an instance that was offline asks for the QSOs it missed;
//   - every instance announces the band of its TX slice, so that only one
//     station of the group transmits per band (the first one keeps it);
//   - the station in the running QSO is announced, so hunting on another
//     instance does not call it too.
//
// Transport: UDP datagrams to an administratively scoped multicast group in
// the LAN (several instances on one computer share the port), plus unicast
// to partners entered by address (VPN, routed networks). Each datagram is
// JSON followed by an HMAC over it with a key derived from the group name
// and the group key; other groups and forged datagrams are ignored.
package peer

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math/big"
	"sort"
	"strings"
	"sync"
	"time"
)

// Defaults.
const (
	DefaultPort  = 52088
	MulticastIP  = "239.255.80.88"
	helloEvery   = 3 * time.Second
	peerTimeout  = 10 * time.Second
	maxClockSkew = 5 * time.Minute
	maxDatagram  = 1200 // bytes of QSO JSON per sync datagram
	protoVersion = 1
)

// QSO is a contact announced in the group.
type QSO struct {
	ID       string `json:"id"`
	Origin   string `json:"o"`            // label of the instance that made it
	Station  string `json:"s"`            // station callsign used on the air
	Operator string `json:"op,omitempty"` // operator's call
	Call     string `json:"c"`
	Band     string `json:"b"`
	Mode     string `json:"m"`
	Time     int64  `json:"t"` // unix seconds UTC (end of the QSO)
	FreqHz   int64  `json:"f,omitempty"`
	Grid     string `json:"g,omitempty"`
	MyGrid   string `json:"mg,omitempty"`
	RSTSent  string `json:"rs,omitempty"`
	RSTRcvd  string `json:"rr,omitempty"`
	Contest  string `json:"ct,omitempty"` // Cabrillo contest name, "" = none
}

// Hello is what an instance tells the group about itself.
type Hello struct {
	Label   string `json:"l"`            // "host / profile", unique in the group
	Call    string `json:"c"`            // station callsign
	Op      string `json:"op,omitempty"` // operator
	TXBand  string `json:"tx,omitempty"` // band of the TX slice, "" = TX off
	TXSince int64  `json:"ts,omitempty"` // unix ms since the TX band is held
	Working string `json:"w,omitempty"`  // station in the running QSO
	Version string `json:"v,omitempty"`
	Last    int64  `json:"lq,omitempty"` // time of the last own QSO (unix s)
}

// Peer is another instance of the group.
type Peer struct {
	Hello
	ID     string    `json:"id"`
	Addr   string    `json:"addr"`
	SeenAt time.Time `json:"seenAt"`
}

type envelope struct {
	V int    `json:"v"`
	G string `json:"g"` // group tag
	F string `json:"f"` // instance id (per process run)
	T int64  `json:"t"` // unix ms
	K string `json:"k"` // hello, qso, req, sync
	H *Hello `json:"h,omitempty"`
	Q []QSO  `json:"q,omitempty"`
	S int64  `json:"s,omitempty"`  // req: QSOs since (unix s)
	O string `json:"to,omitempty"` // req: only this origin answers ("" = all)
}

// Transport sends datagrams to the group and receives them.
type Transport interface {
	Send(b []byte) error
	Recv(b []byte) (int, string, error) // bytes, sender address
	Close() error
}

// learner is a transport that also sends to the addresses it heard valid
// datagrams from (so a partner has to be entered on one side only).
type learner interface {
	Learn(addr string)
}

// Stats counts received datagrams, for finding connection problems.
type Stats struct {
	Received  int       `json:"received"`   // valid datagrams from others
	BadKey    int       `json:"badKey"`     // same group, wrong key or damaged
	OtherGrp  int       `json:"otherGroup"` // another group (or version)
	Clock     int       `json:"clock"`      // timestamp more than 5 min off
	Invalid   int       `json:"invalid"`    // not an OctoDeck datagram
	LastFrom  string    `json:"lastFrom,omitempty"`
	LastAt    time.Time `json:"lastAt,omitempty"`
	LastError string    `json:"lastError,omitempty"` // last dropped: address and reason
	Sent      int       `json:"sent"`                // datagrams sent
	Targets   []string  `json:"targets"`             // where they go
}

// Config of a node.
type Config struct {
	Group string // group name
	Key   string // shared secret (may be empty: the group name alone)
}

// Node is one instance in the group.
type Node struct {
	cfg   Config
	tr    Transport
	store *Store
	id    string
	tag   string
	key   []byte
	clock func() time.Time

	// OnQSO is called for every QSO new to this node (from another
	// instance). OnPeers is called when the peer table changes.
	OnQSO   func(QSO)
	OnPeers func()

	mu      sync.Mutex
	hello   Hello
	peers   map[string]*Peer // by instance id
	sentAt  time.Time
	lastErr string
	reqAt   map[string]time.Time // origin → last request (throttle)
	stats   Stats
}

// Errors of decode, for the statistics.
var (
	errNoMAC      = errors.New("not an OctoDeck datagram")
	errBadMAC     = errors.New("wrong key")
	errOtherGroup = errors.New("other group or version")
	errClock      = errors.New("clock differs by more than 5 min")
)

// Stats returns the receive statistics.
func (n *Node) Stats() Stats {
	n.mu.Lock()
	st := n.stats
	n.mu.Unlock()
	if t, ok := n.tr.(interface{ TargetList() []string }); ok {
		st.Targets = t.TargetList()
	}
	return st
}

func (n *Node) count(err error, addr string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	switch err {
	case nil:
		n.stats.Received++
		n.stats.LastFrom, n.stats.LastAt = addr, n.clock()
		return
	case errBadMAC:
		n.stats.BadKey++
	case errOtherGroup:
		n.stats.OtherGrp++
	case errClock:
		n.stats.Clock++
	default:
		n.stats.Invalid++
	}
	n.stats.LastError = addr + ": " + err.Error()
}

// Keys derives the group tag and the HMAC key.
func Keys(group, key string) (tag string, mac []byte) {
	g := strings.ToLower(strings.TrimSpace(group))
	t := sha256.Sum256([]byte("octodeck-peer-group\x00" + g))
	k := sha256.Sum256([]byte("octodeck-peer-key\x00" + g + "\x00" + key))
	return hex.EncodeToString(t[:4]), k[:]
}

// NewNode creates a node; Run starts it.
func NewNode(cfg Config, tr Transport, store *Store) *Node {
	tag, key := Keys(cfg.Group, cfg.Key)
	return &Node{cfg: cfg, tr: tr, store: store, id: randID(8), tag: tag, key: key,
		clock: time.Now, peers: map[string]*Peer{}, reqAt: map[string]time.Time{}}
}

// ID is the instance id of this run.
func (n *Node) ID() string { return n.id }

func randID(nbytes int) string {
	b := make([]byte, nbytes)
	if _, err := rand.Read(b); err != nil {
		return hex.EncodeToString([]byte(time.Now().String()))[:nbytes*2]
	}
	return hex.EncodeToString(b)
}

// NewQSOID returns a fresh QSO id.
func NewQSOID() string { return randID(8) }

func (n *Node) encode(e envelope) ([]byte, error) {
	e.V, e.G, e.F, e.T = protoVersion, n.tag, n.id, n.clock().UnixMilli()
	b, err := json.Marshal(e)
	if err != nil {
		return nil, err
	}
	m := hmac.New(sha256.New, n.key)
	m.Write(b)
	return append(append(b, '\n'), []byte(hex.EncodeToString(m.Sum(nil)[:16]))...), nil
}

func (n *Node) decode(b []byte) (envelope, error) {
	var e envelope
	i := strings.LastIndexByte(string(b), '\n')
	if i < 0 {
		return e, errNoMAC
	}
	body, sum := b[:i], string(b[i+1:])
	if err := json.Unmarshal(body, &e); err != nil {
		return e, errNoMAC
	}
	if e.V != protoVersion || e.G != n.tag {
		return e, errOtherGroup
	}
	m := hmac.New(sha256.New, n.key)
	m.Write(body)
	want := hex.EncodeToString(m.Sum(nil)[:16])
	if !hmac.Equal([]byte(sum), []byte(want)) {
		return e, errBadMAC
	}
	if d := n.clock().Sub(time.UnixMilli(e.T)); d > maxClockSkew || d < -maxClockSkew {
		return e, errClock
	}
	return e, nil
}

func (n *Node) send(e envelope) {
	b, err := n.encode(e)
	if err == nil {
		err = n.tr.Send(b)
	}
	n.mu.Lock()
	if err != nil {
		n.lastErr = err.Error()
	} else {
		n.lastErr = ""
		n.stats.Sent++
	}
	n.mu.Unlock()
}

// LastError is the last send error ("" = fine).
func (n *Node) LastError() string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.lastErr
}

// SetHello updates what this node announces; a change is sent at once.
func (n *Node) SetHello(h Hello) {
	n.mu.Lock()
	h.Last = n.store.LastFrom(h.Label)
	changed := h != n.hello
	n.hello = h
	n.mu.Unlock()
	if changed {
		n.sendHello()
	}
}

// Hello returns what this node announces.
func (n *Node) Hello() Hello {
	n.mu.Lock()
	defer n.mu.Unlock()
	return n.hello
}

func (n *Node) sendHello() {
	n.mu.Lock()
	h := n.hello
	h.Last = n.store.LastFrom(h.Label)
	n.hello.Last = h.Last
	n.sentAt = n.clock()
	n.mu.Unlock()
	n.send(envelope{K: "hello", H: &h})
}

// Publish stores an own QSO and announces it. It is sent twice (UDP may
// lose a datagram); the receivers drop the copy by its id.
func (n *Node) Publish(q QSO) QSO {
	if q.ID == "" {
		q.ID = NewQSOID()
	}
	n.mu.Lock()
	q.Origin = n.hello.Label
	n.mu.Unlock()
	n.store.Add(q)
	n.send(envelope{K: "qso", Q: []QSO{q}})
	time.AfterFunc(1500*time.Millisecond, func() { n.send(envelope{K: "qso", Q: []QSO{q}}) })
	n.sendHello() // carries the new "last QSO" time
	return q
}

// Peers returns the instances heard recently, sorted by label.
func (n *Node) Peers() []Peer {
	n.mu.Lock()
	defer n.mu.Unlock()
	now := n.clock()
	out := make([]Peer, 0, len(n.peers))
	for _, p := range n.peers {
		if now.Sub(p.SeenAt) <= peerTimeout {
			out = append(out, *p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

// Run receives and sends until ctx ends.
func (n *Node) Run(ctx context.Context) {
	go n.recvLoop(ctx)
	// Ask the group for what we missed while offline.
	n.sendHello()
	n.requestSince("", n.store.LatestForeign(n.Hello().Label))
	t := time.NewTicker(helloEvery)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			_ = n.tr.Close()
			return
		case <-t.C:
			n.sendHello()
			n.expire()
		}
	}
}

func (n *Node) expire() {
	n.mu.Lock()
	now := n.clock()
	changed := false
	for id, p := range n.peers {
		if now.Sub(p.SeenAt) > peerTimeout {
			delete(n.peers, id)
			changed = true
		}
	}
	n.mu.Unlock()
	if changed && n.OnPeers != nil {
		n.OnPeers()
	}
}

// requestSince asks for QSOs since t (unix s); origin "" asks everyone for
// their own QSOs.
func (n *Node) requestSince(origin string, t int64) {
	if min := n.clock().Add(-MaxAge).Unix(); t < min {
		t = min
	}
	n.send(envelope{K: "req", S: t, O: origin})
}

func (n *Node) recvLoop(ctx context.Context) {
	buf := make([]byte, 65536)
	for {
		k, addr, err := n.tr.Recv(buf)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			time.Sleep(200 * time.Millisecond)
			continue
		}
		e, err := n.decode(buf[:k])
		if err == nil && e.F == n.id {
			continue // our own multicast
		}
		n.count(err, addr)
		if err != nil {
			continue
		}
		if l, ok := n.tr.(learner); ok {
			l.Learn(addr)
		}
		n.handle(e, addr)
	}
}

// Handle processes one datagram (exported for tests of the app).
func (n *Node) Handle(b []byte, addr string) error {
	e, err := n.decode(b)
	if err == nil && e.F == n.id {
		return nil
	}
	n.count(err, addr)
	if err != nil {
		return err
	}
	n.handle(e, addr)
	return nil
}

func (n *Node) handle(e envelope, addr string) {
	switch e.K {
	case "hello":
		if e.H == nil {
			return
		}
		n.mu.Lock()
		p := n.peers[e.F]
		isNew := p == nil
		if isNew {
			p = &Peer{ID: e.F}
			n.peers[e.F] = p
		}
		changed := isNew || p.Hello != *e.H
		p.Hello, p.Addr, p.SeenAt = *e.H, addr, n.clock()
		myLabel := n.hello.Label
		n.mu.Unlock()
		// Missing QSOs of this instance (lost datagrams, we were offline):
		// ask that origin for them.
		if e.H.Label != myLabel {
			if have := n.store.LastFrom(e.H.Label); e.H.Last > have {
				n.mu.Lock()
				ask := n.clock().Sub(n.reqAt[e.H.Label]) >= 10*time.Second
				if ask {
					n.reqAt[e.H.Label] = n.clock()
				}
				n.mu.Unlock()
				if ask {
					n.requestSince(e.H.Label, have)
				}
			}
		}
		if isNew {
			n.sendHello() // let a newcomer know us without waiting
		}
		if changed && n.OnPeers != nil {
			n.OnPeers()
		}
	case "qso", "sync":
		for _, q := range e.Q {
			if q.ID == "" || q.Origin == n.Hello().Label {
				continue
			}
			if n.store.Add(q) && n.OnQSO != nil {
				n.OnQSO(q)
			}
		}
	case "req":
		me := n.Hello().Label
		if e.O != "" && e.O != me {
			return
		}
		qs := n.store.Since(me, e.S)
		if len(qs) == 0 {
			return
		}
		// Spread the answers of several instances a little.
		d, _ := rand.Int(rand.Reader, big.NewInt(400))
		time.AfterFunc(time.Duration(d.Int64())*time.Millisecond, func() { n.sendChunks(qs) })
	}
}

func (n *Node) sendChunks(qs []QSO) {
	var chunk []QSO
	size := 0
	for _, q := range qs {
		b, _ := json.Marshal(q)
		if len(chunk) > 0 && size+len(b) > maxDatagram {
			n.send(envelope{K: "sync", Q: chunk})
			chunk, size = nil, 0
			time.Sleep(5 * time.Millisecond)
		}
		chunk = append(chunk, q)
		size += len(b) + 1
	}
	if len(chunk) > 0 {
		n.send(envelope{K: "sync", Q: chunk})
	}
}

// BandHolder returns the peer that holds band for TX before us: it holds
// the band longer (earlier TXSince), or as long and has the smaller id.
// mySince is when we took the band (unix ms).
func (n *Node) BandHolder(band string, mySince int64) (Peer, bool) {
	if band == "" {
		return Peer{}, false
	}
	for _, p := range n.Peers() {
		if p.TXBand != band || p.TXSince == 0 {
			continue
		}
		if mySince == 0 || p.TXSince < mySince || (p.TXSince == mySince && p.ID < n.id) {
			return p, true
		}
	}
	return Peer{}, false
}

// WorkingElsewhere returns the peer that is in a QSO with call.
func (n *Node) WorkingElsewhere(call string) (Peer, bool) {
	call = strings.ToUpper(strings.TrimSpace(call))
	if call == "" {
		return Peer{}, false
	}
	for _, p := range n.Peers() {
		if strings.EqualFold(p.Working, call) {
			return p, true
		}
	}
	return Peer{}, false
}
