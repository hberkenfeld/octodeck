package clock

import (
	"context"
	"encoding/binary"
	"net"
	"testing"
	"time"
)

func TestNTPRoundTrip(t *testing.T) {
	now := time.Date(2026, 12, 13, 9, 0, 0, 123456789, time.UTC)
	got := fromNTP(toNTP(now))
	if d := got.Sub(now); d > time.Microsecond || d < -time.Microsecond {
		t.Errorf("round trip drift %v", d)
	}
}

func TestOffsetRTT(t *testing.T) {
	base := time.Unix(1_800_000_000, 0)
	// Local clock 300 ms behind, 40 ms network delay each way, 1 ms server time.
	t1 := base
	t2 := base.Add(340 * time.Millisecond)
	t3 := t2.Add(time.Millisecond)
	t4 := base.Add(81 * time.Millisecond)
	off, rtt := offsetRTT(t1, t2, t3, t4)
	if off != 300*time.Millisecond {
		t.Errorf("offset = %v", off)
	}
	if rtt != 80*time.Millisecond {
		t.Errorf("rtt = %v", rtt)
	}
}

func TestQueryLocalServer(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	go func() {
		buf := make([]byte, 48)
		n, addr, err := pc.ReadFrom(buf)
		if err != nil || n < 48 {
			return
		}
		resp := make([]byte, 48)
		resp[0] = 0x24 // VN=4, mode=4
		resp[1] = 2    // stratum
		copy(resp[24:32], buf[40:48])
		ts := toNTP(time.Now().Add(time.Second))
		binary.BigEndian.PutUint64(resp[32:], ts)
		binary.BigEndian.PutUint64(resp[40:], ts)
		pc.WriteTo(resp, addr)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	r, err := Query(ctx, pc.LocalAddr().String())
	if err != nil {
		t.Fatal(err)
	}
	if r.Offset < 900*time.Millisecond || r.Offset > 1100*time.Millisecond {
		t.Errorf("offset = %v, want about 1s", r.Offset)
	}
}
