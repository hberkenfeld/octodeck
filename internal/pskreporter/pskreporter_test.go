package pskreporter

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/hex"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func unhex(t *testing.T, s string) []byte {
	b, err := hex.DecodeString(strings.ReplaceAll(s, " ", ""))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// The receiver template as published on pskreporter.info/pskdev.html.
func TestTemplates(t *testing.T) {
	want := unhex(t, "00 03 00 24 99 92 00 03 00 01 80 02 FF FF 00 00 76 8F 80 04 FF FF 00 00 76 8F 80 08 FF FF 00 00 76 8F 00 00")
	if got := receiverTemplate(false); !bytes.Equal(got, want) {
		t.Fatalf("receiver template\n got %X\nwant %X", got, want)
	}
	st := senderTemplate()
	if !bytes.HasPrefix(st, unhex(t, "00 02 00 44 99 93 00 08 80 01 FF FF 00 00 76 8F")) || !bytes.HasSuffix(st, unhex(t, "80 03 FF FF 00 00 76 8F 00 96 00 04")) {
		t.Fatalf("sender template %X", st)
	}
}

func TestPacket(t *testing.T) {
	now := time.Unix(1765700000, 0)
	rcv := Receiver{Call: "DA2E", Locator: "JO31LK", Software: "OctoDeck 0.1.2"}
	spots := []Spot{{Call: "K1ABC", Locator: "FN42", FreqHz: 14075123, SNR: -12, Mode: "FT8", Time: now}}
	p := buildPacket(rcv, spots, 7, 0x01020304, now, true)
	if binary.BigEndian.Uint16(p[0:]) != 10 || int(binary.BigEndian.Uint16(p[2:])) != len(p) ||
		binary.BigEndian.Uint32(p[8:]) != 7 || binary.BigEndian.Uint32(p[12:]) != 0x01020304 {
		t.Fatalf("header %X", p[:16])
	}
	if len(p)%4 != 0 {
		t.Fatalf("length %d not padded", len(p))
	}
	for _, s := range []string{"DA2E", "JO31LK", "OctoDeck 0.1.2", "K1ABC", "FN42", "FT8"} {
		if !bytes.Contains(p, []byte(s)) {
			t.Errorf("%q missing", s)
		}
	}
	noTmpl := buildPacket(rcv, spots, 8, 1, now, false)
	if bytes.Contains(noTmpl, []byte{0x00, 0x02, 0x00, 0x44, 0x99, 0x93}) || !bytes.Contains(noTmpl, []byte{0x99, 0x93}) {
		t.Fatal("template sent again / sender set missing")
	}
}

func TestReporterSendsAndDedupes(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	r := New(pc.LocalAddr().String())
	r.SetReceiver(Receiver{Call: "DA2E", Locator: "JO31", Software: "OctoDeck"})
	now := time.Now()
	r.Add(Spot{Call: "K1ABC", Locator: "FN42", FreqHz: 14075000, SNR: -5, Mode: "FT8", Time: now})
	r.Add(Spot{Call: "K1ABC", FreqHz: 14075100, SNR: -3, Mode: "FT8", Time: now}) // same band: one record, locator kept
	r.Add(Spot{Call: "<...>", FreqHz: 14075000, Mode: "FT8", Time: now})
	r.Flush(now)
	buf := make([]byte, 2000)
	_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := pc.ReadFrom(buf)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Count(buf[:n], []byte("K1ABC")) != 1 || !bytes.Contains(buf[:n], []byte("FN42")) {
		t.Fatalf("datagram %q", buf[:n])
	}
	if sent, err := r.Status(); sent != 1 || err != nil {
		t.Fatalf("status %d %v", sent, err)
	}
	// Reported within the hour: not again.
	r.Add(Spot{Call: "K1ABC", FreqHz: 14075000, Mode: "FT8", Time: now.Add(10 * time.Minute)})
	r.mu.Lock()
	n2 := len(r.pending)
	r.mu.Unlock()
	if n2 != 0 {
		t.Fatal("repeated within the hour")
	}
}

func TestHeard(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Query().Get("senderCallsign") != "DA2E" || req.URL.Query().Get("flowStartSeconds") != "-3600" {
			http.Error(w, "bad query", 400)
			return
		}
		_, _ = w.Write([]byte(`<?xml version="1.0"?><receptionReports currentSeconds="1765700000">
<lastSequenceNumber value="1"/>
<receptionReport receiverCallsign="K1ABC" receiverLocator="FN42aa" senderCallsign="DA2E" frequency="14075512" flowStartSeconds="1765699000" mode="FT8" sNR="-14"/>
<receptionReport receiverCallsign="JA1XY" receiverLocator="PM95" senderCallsign="DA2E" frequency="14075600" flowStartSeconds="1765699500" mode="FT8"/>
</receptionReports>`))
	}))
	defer srv.Close()
	got, err := Heard(context.Background(), nil, srv.URL, "da2e", time.Hour)
	if err != nil || len(got) != 2 {
		t.Fatalf("%v %v", got, err)
	}
	if got[0].Receiver != "JA1XY" || got[0].SNR != nil || got[1].SNR == nil || *got[1].SNR != -14 || got[1].FreqHz != 14075512 {
		t.Fatalf("%+v", got)
	}
}

// The first three packets carry the templates (receiver template with the
// decoding software), later ones not until an hour has passed.
func TestTemplatesInFirstThreePackets(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	r := New(pc.LocalAddr().String())
	r.SetReceiver(Receiver{Call: "DA2E", Locator: "JO31", Software: "OctoDeck 0.4.0"})
	tmpl := receiverTemplate(false)
	now := time.Now()
	buf := make([]byte, 4000)
	for i, call := range []string{"K1ABC", "K2ABC", "K3ABC", "K4ABC"} {
		r.Add(Spot{Call: call, FreqHz: 14075000, Mode: "FT8", Time: now})
		r.Flush(now.Add(time.Duration(i) * 5 * time.Minute))
		_ = pc.SetReadDeadline(time.Now().Add(2 * time.Second))
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(buf[:n], []byte("OctoDeck 0.4.0")) {
			t.Fatalf("packet %d without software", i+1)
		}
		if has := bytes.Contains(buf[:n], tmpl); has != (i < 3) {
			t.Fatalf("packet %d: template %v", i+1, has)
		}
	}
}
