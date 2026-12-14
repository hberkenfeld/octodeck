package flex

import "testing"

func TestParseDiscovery(t *testing.T) {
	hdr := make([]byte, 28)
	pkt := append(hdr, []byte("discovery_protocol_version=3.0.0.2 model=FLEX-6700 serial=1234-5678 version=3.8.20.1234 nickname=DA2E\x7fFlex callsign=DA2E ip=192.168.4.10 port=4992 status=Available\x00\x00")...)
	r, ok := ParseDiscovery(pkt)
	if !ok || r.IP != "192.168.4.10" || r.Model != "FLEX-6700" || r.Nickname != "DA2E Flex" || r.Callsign != "DA2E" {
		t.Fatalf("%+v %v", r, ok)
	}
	if _, ok := ParseDiscovery(append(hdr, []byte("garbage")...)); ok {
		t.Fatal("garbage accepted")
	}
}
