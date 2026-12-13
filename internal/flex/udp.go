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
				handle(p)
			}
		}
	}()
	return nil
}

// VitaPort is the radio's UDP port for VITA-49 streams.
const VitaPort = 4991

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
