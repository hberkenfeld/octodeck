package app

import (
	"sort"
	"strings"
	"sync"

	"github.com/hberkenfeld/octodeck/internal/worked"
)

// The DXCC map shows per entity whether it is worked and confirmed, for a
// band, mode class and year chosen in the UI. The backend keeps one mark per
// entity, band, mode class and year; the UI filters and combines them.

// DXCCEntity is an entity of the country file for the map.
type DXCCEntity struct {
	Prefix    string  `json:"p"`
	Name      string  `json:"n"`
	Continent string  `json:"c"`
	Lat       float64 `json:"lat"`
	Lon       float64 `json:"lon"`
}

// DXCCMark says that an entity is worked (and confirmed, Q) on a band in a
// mode class and year.
type DXCCMark struct {
	Entity string `json:"e"`
	Band   string `json:"b"`
	Mode   string `json:"m"` // FT8, FT4, CW, PHONE, DIGI (other data modes)
	Year   int    `json:"y"`
	Q      bool   `json:"q"` // confirmed (LoTW or paper QSL)
}

type dxccKey struct {
	e, b, m string
	y       int
}

// dxccMarks collects the marks from the worked-before QSOs.
type dxccMarks struct {
	mu sync.Mutex
	m  map[dxccKey]bool
}

func newDXCCMarks() *dxccMarks { return &dxccMarks{m: map[dxccKey]bool{}} }

func (d *dxccMarks) add(q worked.QSO) {
	if q.Entity == "" {
		return
	}
	k := dxccKey{q.Entity, strings.ToLower(q.Band), modeClass(q.Mode), q.Year}
	d.mu.Lock()
	d.m[k] = d.m[k] || q.Confirmed
	d.mu.Unlock()
}

func (d *dxccMarks) list() []DXCCMark {
	d.mu.Lock()
	out := make([]DXCCMark, 0, len(d.m))
	for k, q := range d.m {
		out = append(out, DXCCMark{Entity: k.e, Band: k.b, Mode: k.m, Year: k.y, Q: q})
	}
	d.mu.Unlock()
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Entity != b.Entity {
			return a.Entity < b.Entity
		}
		if a.Band != b.Band {
			return a.Band < b.Band
		}
		if a.Mode != b.Mode {
			return a.Mode < b.Mode
		}
		return a.Year < b.Year
	})
	return out
}

// modeClass groups ADIF modes for the map filter.
func modeClass(mode string) string {
	switch m := strings.ToUpper(mode); m {
	case "FT8", "FT4", "CW":
		return m
	case "SSB", "USB", "LSB", "AM", "FM", "DIGITALVOICE", "DV", "C4FM", "DSTAR", "DMR", "PHONE":
		return "PHONE"
	case "":
		return "DIGI"
	default:
		return "DIGI"
	}
}

// DXCCEntities returns the DXCC entities of the country file (without the
// WAE-only ones) for the map.
func (s *Service) DXCCEntities() []DXCCEntity {
	db := s.cty.Load()
	if db == nil {
		return nil
	}
	var out []DXCCEntity
	for _, e := range db.List() {
		out = append(out, DXCCEntity{Prefix: e.Prefix, Name: e.Name, Continent: e.Continent, Lat: e.Lat, Lon: e.Lon})
	}
	return out
}

// DXCCMap returns the worked/confirmed marks of all entities. The UI asks
// again on each worked:state event.
func (s *Service) DXCCMap() []DXCCMark {
	d := s.dxcc.Load()
	if d == nil {
		return nil
	}
	return d.list()
}
