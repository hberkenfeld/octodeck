package peer

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"
)

// bus is an in-memory group: every Send reaches all other members.
type bus struct {
	mu      sync.Mutex
	members []*memTr
	drop    func(b []byte) bool // lose a datagram
}

type memTr struct {
	b      *bus
	name   string
	ch     chan []byte
	closed chan struct{}
}

func (b *bus) join(name string) *memTr {
	t := &memTr{b: b, name: name, ch: make(chan []byte, 256), closed: make(chan struct{})}
	b.mu.Lock()
	b.members = append(b.members, t)
	b.mu.Unlock()
	return t
}

func (t *memTr) Send(p []byte) error {
	if t.b == nil {
		return nil // not in a group: discard
	}
	t.b.mu.Lock()
	defer t.b.mu.Unlock()
	if t.b.drop != nil && t.b.drop(p) {
		return nil
	}
	for _, m := range t.b.members {
		if m != t {
			select {
			case m.ch <- append([]byte(nil), p...):
			default:
			}
		}
	}
	return nil
}

func (t *memTr) Recv(p []byte) (int, string, error) {
	select {
	case b := <-t.ch:
		return copy(p, b), t.name, nil
	case <-t.closed:
		return 0, "", errors.New("closed")
	}
}

func (t *memTr) Close() error {
	select {
	case <-t.closed:
	default:
		close(t.closed)
	}
	return nil
}

type got struct {
	mu   sync.Mutex
	qsos []QSO
}

func (g *got) add(q QSO) { g.mu.Lock(); g.qsos = append(g.qsos, q); g.mu.Unlock() }
func (g *got) n() int    { g.mu.Lock(); defer g.mu.Unlock(); return len(g.qsos) }

func waitFor(t *testing.T, what string, f func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if f() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("timeout: %s", what)
}

func startNode(t *testing.T, ctx context.Context, b *bus, label, dir string) (*Node, *got) {
	n := NewNode(Config{Group: "DA2E", Key: "geheim"}, b.join(label), OpenStore(filepath.Join(dir, label+".jsonl"), time.Now()))
	g := &got{}
	n.OnQSO = g.add
	n.SetHello(Hello{Label: label, Call: "DA2E"})
	go n.Run(ctx)
	return n, g
}

func TestQSOExchangeAndCatchUp(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	b := &bus{}
	a, _ := startNode(t, ctx, b, "pc1/A", dir)
	c, gc := startNode(t, ctx, b, "pc2/B", dir)
	waitFor(t, "peers", func() bool { return len(a.Peers()) == 1 && len(c.Peers()) == 1 })

	q := a.Publish(QSO{Station: "DA2E", Call: "K1ABC", Band: "20m", Mode: "FT8", Time: time.Now().Unix()})
	if q.Origin != "pc1/A" || q.ID == "" {
		t.Fatalf("%+v", q)
	}
	waitFor(t, "qso at B", func() bool { return gc.n() == 1 })
	time.Sleep(1700 * time.Millisecond) // second copy arrives, must be dropped
	if gc.n() != 1 {
		t.Fatalf("copy not dropped: %d", gc.n())
	}

	// A third instance starts later and gets the QSO by asking.
	d, gd := startNode(t, ctx, b, "pc3/C", dir)
	waitFor(t, "catch-up", func() bool { return gd.n() == 1 })
	_ = d
}

func TestLostQSORecoveredByHello(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	dir := t.TempDir()
	b := &bus{}
	a, _ := startNode(t, ctx, b, "pc1/A", dir)
	_, gc := startNode(t, ctx, b, "pc2/B", dir)
	waitFor(t, "peers", func() bool { return len(a.Peers()) == 1 })
	// Lose every "qso" datagram: the next hello shows the gap.
	b.mu.Lock()
	b.drop = func(p []byte) bool { return contains(p, `"k":"qso"`) }
	b.mu.Unlock()
	a.Publish(QSO{Station: "DA2E", Call: "JA1XYZ", Band: "40m", Mode: "FT4", Time: time.Now().Unix()})
	waitFor(t, "recovered", func() bool { return gc.n() == 1 })
}

func contains(b []byte, s string) bool {
	for i := 0; i+len(s) <= len(b); i++ {
		if string(b[i:i+len(s)]) == s {
			return true
		}
	}
	return false
}

func TestOtherGroupAndForgeryIgnored(t *testing.T) {
	st := OpenStore("", time.Now())
	n := NewNode(Config{Group: "DA2E", Key: "geheim"}, &memTr{closed: make(chan struct{})}, st)
	n.SetHello(Hello{Label: "me"})
	other := NewNode(Config{Group: "DA2E", Key: "falsch"}, &memTr{closed: make(chan struct{})}, OpenStore("", time.Now()))
	b, _ := other.encode(envelope{K: "qso", Q: []QSO{{ID: "x", Origin: "o", Call: "K1ABC"}}})
	if err := n.Handle(b, ""); err == nil {
		t.Fatal("wrong key accepted")
	}
	good := NewNode(Config{Group: "da2e ", Key: "geheim"}, &memTr{closed: make(chan struct{})}, OpenStore("", time.Now()))
	b, _ = good.encode(envelope{K: "qso", Q: []QSO{{ID: "x", Origin: "o", Call: "K1ABC"}}})
	if err := n.Handle(b, ""); err != nil {
		t.Fatalf("same group refused: %v", err)
	}
	b[10] ^= 1
	if err := n.Handle(b, ""); err == nil {
		t.Fatal("tampered datagram accepted")
	}
	if st.Len() != 1 {
		t.Fatalf("store %d", st.Len())
	}
	og := NewNode(Config{Group: "anders", Key: "geheim"}, &memTr{closed: make(chan struct{})}, OpenStore("", time.Now()))
	b, _ = og.encode(envelope{K: "hello", H: &Hello{Label: "x"}})
	_ = n.Handle(b, "10.0.0.9:5000")
	_ = n.Handle([]byte("hello"), "10.0.0.8:5000")
	if s := n.Stats(); s.Received != 1 || s.BadKey+s.Invalid != 3 || s.OtherGrp != 1 || s.LastError == "" {
		t.Fatalf("stats %+v", s)
	}
}

func TestBandHolder(t *testing.T) {
	n := NewNode(Config{Group: "g"}, &memTr{closed: make(chan struct{})}, OpenStore("", time.Now()))
	now := time.Now()
	n.peers["b"] = &Peer{ID: "b", Hello: Hello{Label: "B", TXBand: "20m", TXSince: 1000}, SeenAt: now}
	n.peers["c"] = &Peer{ID: "c", Hello: Hello{Label: "C", TXBand: "40m", TXSince: 5000}, SeenAt: now}
	n.peers["old"] = &Peer{ID: "old", Hello: Hello{Label: "Old", TXBand: "15m", TXSince: 1}, SeenAt: now.Add(-time.Minute)}
	if p, ok := n.BandHolder("20m", 2000); !ok || p.Label != "B" {
		t.Fatal("B holds 20m longer")
	}
	if _, ok := n.BandHolder("40m", 2000); ok {
		t.Fatal("we hold 40m longer than C")
	}
	if _, ok := n.BandHolder("15m", 2000); ok {
		t.Fatal("expired peer still holds 15m")
	}
	if _, ok := n.BandHolder("", 0); ok {
		t.Fatal("no band")
	}
	n.peers["b"].Working = "K1ABC"
	if p, ok := n.WorkingElsewhere("k1abc"); !ok || p.Label != "B" {
		t.Fatal("working")
	}
}

func TestStorePrunesAndReloads(t *testing.T) {
	path := filepath.Join(t.TempDir(), "p.jsonl")
	now := time.Now()
	s := OpenStore(path, now)
	s.Add(QSO{ID: "1", Origin: "A", Time: now.Add(-100 * 24 * time.Hour).Unix()})
	s.Add(QSO{ID: "2", Origin: "A", Time: now.Unix()})
	if s.Add(QSO{ID: "2"}) {
		t.Fatal("duplicate id")
	}
	s2 := OpenStore(path, now)
	if s2.Len() != 1 || s2.LastFrom("A") != now.Unix() || s2.LatestForeign("B") != now.Unix() || s2.LatestForeign("A") != 0 {
		t.Fatalf("reload %d", s2.Len())
	}
	if s3 := OpenStore(path, now); s3.Len() != 1 {
		t.Fatal("pruned file")
	}
}

// Two real UDP nodes on the loopback interface (unicast partners).
func TestUDPLoopback(t *testing.T) {
	u1, err := ListenUDP(52188, false, []string{"127.0.0.1:52189"})
	if err != nil {
		t.Skip(err)
	}
	u2, err := ListenUDP(52189, false, []string{"127.0.0.1:52188"})
	if err != nil {
		u1.Close()
		t.Skip(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n1 := NewNode(Config{Group: "x"}, u1, OpenStore("", time.Now()))
	n2 := NewNode(Config{Group: "x"}, u2, OpenStore("", time.Now()))
	g := &got{}
	n2.OnQSO = g.add
	n1.SetHello(Hello{Label: "one"})
	n2.SetHello(Hello{Label: "two"})
	go n1.Run(ctx)
	go n2.Run(ctx)
	waitFor(t, "udp peers", func() bool { return len(n1.Peers()) == 1 && len(n2.Peers()) == 1 })
	n1.Publish(QSO{Station: "DA2E", Call: "K1ABC", Band: "20m", Mode: "FT8", Time: time.Now().Unix()})
	waitFor(t, "udp qso", func() bool { return g.n() == 1 })
}

// Two instances on one computer share the port through the multicast
// group (Linux/Windows/macOS allow several listeners).
func TestUDPMulticastSamePort(t *testing.T) {
	u1, err := ListenUDP(52288, true, nil)
	if err != nil || !u1.Multicast {
		t.Skipf("no multicast: %v", err)
	}
	u2, err := ListenUDP(52288, true, nil)
	if err != nil || !u2.Multicast {
		u1.Close()
		t.Skipf("second listener: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	n1 := NewNode(Config{Group: "x"}, u1, OpenStore("", time.Now()))
	n2 := NewNode(Config{Group: "x"}, u2, OpenStore("", time.Now()))
	n1.SetHello(Hello{Label: "a"})
	n2.SetHello(Hello{Label: "b"})
	go n1.Run(ctx)
	go n2.Run(ctx)
	for i := 0; i < 250; i++ {
		if len(n1.Peers()) == 1 && len(n2.Peers()) == 1 {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Skip("multicast not delivered here (no route)")
}
