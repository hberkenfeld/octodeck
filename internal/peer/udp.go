package peer

import (
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

// UDP is the network transport: multicast in the LAN and unicast to
// partners.
type UDP struct {
	in        *net.UDPConn
	out       *net.UDPConn
	group     *net.UDPAddr // nil = no multicast
	partners  []string
	mu        sync.Mutex
	resolved  []*net.UDPAddr
	resolveAt time.Time
	port      int
	learned   map[string]time.Time // host → last valid datagram
	// Multicast is false when the multicast group could not be joined; the
	// node then only reaches the partners.
	Multicast bool
}

// ListenUDP opens the transport on port. With multicast, the group is
// joined on the default interface; several instances on one computer can
// listen on the same port. Partners are "host" or "host:port".
func ListenUDP(port int, multicast bool, partners []string) (*UDP, error) {
	if port <= 0 {
		port = DefaultPort
	}
	u := &UDP{port: port, learned: map[string]time.Time{}}
	for _, p := range partners {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if _, _, err := net.SplitHostPort(p); err != nil {
			p = net.JoinHostPort(p, fmt.Sprint(port))
		}
		u.partners = append(u.partners, p)
	}
	if multicast {
		g := &net.UDPAddr{IP: net.ParseIP(MulticastIP), Port: port}
		if c, err := net.ListenMulticastUDP("udp4", nil, g); err == nil {
			_ = c.SetReadBuffer(1 << 20)
			u.in, u.group, u.Multicast = c, g, true
		}
	}
	if u.in == nil {
		c, err := net.ListenUDP("udp4", &net.UDPAddr{Port: port})
		if err != nil {
			return nil, err
		}
		u.in = c
	}
	out, err := net.ListenUDP("udp4", nil)
	if err != nil {
		u.in.Close()
		return nil, err
	}
	u.out = out
	return u, nil
}

func (u *UDP) targets() []*net.UDPAddr {
	u.mu.Lock()
	defer u.mu.Unlock()
	if time.Since(u.resolveAt) > time.Minute || len(u.resolved) == 0 {
		u.resolved = nil
		for _, p := range u.partners {
			if a, err := net.ResolveUDPAddr("udp4", p); err == nil {
				u.resolved = append(u.resolved, a)
			}
		}
		u.resolveAt = time.Now()
	}
	out := append([]*net.UDPAddr(nil), u.resolved...)
	seen := map[string]bool{}
	for _, a := range out {
		seen[a.String()] = true
	}
	for host, at := range u.learned {
		if time.Since(at) > 2*time.Minute {
			delete(u.learned, host)
			continue
		}
		a := &net.UDPAddr{IP: net.ParseIP(host), Port: u.port}
		if a.IP != nil && !seen[a.String()] && !u.isLocal(a.IP) {
			out = append(out, a)
			seen[a.String()] = true
		}
	}
	if u.group != nil {
		out = append(out, u.group)
	}
	return out
}

// Send writes b to the group and all partners.
func (u *UDP) Send(b []byte) error {
	var first error
	for _, a := range u.targets() {
		if _, err := u.out.WriteToUDP(b, a); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Recv reads one datagram.
func (u *UDP) Recv(b []byte) (int, string, error) {
	n, a, err := u.in.ReadFromUDP(b)
	if err != nil {
		return 0, "", err
	}
	return n, a.String(), nil
}

// Close closes both sockets.
func (u *UDP) Close() error {
	u.out.Close()
	return u.in.Close()
}

// Learn remembers the sender of a valid datagram: it gets our datagrams by
// unicast too (a partner entered on one side is enough). Datagrams come
// from an ephemeral port, so only the host is kept; the port is ours.
func (u *UDP) Learn(addr string) {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return
	}
	u.mu.Lock()
	u.learned[host] = time.Now()
	u.mu.Unlock()
}

// isLocal reports whether ip is one of this computer's addresses (other
// windows on this computer are reached by multicast).
func (u *UDP) isLocal(ip net.IP) bool {
	if ip.IsLoopback() {
		return true
	}
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		return false
	}
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.Equal(ip) {
			return true
		}
	}
	return false
}

// TargetList returns where datagrams go (for the diagnostics).
func (u *UDP) TargetList() []string {
	var out []string
	for _, a := range u.targets() {
		out = append(out, a.String())
	}
	return out
}
