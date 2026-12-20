package flex

import (
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"
)

// SmartLink (WAN) connection: the radio is reached at its public address
// over TLS with a self-signed certificate. The first command must be
// "wan validate handle=<h>" with the handle from the SmartLink server; the
// radio then sends the version and handle lines as on the LAN. Audio and
// meters come over UDP from the radio's public UDP port after the client
// registers there with "client udp_register handle=0x<HANDLE>".

const (
	wanRegisterEvery  = 50 * time.Millisecond // until the first VITA packet
	wanKeepaliveEvery = 5 * time.Second       // afterwards
	wanRegisterMax    = 30 * time.Second
)

// ErrCertChanged means the radio's certificate differs from the pinned one.
var ErrCertChanged = errors.New("flex: the radio's certificate has changed")

// CertPin decides on the radio's certificate (SHA-256 of the DER, hex):
// return nil to accept (and pin it on first use), an error to refuse.
type CertPin func(fingerprint string) error

// DialWAN connects to a radio over SmartLink: TLS to host:tlsPort,
// "wan validate handle=<wanHandle>", then the usual handshake. udpPort is
// the radio's public UDP port for StartUDP.
func DialWAN(ctx context.Context, host string, tlsPort, udpPort int, wanHandle string, pin CertPin) (*Client, error) {
	if host == "" || tlsPort <= 0 || udpPort <= 0 {
		return nil, errors.New("flex: SmartLink radio without public address or ports")
	}
	udpAddr, err := net.ResolveUDPAddr("udp", net.JoinHostPort(host, strconv.Itoa(udpPort)))
	if err != nil {
		return nil, err
	}
	cfg := &tls.Config{
		// The radio's certificate is self-signed: checked by its pinned
		// fingerprint instead of a CA (trust on first use).
		InsecureSkipVerify: true, //nolint:gosec // verified in VerifyConnection
		MinVersion:         tls.VersionTLS12,
		VerifyConnection: func(cs tls.ConnectionState) error {
			if len(cs.PeerCertificates) == 0 {
				return errors.New("flex: the radio sent no certificate")
			}
			if pin == nil {
				return nil
			}
			sum := sha256.Sum256(cs.PeerCertificates[0].Raw)
			return pin(hex.EncodeToString(sum[:]))
		},
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: cfg}
	conn, err := d.DialContext(ctx, "tcp", net.JoinHostPort(host, strconv.Itoa(tlsPort)))
	if err != nil {
		return nil, fmt.Errorf("flex: SmartLink TLS: %w", err)
	}
	c := newClient(conn)
	c.wanUDP = udpAddr
	c.seq = 1
	_ = conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := conn.Write([]byte(FormatCommand(1, "wan validate handle="+wanHandle))); err != nil {
		conn.Close()
		return nil, err
	}
	_ = conn.SetWriteDeadline(time.Time{})
	return handshake(ctx, c)
}

// WAN reports whether the client is connected over SmartLink.
func (c *Client) WAN() bool { return c.wanUDP != nil }

// udpRegisterCommand is "client udp_register handle=0x<8 hex digits>".
func udpRegisterCommand(handle string) string {
	h := strings.ToUpper(strings.TrimPrefix(strings.TrimPrefix(handle, "0x"), "0X"))
	if len(h) < 8 {
		h = strings.Repeat("0", 8-len(h)) + h
	}
	return "client udp_register handle=0x" + h
}

// startWANUDP registers the UDP socket at the radio's public UDP port:
// every 50 ms until the first packet (at most 30 s), then every 5 s.
func (c *Client) startWANUDP(ctx context.Context, conn *net.UDPConn) {
	reg := []byte(udpRegisterCommand(c.handle))
	dest := c.wanUDP
	go func() {
		_, _ = conn.WriteToUDP(reg, dest)
		t := time.NewTicker(wanRegisterEvery)
		defer t.Stop()
		start := time.Now()
		fast := true
		for {
			select {
			case <-ctx.Done():
				return
			case <-c.Done():
				return
			case <-t.C:
				if fast && (c.udpRx.Load() > 0 || time.Since(start) > wanRegisterMax) {
					fast = false
					t.Reset(wanKeepaliveEvery)
				}
				_, _ = conn.WriteToUDP(reg, dest)
			}
		}
	}()
}
