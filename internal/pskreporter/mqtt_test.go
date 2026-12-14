package pskreporter

import (
	"bufio"
	"context"
	"encoding/binary"
	"io"
	"net"
	"testing"
	"time"
)

func TestSpotTopic(t *testing.T) {
	if g := SpotTopic("a33aa", 230); g != "pskr/filter/v2/+/+/A33AA/+/+/+/+/230" {
		t.Fatal(g)
	}
	if g := SpotTopic("F/M0LTE/P", 0); g != "pskr/filter/v2/+/+/F.M0LTE.P/#" {
		t.Fatal(g)
	}
}

func TestParseSpot(t *testing.T) {
	s, err := ParseSpot([]byte(`{"sq":30142870791,"f":21074653,"md":"FT8","rp":-5,"t":1662407712,"t_tx":1662407697,"sc":"A33AA","sl":"AG28","rc":"DL1ABC","rl":"JO31","sa":160,"ra":230,"b":"15m"}`))
	if err != nil {
		t.Fatal(err)
	}
	if s.Sender != "A33AA" || s.Receiver != "DL1ABC" || s.ReceiverADIF != 230 || s.FreqHz != 21074653 || s.SNR != -5 || s.Band != "15m" || s.Mode != "FT8" {
		t.Fatalf("%+v", s)
	}
}

// fakeBroker accepts one client, answers CONNECT and SUBSCRIBE and then
// publishes one message on the subscribed topic.
func fakeBroker(t *testing.T, ln net.Listener, payload string) {
	c, err := ln.Accept()
	if err != nil {
		return
	}
	defer c.Close()
	r := bufio.NewReader(c)
	read := func() (byte, []byte) {
		h, _ := r.ReadByte()
		n, _ := readLen(r)
		b := make([]byte, n)
		_, _ = io.ReadFull(r, b)
		return h >> 4, b
	}
	typ, body := read()
	if typ != pConnect || string(body[2:6]) != "MQTT" || body[6] != 4 {
		t.Errorf("bad CONNECT %d %q", typ, body)
		return
	}
	_, _ = c.Write([]byte{pConnack << 4, 2, 0, 0})
	typ, body = read()
	if typ != pSubscribe {
		t.Errorf("want SUBSCRIBE, got %d", typ)
		return
	}
	id := body[:2]
	n := int(binary.BigEndian.Uint16(body[2:]))
	topic := string(body[4 : 4+n])
	_, _ = c.Write(append([]byte{pSuback << 4, 3}, id[0], id[1], 0))
	pub := appendStr(nil, "pskr/filter/v2/15m/FT8/A33AA/DL1ABC/AG28/JO31/160/230")
	_ = topic
	pub = append(pub, payload...)
	_, _ = c.Write(appendLen([]byte{pPublish << 4}, len(pub)))
	_, _ = c.Write(pub)
	time.Sleep(200 * time.Millisecond)
}

func TestMQTTClient(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	const payload = `{"sq":1,"f":21075000,"md":"FT8","rp":-12,"t":1,"sc":"A33AA","rc":"DL1ABC","ra":230,"b":"15m"}`
	go fakeBroker(t, ln, payload)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	m, err := DialMQTT(ctx, ln.Addr().String(), "OctoDeck-test", time.Minute, true)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close()
	if err := m.Subscribe(SpotTopic("A33AA", 230)); err != nil {
		t.Fatal(err)
	}
	got := make(chan LiveSpot, 1)
	go m.Run(ctx, time.Minute, func(topic string, b []byte) {
		if s, err := ParseSpot(b); err == nil {
			got <- s
		}
	})
	select {
	case s := <-got:
		if s.Sender != "A33AA" || s.SNR != -12 {
			t.Fatalf("%+v", s)
		}
	case <-ctx.Done():
		t.Fatal("no message")
	}
}
