package app

import (
	"bufio"
	"bytes"
	"encoding/binary"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/flex"
)

// fakeRadio answers commands like a FLEX with one GUI client owning slice A.
type fakeRadio struct {
	mu   sync.Mutex
	cmds []string

	noXITStatus bool // do not report XIT changes (radio ignoring them)
	conns       []net.Conn
	accepted    int
	txFilter    string // "lo=… hi=…" of the transmit status
}

// drop closes all connections (like a DSL reconnect); the radio accepts
// new ones.
func (f *fakeRadio) drop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.conns {
		c.Close()
	}
	f.conns = nil
}

func (f *fakeRadio) commands() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.cmds...)
}

func (f *fakeRadio) serve(t *testing.T) string {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			f.mu.Lock()
			f.conns = append(f.conns, conn)
			f.accepted++
			f.mu.Unlock()
			go f.handle(conn)
		}
	}()
	return ln.Addr().String()
}

func (f *fakeRadio) handle(conn net.Conn) {
	{
		defer conn.Close()
		conn.Write([]byte("V1.4.0.0\nH0000ABCD\n"))
		sc := bufio.NewScanner(conn)
		for sc.Scan() {
			seq, command, _ := strings.Cut(strings.TrimPrefix(sc.Text(), "C"), "|")
			f.mu.Lock()
			f.cmds = append(f.cmds, command)
			f.mu.Unlock()
			reply := ""
			switch {
			case command == "sub client all":
				conn.Write([]byte("S3BC57EBD|client 0x3BC57EBD connected local_ptt=1 client_id=11111111-2222-3333-4444-555555555555 program=SmartSDR-Win station=DA2E\n"))
			case command == "sub tx all":
				f.mu.Lock()
				filter := f.txFilter
				f.mu.Unlock()
				if filter == "" {
					filter = "lo=100 hi=2900"
				}
				conn.Write([]byte("S3BC57EBD|transmit " + filter + " dax=0\n"))
			case command == "sub slice all":
				conn.Write([]byte("S3BC57EBD|slice 0 in_use=1 RF_frequency=14.074000 client_handle=0x3BC57EBD index_letter=A mode=DIGU dax=0\n"))
			case strings.HasPrefix(command, "stream create type=dax_rx"):
				reply = "04000008"
			case command == "stream create type=dax_tx":
				reply = "84000001"
			case strings.HasPrefix(command, "slice set 0 xit_"):
				// Like the radio: echo the new XIT in a slice status.
				kv := strings.TrimPrefix(command, "slice set 0 ")
				if !f.noXITStatus {
					conn.Write([]byte("S3BC57EBD|slice 0 " + kv + "\n"))
				}
			}
			conn.Write([]byte("R" + seq + "|0|" + reply + "\n"))
		}
	}
}

// readWAV16 reads a 16-bit mono PCM WAV file.
func readWAV16(t *testing.T, path string) []int16 {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	pos := 12
	for pos+8 <= len(data) {
		size := int(binary.LittleEndian.Uint32(data[pos+4:]))
		if string(data[pos:pos+4]) == "data" {
			out := make([]int16, size/2)
			for i := range out {
				out[i] = int16(binary.LittleEndian.Uint16(data[pos+8+2*i:]))
			}
			return out
		}
		pos += 8 + size + size%2
	}
	t.Fatal("no data chunk")
	return nil
}

func daxPacket(streamID uint32, count int, samples []int16) []byte {
	var b bytes.Buffer
	b.WriteByte(0x18)
	b.WriteByte(0xd0 | byte(count&0xf))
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

// TestDecodePipeline runs a recorded FT8 slot through the whole receive
// path: DAX setup commands, VITA-49 packets (24 kHz), decimation, slot
// cutting and decoding.
func TestDecodePipeline(t *testing.T) {
	radio := &fakeRadio{}
	var mu sync.Mutex
	var decodes []decoder.Decode
	var occ []Occupancy
	emit := func(name string, data any) {
		switch name {
		case EventDecode:
			mu.Lock()
			decodes = append(decodes, data.(decoder.Decode))
			mu.Unlock()
		case EventOccupancy:
			mu.Lock()
			occ = append(occ, data.(Occupancy))
			mu.Unlock()
		}
	}
	cfgDir := t.TempDir()
	s, err := New(filepath.Join(cfgDir, "c.json"), emit)
	if err != nil {
		t.Fatal(err)
	}
	cfg := s.GetConfig()
	cfg.Radio = config.Radio{Host: radio.serve(t)}
	if err := s.SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}

	// Simulated clock: starts at a slot boundary and advances with the audio.
	t0 := time.Date(2026, 12, 13, 12, 0, 0, 0, time.UTC)
	var clockMu sync.Mutex
	now := t0
	s.now = func() time.Time { clockMu.Lock(); defer clockMu.Unlock(); return now }

	if err := s.Connect(); err != nil {
		t.Fatal(err)
	}
	defer Close(s) // before TempDir cleanup: Windows cannot delete open files

	// Wait until the slice and client status lines are processed.
	deadline := time.Now().Add(2 * time.Second)
	for len(s.Slices()) == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if err := s.StartDecode("A", "FT8"); err != nil {
		t.Fatal(err)
	}

	cmds := strings.Join(radio.commands(), "\n")
	for _, want := range []string{
		"client set send_reduced_bw_dax=true",
		"client bind client_id=11111111-2222-3333-4444-555555555555",
		"slice set 0 dax=1",
		"stream create type=dax_rx dax_channel=1",
	} {
		if !strings.Contains(cmds, want) {
			t.Errorf("command %q not sent; got:\n%s", want, cmds)
		}
	}
	sl := s.Slices()
	if len(sl) != 1 || !sl[0].Decoding || sl[0].DecodeMode != "FT8" {
		t.Errorf("slice state = %+v", sl)
	}

	// Upsample the 12 kHz recording to 24 kHz and send it as DAX packets.
	pcm12 := readWAV16(t, "../decoder/ftx/testdata/bench/test_01.wav")
	pcm24 := make([]int16, 0, 2*len(pcm12))
	for i, v := range pcm12 {
		next := v
		if i+1 < len(pcm12) {
			next = pcm12[i+1]
		}
		pcm24 = append(pcm24, v, int16((int32(v)+int32(next))/2))
	}
	const per = 128
	for i, k := 0, 0; i+per <= len(pcm24); i, k = i+per, k+1 {
		clockMu.Lock()
		now = t0.Add(time.Duration(i+per) * time.Second / 24000)
		clockMu.Unlock()
		p, err := flex.ParseVita(daxPacket(0x04000008, k, pcm24[i:i+per]))
		if err != nil {
			t.Fatal(err)
		}
		s.handleVita(p)
	}

	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(decodes)
		mu.Unlock()
		if n > 0 {
			time.Sleep(100 * time.Millisecond) // let the batch finish
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	// Copy under the lock: the test must not hold mu across later calls
	// (a t.Fatal there with a deferred Unlock crashed the test binary).
	mu.Lock()
	got := append([]decoder.Decode(nil), decodes...)
	gotOcc := append([]Occupancy(nil), occ...)
	mu.Unlock()
	found := false
	for _, d := range got {
		if d.Slice != "A" || !d.Slot.Equal(t0) {
			t.Errorf("decode metadata = %+v", d)
		}
		if d.Message == "CQ HB9CUZ JN47" {
			found = true
		}
	}
	if len(got) < 12 || !found {
		t.Errorf("got %d decodes (CQ HB9CUZ found: %v)", len(got), found)
	}

	if len(gotOcc) != 1 || gotOcc[0].Slice != "A" || gotOcc[0].Parity != "even" || len(gotOcc[0].Profile) != 112 {
		t.Errorf("occupancy events = %d %+v", len(gotOcc), gotOcc)
	}
	f, err := s.FreeFrequency("A", "even")
	t.Logf("free frequency on the busy recording: %.0f Hz (%v)", f, err)
	if err == nil {
		for _, d := range got {
			if f+50 > d.FreqHz && f < d.FreqHz+50 {
				t.Errorf("suggested %.0f Hz overlaps decoded signal at %.0f Hz", f, d.FreqHz)
			}
		}
	}
	if _, err := s.FreeFrequency("A", "odd"); err == nil {
		t.Error("odd period has no data yet, expected error")
	}
	// CQ with "auto free frequency" (default on) uses the suggestion.
	cfg = s.GetConfig()
	cfg.Station = config.Station{Callsign: "DA2E", Grid: "JO31"}
	s.SaveConfig(cfg)
	if err := s.EnableTX("A"); err != nil {
		t.Fatalf("EnableTX: %v (slices %+v)", err, s.Slices())
	}
	if err := s.CallCQ(2500, "even"); err != nil {
		t.Fatal(err)
	}
	if st := s.TXState(); err == nil && st.FreqHz != f {
		t.Errorf("CQ on %.0f Hz, want free frequency %.0f Hz", st.FreqHz, f)
	}
	s.HaltTX()
	s.DisableTX()

	logged, err := os.ReadFile(filepath.Join(cfgDir, "decodes", "decodes-2026-12.txt"))
	if err != nil || !strings.Contains(string(logged), "  A   14.074000  FT8") || !strings.Contains(string(logged), "CQ HB9CUZ JN47") {
		t.Errorf("decode log: %v\n%s", err, logged)
	}

	if err := s.StopDecode("A"); err != nil {
		t.Fatal(err)
	}
	cmds = strings.Join(radio.commands(), "\n")
	if !strings.Contains(cmds, "stream remove 0x04000008") || !strings.Contains(cmds, "slice set 0 dax=0") {
		t.Errorf("stop did not clean up; commands:\n%s", cmds)
	}
}
