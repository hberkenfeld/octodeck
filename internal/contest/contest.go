// Package contest holds the FT8/FT4 contests OctoDeck supports: their
// rules (exchange, points, multipliers, dupes), the running score of a
// contest log and the Cabrillo export.
//
// Supported (rules checked December 2026):
//   - WW Digi DX Contest (WWROF): exchange 4-character grid; 1 point plus
//     1 per 3000 km between the grid centres (rounded down); multipliers:
//     2-character grid fields per band; score = points × multipliers.
//   - ARRL International Digital Contest: exchange 4-character grid; 1 point
//     plus 1 per 500 km (rounded up, at least 1); no multipliers.
//   - RSGB FT4 Series: normal FT4 exchange (signal report); 1 point per QSO;
//     multipliers: DXCC entities per band; score = points × multipliers.
//
// All three: each station once per band, whatever the mode (FT8 or FT4).
package contest

import (
	"math"
	"sort"
	"strings"
)

// Exchange is what the stations send.
type Exchange int

const (
	// ExchGrid: 4-character grid instead of a report ("R FN42").
	ExchGrid Exchange = iota
	// ExchReport: the normal FT8/FT4 sequence with signal reports.
	ExchReport
)

// Def describes a contest.
type Def struct {
	ID       string   // OctoDeck id
	Name     string   // display name
	Cabrillo string   // CONTEST: line and ADIF CONTEST_ID
	CQ       string   // CQ word: "TEST", "WW" or "" (plain CQ)
	Exchange Exchange // grid or report
	Bands    []string // allowed bands (lower case, e.g. "20m")
	Modes    []string // allowed modes
	Rules    string   // URL of the rules
}

// Defs lists the supported contests.
var Defs = []Def{
	{
		ID: "ww-digi", Name: "WW Digi DX Contest", Cabrillo: "WW-DIGI", CQ: "WW", Exchange: ExchGrid,
		Bands: []string{"160m", "80m", "40m", "20m", "15m", "10m"}, Modes: []string{"FT8", "FT4"},
		Rules: "https://ww-digi.com/rules.htm",
	},
	{
		ID: "arrl-digi", Name: "ARRL International Digital Contest", Cabrillo: "ARRL-DIGI", CQ: "TEST", Exchange: ExchGrid,
		Bands: []string{"160m", "80m", "40m", "20m", "15m", "10m", "6m"}, Modes: []string{"FT8", "FT4"},
		Rules: "https://www.arrl.org/arrl-digital-contest",
	},
	{
		ID: "rsgb-ft4", Name: "RSGB FT4 Series", Cabrillo: "RSGB-FT4", CQ: "", Exchange: ExchReport,
		Bands: []string{"80m", "40m", "20m", "15m", "10m"}, Modes: []string{"FT4"},
		Rules: "https://www.rsgbcc.org/hf/rules/2026/r80m_ft4.shtml",
	},
}

// ByID returns the contest definition.
func ByID(id string) (Def, bool) {
	for _, d := range Defs {
		if d.ID == id {
			return d, true
		}
	}
	return Def{}, false
}

// BandAllowed reports whether the band counts in the contest.
func (d Def) BandAllowed(band string) bool {
	band = strings.ToLower(band)
	for _, b := range d.Bands {
		if b == band {
			return true
		}
	}
	return false
}

// QSO is a contest contact.
type QSO struct {
	Time     int64  `json:"t"` // unix seconds UTC
	FreqHz   int64  `json:"f"`
	Band     string `json:"b"`
	Mode     string `json:"m"`
	Call     string `json:"c"`
	SentRST  string `json:"sr,omitempty"` // report sent (report contests)
	RcvdRST  string `json:"rr,omitempty"` // report received
	SentGrid string `json:"sg,omitempty"` // own 4-char grid
	RcvdGrid string `json:"rg,omitempty"` // grid received
	DXCC     string `json:"x,omitempty"`  // entity prefix of the station
}

// Points returns the QSO points of a contact.
func (d Def) Points(q QSO) int {
	switch d.ID {
	case "ww-digi":
		km, ok := gridKm(q.SentGrid, q.RcvdGrid)
		if !ok {
			return 1
		}
		return 1 + int(math.Floor(km/3000))
	case "arrl-digi":
		km, ok := gridKm(q.SentGrid, q.RcvdGrid)
		if !ok {
			return 1
		}
		return 1 + max(1, int(math.Ceil(km/500)))
	default:
		return 1
	}
}

// Mult returns the multiplier key of a contact ("" = none). Multipliers
// count per band in all supported contests.
func (d Def) Mult(q QSO) string {
	switch d.ID {
	case "ww-digi":
		g := strings.ToUpper(strings.TrimSpace(q.RcvdGrid))
		if len(g) >= 2 && g[0] >= 'A' && g[0] <= 'R' && g[1] >= 'A' && g[1] <= 'R' {
			return g[:2]
		}
	case "rsgb-ft4":
		return q.DXCC
	}
	return ""
}

// HasMults reports whether the contest has multipliers.
func (d Def) HasMults() bool { return d.ID != "arrl-digi" }

// gridKm is the distance between the centres of two 4-character grids.
func gridKm(a, b string) (float64, bool) {
	la, oa, ok1 := gridCentre(a)
	lb, ob, ok2 := gridCentre(b)
	if !ok1 || !ok2 {
		return 0, false
	}
	const r = 6371.0
	rad := math.Pi / 180
	dlat, dlon := (lb-la)*rad, (ob-oa)*rad
	h := math.Sin(dlat/2)*math.Sin(dlat/2) + math.Cos(la*rad)*math.Cos(lb*rad)*math.Sin(dlon/2)*math.Sin(dlon/2)
	return 2 * r * math.Asin(math.Min(1, math.Sqrt(h))), true
}

// gridCentre is the centre of the 4-character square of a locator.
func gridCentre(g string) (lat, lon float64, ok bool) {
	g = strings.ToUpper(strings.TrimSpace(g))
	if len(g) < 4 || g[0] < 'A' || g[0] > 'R' || g[1] < 'A' || g[1] > 'R' || g[2] < '0' || g[2] > '9' || g[3] < '0' || g[3] > '9' {
		return 0, 0, false
	}
	lon = float64(g[0]-'A')*20 - 180 + float64(g[2]-'0')*2 + 1
	lat = float64(g[1]-'A')*10 - 90 + float64(g[3]-'0') + 0.5
	return lat, lon, true
}

// Score is the running result of a contest log.
type Score struct {
	QSOs   int            `json:"qsos"`
	Points int            `json:"points"`
	Mults  int            `json:"mults"`
	Total  int            `json:"total"`
	Bands  map[string]int `json:"bands"`     // QSOs per band
	BandMx map[string]int `json:"bandMults"` // multipliers per band
}

// Log is the contact list of one contest run, with dupe and multiplier
// bookkeeping.
type Log struct {
	Def   Def
	QSOs  []QSO
	dupes map[string]bool // band|call
	mults map[string]bool // band|mult
}

// NewLog starts an empty contest log.
func NewLog(d Def) *Log {
	return &Log{Def: d, dupes: map[string]bool{}, mults: map[string]bool{}}
}

func baseCall(call string) string {
	c := strings.ToUpper(strings.TrimSpace(call))
	// A portable or region suffix does not make a different station for
	// the dupe check (K1ABC/P = K1ABC); a prefix does (DL/K1ABC is kept).
	if i := strings.LastIndexByte(c, '/'); i > 0 && len(c)-i-1 <= 2 {
		c = c[:i]
	}
	return c
}

// IsDupe reports whether the station was worked on the band already.
func (l *Log) IsDupe(call, band string) bool {
	return l.dupes[strings.ToLower(band)+"|"+baseCall(call)]
}

// IsNewMult reports whether a contact would bring a new multiplier.
func (l *Log) IsNewMult(q QSO) bool {
	m := l.Def.Mult(q)
	return m != "" && !l.mults[strings.ToLower(q.Band)+"|"+m]
}

// Value is what a contact would add: its points, and whether it is a new
// multiplier. Dupes are worth nothing.
func (l *Log) Value(q QSO) (points int, newMult bool) {
	if l.IsDupe(q.Call, q.Band) || !l.Def.BandAllowed(q.Band) {
		return 0, false
	}
	return l.Def.Points(q), l.IsNewMult(q)
}

// Add logs a contact. It returns false for a dupe (not added).
func (l *Log) Add(q QSO) bool {
	q.Band = strings.ToLower(q.Band)
	q.Call = strings.ToUpper(strings.TrimSpace(q.Call))
	if l.IsDupe(q.Call, q.Band) {
		return false
	}
	l.dupes[q.Band+"|"+baseCall(q.Call)] = true
	if m := l.Def.Mult(q); m != "" {
		l.mults[q.Band+"|"+m] = true
	}
	l.QSOs = append(l.QSOs, q)
	return true
}

// Score computes the result.
func (l *Log) Score() Score {
	s := Score{Bands: map[string]int{}, BandMx: map[string]int{}}
	for _, q := range l.QSOs {
		if !l.Def.BandAllowed(q.Band) {
			continue
		}
		s.QSOs++
		s.Points += l.Def.Points(q)
		s.Bands[q.Band]++
	}
	for k := range l.mults {
		band, _, _ := strings.Cut(k, "|")
		if l.Def.BandAllowed(band) {
			s.Mults++
			s.BandMx[band]++
		}
	}
	if l.Def.HasMults() {
		s.Total = s.Points * s.Mults
	} else {
		s.Total = s.Points
	}
	return s
}

// Sorted returns the contacts in time order.
func (l *Log) Sorted() []QSO {
	out := append([]QSO(nil), l.QSOs...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].Time < out[j].Time })
	return out
}
