package smartlink

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestLoginAndRefresh(t *testing.T) {
	var got []map[string]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/oauth/token" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		got = append(got, b)
		switch {
		case b["password"] == "secret" || b["refresh_token"] == "R1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": "ID", "refresh_token": "R1", "expires_in": 36000})
		case b["refresh_token"] == "R2":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": "ID2", "expires_in": 36000}) // keeps the old refresh token
		default:
			w.WriteHeader(http.StatusForbidden)
			_ = json.NewEncoder(w).Encode(map[string]any{"error": "invalid_grant", "error_description": "Wrong email or password."})
		}
	}))
	defer srv.Close()
	a := &Auth{BaseURL: srv.URL, ClientID: "CID", HTTP: srv.Client()}
	ctx := context.Background()

	tk, err := a.Login(ctx, " df1qr@example.org ", "secret")
	if err != nil || tk.IDToken != "ID" || tk.RefreshToken != "R1" || tk.Expires.IsZero() {
		t.Fatalf("login %+v %v", tk, err)
	}
	b := got[0]
	if b["grant_type"] != "http://auth0.com/oauth/grant-type/password-realm" || b["realm"] != "Username-Password-Authentication" ||
		b["username"] != "df1qr@example.org" || b["client_id"] != "CID" || !strings.Contains(b["scope"], "offline_access") {
		t.Fatalf("login request %v", b)
	}
	if _, err := a.Login(ctx, "x@example.org", "wrong"); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("wrong password: %v", err)
	}
	if tk, err := a.Refresh(ctx, "R2"); err != nil || tk.IDToken != "ID2" || tk.RefreshToken != "R2" {
		t.Fatalf("refresh %+v %v", tk, err)
	}
	if got[len(got)-1]["grant_type"] != "refresh_token" {
		t.Fatalf("refresh request %v", got[len(got)-1])
	}
	if _, err := a.Refresh(ctx, "dead"); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("dead token: %v", err)
	}
	if _, err := a.Refresh(ctx, ""); !errors.Is(err, ErrTokenRevoked) {
		t.Fatalf("empty token: %v", err)
	}
}

func TestParseRadioList(t *testing.T) {
	line := "radio list name=FLEX-6700 radio_name=DA2E\x7fHome callsign=DA2E serial=1234-5678 model=FLEX-6700 status=Available public_ip=203.0.113.5 public_tls_port=4994 public_udp_port=4993 upnp_supported=0 gui_client_programs=SmartSDR-Win,OctoDeck gui_client_stations=PC1,PC2" +
		"|serial=9999 model=FLEX-8600 public_ip=198.51.100.7 public_tls_port=-1 public_udp_port=-1 upnp_supported=1 public_upnp_tls_port=21000 public_upnp_udp_port=22000" +
		"|serial=7777 public_ip=192.0.2.1 upnp_supported=0|name=noserial"
	ev, ok := parseLine(line)
	if !ok || len(ev.Radios) != 3 {
		t.Fatalf("%+v", ev)
	}
	r := ev.Radios[0]
	if r.Name != "DA2E Home" || r.Serial != "1234-5678" || r.TLSPort != 4994 || r.UDPPort != 4993 || r.HolePunch || !r.Reachable() ||
		len(r.GUIClients) != 2 || r.GUIClients[1] != "OctoDeck (PC2)" {
		t.Errorf("manual ports: %+v", r)
	}
	if r := ev.Radios[1]; r.TLSPort != 21000 || r.UDPPort != 22000 || r.HolePunch || r.Status != "Unknown" {
		t.Errorf("upnp: %+v", r)
	}
	if r := ev.Radios[2]; r.TLSPort != -1 || !r.HolePunch || r.Reachable() {
		t.Errorf("hole punch: %+v", r)
	}
	if ev, _ := parseLine("radio connect_ready handle=0x12AB serial=1234-5678"); ev.Ready == nil || ev.Ready.Handle != "0x12AB" {
		t.Errorf("connect_ready %+v", ev)
	}
	if ev, _ := parseLine("application info public_ip=203.0.113.9"); ev.PublicIP != "203.0.113.9" {
		t.Errorf("info %+v", ev)
	}
	if ev, _ := parseLine("application registration_invalid"); !ev.Invalid {
		t.Errorf("invalid %+v", ev)
	}
	if _, ok := parseLine("application user_settings callsign=DA2E"); ok {
		t.Error("user_settings should be ignored")
	}
}

// fakeServer is a TLS line server like smartlink.flexradio.com.
func fakeServer(t *testing.T, handle func(lines <-chan string, w func(string))) (addr string, pool *x509.CertPool) {
	t.Helper()
	hs := httptest.NewUnstartedServer(nil)
	hs.StartTLS()
	cert := hs.TLS.Certificates[0]
	pool = x509.NewCertPool()
	pool.AddCert(hs.Certificate())
	hs.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		c, err := ln.Accept()
		if err != nil {
			return
		}
		defer c.Close()
		lines := make(chan string, 16)
		go func() {
			sc := bufio.NewScanner(c)
			for sc.Scan() {
				lines <- sc.Text()
			}
			close(lines)
		}()
		handle(lines, func(s string) { _, _ = c.Write([]byte(s + "\n")) })
	}()
	return ln.Addr().String(), pool
}

func TestServerRegisterListConnect(t *testing.T) {
	addr, pool := fakeServer(t, func(lines <-chan string, w func(string)) {
		reg := <-lines
		if !strings.HasPrefix(reg, "application register name=OctoDeck platform=") || !strings.HasSuffix(reg, " token=IDTOKEN") {
			w("application registration_invalid")
			return
		}
		w("application info public_ip=203.0.113.9")
		w("radio list name=FLEX-6700 serial=1234-5678 public_ip=203.0.113.5 public_tls_port=4994 public_udp_port=4993 upnp_supported=0 status=Available")
		for l := range lines {
			if l == "application connect serial=1234-5678 hole_punch_port=0" {
				w("radio connect_ready handle=0x4F2A serial=1234-5678")
			}
		}
	})
	ctx := context.Background()
	host, _, _ := net.SplitHostPort(addr)
	s, err := Dial(ctx, addr, "IDTOKEN", &tls.Config{RootCAs: pool, ServerName: host})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	deadline := time.After(3 * time.Second)
	var radios []Radio
	for radios == nil {
		select {
		case ev := <-s.Events():
			radios = ev.Radios
		case <-deadline:
			t.Fatal("no radio list")
		}
	}
	if len(radios) != 1 || radios[0].Serial != "1234-5678" || len(s.Radios()) != 1 {
		t.Fatalf("radios %+v", radios)
	}
	r, err := s.Connect(ctx, "1234-5678", 0)
	if err != nil || r.Handle != "0x4F2A" {
		t.Fatalf("connect %+v %v", r, err)
	}
}

func TestServerRegistrationInvalid(t *testing.T) {
	addr, pool := fakeServer(t, func(lines <-chan string, w func(string)) {
		<-lines
		w("application registration_invalid")
	})
	host, _, _ := net.SplitHostPort(addr)
	s, err := Dial(context.Background(), addr, "BAD", &tls.Config{RootCAs: pool, ServerName: host})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	invalid, closed := false, false
	for ev := range s.Events() {
		if ev.Invalid {
			invalid = true
		}
		if ev.Disconnected != nil {
			closed = true
		}
	}
	if !invalid || !closed {
		t.Fatalf("invalid %v closed %v", invalid, closed)
	}
}

func TestStore(t *testing.T) {
	s := NewStore(t.TempDir() + "/smartlink.json")
	if tok, err := s.Token("x@example.org"); err != nil || tok != "" {
		t.Fatalf("empty store: %q %v", tok, err)
	}
	if err := s.SetToken(" DF1QR@Example.org ", "R1"); err != nil {
		t.Fatal(err)
	}
	if tok, _ := s.Token("df1qr@example.org"); tok != "R1" {
		t.Fatalf("token %q", tok)
	}
	if acc, _ := s.Accounts(); len(acc) != 1 || acc[0] != "df1qr@example.org" {
		t.Fatalf("accounts %v", acc)
	}
	pinned, set, err := s.Pin("1234")
	if err != nil || pinned != "" {
		t.Fatalf("pin %q %v", pinned, err)
	}
	if err := set("abc"); err != nil {
		t.Fatal(err)
	}
	if pinned, _, _ := s.Pin("1234"); pinned != "abc" {
		t.Fatalf("pinned %q", pinned)
	}
	if err := s.Remove("df1qr@example.org"); err != nil {
		t.Fatal(err)
	}
	if acc, _ := s.Accounts(); len(acc) != 0 {
		t.Fatalf("after remove %v", acc)
	}
	if pinned, _, _ := s.Pin("1234"); pinned != "abc" {
		t.Fatal("pin lost on logout")
	}
}
