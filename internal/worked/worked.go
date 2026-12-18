// Package worked answers "is this station new for me?" from a set of logged
// QSOs: new DXCC (all time, this year, on this band, in this mode), new CQ
// zone (all time, this year), new call, new call on this band, and whether
// the call was already worked on this band and mode.
package worked

import (
	"strconv"
	"strings"
	"sync"
)

// Reasons a station is new, in order of importance.
const (
	NewDXCC     = "dxcc"     // entity never worked
	NewZone     = "zone"     // CQ zone never worked
	NewDXCCYear = "dxccYear" // entity not worked in the selected year
	NewZoneYear = "zoneYear" // CQ zone not worked in the selected year
	NewDXCCBand = "dxccBand" // entity not worked on this band
	NewDXCCMode = "dxccMode" // entity not worked in this mode
	// AnyCQ is no "new" category: the hunting mode answers every CQ that
	// invites us (plain CQ, CQ <our continent>, CQ DX) from a station not
	// worked on this band and mode.
	AnyCQ       = "cq"
	NewCall     = "call"     // call never worked
	NewCallBand = "callBand" // call not worked on this band
)

// QSO is one logged contact, reduced to what the checks need.
type QSO struct {
	Call      string
	Band      string // "20m"
	Mode      string // "FT8"
	Year      int
	Entity    string // DXCC entity, as primary cty.dat prefix ("DL")
	Zone      int    // CQ zone, 0 if unknown
	Confirmed bool   // LoTW or paper QSL received
}

// Query describes a decoded station.
type Query struct {
	Call   string
	Band   string
	Mode   string
	Entity string
	Zone   int
	Year   int
}

// Status is the result of a check.
type Status struct {
	Worked bool     // call worked on this band and mode
	New    []string // reasons, most important first
}

// Log holds the sets built from the QSOs. It is safe for concurrent use.
type Log struct {
	// ConfirmedOnly counts only confirmed QSOs for the entity and zone
	// checks (call checks always use all QSOs).
	ConfirmedOnly bool

	mu   sync.RWMutex
	sets map[string]bool
	n    int
}

// Len returns the number of QSOs added.
func (l *Log) Len() int {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.n
}

func key(parts ...string) string { return strings.Join(parts, "|") }

func itoa(i int) string { return strconv.Itoa(i) }

func norm(q QSO) QSO {
	q.Call = strings.ToUpper(strings.TrimSpace(q.Call))
	q.Band = strings.ToLower(q.Band)
	q.Mode = strings.ToUpper(q.Mode)
	return q
}

// Add records a QSO.
func (l *Log) Add(q QSO) {
	q = norm(q)
	if q.Call == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.sets == nil {
		l.sets = map[string]bool{}
	}
	l.n++
	s := l.sets
	s[key("c", q.Call)] = true
	s[key("cb", q.Call, q.Band)] = true
	s[key("cbm", q.Call, q.Band, q.Mode)] = true
	if l.ConfirmedOnly && !q.Confirmed {
		return
	}
	if q.Entity != "" {
		s[key("e", q.Entity)] = true
		s[key("eb", q.Entity, q.Band)] = true
		s[key("em", q.Entity, q.Mode)] = true
		s[key("ey", q.Entity, itoa(q.Year))] = true
	}
	if q.Zone > 0 {
		s[key("z", itoa(q.Zone))] = true
		s[key("zy", itoa(q.Zone), itoa(q.Year))] = true
	}
}

// Check classifies a decoded station.
func (l *Log) Check(q Query) Status {
	n := norm(QSO{Call: q.Call, Band: q.Band, Mode: q.Mode})
	l.mu.RLock()
	defer l.mu.RUnlock()
	s := l.sets
	var st Status
	st.Worked = s[key("cbm", n.Call, n.Band, n.Mode)]
	add := func(cond bool, reason string) {
		if cond {
			st.New = append(st.New, reason)
		}
	}
	if q.Entity != "" {
		newE := !s[key("e", q.Entity)]
		add(newE, NewDXCC)
		if q.Zone > 0 {
			add(!s[key("z", itoa(q.Zone))], NewZone)
		}
		add(!newE && q.Year > 0 && !s[key("ey", q.Entity, itoa(q.Year))], NewDXCCYear)
		if q.Zone > 0 && q.Year > 0 && s[key("z", itoa(q.Zone))] {
			add(!s[key("zy", itoa(q.Zone), itoa(q.Year))], NewZoneYear)
		}
		add(!newE && n.Band != "" && !s[key("eb", q.Entity, n.Band)], NewDXCCBand)
		add(!newE && n.Mode != "" && !s[key("em", q.Entity, n.Mode)], NewDXCCMode)
	}
	newC := !s[key("c", n.Call)]
	add(newC, NewCall)
	add(!newC && n.Band != "" && !s[key("cb", n.Call, n.Band)], NewCallBand)
	return st
}
