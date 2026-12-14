package app

import (
	"sort"
	"strconv"
)

// LogbookEntry is one QSO of OctoDeck's own log (octodeck.adi), for the
// Logbook view.
type LogbookEntry struct {
	Date    string  `json:"date"` // YYYY-MM-DD (UTC)
	TimeOn  string  `json:"timeOn"`
	TimeOff string  `json:"timeOff"`
	Call    string  `json:"call"`
	Band    string  `json:"band"`
	Mode    string  `json:"mode"` // submode if set (FT4), else mode
	FreqMHz float64 `json:"freqMHz"`
	RSTSent string  `json:"rstSent"`
	RSTRcvd string  `json:"rstRcvd"`
	Grid    string  `json:"grid"`
	Country string  `json:"country"`
	Comment string  `json:"comment"`
}

func fmtADIFDate(d string) string {
	if len(d) != 8 {
		return d
	}
	return d[:4] + "-" + d[4:6] + "-" + d[6:]
}

func fmtADIFTime(t string) string {
	switch len(t) {
	case 4:
		return t[:2] + ":" + t[2:]
	case 6:
		return t[:2] + ":" + t[2:4] + ":" + t[4:]
	}
	return t
}

// Logbook returns the QSOs OctoDeck has logged, newest first.
func (s *Service) Logbook() []LogbookEntry {
	recs := s.readRecords(localLogFile)
	db := s.cty.Load()
	out := make([]LogbookEntry, 0, len(recs))
	for _, r := range recs {
		f := r.fields
		mode := f["submode"]
		if mode == "" {
			mode = f["mode"]
		}
		e := LogbookEntry{
			Date: fmtADIFDate(f["qso_date"]), TimeOn: fmtADIFTime(f["time_on"]), TimeOff: fmtADIFTime(f["time_off"]),
			Call: f["call"], Band: f["band"], Mode: mode,
			RSTSent: f["rst_sent"], RSTRcvd: f["rst_rcvd"], Grid: f["gridsquare"], Comment: f["comment"],
		}
		e.FreqMHz, _ = strconv.ParseFloat(f["freq"], 64)
		if db != nil {
			if c, ok := db.Lookup(e.Call); ok {
				e.Country = c.Name
			}
		}
		out = append(out, e)
	}
	sort.SliceStable(out, func(i, j int) bool {
		return out[i].Date+out[i].TimeOn > out[j].Date+out[j].TimeOn
	})
	return out
}
