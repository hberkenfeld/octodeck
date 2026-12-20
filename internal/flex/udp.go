package flex

import (
	"context"
	"fmt"
	"net"
	"time"
)

// StartUDP opens a local UDP port, tells the radio to send VITA-49 streams
// to it ("client udpport") and calls handle for every parsed packet until
// ctx is cancelled or the connection ends. ctx controls the lifetime of the
// receiver, not just the setup. handle runs on the receive
// goroutine and must not keep p.Payload after it returns.
func (c *Client) StartUDP(ctx context.Context, handle func(p VitaPacket)) error {
	conn, err := net.ListenUDP("udp", &net.UDPAddr{})
	if err != nil {
		return fmt.Errorf("flex: UDP listen: %w", err)
	}
	if c.wanUDP != nil {
		// SmartLink: no "client udpport"; the radio learns our address from
		// the udp_register datagrams.
		c.mu.Lock()
		c.udp, c.udpDest = conn, c.wanUDP
		c.mu.Unlock()
		c.startWANUDP(ctx, conn)
		c.receiveUDP(ctx, conn, handle)
		return nil
	}
	port := conn.LocalAddr().(*net.UDPAddr).Port
	host, _, _ := net.SplitHostPort(c.conn.RemoteAddr().String())
	dest, err := net.ResolveUDPAddr("udp", net.JoinHostPort(host, fmt.Sprint(VitaPort)))
	if err != nil {
		conn.Close()
		return err
	}
	cmdCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	r, err := c.Command(cmdCtx, fmt.Sprintf("client udpport %d", port))
	if err != nil {
		conn.Close()
		return err
	}
	if !r.OK() {
		conn.Close()
		return fmt.Errorf("flex: client udpport: %08X %s", r.Code, r.Text)
	}

	c.mu.Lock()
	c.udp, c.udpDest = conn, dest
	c.mu.Unlock()

	// The radio sends its VITA streams from UDP port 4993 to the address of
	// the TCP connection. A firewall or VPN/NAT gateway (e.g. ZeroTier
	// routing) drops that unsolicited inbound UDP while TCP works. A byte to
	// the radio's command port (registration) and one every 5 s to the
	// radio's sending port keep the return path open (as AetherSDR does).
	keepalive := func(port int) {
		if a, err := net.ResolveUDPAddr("udp", net.JoinHostPort(host, fmt.Sprint(port))); err == nil {
			_, _ = conn.WriteToUDP([]byte{0}, a)
		}
	}
	keepalive(CommandPort)
	keepalive(VitaSourcePort)
	go func() {
		t := time.NewTicker(udpKeepaliveEvery)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.Done():
				return
			case <-t.C:
				keepalive(VitaSourcePort)
			}
		}
	}()

	c.receiveUDP(ctx, conn, handle)
	return nil
}

// receiveUDP reads VITA packets until ctx ends or the connection closes.
func (c *Client) receiveUDP(ctx context.Context, conn *net.UDPConn, handle func(p VitaPacket)) {
	go func() {
		select {
		case <-ctx.Done():
		case <-c.Done():
		}
		conn.Close()
	}()
	go func() {
		buf := make([]byte, 64*1024)
		for {
			n, _, err := conn.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if p, err := ParseVita(buf[:n]); err == nil {
				c.udpRx.Add(1)
				handle(p)
			}
		}
	}()
}

// VitaPort is the radio's UDP port for VITA-49 streams.
const VitaPort = 4991

const (
	// CommandPort is the radio's TCP/UDP command port.
	CommandPort = 4992
	// VitaSourcePort is the port the radio sends its VITA streams from.
	VitaSourcePort    = 4993
	udpKeepaliveEvery = 5 * time.Second
)

// UDPReceived returns the number of VITA packets received so far.
func (c *Client) UDPReceived() uint64 { return c.udpRx.Load() }

// SendVita sends a VITA-49 packet to the radio from the socket opened by
// StartUDP.
func (c *Client) SendVita(pkt []byte) error {
	c.mu.Lock()
	conn, dest := c.udp, c.udpDest
	c.mu.Unlock()
	if conn == nil {
		return fmt.Errorf("flex: UDP not started")
	}
	_, err := conn.WriteToUDP(pkt, dest)
	return err
}

// RemoteHost returns the radio's address of the TCP connection.
func (c *Client) RemoteHost() string {
	host, _, _ := net.SplitHostPort(c.conn.RemoteAddr().String())
	return host
}
