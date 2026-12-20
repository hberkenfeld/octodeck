package udplog

import (
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

var testQSO = wavelog.QSO{
	Call: "NF3R", Gridsquare: "FN20", Mode: "FT8", FreqHz: 14_075_810,
	TimeOn:  time.Date(2026, 12, 13, 15, 22, 0, 0, time.UTC),
	TimeOff: time.Date(2026, 12, 13, 15, 23, 15, 0, time.UTC),
	RSTSent: "-04", RSTRcvd: "-13", StationCallsign: "DF1QR", MyGridsquare: "JO31",
}

func listen(t *testing.T) (*net.UDPConn, string) {
	t.Helper()
	c, err := net.ListenUDP("udp", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { c.Close() })
	return c, c.LocalAddr().String()
}

func recv(t *testing.T, c *net.UDPConn) []byte {
	t.Helper()
	buf := make([]byte, 64*1024)
	_ = c.SetReadDeadline(time.Now().Add(2 * time.Second))
	n, _, err := c.ReadFromUDP(buf)
	if err != nil {
		t.Fatal(err)
	}
	return buf[:n]
}

func TestN1MM(t *testing.T) {
	c, addr := listen(t)
	if errs := Send([]Target{{Addr: addr, Format: FormatN1MM}}, testQSO, Extra{Country: "K", Continent: "NA", CQZone: 5}); errs != nil {
		t.Fatal(errs)
	}
	data := recv(t, c)
	var got struct {
		XMLName   xml.Name `xml:"contactinfo"`
		Call      string   `xml:"call"`
		MyCall    string   `xml:"mycall"`
		Band      string   `xml:"band"`
		RxFreq    int64    `xml:"rxfreq"`
		Mode      string   `xml:"mode"`
		Timestamp string   `xml:"timestamp"`
		Snt, Rcv  string
		Country   string `xml:"countryprefix"`
	}
	if err := xml.Unmarshal(data, &got); err != nil {
		t.Fatalf("%v\n%s", err, data)
	}
	if got.Call != "NF3R" || got.MyCall != "DF1QR" || got.Band != "14" || got.RxFreq != 1407581 ||
		got.Mode != "FT8" || got.Timestamp != "2026-12-13 15:23:15" || got.Country != "K" {
		t.Errorf("contactinfo %+v\n%s", got, data)
	}
	if !strings.Contains(string(data), "<snt>-04</snt>") || !strings.Contains(string(data), "<rcv>-13</rcv>") {
		t.Errorf("reports missing:\n%s", data)
	}
	if !strings.Contains(string(data), "<operator>DF1QR</operator>") {
		t.Errorf("operator (station call when no operator set):\n%s", data)
	}
	q := testQSO
	q.StationCallsign, q.Operator = "DL26WWA", "df1qr"
	if errs := Send([]Target{{Addr: addr, Format: FormatN1MM}}, q, Extra{}); errs != nil {
		t.Fatal(errs)
	}
	data = recv(t, c)
	if !strings.Contains(string(data), "<mycall>DL26WWA</mycall>") || !strings.Contains(string(data), "<operator>DF1QR</operator>") {
		t.Errorf("special call + operator:\n%s", data)
	}
}

func TestADIFAndWSJTX(t *testing.T) {
	c, addr := listen(t)
	if errs := Send([]Target{{Addr: addr, Format: FormatADIF}, {Addr: addr, Format: FormatWSJTX}}, testQSO, Extra{}); errs != nil {
		t.Fatal(errs)
	}
	adif := recv(t, c)
	if !bytes.Contains(adif, []byte("<call:4>NF3R")) || !bytes.Contains(adif, []byte("<eor>")) {
		t.Errorf("adif %s", adif)
	}
	w := recv(t, c)
	be := binary.BigEndian
	if be.Uint32(w) != 0xadbccbda || be.Uint32(w[4:]) != 2 || be.Uint32(w[8:]) != 12 {
		t.Fatalf("wsjtx header % x", w[:12])
	}
	idLen := be.Uint32(w[12:])
	if string(w[16:16+idLen]) != "OctoDeck" {
		t.Errorf("id %q", w[16:16+idLen])
	}
	rest := w[16+idLen:]
	n := be.Uint32(rest)
	if int(n) != len(rest)-4 || !bytes.Contains(rest[4:], []byte("<call:4>NF3R")) {
		t.Errorf("adif field len %d of %d", n, len(rest)-4)
	}
}

func TestParseTargets(t *testing.T) {
	got, err := ParseTargets("127.0.0.1:12060\n192.168.1.5:2237 wsjtx, logpc:2333 ADIF")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 || got[0].Format != FormatN1MM || got[1].Format != FormatWSJTX || got[2].Addr != "logpc:2333" || got[2].Format != FormatADIF {
		t.Errorf("%+v", got)
	}
	if _, err := ParseTargets("nohost"); err == nil {
		t.Error("missing port accepted")
	}
	if _, err := ParseTargets("1.2.3.4:5 xml"); err == nil {
		t.Error("unknown format accepted")
	}
}

func TestWSJTXQSOLogged(t *testing.T) {
	on := time.Date(2026, 12, 20, 15, 4, 5, 0, time.UTC)
	q := wavelog.QSO{Call: "k1abc", Gridsquare: "FN42", Mode: "FT4", FreqHz: 14081500, TimeOn: on,
		TimeOff: on.Add(time.Minute), RSTSent: "-05", RSTRcvd: "-12", StationCallsign: "DA2E", Operator: "DF1QR",
		MyGridsquare: "JO31", TxPower: "100"}
	p, err := Packet(FormatWSJTX5, q, Extra{})
	if err != nil {
		t.Fatal(err)
	}
	r := bytes.NewReader(p)
	be := binary.BigEndian
	var u32 uint32
	read32 := func() uint32 { _ = binary.Read(r, be, &u32); return u32 }
	str := func() string {
		n := read32()
		s := make([]byte, n)
		_, _ = io.ReadFull(r, s)
		return string(s)
	}
	dt := func() time.Time {
		var jdn int64
		var ms uint32
		var spec uint8
		_ = binary.Read(r, be, &jdn)
		_ = binary.Read(r, be, &ms)
		_ = binary.Read(r, be, &spec)
		if spec != 1 {
			t.Fatalf("timespec %d", spec)
		}
		return time.Unix((jdn-2440588)*86400, 0).UTC().Add(time.Duration(ms) * time.Millisecond)
	}
	if read32() != 0xadbccbda || read32() != 2 || read32() != 5 || str() != "OctoDeck" {
		t.Fatal("header")
	}
	if off := dt(); !off.Equal(on.Add(time.Minute)) {
		t.Fatalf("time off %v", off)
	}
	if str() != "K1ABC" || str() != "FN42" {
		t.Fatal("call/grid")
	}
	var f uint64
	_ = binary.Read(r, be, &f)
	if f != 14081500 || str() != "FT4" || str() != "-05" || str() != "-12" || str() != "100" || str() != "" || str() != "" {
		t.Fatal("freq/mode/reports")
	}
	if got := dt(); !got.Equal(on) {
		t.Fatalf("time on %v", got)
	}
	if str() != "DF1QR" || str() != "DA2E" || str() != "JO31" || str() != "" || str() != "" || str() != "" || r.Len() != 0 {
		t.Fatal("tail")
	}
}
