package contest

import (
	"fmt"
	"io"
	"strings"
	"time"
)

// Header holds the Cabrillo header fields the user fills in.
type Header struct {
	Callsign    string
	Operators   string // CATEGORY-OPERATOR SINGLE-OP: own call; multi: list
	Location    string // WW Digi: ARRL/RAC section (US/VE) or "DX"
	CatOperator string // SINGLE-OP, MULTI-OP, CHECKLOG
	CatAssisted string // ASSISTED, NON-ASSISTED
	CatBand     string // ALL or band
	CatPower    string // HIGH, LOW, QRP
	CatStation  string // FIXED, PORTABLE, … (optional)
	CatTX       string // ONE, TWO, UNLIMITED (optional)
	Club        string
	Name        string
	Email       string
	Address     string
	Soapbox     string
	Grid        string // own grid (header GRID-LOCATOR)
}

// Cabrillo writes the log in Cabrillo 3.0 format. Software is the
// CREATED-BY value (e.g. "OctoDeck 0.4.0").
func (l *Log) Cabrillo(w io.Writer, h Header, software string) error {
	var b strings.Builder
	line := func(k, v string) {
		if v = strings.TrimSpace(v); v != "" {
			fmt.Fprintf(&b, "%s: %s\n", k, v)
		}
	}
	s := l.Score()
	b.WriteString("START-OF-LOG: 3.0\n")
	line("CONTEST", l.Def.Cabrillo)
	line("CALLSIGN", strings.ToUpper(h.Callsign))
	line("LOCATION", strings.ToUpper(h.Location))
	line("CATEGORY-OPERATOR", h.CatOperator)
	line("CATEGORY-ASSISTED", h.CatAssisted)
	line("CATEGORY-BAND", h.CatBand)
	line("CATEGORY-MODE", "DIGI")
	line("CATEGORY-POWER", h.CatPower)
	line("CATEGORY-STATION", h.CatStation)
	line("CATEGORY-TRANSMITTER", h.CatTX)
	line("GRID-LOCATOR", strings.ToUpper(h.Grid))
	line("CLAIMED-SCORE", fmt.Sprint(s.Total))
	line("CLUB", h.Club)
	line("OPERATORS", strings.ToUpper(h.Operators))
	line("NAME", h.Name)
	line("EMAIL", h.Email)
	for _, a := range strings.Split(h.Address, "\n") {
		line("ADDRESS", a)
	}
	line("CREATED-BY", software)
	for _, sb := range strings.Split(h.Soapbox, "\n") {
		line("SOAPBOX", sb)
	}
	for _, q := range l.Sorted() {
		if !l.Def.BandAllowed(q.Band) {
			continue
		}
		t := time.Unix(q.Time, 0).UTC()
		my := strings.ToUpper(h.Callsign)
		var sent, rcvd string
		if l.Def.Exchange == ExchGrid {
			sent, rcvd = grid4(q.SentGrid), grid4(q.RcvdGrid)
		} else {
			sent, rcvd = q.SentRST, q.RcvdRST
		}
		line := fmt.Sprintf("QSO: %5d DG %s %s %-13s %-8s %-13s %-8s",
			q.FreqHz/1000, t.Format("2006-01-02"), t.Format("1504"), my, sent, q.Call, rcvd)
		if l.Def.ID == "ww-digi" {
			line += " 0" // transmitter ID (ww-digi.com/cabrillo.htm); one transmitter
		}
		b.WriteString(strings.TrimRight(line, " ") + "\n")
	}
	b.WriteString("END-OF-LOG:\n")
	_, err := io.WriteString(w, b.String())
	return err
}

func grid4(g string) string {
	g = strings.ToUpper(strings.TrimSpace(g))
	if len(g) > 4 {
		g = g[:4]
	}
	return g
}
