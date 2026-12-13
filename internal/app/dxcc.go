package app

import (
	"context"
	"fmt"
	"path/filepath"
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

// markDXCC sets the DXCC entity of the caller on CQ and 73/RR73 decodes.
func (s *Service) markDXCC(res []decoder.Decode) {
	db := s.cty.Load()
	if db == nil {
		return
	}
	for i := range res {
		p, ok := qso.Parse(res[i].Message)
		if !ok || !(p.CQ || p.Extra == "73" || p.Extra == "RR73") {
			continue
		}
		if e, ok := db.Lookup(p.From); ok {
			res[i].Country, res[i].DXCC, res[i].Continent = e.Name, e.Prefix, e.Continent
			res[i].CQZone, res[i].ITUZone = e.CQZone, e.ITUZone
		}
	}
}
