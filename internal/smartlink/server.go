package smartlink

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Server address of the SmartLink service.
const (
	ServerHost = "smartlink.flexradio.com"
	ServerPort = 443
)

const (
	pingEvery   = 10 * time.Second
	maxLine     = 64 << 10
	connectWait = 15 * time.Second
)

// Radio is a radio of the account as the server lists it.
type Radio struct {
	Serial   string `json:"serial"`
	Name     string `json:"name"`
	Callsign string `json:"callsign"`
	Model    string `json:"model"`
	Status   string `json:"status"` // e.g. "Available", "In_Use"
	PublicIP string `json:"publicIP"`
	// Ports to use: manual port forwarding first, else UPnP; -1 = none.
	TLSPort int `json:"tlsPort"`
	UDPPort int `json:"udpPort"`
	// HolePunch: neither forwarded ports nor UPnP – a direct connection
	// needs UDP hole punching.
	HolePunch bool `json:"holePunch"`
	// GUI clients connected now (program names, stations).
	GUIClients []string `json:"guiClients"`
}

// Reachable reports whether the radio can be connected to without hole
// punching.
func (r Radio) Reachable() bool { return r.PublicIP != "" && r.TLSPort > 0 && r.UDPPort > 0 }

// ConnectReady is the server's answer to a connect request.
type ConnectReady struct {
	Handle string
	Serial string
}

// Event is a message of the server: one of the fields is set.
type Event struct {
	Radios       []Radio       // "radio list"
	Ready        *ConnectReady // "radio connect_ready"
	PublicIP     string        // "application info public_ip="
	Invalid      bool          // "application registration_invalid"
	Disconnected error         // the connection ended (nil error = closed)
}

// Server is a registered connection to the SmartLink server.
type Server struct {
	conn   net.Conn
	events chan Event
	mu     sync.Mutex
	radios []Radio
	ready  chan ConnectReady
	done   chan struct{}
	once   sync.Once
}

// Dial connects to addr ("" = smartlink.flexradio.com:443) and registers
// with the id token. cfg nil = default TLS checks of the server name.
func Dial(ctx context.Context, addr, idToken string, cfg *tls.Config) (*Server, error) {
	if addr == "" {
		addr = net.JoinHostPort(ServerHost, strconv.Itoa(ServerPort))
	}
	if cfg == nil {
		host, _, _ := net.SplitHostPort(addr)
		cfg = &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}
	}
	d := tls.Dialer{NetDialer: &net.Dialer{Timeout: 15 * time.Second}, Config: cfg}
	c, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, fmt.Errorf("SmartLink server: %w", err)
	}
	s := &Server{conn: c, events: make(chan Event, 16), ready: make(chan ConnectReady, 1), done: make(chan struct{})}
	if err := s.write(fmt.Sprintf("application register name=OctoDeck platform=%s token=%s", platform(), idToken)); err != nil {
		c.Close()
		return nil, err
	}
	go s.read()
	go s.ping()
	return s, nil
}

// platform names the operating system for the server.
func platform() string {
	switch runtime.GOOS {
	case "windows":
		return "Windows"
	case "darwin":
		return "macOS"
	default:
		return "Linux"
	}
}

// Events delivers the server messages; closed when the connection ends.
func (s *Server) Events() <-chan Event { return s.events }

// Radios returns the last radio list.
func (s *Server) Radios() []Radio {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Radio(nil), s.radios...)
}

// Connect asks the server to prepare a connection to the radio and waits
// for the handle (at most 15 s). holePunchPort 0 = no hole punching.
func (s *Server) Connect(ctx context.Context, serial string, holePunchPort int) (ConnectReady, error) {
	for {
		select {
		case <-s.ready: // drop a stale answer
			continue
		default:
		}
		break
	}
	if err := s.write(fmt.Sprintf("application connect serial=%s hole_punch_port=%d", serial, holePunchPort)); err != nil {
		return ConnectReady{}, err
	}
	t := time.NewTimer(connectWait)
	defer t.Stop()
	for {
		select {
		case r := <-s.ready:
			if r.Serial == "" || r.Serial == serial {
				return r, nil
			}
		case <-t.C:
			return ConnectReady{}, errors.New("SmartLink: the radio did not answer the connect request (15 s)")
		case <-s.done:
			return ConnectReady{}, errors.New("SmartLink: connection to the server lost")
		case <-ctx.Done():
			return ConnectReady{}, ctx.Err()
		}
	}
}

// DisconnectUsers asks the server to disconnect a GUI client from the radio
// (handle as listed, "" = all).
func (s *Server) DisconnectUsers(serial, handle string) error {
	cmd := "application disconnect_users serial=" + serial
	if handle != "" {
		cmd += " handle=" + handle
	}
	return s.write(cmd)
}

// Close ends the connection.
func (s *Server) Close() error {
	s.once.Do(func() { close(s.done) })
	return s.conn.Close()
}

func (s *Server) write(line string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = s.conn.SetWriteDeadline(time.Now().Add(10 * time.Second))
	_, err := s.conn.Write([]byte(line + "\n"))
	return err
}

func (s *Server) ping() {
	t := time.NewTicker(pingEvery)
	defer t.Stop()
	for {
		select {
		case <-t.C:
			if s.write("ping from client") != nil {
				return
			}
		case <-s.done:
			return
		}
	}
}

func (s *Server) read() {
	defer close(s.events)
	sc := bufio.NewScanner(s.conn)
	sc.Buffer(make([]byte, 4096), maxLine)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		ev, ok := parseLine(line)
		if !ok {
			continue
		}
		if ev.Radios != nil {
			s.mu.Lock()
			s.radios = ev.Radios
			s.mu.Unlock()
		}
		if ev.Ready != nil {
			select {
			case s.ready <- *ev.Ready:
			default:
			}
		}
		s.emit(ev)
	}
	select {
	case <-s.done:
		s.emit(Event{Disconnected: nil})
	default:
		err := sc.Err()
		if err == nil {
			err = errors.New("SmartLink server closed the connection")
		}
		s.emit(Event{Disconnected: err})
	}
	s.once.Do(func() { close(s.done) })
}

func (s *Server) emit(ev Event) {
	select {
	case s.events <- ev:
	default: // nobody reads: drop, the last list is kept in Radios()
	}
}

// parseLine reads one server message.
func parseLine(line string) (Event, bool) {
	switch {
	case strings.HasPrefix(line, "radio list"):
		return Event{Radios: parseRadioList(strings.TrimSpace(strings.TrimPrefix(line, "radio list")))}, true
	case strings.HasPrefix(line, "radio connect_ready"):
		kv := keyValues(line)
		return Event{Ready: &ConnectReady{Handle: kv["handle"], Serial: kv["serial"]}}, true
	case strings.HasPrefix(line, "application registration_invalid"):
		return Event{Invalid: true}, true
	case strings.HasPrefix(line, "application info"):
		return Event{PublicIP: keyValues(line)["public_ip"]}, true
	}
	return Event{}, false
}

// parseRadioList reads "name=… serial=… …|name=… …".
func parseRadioList(body string) []Radio {
	out := []Radio{}
	for _, part := range strings.Split(body, "|") {
		kv := keyValues(part)
		if kv["serial"] == "" {
			continue
		}
		r := Radio{
			Serial: kv["serial"], Callsign: kv["callsign"], Model: kv["model"],
			Status: kv["status"], PublicIP: kv["public_ip"], TLSPort: -1, UDPPort: -1,
		}
		r.Name = kv["radio_name"]
		if r.Name == "" {
			r.Name = kv["name"]
		}
		if r.Status == "" {
			r.Status = "Unknown"
		}
		manualTLS, manualUDP := atoi(kv["public_tls_port"]), atoi(kv["public_udp_port"])
		upnp := kv["upnp_supported"] == "1"
		upnpTLS, upnpUDP := atoi(kv["public_upnp_tls_port"]), atoi(kv["public_upnp_udp_port"])
		switch {
		case manualTLS > 0 && manualUDP > 0:
			r.TLSPort, r.UDPPort = manualTLS, manualUDP
		case upnp && upnpTLS > 0 && upnpUDP > 0:
			r.TLSPort, r.UDPPort = upnpTLS, upnpUDP
		}
		r.HolePunch = !upnp && !(r.TLSPort > 0 && r.UDPPort > 0)
		progs := splitList(kv["gui_client_programs"])
		stations := splitList(kv["gui_client_stations"])
		for i, p := range progs {
			if i < len(stations) && stations[i] != "" {
				p += " (" + stations[i] + ")"
			}
			r.GUIClients = append(r.GUIClients, p)
		}
		out = append(out, r)
	}
	return out
}

// keyValues reads space separated key=value words. FlexRadio encodes
// spaces inside values as 0x7F.
func keyValues(s string) map[string]string {
	kv := map[string]string{}
	for _, w := range strings.Fields(s) {
		if i := strings.IndexByte(w, '='); i > 0 {
			kv[w[:i]] = strings.ReplaceAll(w[i+1:], "\x7f", " ")
		}
	}
	return kv
}

func splitList(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(s, ",")
}

func atoi(s string) int {
	if s == "" {
		return -1
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return -1
	}
	return n
}
