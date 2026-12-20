package flex

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestUDPRegisterCommand(t *testing.T) {
	for in, want := range map[string]string{
		"12AB34CD": "client udp_register handle=0x12AB34CD",
		"0x4f2a":   "client udp_register handle=0x00004F2A",
		"0000ABCD": "client udp_register handle=0x0000ABCD",
	} {
		if got := udpRegisterCommand(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

// fakeWANRadio: TLS command port that wants "wan validate" first, and a UDP
// port that answers udp_register with a VITA packet.
func fakeWANRadio(t *testing.T) (host string, tlsPort, udpPort int, validated chan string, registered *atomic.Int32) {
	t.Helper()
	hs := httptest.NewUnstartedServer(nil)
	hs.StartTLS()
	cert := hs.TLS.Certificates[0]
	hs.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	pc, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	validated = make(chan string, 1)
	registered = &atomic.Int32{}
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		sc := bufio.NewScanner(conn)
		if !sc.Scan() {
			return
		}
		first := sc.Text()
		validated <- first
		if first != "C1|wan validate handle=WANH" {
			return
		}
		conn.Write([]byte("V1.4.0.0\nH12AB34CD\n"))
		for sc.Scan() {
			seq, _, _ := strings.Cut(strings.TrimPrefix(sc.Text(), "C"), "|")
			conn.Write([]byte("R" + seq + "|0|\n"))
		}
	}()
	go func() {
		buf := make([]byte, 2048)
		for {
			n, from, err := pc.ReadFromUDP(buf)
			if err != nil {
				return
			}
			if string(buf[:n]) == "client udp_register handle=0x12AB34CD" {
				if registered.Add(1) == 1 {
					pc.WriteToUDP(buildDAXPacket(0x04000008, 0, []int16{1, 2, 3, 4}), from)
				}
			}
		}
	}()
	return "127.0.0.1", ln.Addr().(*net.TCPAddr).Port, pc.LocalAddr().(*net.UDPAddr).Port, validated, registered
}

func TestDialWAN(t *testing.T) {
	host, tlsPort, udpPort, validated, registered := fakeWANRadio(t)
	var pinned string
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := DialWAN(ctx, host, tlsPort, udpPort, "WANH", func(fp string) error { pinned = fp; return nil })
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if first := <-validated; first != "C1|wan validate handle=WANH" {
		t.Fatalf("first command %q", first)
	}
	if c.Handle() != "12AB34CD" || c.Version() != "1.4.0.0" || !c.WAN() || len(pinned) != 64 {
		t.Fatalf("handle %q version %q wan %v pin %q", c.Handle(), c.Version(), c.WAN(), pinned)
	}
	// Commands after the validation use the next sequence numbers.
	if r, err := c.Command(ctx, "client gui"); err != nil || !r.OK() {
		t.Fatalf("command: %+v %v", r, err)
	}
	got := make(chan VitaPacket, 1)
	if err := c.StartUDP(ctx, func(p VitaPacket) {
		select {
		case got <- p:
		default:
		}
	}); err != nil {
		t.Fatal(err)
	}
	select {
	case p := <-got:
		if p.StreamID != 0x04000008 {
			t.Fatalf("stream %08X", p.StreamID)
		}
	case <-ctx.Done():
		t.Fatal("no VITA packet after udp_register")
	}
	// After the first packet the registration slows down to every 5 s.
	n := registered.Load()
	time.Sleep(300 * time.Millisecond)
	if d := registered.Load() - n; d > 2 {
		t.Fatalf("still registering fast: %d more in 300 ms", d)
	}
}

func TestDialWANCertRefused(t *testing.T) {
	host, tlsPort, udpPort, _, _ := fakeWANRadio(t)
	_, err := DialWAN(context.Background(), host, tlsPort, udpPort, "WANH", func(string) error { return ErrCertChanged })
	if !errors.Is(err, ErrCertChanged) {
		t.Fatalf("err %v", err)
	}
	if _, err := DialWAN(context.Background(), host, 0, udpPort, "WANH", nil); err == nil {
		t.Fatal("no port accepted")
	}
}
