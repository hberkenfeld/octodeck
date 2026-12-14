package flex

import (
	"context"
	"net"
	"sort"
	"strings"
	"time"
)

// DiscoveryPort is where FlexRadio radios broadcast their discovery
// packets (VITA-49 extension data with "key=value" pairs, e.g.
// "model=FLEX-6700 serial=… nickname=… ip=192.168.1.50 …").
const DiscoveryPort = 4992

// FoundRadio is a radio seen on the local network.
type FoundRadio struct {
	IP       string `json:"ip"`
	Model    string `json:"model"`
	Nickname string `json:"nickname"`
	Serial   string `json:"serial"`
	Callsign string `json:"callsign"`
	Version  string `json:"version"`
}

// ParseDiscovery reads the key=value payload of a discovery packet.
func ParseDiscovery(pkt []byte) (FoundRadio, bool) {
	// VITA-49 header (28 bytes) before the payload; the text itself is
	// recognised by its keys, so a different header size does not matter.
	text := strings.ToValidUTF8(strings.Trim(string(pkt), "\x00"), " ")
	if i := strings.Index(text, "discovery_protocol_version="); i >= 0 {
		text = text[i:]
	} else if len(pkt) > 28 {
		text = strings.Trim(string(pkt[28:]), "\x00")
	}
	kv := map[string]string{}
	for _, w := range strings.Fields(text) {
		if k, v, ok := strings.Cut(w, "="); ok {
			kv[k] = strings.Trim(v, "\x00")
		}
	}
	r := FoundRadio{IP: kv["ip"], Model: kv["model"], Nickname: strings.ReplaceAll(kv["nickname"], "\x7f", " "),
		Serial: kv["serial"], Callsign: kv["callsign"], Version: kv["version"]}
	if net.ParseIP(r.IP) == nil || r.Model == "" {
		return FoundRadio{}, false
	}
	return r, true
}

// Discover listens for discovery broadcasts for the given time and returns
// the radios seen (sorted by IP). The port is shared with SmartSDR and
// other programs (SO_REUSEADDR).
func Discover(ctx context.Context, wait time.Duration) ([]FoundRadio, error) {
	lc := net.ListenConfig{Control: reuseAddr}
	pc, err := lc.ListenPacket(ctx, "udp4", ":4992")
	if err != nil {
		return nil, err
	}
	defer pc.Close()
	deadline := time.Now().Add(wait)
	found := map[string]FoundRadio{}
	buf := make([]byte, 2048)
	for time.Now().Before(deadline) {
		if ctx.Err() != nil {
			break
		}
		_ = pc.SetReadDeadline(deadline)
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			break
		}
		if r, ok := ParseDiscovery(buf[:n]); ok {
			found[r.IP] = r
		}
	}
	out := make([]FoundRadio, 0, len(found))
	for _, r := range found {
		out = append(out, r)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].IP < out[j].IP })
	return out, nil
}
