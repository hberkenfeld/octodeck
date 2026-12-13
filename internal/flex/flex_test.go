package flex

import (
	"bufio"
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestParseLine(t *testing.T) {
	tests := []struct {
		in   string
		want Line
	}{
		{"V1.4.0.0", Line{Kind: KindVersion, Text: "1.4.0.0"}},
		{"H6F4EC23D\r\n", Line{Kind: KindHandle, Handle: "6F4EC23D"}},
		{"R12|0|", Line{Kind: KindResponse, Seq: 12}},
		{"R7|50000016|malformed", Line{Kind: KindResponse, Seq: 7, Code: 0x50000016, Text: "malformed"}},
		{"S3B29E519|slice 0 RF_frequency=14.074000", Line{Kind: KindStatus, Handle: "3B29E519", Text: "slice 0 RF_frequency=14.074000"}},
		{"M10000001|Client connected", Line{Kind: KindMessage, Code: 0x10000001, Text: "Client connected"}},
	}
	for _, tt := range tests {
		got, err := ParseLine(tt.in)
		if err != nil {
			t.Fatalf("ParseLine(%q): %v", tt.in, err)
		}
		if got != tt.want {
			t.Errorf("ParseLine(%q) = %+v, want %+v", tt.in, got, tt.want)
		}
	}
	for _, bad := range []string{"", "Rx|0|", "R1", "Sabc", "Mzz|x"} {
		if _, err := ParseLine(bad); err == nil {
			t.Errorf("ParseLine(%q): expected error", bad)
		}
	}
}

func TestParseStatus(t *testing.T) {
	obj, kv := ParseStatus("slice 0 RF_frequency=14.074000 mode=DIGU active=1")
	if strings.Join(obj, " ") != "slice 0" {
		t.Errorf("object = %v", obj)
	}
	if kv["RF_frequency"] != "14.074000" || kv["mode"] != "DIGU" || kv["active"] != "1" {
		t.Errorf("kv = %v", kv)
	}
}

func TestFormatCommand(t *testing.T) {
	if got := FormatCommand(5, "info"); got != "C5|info\n" {
		t.Errorf("got %q", got)
	}
}

// fakeRadio answers the handshake, echoes OK for every command and sends one
// status line.
func fakeRadio(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.Write([]byte("V1.4.0.0\nH0000ABCD\n"))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			cmd := sc.Text() // C<seq>|...
			seq, _, _ := strings.Cut(strings.TrimPrefix(cmd, "C"), "|")
			conn.Write([]byte("S0000ABCD|radio slices=8\nR" + seq + "|0|ok\n"))
		}
	}()
	return ln.Addr().String()
}

func TestClientRoundTrip(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	c, err := Dial(ctx, fakeRadio(t))
	if err != nil {
		t.Fatal(err)
	}
	if c.Version() != "1.4.0.0" || c.Handle() != "0000ABCD" {
		t.Fatalf("handshake: version=%q handle=%q", c.Version(), c.Handle())
	}
	r, err := c.Command(ctx, "info")
	if err != nil {
		t.Fatal(err)
	}
	if !r.OK() || r.Text != "ok" {
		t.Errorf("response = %+v", r)
	}
	select {
	case s := <-c.Status():
		if s.Text != "radio slices=8" {
			t.Errorf("status = %+v", s)
		}
	case <-ctx.Done():
		t.Fatal("no status line")
	}
	c.Close()
	if _, err := c.Command(ctx, "info"); err == nil {
		t.Error("expected error after Close")
	}
}

func TestKeepalive(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	got := make(chan string, 16)
	go func() {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		conn.Write([]byte("V1.4.0.0\nH0000ABCD\n"))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			seq, cmd, _ := strings.Cut(strings.TrimPrefix(sc.Text(), "C"), "|")
			got <- cmd
			conn.Write([]byte("R" + seq + "|0|\n"))
		}
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, ln.Addr().String())
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.StartKeepalive(ctx); err != nil {
		t.Fatal(err)
	}
	if cmd := <-got; cmd != "keepalive enable" {
		t.Fatalf("first command %q", cmd)
	}
	select {
	case cmd := <-got:
		if cmd != "ping" {
			t.Errorf("expected ping, got %q", cmd)
		}
	case <-time.After(3 * time.Second):
		t.Error("no ping within 3 s")
	}
}
