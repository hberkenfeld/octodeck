package pskreporter

// Live spots from the PSK Reporter MQTT feed (mqtt.pskreporter.info, run by
// Tom Fanning M0LTE). A small MQTT 3.1.1 client (QoS 0 subscribe only),
// enough for a read-only feed.
//
// Topic: pskr/filter/v2/{band}/{mode}/{tx_call}/{rx_call}/{tx_grid}/{rx_grid}/{tx_adif}/{rx_adif}
// Payload (JSON): sq, f, b, md, rp, t, sc, sl, sa, rc, rl, ra.

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"
)

// MQTTAddr is the TLS port of the feed.
const MQTTAddr = "mqtt.pskreporter.info:1884"

// LiveSpot is one reception report from the live feed.
type LiveSpot struct {
	Seq          int64  `json:"sq"`
	FreqHz       int64  `json:"f"`
	Band         string `json:"b"`
	Mode         string `json:"md"`
	SNR          int    `json:"rp"`
	Unix         int64  `json:"t"`
	Sender       string `json:"sc"`
	SenderLoc    string `json:"sl"`
	SenderADIF   int    `json:"sa"`
	Receiver     string `json:"rc"`
	ReceiverLoc  string `json:"rl"`
	ReceiverADIF int    `json:"ra"`
}

// Time is the receiver's report time.
func (s LiveSpot) Time() time.Time { return time.Unix(s.Unix, 0).UTC() }

// ParseSpot reads one feed message.
func ParseSpot(b []byte) (LiveSpot, error) {
	var s LiveSpot
	err := json.Unmarshal(b, &s)
	return s, err
}

// SpotTopic is the subscription for the reports of sender. With rxADIF > 0
// only receivers in that DXCC entity (ADIF number) are delivered.
func SpotTopic(sender string, rxADIF int) string {
	call := strings.ReplaceAll(strings.ToUpper(sender), "/", ".")
	if rxADIF > 0 {
		return "pskr/filter/v2/+/+/" + call + "/+/+/+/+/" + strconv.Itoa(rxADIF)
	}
	return "pskr/filter/v2/+/+/" + call + "/#"
}

// MQTT packet types.
const (
	pConnect    = 1
	pConnack    = 2
	pPublish    = 3
	pPuback     = 4
	pSubscribe  = 8
	pSuback     = 9
	pUnsub      = 10
	pUnsuback   = 11
	pPingreq    = 12
	pPingresp   = 13
	pDisconnect = 14
)

// MQTTConn is one connection to the broker.
type MQTTConn struct {
	conn   net.Conn
	r      *bufio.Reader
	wmu    sync.Mutex
	nextID uint16
	// Flags of the last packet read (only touched by the reader).
	lastFlags byte
}

// DialMQTT connects (TLS unless plain is set) and sends CONNECT with a clean
// session and the given keepalive.
func DialMQTT(ctx context.Context, addr, clientID string, keepalive time.Duration, plain bool) (*MQTTConn, error) {
	d := &net.Dialer{Timeout: 15 * time.Second}
	var c net.Conn
	var err error
	if plain {
		c, err = d.DialContext(ctx, "tcp", addr)
	} else {
		host, _, _ := net.SplitHostPort(addr)
		c, err = (&tls.Dialer{NetDialer: d, Config: &tls.Config{ServerName: host}}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return nil, err
	}
	m := &MQTTConn{conn: c, r: bufio.NewReader(c)}
	var vh []byte
	vh = appendStr(vh, "MQTT")
	vh = append(vh, 4, 0x02) // protocol level 3.1.1, clean session
	vh = binary.BigEndian.AppendUint16(vh, uint16(keepalive/time.Second))
	vh = appendStr(vh, clientID)
	_ = c.SetDeadline(time.Now().Add(15 * time.Second))
	if err := m.write(pConnect<<4, vh); err != nil {
		c.Close()
		return nil, err
	}
	typ, body, err := m.read()
	if err != nil {
		c.Close()
		return nil, err
	}
	if typ != pConnack || len(body) < 2 {
		c.Close()
		return nil, fmt.Errorf("mqtt: unexpected packet %d", typ)
	}
	if body[1] != 0 {
		c.Close()
		return nil, fmt.Errorf("mqtt: connection refused (code %d)", body[1])
	}
	_ = c.SetDeadline(time.Time{})
	return m, nil
}

// Subscribe asks for the topics at QoS 0. The SUBACK arrives in Run.
func (m *MQTTConn) Subscribe(topics ...string) error {
	if len(topics) == 0 {
		return nil
	}
	m.wmu.Lock()
	m.nextID++
	if m.nextID == 0 {
		m.nextID = 1
	}
	id := m.nextID
	m.wmu.Unlock()
	b := binary.BigEndian.AppendUint16(nil, id)
	for _, t := range topics {
		b = appendStr(b, t)
		b = append(b, 0)
	}
	return m.write(pSubscribe<<4|0x02, b)
}

// Unsubscribe drops topics.
func (m *MQTTConn) Unsubscribe(topics ...string) error {
	if len(topics) == 0 {
		return nil
	}
	m.wmu.Lock()
	m.nextID++
	if m.nextID == 0 {
		m.nextID = 1
	}
	id := m.nextID
	m.wmu.Unlock()
	b := binary.BigEndian.AppendUint16(nil, id)
	for _, t := range topics {
		b = appendStr(b, t)
	}
	return m.write(pUnsub<<4|0x02, b)
}

// Run reads packets until the connection fails or ctx ends, calls onMsg for
// every PUBLISH and sends PINGREQ every keepalive.
func (m *MQTTConn) Run(ctx context.Context, keepalive time.Duration, onMsg func(topic string, payload []byte)) error {
	done := make(chan struct{})
	defer close(done)
	go func() {
		t := time.NewTicker(keepalive)
		defer t.Stop()
		for {
			select {
			case <-done:
				return
			case <-ctx.Done():
				_ = m.write(pDisconnect<<4, nil)
				m.conn.Close()
				return
			case <-t.C:
				if m.write(pPingreq<<4, nil) != nil {
					m.conn.Close()
					return
				}
			}
		}
	}()
	for {
		// No packet (not even PINGRESP) for two keepalives: dead.
		_ = m.conn.SetReadDeadline(time.Now().Add(2*keepalive + 10*time.Second))
		typ, body, err := m.read()
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		if typ != pPublish {
			continue
		}
		flags := m.lastFlags
		if len(body) < 2 {
			continue
		}
		n := int(binary.BigEndian.Uint16(body))
		if len(body) < 2+n {
			continue
		}
		topic := string(body[2 : 2+n])
		rest := body[2+n:]
		if qos := (flags >> 1) & 3; qos > 0 {
			if len(rest) < 2 {
				continue
			}
			id := rest[:2]
			rest = rest[2:]
			if qos == 1 {
				_ = m.write(pPuback<<4, id)
			}
		}
		onMsg(topic, rest)
	}
}

// Close closes the connection.
func (m *MQTTConn) Close() error { return m.conn.Close() }

func (m *MQTTConn) write(header byte, body []byte) error {
	b := []byte{header}
	b = appendLen(b, len(body))
	b = append(b, body...)
	m.wmu.Lock()
	defer m.wmu.Unlock()
	_, err := m.conn.Write(b)
	return err
}

// read returns the next packet type and body; the fixed-header flags of
// the last packet are kept in lastFlags.
func (m *MQTTConn) read() (byte, []byte, error) {
	h, err := m.r.ReadByte()
	if err != nil {
		return 0, nil, err
	}
	n, err := readLen(m.r)
	if err != nil {
		return 0, nil, err
	}
	if n > 1<<20 {
		return 0, nil, errors.New("mqtt: packet too large")
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(m.r, body); err != nil {
		return 0, nil, err
	}
	m.lastFlags = h & 0x0f
	return h >> 4, body, nil
}

func appendStr(b []byte, s string) []byte {
	b = binary.BigEndian.AppendUint16(b, uint16(len(s)))
	return append(b, s...)
}

func appendLen(b []byte, n int) []byte {
	for {
		d := byte(n % 128)
		n /= 128
		if n > 0 {
			d |= 0x80
		}
		b = append(b, d)
		if n == 0 {
			return b
		}
	}
}

func readLen(r io.ByteReader) (int, error) {
	n, mul := 0, 1
	for i := 0; i < 4; i++ {
		d, err := r.ReadByte()
		if err != nil {
			return 0, err
		}
		n += int(d&0x7f) * mul
		if d&0x80 == 0 {
			return n, nil
		}
		mul *= 128
	}
	return 0, errors.New("mqtt: bad remaining length")
}
