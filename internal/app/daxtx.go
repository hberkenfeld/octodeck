package app

import (
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/flex"
)

// daxTXStream is the radio's status of one DAX TX audio stream (any client).
// The radio sets "tx=1" on the stream it currently takes TX audio from
// (FlexLib: DAXTXAudioStream.Transmit is "tracked from the radio").
type daxTXStream struct {
	client string // client handle (hex, upper)
	tx     bool
}

// applyDAXTXStatusLocked tracks "stream 0x… type=dax_tx …" and
// "stream 0x… removed" status lines. s.mu must be held.
func (s *Service) applyDAXTXStatusLocked(text string) {
	obj, kv := flex.ParseStatus(text)
	if len(obj) < 2 || obj[0] != "stream" {
		return
	}
	id, err := strconv.ParseUint(strings.TrimPrefix(strings.ToLower(obj[1]), "0x"), 16, 32)
	if err != nil {
		return
	}
	if len(obj) >= 3 && obj[2] == "removed" {
		delete(s.daxTX, uint32(id))
		return
	}
	if kv["type"] != "dax_tx" {
		return
	}
	st := s.daxTX[uint32(id)]
	if h, ok := kv["client_handle"]; ok {
		st.client = handleKey(h)
	}
	if v, ok := kv["tx"]; ok {
		st.tx = v == "1"
	}
	s.daxTX[uint32(id)] = st
}

// ownDAXTX returns a DAX TX stream of OctoDeck's own client handle, the
// one the radio transmits from if there are several.
func (s *Service) ownDAXTX(own string) (uint32, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return ownDAXTXLocked(s.daxTX, own)
}

func ownDAXTXLocked(streams map[uint32]daxTXStream, own string) (uint32, bool) {
	best, found := uint32(0), false
	for id, st := range streams {
		if st.client != own {
			continue
		}
		if !found || (st.tx && !streams[best].tx) || (st.tx == streams[best].tx && id < best) {
			best, found = id, true
		}
	}
	return best, found
}

// ownDAXTXExtra returns OctoDeck's own DAX TX streams other than keep.
func (s *Service) ownDAXTXExtra(own string, keep uint32) []uint32 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var ids []uint32
	for id, st := range s.daxTX {
		if st.client == own && id != keep {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

// otherDAXTX describes the DAX TX streams that are not OctoDeck's own
// stream own, e.g. "0x84000001 (Client 0x1234ABCD, tx=1)". Empty if none.
func (s *Service) otherDAXTX(own uint32) (list string, otherActive bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var parts []string
	for id, st := range s.daxTX {
		if id == own {
			continue
		}
		tx := 0
		if st.tx {
			tx, otherActive = 1, true
		}
		parts = append(parts, fmt.Sprintf("0x%08X (Client 0x%s%s, tx=%d)", id, st.client, s.clientNameLocked(st.client), tx))
	}
	sort.Strings(parts)
	return strings.Join(parts, ", "), otherActive
}

// clientNameLocked returns " <program> <station>" of a client handle, if known.
func (s *Service) clientNameLocked(h string) string {
	c := s.clients[h]
	if c == nil {
		return ""
	}
	var n []string
	for _, k := range []string{"program", "station"} {
		if v := c[k]; v != "" {
			n = append(n, v)
		}
	}
	if len(n) == 0 {
		return ""
	}
	return " " + strings.Join(n, " ")
}

// daxTXActive reports whether the radio has marked our DAX TX stream as the
// one it transmits from, and whether it reported that at all.
func (s *Service) daxTXActive(own uint32) (active, known bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st, ok := s.daxTX[own]
	return st.tx, ok
}

// daxTXCheckAfter is how long after "xmit 1" the radio must have switched
// to our DAX TX stream.
const daxTXCheckAfter = 1500 * time.Millisecond

// checkDAXTXSource is called while keyed. It returns an error when the
// radio takes its TX audio from another client's DAX TX stream: then
// OctoDeck's audio never reaches the transmitter (keyed, but no power).
func (s *Service) checkDAXTXSource(own uint32) error {
	if active, _ := s.daxTXActive(own); active {
		return nil
	}
	others, otherActive := s.otherDAXTX(own)
	if otherActive {
		return fmt.Errorf("radio transmits the DAX TX audio of another program, not OctoDeck's: %s – close its DAX TX (e.g. SmartSDR DAX, WSJT-X, JTDX)", others)
	}
	return nil
}

// logf writes a line to the radio status log in the UI.
func (s *Service) logf(format string, args ...any) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	if emit != nil {
		emit(EventRadioStatus, fmt.Sprintf(format, args...))
	}
}
