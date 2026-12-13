// Package dxped merges two sources of DXpedition data:
//
//   - the NG3K Announced DX Operations feed (https://www.ng3k.com/adxo.xml),
//     which Wavelog's DX calendar also uses: dates, entity, QSL, bands and
//     modes as free text;
//   - OctoDeck's own data/dxpeditions.json: dial frequencies, Fox/Hound or
//     SuperFox, notes, and entries NG3K does not list.
//
// The JSON wins where both have a value.
package dxped

import (
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

// Freq is an announced dial frequency.
type Freq struct {
	Band      string  `json:"band"`
	Mode      string  `json:"mode"` // FT8, FT4, CW, SSB
	KHz       float64 `json:"kHz"`
	Operation string  `json:"operation,omitempty"` // normal, foxhound, superfox
}

// Entry is one DXpedition.
type Entry struct {
	Call        string   `json:"call"`
	Name        string   `json:"name"` // entity
	DXCC        string   `json:"dxcc,omitempty"`
	From        string   `json:"from"` // YYYY-MM-DD
	To          string   `json:"to"`
	Operator    string   `json:"operator,omitempty"`
	Location    string   `json:"location,omitempty"`
	IOTA        string   `json:"iota,omitempty"`
	Bands       []string `json:"bands,omitempty"`
	Modes       []string `json:"modes,omitempty"`
	QSL         string   `json:"qsl,omitempty"`
	Source      string   `json:"source,omitempty"`
	Info        string   `json:"info,omitempty"` // NG3K free text
	Notes       []string `json:"notes,omitempty"`
	AlsoStdFT8  bool     `json:"alsoStandardFT8,omitempty"`
	Frequencies []Freq   `json:"frequencies,omitempty"`
}

type jsonFile struct {
	Version     int     `json:"version"`
	DXpeditions []Entry `json:"dxpeditions"`
}

// ParseJSON reads dxpeditions.json.
func ParseJSON(data []byte) ([]Entry, error) {
	var f jsonFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("dxpeditions.json: %w", err)
	}
	for i := range f.DXpeditions {
		f.DXpeditions[i].Call = strings.ToUpper(strings.TrimSpace(f.DXpeditions[i].Call))
	}
	return f.DXpeditions, nil
}

type rss struct {
	Items []struct {
		Title       string `xml:"title"`
		Description string `xml:"description"`
		Link        string `xml:"link"`
	} `xml:"channel>item"`
}

var months = map[string]time.Month{"Jan": 1, "Feb": 2, "Mar": 3, "Apr": 4, "May": 5, "Jun": 6,
	"Jul": 7, "Aug": 8, "Sep": 9, "Oct": 10, "Nov": 11, "Dec": 12}

// parseRange reads NG3K date ranges: "Dec 6-15, 2026", "Dec 28-Jan 8, 2027",
// "Dec 29, 2026-Jan 3, 2027", "Dec 12, 2026" (one day).
func parseRange(s string) (from, to time.Time, ok bool) {
	s = strings.TrimSpace(s)
	parts := strings.SplitN(s, "-", 2)
	start := strings.TrimSpace(parts[0])
	end := start
	if len(parts) == 2 {
		end = strings.TrimSpace(parts[1])
	}
	// The year is the last comma field of each side, if any.
	splitYear := func(x string) (md string, year int, has bool) {
		if i := strings.LastIndex(x, ","); i >= 0 {
			var y int
			if _, err := fmt.Sscan(strings.TrimSpace(x[i+1:]), &y); err == nil {
				return strings.TrimSpace(x[:i]), y, true
			}
		}
		return x, 0, false
	}
	smd, sy, sHas := splitYear(start)
	emd, ey, eHas := splitYear(end)
	if !eHas {
		return time.Time{}, time.Time{}, false
	}
	sf := strings.Fields(smd)
	if len(sf) != 2 {
		return time.Time{}, time.Time{}, false
	}
	sm, okm := months[sf[0]]
	var sd int
	if _, err := fmt.Sscan(sf[1], &sd); err != nil || !okm {
		return time.Time{}, time.Time{}, false
	}
	ef := strings.Fields(emd)
	em, ed := sm, 0
	switch len(ef) {
	case 1: // "15" – same month
		if _, err := fmt.Sscan(ef[0], &ed); err != nil {
			return time.Time{}, time.Time{}, false
		}
	case 2:
		m, okm := months[ef[0]]
		if _, err := fmt.Sscan(ef[1], &ed); err != nil || !okm {
			return time.Time{}, time.Time{}, false
		}
		em = m
	default:
		return time.Time{}, time.Time{}, false
	}
	if !sHas {
		sy = ey
		if em < sm { // "Dec 28-Jan 8, 2027"
			sy = ey - 1
		}
	}
	from = time.Date(sy, sm, sd, 0, 0, 0, 0, time.UTC)
	to = time.Date(ey, em, ed, 0, 0, 0, 0, time.UTC)
	return from, to, !to.Before(from)
}

// ParseADXO reads the NG3K feed. Item title: "Entity: dates -- CALL -- QSL";
// description lines: …, "--CALL", "QSL: …", "Source: …", free text.
func ParseADXO(r io.Reader) ([]Entry, error) {
	var f rss
	if err := xml.NewDecoder(r).Decode(&f); err != nil {
		return nil, fmt.Errorf("adxo: %w", err)
	}
	var out []Entry
	for _, it := range f.Items {
		title := strings.Split(it.Title, "--")
		name, dates, _ := strings.Cut(title[0], ":")
		from, to, ok := parseRange(dates)
		if !ok {
			continue
		}
		e := Entry{Name: strings.TrimSpace(name), From: from.Format("2006-01-02"), To: to.Format("2006-01-02"), Source: "NG3K ADXO"}
		if len(title) > 1 {
			e.Call = strings.ToUpper(strings.TrimSpace(title[1]))
		}
		lines := strings.Split(it.Description, "\n")
		for i, l := range lines {
			l = strings.TrimSpace(strings.ReplaceAll(l, "--", ""))
			switch {
			case strings.HasPrefix(l, "QSL:"):
				e.QSL = strings.TrimSpace(strings.TrimPrefix(l, "QSL:"))
			case strings.HasPrefix(l, "Source:"):
				e.Source = "NG3K ADXO (" + strings.TrimSpace(strings.TrimPrefix(l, "Source:")) + ")"
			case i == 3 && e.Call == "":
				e.Call = strings.ToUpper(l)
			}
		}
		if n := len(lines); n > 6 {
			e.Info = strings.TrimSpace(strings.Join(lines[6:], " "))
		}
		if e.Call == "" {
			continue
		}
		out = append(out, e)
	}
	return out, nil
}

// Merge combines the feed with the JSON list; JSON values win.
func Merge(feed, own []Entry) []Entry {
	out := append([]Entry(nil), feed...)
	idx := map[string]int{}
	for i := range out {
		idx[out[i].Call] = i
	}
	for _, o := range own {
		i, ok := idx[o.Call]
		if !ok {
			out = append(out, o)
			idx[o.Call] = len(out) - 1
			continue
		}
		e := &out[i] // no append below while e is in use
		set := func(dst *string, v string) {
			if v != "" {
				*dst = v
			}
		}
		set(&e.Name, o.Name)
		set(&e.DXCC, o.DXCC)
		set(&e.From, o.From)
		set(&e.To, o.To)
		set(&e.Operator, o.Operator)
		set(&e.Location, o.Location)
		set(&e.IOTA, o.IOTA)
		set(&e.QSL, o.QSL)
		if o.Source != "" {
			e.Source = o.Source + "; " + e.Source
		}
		if len(o.Bands) > 0 {
			e.Bands = o.Bands
		}
		if len(o.Modes) > 0 {
			e.Modes = o.Modes
		}
		e.Notes = append(e.Notes, o.Notes...)
		e.AlsoStdFT8 = e.AlsoStdFT8 || o.AlsoStdFT8
		if len(o.Frequencies) > 0 {
			e.Frequencies = o.Frequencies
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].From != out[j].From {
			return out[i].From < out[j].From
		}
		return out[i].Call < out[j].Call
	})
	return out
}

// Active returns the entries running on day (UTC date), with dates.
func Active(list []Entry, now time.Time) []Entry {
	day := now.UTC().Format("2006-01-02")
	var out []Entry
	for _, e := range list {
		if e.From != "" && e.To != "" && e.From <= day && day <= e.To {
			out = append(out, e)
		}
	}
	return out
}
