package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/flex"
)

// The radio keeps the narrow TX filter when OctoDeck ends without restoring
// it (crash, lost connection). Every other signal is then cut off: the radio
// keys, but there is no power. OctoDeck therefore writes down the user's
// filter before narrowing it and puts it back at the next connect.

const (
	// defaultTXFilter replaces a leftover narrow filter whose original is
	// not known.
	defaultTXFilter = "100,2900"
	// txFilterWidth is the width of the narrow filter for one signal
	// (txFilterFor).
	txFilterWidth = 250

	txFilterWait = 10 * time.Second
)

// txFilterRecord is the content of txfilter.json: filters as "lo,hi".
type txFilterRecord struct {
	Original string `json:"original"`
	Narrow   string `json:"narrow"`
}

func (s *Service) txFilterPath() string {
	return filepath.Join(filepath.Dir(s.configPath), "txfilter.json")
}

func (s *Service) saveTXFilterRecord(original, narrow string) {
	data, err := json.Marshal(txFilterRecord{original, narrow})
	if err == nil {
		err = os.WriteFile(s.txFilterPath(), data, 0o600)
	}
	if err != nil {
		s.logf("TX filter: %v", err)
	}
}

func (s *Service) dropTXFilterRecord() { _ = os.Remove(s.txFilterPath()) }

// originalTXFilter returns the filter to restore instead of cur ("lo,hi") if
// cur is a leftover narrow filter.
func (s *Service) originalTXFilter(cur string) (string, bool) {
	var rec txFilterRecord
	if data, err := os.ReadFile(s.txFilterPath()); err == nil && json.Unmarshal(data, &rec) == nil {
		if cur == rec.Narrow && validTXFilter(rec.Original) {
			return rec.Original, true
		}
	}
	lo, hi, ok := txFilterEdges(cur)
	if ok && hi-lo <= txFilterWidth {
		return defaultTXFilter, true
	}
	return "", false
}

func txFilterEdges(f string) (lo, hi int, ok bool) {
	a, b, _ := strings.Cut(f, ",")
	lo, err1 := strconv.Atoi(a)
	hi, err2 := strconv.Atoi(b)
	return lo, hi, err1 == nil && err2 == nil && lo < hi
}

func validTXFilter(f string) bool {
	lo, hi, ok := txFilterEdges(f)
	return ok && hi-lo > txFilterWidth
}

// recoverTXFilter runs after connecting and puts back the TX filter that an
// earlier OctoDeck left narrow. It leaves the filter alone while anyone
// transmits or another OctoDeck uses the radio.
func (s *Service) recoverTXFilter(c *flex.Client) {
	own := handleKey(c.Handle())
	for end := time.Now().Add(txFilterWait); time.Now().Before(end); {
		if !s.sleepConn(c, 200*time.Millisecond) {
			return
		}
		s.mu.Lock()
		if s.tx != nil && s.tx.filterAt != 0 { // narrowed by us in the meantime
			s.mu.Unlock()
			return
		}
		lo, hi := txFilterStatus(s.transmit)
		busy := s.transmit["tune"] == "1"
		switch s.interlock["state"] {
		case "PTT_REQUESTED", "TRANSMITTING", "UNKEY_REQUESTED":
			busy = true
		}
		other := false
		for h, kv := range s.clients {
			other = other || (h != own && strings.Contains(strings.ToLower(kv["program"]), "octodeck"))
		}
		s.mu.Unlock()
		if lo == "" || hi == "" || busy {
			continue
		}
		cur := lo + "," + hi
		orig, leftover := s.originalTXFilter(cur)
		if !leftover {
			s.dropTXFilterRecord()
			return
		}
		if other {
			return
		}
		oLo, oHi, _ := strings.Cut(orig, ",")
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_, err := cmd(ctx, c, fmt.Sprintf("transmit set filter_low=%s filter_high=%s", oLo, oHi))
		cancel()
		if err != nil {
			s.logf("TX filter: %v", err)
			return
		}
		s.mu.Lock()
		if s.radio == c {
			// The radio does not report a client's own changes to it.
			s.transmit["lo"], s.transmit["hi"] = oLo, oHi
		}
		s.mu.Unlock()
		s.dropTXFilterRecord()
		s.logf("TX filter was left at %s–%s Hz by an earlier session, restored to %s–%s Hz", lo, hi, oLo, oHi)
		return
	}
}
