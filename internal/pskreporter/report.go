// Package pskreporter sends reception reports to PSK Reporter
// (https://pskreporter.info/pskdev.html) and queries where a call was heard.
//
// Reports are IPFIX datagrams (RFC 5101, simplified) sent by UDP to
// report.pskreporter.info:4739 from one socket: a receiver record (our call,
// locator, software) and sender records (call, frequency, SNR, mode,
// locator, time). At most one datagram every five minutes; each call is
// reported at most once per five minutes (here: once per band and hour).
package pskreporter

import (
	"bytes"
	"context"
	"encoding/binary"
	"math/rand"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Host and Port of the report service (test service: port 14739).
const (
	Host = "report.pskreporter.info"
	Port = 4739
)

const (
	enterprise     = 30351
	receiverTmplID = 0x9992
	senderTmplID   = 0x9993
	maxRecords     = 80
	sendInterval   = 5 * time.Minute
	repeatAfter    = time.Hour
	templateEvery  = time.Hour
)

// Spot is one decoded station.
type Spot struct {
	Call    string
	Locator string // 4 or 6 characters, "" if unknown
	FreqHz  int64  // RF frequency (dial + audio)
	SNR     int
	Mode    string // "FT8", "FT4"
	Time    time.Time
}

// Receiver describes our station.
type Receiver struct {
	Call     string
	Locator  string
	Software string // e.g. "OctoDeck 0.1.2"
	Antenna  string // optional
}

// Reporter collects spots and sends them in the background.
type Reporter struct {
	mu       sync.Mutex
	rcv      Receiver
	pending  map[string]Spot // call|band → newest spot
	reported map[string]time.Time
	seq      uint32
	domain   uint32
	lastTmpl time.Time
	tmplLeft int // packets that still carry the templates after the start
	conn     net.Conn
	addr     string // host:port
	sent     int    // spots sent (status)
	lastErr  error
}

// New returns a reporter that sends to addr ("" = the PSK Reporter service).
func New(addr string) *Reporter {
	if addr == "" {
		addr = net.JoinHostPort(Host, "4739")
	}
	return &Reporter{
		pending:  map[string]Spot{},
		reported: map[string]time.Time{},
		domain:   rand.Uint32(),
		// pskdev.html: the record format descriptors go into the first
		// three packets after the start, then about once an hour. Without
		// them (a lost first datagram) the service cannot read the
		// records, the decoding software included.
		tmplLeft: 3,
		addr:     addr,
	}
}

// SetReceiver sets our station data (sent with every datagram).
func (r *Reporter) SetReceiver(rcv Receiver) {
	r.mu.Lock()
	r.rcv = rcv
	r.mu.Unlock()
}

// band groups frequencies for the "once per band and hour" rule.
func band(hz int64) int64 { return hz / 1_000_000 }

// Add queues a spot unless the call was reported on that band within the
// last hour.
func (r *Reporter) Add(s Spot) {
	s.Call = strings.ToUpper(strings.Trim(s.Call, "<>"))
	if s.Call == "" || strings.Contains(s.Call, "...") || s.FreqHz <= 0 {
		return
	}
	s.Locator = strings.ToUpper(s.Locator)
	key := s.Call + "|" + strconv.FormatInt(band(s.FreqHz), 10)
	r.mu.Lock()
	defer r.mu.Unlock()
	if t, ok := r.reported[key]; ok && s.Time.Sub(t) < repeatAfter {
		return
	}
	if old, ok := r.pending[key]; ok && old.Locator != "" && s.Locator == "" {
		s.Locator = old.Locator
	}
	r.pending[key] = s
}

// Status returns the number of spots sent and the last send error.
func (r *Reporter) Status() (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sent, r.lastErr
}

// Run sends the queued spots every five minutes (first after about a
// minute, with jitter, not synchronised to the clock) until ctx ends; the
// rest is flushed at the end.
func (r *Reporter) Run(ctx context.Context) {
	wait := time.Minute + time.Duration(rand.Intn(30))*time.Second
	for {
		select {
		case <-ctx.Done():
			r.Flush(time.Now())
			r.close()
			return
		case <-time.After(wait):
		}
		r.Flush(time.Now())
		wait = sendInterval + time.Duration(rand.Intn(20))*time.Second
	}
}

func (r *Reporter) close() {
	r.mu.Lock()
	if r.conn != nil {
		r.conn.Close()
		r.conn = nil
	}
	r.mu.Unlock()
}

// Flush sends all queued spots now.
func (r *Reporter) Flush(now time.Time) {
	r.mu.Lock()
	if len(r.pending) == 0 || r.rcv.Call == "" {
		r.mu.Unlock()
		return
	}
	spots := make([]Spot, 0, len(r.pending))
	for k, s := range r.pending {
		spots = append(spots, s)
		r.reported[k] = s.Time
		delete(r.pending, k)
	}
	for k, t := range r.reported {
		if now.Sub(t) > 2*repeatAfter {
			delete(r.reported, k)
		}
	}
	rcv := r.rcv
	r.mu.Unlock()

	for len(spots) > 0 {
		n := min(len(spots), maxRecords)
		r.mu.Lock()
		withTmpl := r.tmplLeft > 0 || now.Sub(r.lastTmpl) >= templateEvery
		pkt := buildPacket(rcv, spots[:n], r.seq, r.domain, now, withTmpl)
		r.seq += uint32(n)
		r.mu.Unlock()
		err := r.send(pkt)
		r.mu.Lock()
		r.lastErr = err
		if err == nil {
			r.sent += n
			if withTmpl {
				r.lastTmpl = now
				if r.tmplLeft > 0 {
					r.tmplLeft--
				}
			}
		}
		r.mu.Unlock()
		spots = spots[n:]
	}
}

func (r *Reporter) send(pkt []byte) error {
	r.mu.Lock()
	conn := r.conn
	r.mu.Unlock()
	if conn == nil {
		c, err := net.DialTimeout("udp", r.addr, 10*time.Second)
		if err != nil {
			return err
		}
		r.mu.Lock()
		r.conn, conn = c, c
		r.mu.Unlock()
	}
	_, err := conn.Write(pkt)
	if err != nil {
		r.close()
	}
	return err
}

// Templates (field specifiers with enterprise number 30351, see pskdev.html):
// receiver: receiverCallsign, receiverLocator, decodingSoftware
// [, antennaInformation]; sender: senderCallsign, frequency, sNR, iMD, mode,
// informationSource, senderLocator, flowStartSeconds.
func ent(id uint16, length uint16) []byte {
	b := make([]byte, 8)
	binary.BigEndian.PutUint16(b[0:], 0x8000|id)
	binary.BigEndian.PutUint16(b[2:], length)
	binary.BigEndian.PutUint32(b[4:], enterprise)
	return b
}

const varLen = 0xFFFF

func receiverTemplate(antenna bool) []byte {
	fields := [][]byte{ent(2, varLen), ent(4, varLen), ent(8, varLen)}
	if antenna {
		fields = append(fields, ent(9, varLen))
	}
	var body bytes.Buffer
	_ = binary.Write(&body, binary.BigEndian, uint16(receiverTmplID))
	_ = binary.Write(&body, binary.BigEndian, uint16(len(fields)))
	_ = binary.Write(&body, binary.BigEndian, uint16(1)) // scope field count
	for _, f := range fields {
		body.Write(f)
	}
	return set(3, body.Bytes()) // options template set
}

func senderTemplate() []byte {
	fields := [][]byte{
		ent(1, varLen),           // senderCallsign
		ent(5, 4),                // frequency
		ent(6, 1),                // sNR
		ent(7, 1),                // iMD
		ent(10, varLen),          // mode
		ent(11, 1),               // informationSource
		ent(3, varLen),           // senderLocator
		{0x00, 0x96, 0x00, 0x04}, // flowStartSeconds (IE 150)
	}
	var body bytes.Buffer
	_ = binary.Write(&body, binary.BigEndian, uint16(senderTmplID))
	_ = binary.Write(&body, binary.BigEndian, uint16(len(fields)))
	for _, f := range fields {
		body.Write(f)
	}
	return set(2, body.Bytes()) // template set
}

// set wraps a body into a set with id and length, padded to 4 bytes.
func set(id uint16, body []byte) []byte {
	pad := (4 - (4+len(body))%4) % 4
	b := make([]byte, 4, 4+len(body)+pad)
	binary.BigEndian.PutUint16(b[0:], id)
	binary.BigEndian.PutUint16(b[2:], uint16(4+len(body)+pad))
	b = append(b, body...)
	return append(b, make([]byte, pad)...)
}

func putString(b *bytes.Buffer, s string) {
	if len(s) > 254 {
		s = s[:254]
	}
	b.WriteByte(byte(len(s)))
	b.WriteString(s)
}

// buildPacket assembles one datagram.
func buildPacket(rcv Receiver, spots []Spot, seq, domain uint32, now time.Time, withTemplates bool) []byte {
	var sets bytes.Buffer
	if withTemplates {
		sets.Write(receiverTemplate(rcv.Antenna != ""))
		sets.Write(senderTemplate())
	}
	var rb bytes.Buffer
	putString(&rb, strings.ToUpper(rcv.Call))
	putString(&rb, rcv.Locator)
	putString(&rb, rcv.Software)
	if rcv.Antenna != "" {
		putString(&rb, rcv.Antenna)
	}
	sets.Write(set(receiverTmplID, rb.Bytes()))
	var sb bytes.Buffer
	for _, s := range spots {
		putString(&sb, s.Call)
		_ = binary.Write(&sb, binary.BigEndian, uint32(s.FreqHz))
		snr := s.SNR
		if snr < -128 {
			snr = -128
		} else if snr > 127 {
			snr = 127
		}
		sb.WriteByte(byte(int8(snr)))
		sb.WriteByte(0) // iMD
		putString(&sb, s.Mode)
		sb.WriteByte(1) // informationSource: automatically extracted
		putString(&sb, s.Locator)
		_ = binary.Write(&sb, binary.BigEndian, uint32(s.Time.Unix()))
	}
	sets.Write(set(senderTmplID, sb.Bytes()))

	hdr := make([]byte, 16)
	binary.BigEndian.PutUint16(hdr[0:], 0x000A)
	binary.BigEndian.PutUint16(hdr[2:], uint16(16+sets.Len()))
	binary.BigEndian.PutUint32(hdr[4:], uint32(now.Unix()))
	binary.BigEndian.PutUint32(hdr[8:], seq)
	binary.BigEndian.PutUint32(hdr[12:], domain)
	return append(hdr, sets.Bytes()...)
}

// Pending returns the queued spots (tests and status).
func Pending(r *Reporter) []Spot {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]Spot, 0, len(r.pending))
	for _, s := range r.pending {
		out = append(out, s)
	}
	return out
}
