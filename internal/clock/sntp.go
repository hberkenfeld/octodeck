// Package clock measures the offset of the system clock against an NTP
// server (SNTPv4, RFC 4330). FT8/FT4 need the clock within a few hundred
// milliseconds of UTC.
package clock

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"time"
)

// DefaultServer is used when no server is configured.
const DefaultServer = "pool.ntp.org"

// WarnThreshold is the offset above which the UI should warn.
const WarnThreshold = 500 * time.Millisecond

// ntpEpochOffset is the number of seconds between 1900-01-01 and 1970-01-01.
const ntpEpochOffset = 2208988800

// Result of one measurement.
type Result struct {
	Server string        `json:"server"`
	Offset time.Duration `json:"offset"` // positive: local clock is behind
	RTT    time.Duration `json:"rtt"`
}

func toNTP(t time.Time) uint64 {
	sec := uint64(t.Unix() + ntpEpochOffset)
	frac := uint64(t.Nanosecond()) << 32 / 1e9
	return sec<<32 | frac
}

func fromNTP(v uint64) time.Time {
	sec := int64(v>>32) - ntpEpochOffset
	nsec := int64((v & 0xffffffff) * 1e9 >> 32)
	return time.Unix(sec, nsec)
}

// offsetRTT computes clock offset and round-trip time from the four SNTP
// timestamps: t1 client send, t2 server receive, t3 server send, t4 client
// receive.
func offsetRTT(t1, t2, t3, t4 time.Time) (offset, rtt time.Duration) {
	offset = (t2.Sub(t1) + t3.Sub(t4)) / 2
	rtt = t4.Sub(t1) - t3.Sub(t2)
	return offset, rtt
}

// Query asks server (host or host:port) for the time and returns the offset.
func Query(ctx context.Context, server string) (Result, error) {
	if server == "" {
		server = DefaultServer
	}
	addr := server
	if _, _, err := net.SplitHostPort(server); err != nil {
		addr = net.JoinHostPort(server, "123")
	}
	var d net.Dialer
	conn, err := d.DialContext(ctx, "udp", addr)
	if err != nil {
		return Result{}, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	} else {
		_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	}

	req := make([]byte, 48)
	req[0] = 0x23 // LI=0, VN=4, Mode=3 (client)
	t1 := time.Now()
	binary.BigEndian.PutUint64(req[40:], toNTP(t1))
	if _, err := conn.Write(req); err != nil {
		return Result{}, err
	}
	resp := make([]byte, 48)
	n, err := conn.Read(resp)
	t4 := time.Now()
	if err != nil {
		return Result{}, err
	}
	if n < 48 {
		return Result{}, errors.New("clock: short NTP reply")
	}
	if resp[0]&0x07 != 4 { // mode 4 = server
		return Result{}, errors.New("clock: reply is not from an NTP server")
	}
	if resp[1] == 0 { // stratum 0 = kiss-o'-death
		return Result{}, errors.New("clock: server sent kiss-o'-death")
	}
	if binary.BigEndian.Uint64(resp[24:]) != binary.BigEndian.Uint64(req[40:]) {
		return Result{}, errors.New("clock: reply does not match request")
	}
	t2 := fromNTP(binary.BigEndian.Uint64(resp[32:]))
	t3 := fromNTP(binary.BigEndian.Uint64(resp[40:]))
	off, rtt := offsetRTT(t1, t2, t3, t4)
	return Result{Server: server, Offset: off, RTT: rtt}, nil
}
