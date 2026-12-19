// Package cty resolves callsigns to DXCC entities with the AD1C country
// file (cty.dat, https://www.country-files.com/cty-dat-format/).
//
// A copy of the file is embedded as a fallback; OctoDeck keeps a newer copy
// in its settings directory (see update.go).
package cty

import (
	"bufio"
	_ "embed"
	"fmt"
	"io"
	"strconv"
	"strings"
)

//go:embed cty.dat
var embedded string

// Entity is the result of a lookup: a country file entity with any per-alias
// overrides applied.
type Entity struct {
	Name      string  `json:"name"`      // e.g. "Fed. Rep. of Germany"
	Prefix    string  `json:"prefix"`    // primary prefix, e.g. "DL"
	CQZone    int     `json:"cqZone"`    // CQ zone
	ITUZone   int     `json:"ituZone"`   // ITU zone
	Continent string  `json:"continent"` // two letters, e.g. "EU"
	Lat       float64 `json:"lat"`       // degrees, + north
	Lon       float64 `json:"lon"`       // degrees, + east (the file uses + west)
	WAE       bool    `json:"wae,omitempty"`
}

// DB is a parsed country file.
type DB struct {
	exact   map[string]*Entity
	prefix  map[string]*Entity
	maxLen  int
	Version string // "VER20260803" style version entry, if present
	count   int
	list    []Entity
}

// Entities returns the number of entities in the database.
func (db *DB) Entities() int { return db.count }

// List returns all entities as in the file headers (without per-alias
// overrides), in file order.
func (db *DB) List() []Entity {
	return append([]Entity(nil), db.list...)
}

// Options controls parsing.
type Options struct {
	// WAE keeps the entities that only count for the DARC WAE list (marked
	// "*", e.g. Sicily or Shetland). Without it their prefixes and calls
	// resolve to the ARRL DXCC entity, which is what DXCC tracking needs.
	WAE bool
}

// Embedded parses the embedded copy of the country file.
func Embedded(opt Options) *DB {
	db, err := Parse(strings.NewReader(embedded), opt)
	if err != nil {
		panic("cty: embedded cty.dat: " + err.Error())
	}
	return db
}

// Parse reads a country file.
func Parse(r io.Reader, opt Options) (*DB, error) {
	db := &DB{exact: map[string]*Entity{}, prefix: map[string]*Entity{}}
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	var cur *Entity
	skip := false
	var aliases strings.Builder
	flush := func() error {
		list := aliases.String()
		aliases.Reset()
		if cur == nil || skip {
			return nil
		}
		for _, tok := range strings.Split(list, ",") {
			tok = strings.TrimSpace(tok)
			if tok == "" {
				continue
			}
			if err := db.addAlias(cur, tok); err != nil {
				return err
			}
		}
		return nil
	}
	line := 0
	for sc.Scan() {
		line++
		text := strings.TrimRight(sc.Text(), "\r ")
		if strings.TrimSpace(text) == "" {
			continue
		}
		if text[0] != ' ' && text[0] != '\t' {
			// Header line.
			e, wae, err := parseHeader(text)
			if err != nil {
				return nil, fmt.Errorf("cty: line %d: %w", line, err)
			}
			cur, skip = e, wae && !opt.WAE
			if !skip {
				db.count++
				db.list = append(db.list, *e)
			}
			continue
		}
		if cur == nil {
			return nil, fmt.Errorf("cty: line %d: alias line before the first entity", line)
		}
		t := strings.TrimSpace(text)
		end := strings.HasSuffix(t, ";")
		aliases.WriteString(strings.TrimSuffix(t, ";"))
		if !strings.HasSuffix(t, ",") {
			aliases.WriteString(",")
		}
		if end {
			if err := flush(); err != nil {
				return nil, fmt.Errorf("cty: line %d: %w", line, err)
			}
			cur = nil
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if db.count == 0 {
		return nil, fmt.Errorf("cty: no entities")
	}
	return db, nil
}

func parseHeader(text string) (*Entity, bool, error) {
	f := strings.Split(text, ":")
	if len(f) < 8 {
		return nil, false, fmt.Errorf("header needs 8 fields: %q", text)
	}
	for i := range f {
		f[i] = strings.TrimSpace(f[i])
	}
	cq, err1 := strconv.Atoi(f[1])
	itu, err2 := strconv.Atoi(f[2])
	lat, err3 := strconv.ParseFloat(f[4], 64)
	lon, err4 := strconv.ParseFloat(f[5], 64)
	for _, err := range []error{err1, err2, err3, err4} {
		if err != nil {
			return nil, false, err
		}
	}
	prefix, wae := strings.CutPrefix(f[7], "*")
	return &Entity{Name: f[0], CQZone: cq, ITUZone: itu, Continent: f[3],
		Lat: lat, Lon: -lon, Prefix: prefix, WAE: wae}, wae, nil
}

// addAlias adds one alias such as "=DL0ABC(14)[28]" or "KH6".
func (db *DB) addAlias(base *Entity, tok string) error {
	exact := strings.HasPrefix(tok, "=")
	tok = strings.TrimPrefix(tok, "=")
	name := tok
	if i := strings.IndexAny(tok, "([<{~"); i >= 0 {
		name = tok[:i]
	}
	e := *base
	rest := tok[len(name):]
	for rest != "" {
		open := rest[0]
		closeCh := map[byte]byte{'(': ')', '[': ']', '<': '>', '{': '}', '~': '~'}[open]
		j := strings.IndexByte(rest[1:], closeCh)
		if closeCh == 0 || j < 0 {
			return fmt.Errorf("bad override in %q", tok)
		}
		v := rest[1 : 1+j]
		rest = rest[2+j:]
		var err error
		switch open {
		case '(':
			e.CQZone, err = strconv.Atoi(v)
		case '[':
			e.ITUZone, err = strconv.Atoi(v)
		case '{':
			e.Continent = v
		case '<':
			ll := strings.Split(v, "/")
			if len(ll) == 2 {
				var lon float64
				e.Lat, err = strconv.ParseFloat(ll[0], 64)
				if err == nil {
					lon, err = strconv.ParseFloat(ll[1], 64)
					e.Lon = -lon
				}
			}
		case '~':
			// Time offset override; not used.
		}
		if err != nil {
			return fmt.Errorf("bad override in %q: %w", tok, err)
		}
	}
	name = strings.ToUpper(name)
	if name == "" {
		return nil
	}
	// The first occurrence wins.
	if exact {
		if _, ok := db.exact[name]; !ok {
			db.exact[name] = &e
		}
		if v, ok := strings.CutPrefix(name, "VER"); ok && len(v) == 8 && strings.Trim(v, "0123456789") == "" && db.Version == "" {
			db.Version = name
		}
		return nil
	}
	if _, ok := db.prefix[name]; !ok {
		db.prefix[name] = &e
		if len(name) > db.maxLen {
			db.maxLen = len(name)
		}
	}
	return nil
}

// Suffixes that do not change the entity (besides any single letter).
var ignoredSuffix = map[string]bool{
	"P": true, "M": true, "QRP": true, "QRPP": true, "A": true, "B": true,
	"LH": true,
	"J":  true, "N": true, "T": true, "Z": true, "AG": true, "AE": true, "KT": true,
}

// Lookup resolves a callsign. Maritime and aeronautical mobile stations
// (/MM, /AM) have no entity.
func (db *DB) Lookup(call string) (Entity, bool) {
	call = strings.ToUpper(strings.Trim(strings.TrimSpace(call), "<>"))
	if call == "" || strings.Contains(call, "...") {
		return Entity{}, false
	}
	if e, ok := db.exact[call]; ok {
		return *e, true
	}
	parts := strings.Split(call, "/")
	var keep []string
	for i, p := range parts {
		if p == "" {
			continue
		}
		if i > 0 && (p == "MM" || p == "AM") {
			return Entity{}, false
		}
		if i > 0 && (ignoredSuffix[p] || (len(p) == 1 && p[0] >= 'A' && p[0] <= 'Z')) {
			continue
		}
		keep = append(keep, p)
	}
	switch len(keep) {
	case 0:
		return Entity{}, false
	case 1:
		if e, ok := db.exact[keep[0]]; ok {
			return *e, true
		}
		return db.byPrefix(keep[0])
	}
	home, other := keep[0], keep[1]
	// "CALL/9": a call area digit replaces the digit of the home call
	// (UA1ABC/9 is Asiatic Russia).
	if len(other) == 1 && other[0] >= '0' && other[0] <= '9' {
		if i := strings.LastIndexAny(home, "0123456789"); i >= 0 {
			return db.byPrefix(home[:i] + other + home[i+1:])
		}
		return db.byPrefix(home)
	}
	// The shorter part is the prefix ("KH6/DL1T", "DL1T/KH6", "VP2V/K1ABC").
	// A prefix without a digit gets one: "F/DL1T" is looked up as "F0".
	if len(home) < len(other) {
		home, other = other, home
	}
	pfx := other
	if strings.IndexAny(pfx, "0123456789") < 0 {
		if e, ok := db.byPrefix(pfx); ok {
			return e, true
		}
		pfx += "0"
	}
	if e, ok := db.exact[pfx]; ok {
		return *e, true
	}
	return db.byPrefix(pfx)
}

func (db *DB) byPrefix(s string) (Entity, bool) {
	n := len(s)
	if n > db.maxLen {
		n = db.maxLen
	}
	for ; n > 0; n-- {
		if e, ok := db.prefix[s[:n]]; ok {
			return *e, true
		}
	}
	return Entity{}, false
}
