// Package udplog sends logged QSOs to other programs over UDP, as WSJT-X,
// N1MM Logger+ and DXLog do:
//
//   - "n1mm":  N1MM Logger+ <contactinfo> XML (also sent by DXLog; read by
//     hamConnect and many others), default port 12060.
//     https://n1mmwp.hamdocs.com/appendices/external-udp-broadcasts/
//   - "adif":  one plain ADIF record per datagram, like WSJT-X's
//     "secondary UDP server" (e.g. N1MM on port 2333).
//   - "wsjtx": WSJT-X UDP message 12 "Logged ADIF" (Network/NetworkMessage.hpp),
//     default port 2237 (GridTracker, JTAlert, Log4OM, ...).
//   - "wsjtx5": WSJT-X UDP message 5 "QSO Logged" (the fields of the Log QSO
//     window), for loggers that read this one (e.g. MacLoggerDX by default).
package udplog

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// Formats.
const (
	FormatN1MM  = "n1mm"
	FormatADIF  = "adif"
	FormatWSJTX = "wsjtx"
	// FormatWSJTX5 is WSJT-X message 5 "QSO Logged".
	FormatWSJTX5 = "wsjtx5"
)

// Target is one receiver.
type Target struct {
	Addr   string `json:"addr"`   // host:port
	Format string `json:"format"` // n1mm, adif, wsjtx
}

// Extra holds fields the QSO itself does not carry.
type Extra struct {
	Country   string // DXCC primary prefix, e.g. "DL"
	Continent string
	CQZone    int
}

// ParseTargets reads "host:port format" entries separated by newlines or
// commas; the format defaults to n1mm.
func ParseTargets(text string) ([]Target, error) {
	var out []Target
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' || r == ';' }) {
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		t := Target{Addr: f[0], Format: FormatN1MM}
		if len(f) > 1 {
			t.Format = strings.ToLower(f[1])
		}
		if err := t.check(); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, nil
}

func (t Target) check() error {
	if _, _, err := net.SplitHostPort(t.Addr); err != nil {
		return fmt.Errorf("udp log target %q: %w", t.Addr, err)
	}
	switch t.Format {
	case FormatN1MM, FormatADIF, FormatWSJTX, FormatWSJTX5:
		return nil
	}
	return fmt.Errorf("udp log target %q: unknown format %q (n1mm, adif, wsjtx, wsjtx5)", t.Addr, t.Format)
}

// Packet builds the datagram for a format.
func Packet(format string, q wavelog.QSO, x Extra) ([]byte, error) {
	switch format {
	case FormatN1MM:
		return n1mmXML(q, x), nil
	case FormatADIF:
		return []byte(adifFile(q)), nil
	case FormatWSJTX:
		return wsjtxLoggedADIF(q), nil
	case FormatWSJTX5:
		return wsjtxQSOLogged(q), nil
	}
	return nil, fmt.Errorf("unknown format %q", format)
}

// Send sends the QSO to every target. Errors are collected; one failing
// target does not stop the others.
func Send(targets []Target, q wavelog.QSO, x Extra) []error {
	var errs []error
	for _, t := range targets {
		if err := t.check(); err != nil {
			errs = append(errs, err)
			continue
		}
		pkt, err := Packet(t.Format, q, x)
		if err == nil {
			err = sendUDP(t.Addr, pkt)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s (%s): %w", t.Addr, t.Format, err))
		}
	}
	return errs
}

func sendUDP(addr string, pkt []byte) error {
	ua, err := net.ResolveUDPAddr("udp", addr)
	if err != nil {
		return err
	}
	c, err := net.DialUDP("udp", nil, ua)
	if err != nil {
		return err
	}
	defer c.Close()
	_ = c.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_, err = c.Write(pkt)
	return err
}

func adifFile(q wavelog.QSO) string {
	return "<adif_ver:5>3.1.4<programid:8>OctoDeck<eoh>\n" + q.ADIF() + "\n"
}

// wsjtxLoggedADIF builds WSJT-X message 12: magic, schema 2, type 12, id,
// ADIF text; strings are QByteArray (32-bit big-endian length + bytes).
func wsjtxLoggedADIF(q wavelog.QSO) []byte {
	var b bytes.Buffer
	be := binary.BigEndian
	_ = binary.Write(&b, be, uint32(0xadbccbda))
	_ = binary.Write(&b, be, uint32(2))
	_ = binary.Write(&b, be, uint32(12))
	for _, s := range []string{"OctoDeck", adifFile(q)} {
		_ = binary.Write(&b, be, uint32(len(s)))
		b.WriteString(s)
	}
	return b.Bytes()
}

// wsjtxQSOLogged builds WSJT-X message 5 "QSO Logged" (schema 2): id, time
// off, DX call, DX grid, TX frequency (Hz), mode, report sent, report
// received, TX power, comments, name, time on, operator, my call, my grid,
// exchange sent, exchange received, ADIF propagation mode.
func wsjtxQSOLogged(q wavelog.QSO) []byte {
	var b bytes.Buffer
	be := binary.BigEndian
	str := func(s string) {
		_ = binary.Write(&b, be, uint32(len(s)))
		b.WriteString(s)
	}
	_ = binary.Write(&b, be, uint32(0xadbccbda))
	_ = binary.Write(&b, be, uint32(2))
	_ = binary.Write(&b, be, uint32(5))
	str("OctoDeck")
	on, off := q.TimeOn.UTC(), q.TimeOff.UTC()
	if off.IsZero() {
		off = on
	}
	if on.IsZero() {
		on = off
	}
	qDateTime(&b, off)
	str(strings.ToUpper(q.Call))
	str(q.Gridsquare)
	_ = binary.Write(&b, be, uint64(max(q.FreqHz, 0)))
	str(strings.ToUpper(q.Mode))
	str(q.RSTSent)
	str(q.RSTRcvd)
	str(q.TxPower)
	str(q.Comment)
	str("") // name
	qDateTime(&b, on)
	str(strings.ToUpper(q.Operator))
	str(strings.ToUpper(q.StationCallsign))
	str(q.MyGridsquare)
	str(q.STXString)
	str(q.SRXString)
	str("") // ADIF propagation mode
	return b.Bytes()
}

// qDateTime writes a QDateTime in UTC: Julian day (qint64), milliseconds
// since midnight (quint32), timespec 1 = UTC (quint8).
func qDateTime(b *bytes.Buffer, t time.Time) {
	be := binary.BigEndian
	t = t.UTC()
	day := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	jdn := int64(2440588) + day.Unix()/86400 // 1970-01-01 = JD 2440588
	_ = binary.Write(b, be, jdn)
	_ = binary.Write(b, be, uint32(t.Sub(day)/time.Millisecond))
	b.WriteByte(1)
}

// n1mmBand is the band as N1MM sends it, in MHz ("1.8", "3.5", "14").
func n1mmBand(hz int64) string {
	switch wavelog.BandForHz(hz) {
	case "160m":
		return "1.8"
	case "80m":
		return "3.5"
	case "60m":
		return "5"
	case "40m":
		return "7"
	case "30m":
		return "10"
	case "20m":
		return "14"
	case "17m":
		return "18"
	case "15m":
		return "21"
	case "12m":
		return "24"
	case "10m":
		return "28"
	case "6m":
		return "50"
	case "2m":
		return "144"
	}
	return strconv.FormatFloat(float64(hz)/1e6, 'f', 3, 64)
}

type n1mmContact struct {
	XMLName       xml.Name `xml:"contactinfo"`
	App           string   `xml:"app"`
	ContestName   string   `xml:"contestname"`
	ContestNr     int      `xml:"contestnr"`
	Timestamp     string   `xml:"timestamp"`
	MyCall        string   `xml:"mycall"`
	Band          string   `xml:"band"`
	RxFreq        int64    `xml:"rxfreq"`
	TxFreq        int64    `xml:"txfreq"`
	Operator      string   `xml:"operator"`
	Mode          string   `xml:"mode"`
	Call          string   `xml:"call"`
	CountryPrefix string   `xml:"countryprefix"`
	WPXPrefix     string   `xml:"wpxprefix"`
	StationPrefix string   `xml:"stationprefix"`
	Continent     string   `xml:"continent"`
	Snt           string   `xml:"snt"`
	SntNr         int      `xml:"sntnr"`
	Rcv           string   `xml:"rcv"`
	RcvNr         int      `xml:"rcvnr"`
	GridSquare    string   `xml:"gridsquare"`
	Exchange1     string   `xml:"exchange1"`
	Section       string   `xml:"section"`
	Comment       string   `xml:"comment"`
	QTH           string   `xml:"qth"`
	Name          string   `xml:"name"`
	Power         string   `xml:"power"`
	MiscText      string   `xml:"misctext"`
	Zone          int      `xml:"zone"`
	Prec          string   `xml:"prec"`
	Ck            int      `xml:"ck"`
	IsMult1       int      `xml:"ismultiplier1"`
	IsMult2       int      `xml:"ismultiplier2"`
	IsMult3       int      `xml:"ismultiplier3"`
	Points        int      `xml:"points"`
	RadioNr       int      `xml:"radionr"`
	Run1Run2      int      `xml:"run1run2"`
	RoverLocation string   `xml:"RoverLocation"`
	RadioIntf     int      `xml:"RadioInterfaced"`
	NetCompNr     int      `xml:"NetworkedCompNr"`
	IsOriginal    string   `xml:"IsOriginal"`
	NetBiosName   string   `xml:"NetBiosName"`
	IsRunQSO      int      `xml:"IsRunQSO"`
	StationName   string   `xml:"StationName"`
	ID            string   `xml:"ID"`
	IsClaimedQso  int      `xml:"IsClaimedQso"`
}

// n1mmXML builds an N1MM Logger+ <contactinfo> packet. Frequencies are in
// units of 10 Hz, the timestamp is "YYYY-MM-DD HH:MM:SS" UTC.
func n1mmXML(q wavelog.QSO, x Extra) []byte {
	host, _ := os.Hostname()
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	t := q.TimeOff
	if t.IsZero() {
		t = q.TimeOn
	}
	f := q.FreqHz / 10
	mode := q.Mode
	op := strings.ToUpper(strings.TrimSpace(q.Operator))
	if op == "" {
		op = strings.ToUpper(q.StationCallsign)
	}
	c := n1mmContact{
		App: "OctoDeck", ContestName: "DXCC", Timestamp: t.UTC().Format("2006-01-02 15:04:05"),
		MyCall: strings.ToUpper(q.StationCallsign), Band: n1mmBand(q.FreqHz), RxFreq: f, TxFreq: f,
		Operator: op, Mode: mode, Call: strings.ToUpper(q.Call),
		CountryPrefix: x.Country, Continent: x.Continent, StationPrefix: strings.ToUpper(q.StationCallsign),
		Snt: q.RSTSent, Rcv: q.RSTRcvd, GridSquare: q.Gridsquare, Comment: q.Comment, Power: q.TxPower,
		Zone: x.CQZone, RadioNr: 1, Run1Run2: 1, RadioIntf: 1, IsOriginal: "True", StationName: host,
		ID: hex.EncodeToString(id), IsClaimedQso: 1,
	}
	out, _ := xml.Marshal(c)
	return append([]byte(xml.Header), out...)
}
