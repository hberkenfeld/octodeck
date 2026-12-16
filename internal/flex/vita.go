package flex

import (
	"encoding/binary"
	"errors"
	"math"
)

// FlexRadio VITA-49 class identifiers.
const (
	FlexOUI = 0x001C2D

	// ClassDAXReduced is DAX audio at 24 kHz, 16-bit big-endian mono
	// (client set send_reduced_bw_dax=true).
	ClassDAXReduced = 0x0123
	// ClassIFNarrow is audio at 48 kHz, 32-bit big-endian float stereo.
	ClassIFNarrow = 0x03E3
	// ClassMeter carries meter values: pairs of uint16 meter ID and int16
	// raw value (FlexLib VitaMeterPacket).
	ClassMeter = 0x8002
)

// VitaPacket is a parsed VITA-49 packet.
type VitaPacket struct {
	Type        uint8
	Count       uint8
	HasStreamID bool
	StreamID    uint32
	HasClass    bool
	OUI         uint32
	InfoClass   uint16
	PacketClass uint16
	Payload     []byte // points into the input buffer
}

var errShortVita = errors.New("flex: short VITA-49 packet")

// ParseVita parses one VITA-49 packet. Payload aliases b.
func ParseVita(b []byte) (VitaPacket, error) {
	if len(b) < 4 {
		return VitaPacket{}, errShortVita
	}
	h := binary.BigEndian.Uint32(b)
	p := VitaPacket{
		Type:  uint8(h >> 28),
		Count: uint8(h>>16) & 0x0F,
	}
	hasClass := h&(1<<27) != 0
	hasTrailer := h&(1<<26) != 0
	tsi := (h >> 22) & 0x3
	tsf := (h >> 20) & 0x3
	size := int(h&0xFFFF) * 4
	if size > len(b) || size < 4 {
		return VitaPacket{}, errShortVita
	}
	b = b[:size]
	pos := 4

	// Packet types 1 (IF data) and 3 (extension data) carry a stream ID.
	if p.Type == 1 || p.Type == 3 || p.Type == 4 || p.Type == 5 {
		if pos+4 > len(b) {
			return VitaPacket{}, errShortVita
		}
		p.HasStreamID = true
		p.StreamID = binary.BigEndian.Uint32(b[pos:])
		pos += 4
	}
	if hasClass {
		if pos+8 > len(b) {
			return VitaPacket{}, errShortVita
		}
		p.HasClass = true
		p.OUI = binary.BigEndian.Uint32(b[pos:]) & 0x00FFFFFF
		p.InfoClass = binary.BigEndian.Uint16(b[pos+4:])
		p.PacketClass = binary.BigEndian.Uint16(b[pos+6:])
		pos += 8
	}
	if tsi != 0 {
		pos += 4
	}
	if tsf != 0 {
		pos += 8
	}
	end := len(b)
	if hasTrailer {
		end -= 4
	}
	if pos > end {
		return VitaPacket{}, errShortVita
	}
	p.Payload = b[pos:end]
	return p, nil
}

// AudioSamples converts the payload of a DAX/audio packet to mono float32
// samples and returns them with their sample rate. ok is false for other
// packet classes.
func (p VitaPacket) AudioSamples(dst []float32) (out []float32, rate int, ok bool) {
	out = dst[:0]
	switch p.PacketClass {
	case ClassDAXReduced:
		for i := 0; i+2 <= len(p.Payload); i += 2 {
			out = append(out, float32(int16(binary.BigEndian.Uint16(p.Payload[i:])))/32768)
		}
		return out, 24000, true
	case ClassIFNarrow:
		for i := 0; i+8 <= len(p.Payload); i += 8 { // L/R pairs, use L
			out = append(out, math.Float32frombits(binary.BigEndian.Uint32(p.Payload[i:])))
		}
		return out, 48000, true
	}
	return out, 0, false
}

// DAXTXSamplesPerPacket is the number of 24 kHz mono samples per DAX TX
// packet in reduced-bandwidth mode (as used by nDAX).
const DAXTXSamplesPerPacket = 128

// BuildDAXTXPacket builds a reduced-bandwidth DAX TX packet (24 kHz,
// 16-bit big-endian mono) in the layout nDAX uses: IF data with stream ID,
// class ID and zero timestamps. samples are clipped to [-1, 1].
func BuildDAXTXPacket(dst []byte, streamID uint32, count uint8, samples []float32) []byte {
	words := len(samples)*2/4 + 7
	dst = dst[:0]
	dst = append(dst, 0x18, 0xd0|count&0x0f, byte(words>>8), byte(words))
	dst = binary.BigEndian.AppendUint32(dst, streamID)
	dst = binary.BigEndian.AppendUint32(dst, FlexOUI)
	dst = binary.BigEndian.AppendUint32(dst, 0x534C<<16|ClassDAXReduced)
	dst = append(dst, make([]byte, 12)...) // integer + fractional timestamp
	for _, v := range samples {
		if v > 1 {
			v = 1
		} else if v < -1 {
			v = -1
		}
		dst = binary.BigEndian.AppendUint16(dst, uint16(int16(v*32767)))
	}
	return dst
}

// MeterValue is one value of a meter packet.
type MeterValue struct {
	ID  uint16
	Raw int16
}

// MeterValues returns the values of a meter packet (ClassMeter); ok is
// false for other packets.
func (p VitaPacket) MeterValues(dst []MeterValue) (out []MeterValue, ok bool) {
	if !p.HasClass || p.PacketClass != ClassMeter {
		return dst, false
	}
	for i := 0; i+4 <= len(p.Payload); i += 4 {
		dst = append(dst, MeterValue{
			ID:  binary.BigEndian.Uint16(p.Payload[i:]),
			Raw: int16(binary.BigEndian.Uint16(p.Payload[i+2:])),
		})
	}
	return dst, true
}
