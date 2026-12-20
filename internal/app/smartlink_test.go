package app

import (
	"bufio"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/hberkenfeld/octodeck/internal/smartlink"
)

// SmartLink in the service: login keeps only the refresh token, the radio
// list comes from the server after a refresh, logout removes the login.
func TestSmartLinkLoginAndRadios(t *testing.T) {
	cfgDir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", cfgDir)
	t.Setenv("HOME", cfgDir)
	t.Setenv("AppData", cfgDir)

	auth := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var b map[string]string
		_ = json.NewDecoder(r.Body).Decode(&b)
		switch {
		case b["password"] == "pw":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": "ID1", "refresh_token": "R1"})
		case b["refresh_token"] == "R1":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": "ID2", "refresh_token": "R2"})
		case b["refresh_token"] == "R2":
			_ = json.NewEncoder(w).Encode(map[string]any{"id_token": "ID3"})
		default:
			w.WriteHeader(http.StatusForbidden)
		}
	}))
	defer auth.Close()
	oldAuth, oldAddr, oldTLS := smartLinkAuth, smartLinkServerAddr, smartLinkServerTLS
	defer func() { smartLinkAuth, smartLinkServerAddr, smartLinkServerTLS = oldAuth, oldAddr, oldTLS }()
	oldAvail := smartLinkAvailable
	defer func() { smartLinkAvailable = oldAvail }()
	smartLinkAvailable = func() bool { return false }
	if s0, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {}); err == nil {
		if s0.SmartLinkAvailable() || s0.SmartLinkLogin("a@b.c", "pw") == nil {
			t.Fatal("SmartLink usable in a release build")
		}
	}
	smartLinkAvailable = func() bool { return true }
	smartLinkAuth = func() *smartlink.Auth {
		return &smartlink.Auth{BaseURL: auth.URL, ClientID: "C", HTTP: auth.Client()}
	}

	// Fake SmartLink server: accepts tokens ID2/ID3.
	hs := httptest.NewUnstartedServer(nil)
	hs.StartTLS()
	cert := hs.TLS.Certificates[0]
	pool := x509.NewCertPool()
	pool.AddCert(hs.Certificate())
	hs.Close()
	ln, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{Certificates: []tls.Certificate{cert}})
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				sc := bufio.NewScanner(c)
				if !sc.Scan() {
					return
				}
				reg := sc.Text()
				if !strings.HasSuffix(reg, "token=ID2") && !strings.HasSuffix(reg, "token=ID3") {
					c.Write([]byte("application registration_invalid\n"))
					return
				}
				c.Write([]byte("radio list radio_name=DA2E\x7fHome serial=1234 model=FLEX-6700 public_ip=203.0.113.5 public_tls_port=4994 public_udp_port=4993 status=Available\n"))
				for sc.Scan() {
				}
			}(c)
		}
	}()
	smartLinkServerAddr = ln.Addr().String()
	smartLinkServerTLS = &tls.Config{RootCAs: pool, ServerName: "127.0.0.1"}

	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SmartLinkLogin("DA2E@example.org", "wrong"); err == nil {
		t.Fatal("wrong password accepted")
	}
	if err := s.SmartLinkLogin("DA2E@example.org", "pw"); err != nil {
		t.Fatal(err)
	}
	if acc, _ := s.SmartLinkAccounts(); len(acc) != 1 || acc[0] != "da2e@example.org" {
		t.Fatalf("accounts %v", acc)
	}
	radios, err := s.SmartLinkRadios("da2e@example.org")
	if err != nil || len(radios) != 1 || radios[0].Name != "DA2E Home" || !radios[0].Reachable() {
		t.Fatalf("radios %+v %v", radios, err)
	}
	// The renewed refresh token (R2) was kept: a second list works.
	if _, err := s.SmartLinkRadios("da2e@example.org"); err != nil {
		t.Fatalf("second list: %v", err)
	}
	if err := s.SmartLinkLogout("da2e@example.org"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SmartLinkRadios("da2e@example.org"); err == nil {
		t.Fatal("radios after logout")
	}
}
