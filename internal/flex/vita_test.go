package flex

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// buildDAXPacket builds a packet the way nDAX builds its DAX TX packets:
// IF data with stream ID, class ID, integer and fractional timestamps.
func buildDAXPacket(streamID uint32, count uint8, samples []int16) []byte {
	var b bytes.Buffer
	b.WriteByte(0x18)
	b.WriteByte(0xd0 | count&0xf)
	binary.Write(&b, binary.BigEndian, uint16(len(samples)*2/4+7))
	binary.Write(&b, binary.BigEndian, streamID)
	binary.Write(&b, binary.BigEndian, uint64(0x00001c2d534c0123))
	binary.Write(&b, binary.BigEndian, uint32(0))
	binary.Write(&b, binary.BigEndian, uint64(0))
	for _, s := range samples {
		binary.Write(&b, binary.BigEndian, s)
	}
	return b.Bytes()
}

func TestParseVitaDAX(t *testing.T) {
	pkt := buildDAXPacket(0x04000008, 5, []int16{16384, -16384, 0, 32767})
	p, err := ParseVita(pkt)
	if err != nil {
		t.Fatal(err)
	}
	if p.Type != 1 || p.Count != 5 || p.StreamID != 0x04000008 {
		t.Errorf("header = %+v", p)
	}
	if p.OUI != FlexOUI || p.InfoClass != 0x534C || p.PacketClass != ClassDAXReduced {
		t.Errorf("class = %06X %04X %04X", p.OUI, p.InfoClass, p.PacketClass)
	}
	s, rate, ok := p.AudioSamples(nil)
	if !ok || rate != 24000 || len(s) != 4 {
		t.Fatalf("samples = %v rate=%d ok=%v", s, rate, ok)
	}
	if s[0] != 0.5 || s[1] != -0.5 || s[2] != 0 {
		t.Errorf("samples = %v", s)
	}
}

func TestParseVitaShort(t *testing.T) {
	pkt := buildDAXPacket(1, 0, []int16{1, 2})
	if _, err := ParseVita(pkt[:10]); err == nil {
		t.Error("expected error for truncated packet")
	}
}

func TestBuildDAXTXPacketMatchesNDAX(t *testing.T) {
	in := []int16{16384, -16384, 0, 32767}
	want := buildDAXPacket(0x84000001, 3, in)
	f := []float32{16384.0 / 32767, -16384.0 / 32767, 0, 1}
	got := BuildDAXTXPacket(nil, 0x84000001, 3, f)
	if !bytes.Equal(got, want) {
		t.Errorf("got  % x\nwant % x", got, want)
	}
	p, err := ParseVita(got)
	if err != nil || p.StreamID != 0x84000001 || p.PacketClass != ClassDAXReduced || len(p.Payload) != 8 {
		t.Errorf("parse back: %+v %v", p, err)
	}
}
