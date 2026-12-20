package peer

import (
	"bufio"
	"encoding/json"
	"os"
	"sort"
	"sync"
	"time"
)

// MaxAge is how long QSOs are kept and exchanged. Older ones come from
// Wavelog or the own log.
const MaxAge = 90 * 24 * time.Hour

// Store keeps the QSOs of the group (own and received) in a JSON-lines
// file, one QSO per line, appended.
type Store struct {
	mu   sync.Mutex
	path string
	byID map[string]bool
	list []QSO
	last map[string]int64 // origin → latest QSO time
}

// OpenStore reads the file (if any) and drops QSOs older than MaxAge.
// An empty path keeps the QSOs in memory only.
func OpenStore(path string, now time.Time) *Store {
	s := &Store{path: path, byID: map[string]bool{}, last: map[string]int64{}}
	if path == "" {
		return s
	}
	f, err := os.Open(path)
	if err != nil {
		return s
	}
	min := now.Add(-MaxAge).Unix()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	dropped := false
	for sc.Scan() {
		var q QSO
		if json.Unmarshal(sc.Bytes(), &q) != nil || q.ID == "" || s.byID[q.ID] {
			continue
		}
		if q.Time < min {
			dropped = true
			continue
		}
		s.addLocked(q)
	}
	f.Close()
	if dropped {
		s.rewriteLocked()
	}
	return s
}

func (s *Store) addLocked(q QSO) {
	s.byID[q.ID] = true
	s.list = append(s.list, q)
	if q.Time > s.last[q.Origin] {
		s.last[q.Origin] = q.Time
	}
}

func (s *Store) rewriteLocked() {
	tmp := s.path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	w := bufio.NewWriter(f)
	for _, q := range s.list {
		b, _ := json.Marshal(q)
		w.Write(append(b, '\n'))
	}
	if w.Flush() == nil && f.Close() == nil {
		_ = os.Rename(tmp, s.path)
	} else {
		f.Close()
	}
}

// Add stores a QSO; it returns false if its id is known already.
func (s *Store) Add(q QSO) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.byID[q.ID] {
		return false
	}
	s.addLocked(q)
	if s.path != "" {
		if f, err := os.OpenFile(s.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600); err == nil {
			b, _ := json.Marshal(q)
			f.Write(append(b, '\n'))
			f.Close()
		}
	}
	return true
}

// All returns every stored QSO.
func (s *Store) All() []QSO {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]QSO(nil), s.list...)
}

// Len is the number of stored QSOs.
func (s *Store) Len() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.list)
}

// LastFrom is the time of the latest QSO of an origin (0 = none).
func (s *Store) LastFrom(origin string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.last[origin]
}

// LatestForeign is the time of the latest QSO not made by origin me.
func (s *Store) LatestForeign(me string) int64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	var t int64
	for o, v := range s.last {
		if o != me && v > t {
			t = v
		}
	}
	return t
}

// Since returns the QSOs of origin with Time >= t, oldest first.
func (s *Store) Since(origin string, t int64) []QSO {
	s.mu.Lock()
	var out []QSO
	for _, q := range s.list {
		if q.Origin == origin && q.Time >= t {
			out = append(out, q)
		}
	}
	s.mu.Unlock()
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out
}
