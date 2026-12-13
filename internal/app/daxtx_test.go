package app

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestDAXTXSource(t *testing.T) {
	s, err := New(filepath.Join(t.TempDir(), "c.json"), func(string, any) {})
	if err != nil {
		t.Fatal(err)
	}
	const own = 0x84000002
	feed := func(lines ...string) {
		s.mu.Lock()
		for _, l := range lines {
			s.applyClientStatusLocked(l)
			s.applyDAXTXStatusLocked(l)
		}
		s.mu.Unlock()
	}
	feed("stream 0x84000002 type=dax_tx client_handle=0x087A8171 tx=0 ip=192.168.4.15")
	if err := s.checkDAXTXSource(own); err != nil {
		t.Fatalf("only our stream: %v", err)
	}

	feed("client 0x11112222 connected client_id=X program=DAX station=SHACK",
		"stream 0x84000001 type=dax_tx client_handle=0x11112222 tx=1")
	err = s.checkDAXTXSource(own)
	if err == nil || !strings.Contains(err.Error(), "0x84000001 (Client 0x11112222 DAX SHACK, tx=1)") {
		t.Fatalf("other active stream: %v", err)
	}

	feed("stream 0x84000002 type=dax_tx client_handle=0x087A8171 tx=1")
	if err := s.checkDAXTXSource(own); err != nil {
		t.Fatalf("ours active: %v", err)
	}

	feed("stream 0x84000002 type=dax_tx tx=0", "stream 0x84000001 removed")
	if err := s.checkDAXTXSource(own); err != nil {
		t.Fatalf("other removed: %v", err)
	}
	if others, _ := s.otherDAXTX(own); others != "" {
		t.Fatalf("others = %q", others)
	}
}
