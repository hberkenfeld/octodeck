package app

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/cty"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
)

// ctyMaxAge is how old the downloaded country file may get before
// StartCtyUpdate fetches a new one.
const ctyMaxAge = 7 * 24 * time.Hour

func (s *Service) ctyPath() string {
	return filepath.Join(filepath.Dir(s.configPath), "cty.dat")
}

// loadCty uses the downloaded country file if there is one and it is not
// older than the embedded copy, otherwise the embedded copy.
func (s *Service) loadCty() {
	db := cty.Embedded(cty.Options{})
	if dl, err := cty.Load(s.ctyPath(), cty.Options{}); err == nil && (dl.Version == "" || dl.Version >= db.Version) {
		db = dl
	}
	s.cty.Store(db)
}

// StartCtyUpdate downloads the current country file in the background when
// the local copy is missing or older than a week, unless the setting is off.
// It is a function, not a method, so it is not exposed to the UI.
func StartCtyUpdate(s *Service) {
	s.mu.Lock()
	enabled := s.cfg.Display.CtyAutoUpdate
	emit := s.emit
	s.mu.Unlock()
	if !enabled || !cty.Stale(s.ctyPath(), ctyMaxAge, time.Now()) {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
		defer cancel()
		db, err := cty.Download(ctx, nil, cty.UpdateURLs, s.ctyPath(), cty.Options{})
		if err != nil {
			emit(EventRadioStatus, fmt.Sprintf("cty.dat: %v", err))
			return
		}
		s.cty.Store(db)
		s.rebuildWorked()
	}()
}

// cqDirectedAway reports whether a CQ is directed at others: "CQ NA" when
// we are not in North America, "CQ DX" from our own continent. Other
// additions ("CQ POTA", "CQ TEST") are open to everyone. With an unknown
// continent nothing is blocked.
func cqDirectedAway(msg, myCont, theirCont string) bool {
	f := strings.Fields(strings.ToUpper(msg))
	if len(f) < 3 || f[0] != "CQ" {
		return false
	}
	switch dir := f[1]; dir {
	case "DX":
		return myCont != "" && theirCont != "" && myCont == theirCont
	case "EU", "NA", "SA", "AF", "AS", "OC", "AN":
		return myCont != "" && dir != myCont
	}
	return false
}

// myContinent returns our continent: the setting, else from our call.
func (s *Service) myContinent() string {
	st := s.GetConfig().Station
	if c := strings.ToUpper(strings.TrimSpace(st.Continent)); c != "" {
		return c
	}
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(st.Callsign); ok {
			return e.Continent
		}
	}
	return ""
}

// notForMe reports whether a message is a CQ directed at others.
func (s *Service) notForMe(msg string) bool {
	p, ok := qso.Parse(msg)
	if !ok || !p.CQ {
		return false
	}
	theirs := ""
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(p.From); ok {
			theirs = e.Continent
		}
	}
	return cqDirectedAway(msg, s.myContinent(), theirs)
}

// markDXCC sets the DXCC entity of the caller on CQ and 73/RR73 decodes,
// and NotForMe on CQs directed at others.
func (s *Service) markDXCC(res []decoder.Decode) {
	db := s.cty.Load()
	if db == nil {
		return
	}
	myCont := s.myContinent()
	for i := range res {
		p, ok := qso.Parse(res[i].Message)
		if !ok || !(p.CQ || p.Extra == "73" || p.Extra == "RR73") {
			continue
		}
		if e, ok := db.Lookup(p.From); ok {
			res[i].Country, res[i].DXCC, res[i].Continent = e.Name, e.Prefix, e.Continent
			res[i].CQZone, res[i].ITUZone = e.CQZone, e.ITUZone
		}
		res[i].NotForMe = p.CQ && cqDirectedAway(res[i].Message, myCont, res[i].Continent)
		if _, on := s.activeDXped(p.From); on {
			res[i].DXped = true
		}
	}
}

// cqForMe reports whether a CQ invites us: plain CQ, CQ <our continent>, or
// CQ DX from another continent. Any other direction (CQ NA from Europe, CQ
// WI, CQ POTA, CQ TEST, …) does not.
func cqForMe(msg, from, myCont, theirCont string) bool {
	f := strings.Fields(strings.ToUpper(msg))
	if len(f) < 2 || f[0] != "CQ" {
		return false
	}
	if strings.Trim(f[1], "<>") == strings.Trim(strings.ToUpper(from), "<>") {
		return true // no direction
	}
	switch dir := f[1]; dir {
	case "DX":
		return myCont == "" || theirCont == "" || theirCont != myCont
	case "EU", "NA", "SA", "AF", "AS", "OC", "AN":
		return dir == myCont
	}
	return false
}
