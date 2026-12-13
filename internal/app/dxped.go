package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/data"
	"github.com/hberkenfeld/octodeck/internal/dxped"
)

const (
	adxoMaxAge    = 12 * time.Hour
	dxJSONMaxAge  = 7 * 24 * time.Hour
	dxpedInterval = 6 * time.Hour
)

// dxpedState is the merged DXpedition list.
type dxpedState struct {
	all    []dxped.Entry
	byCall map[string]dxped.Entry
}

func (s *Service) dxpedPaths() (adxo, own string) {
	dir := filepath.Dir(s.configPath)
	return filepath.Join(dir, "adxo.xml"), filepath.Join(dir, "dxpeditions.json")
}

// loadDXpeds merges the cached NG3K feed with the downloaded or embedded
// dxpeditions.json.
func (s *Service) loadDXpeds() {
	adxoPath, ownPath := s.dxpedPaths()
	var feed []dxped.Entry
	if b, err := os.ReadFile(adxoPath); err == nil {
		feed, _ = dxped.ParseADXO(bytes.NewReader(b))
	}
	own, err := dxped.ParseJSON(data.DXpeditions)
	if b, rerr := os.ReadFile(ownPath); rerr == nil {
		if dl, perr := dxped.ParseJSON(b); perr == nil {
			own, err = dl, nil
		}
	}
	if err != nil {
		own = nil
	}
	st := &dxpedState{all: dxped.Merge(feed, own), byCall: map[string]dxped.Entry{}}
	for _, e := range st.all {
		st.byCall[e.Call] = e
	}
	s.dx.Store(st)
}

// activeDXped returns the DXpedition entry for a call if it is on now.
func (s *Service) activeDXped(call string) (dxped.Entry, bool) {
	st := s.dx.Load()
	if st == nil {
		return dxped.Entry{}, false
	}
	e, ok := st.byCall[strings.ToUpper(call)]
	if !ok {
		return dxped.Entry{}, false
	}
	day := s.clock().UTC().Format("2006-01-02")
	return e, e.From != "" && e.To != "" && e.From <= day && day <= e.To
}

// DXpeditions returns the DXpeditions running today.
func (s *Service) DXpeditions() []dxped.Entry {
	st := s.dx.Load()
	if st == nil {
		return nil
	}
	return dxped.Active(st.all, s.clock())
}

// StartDXpedUpdate refreshes the NG3K feed (twice a day) and the shared
// dxpeditions.json (weekly) in the background. It is a function, not a
// method, so it is not exposed to the UI.
func StartDXpedUpdate(s *Service) {
	go func() {
		for {
			s.updateDXpeds(s.bg)
			select {
			case <-s.bg.Done():
				return
			case <-time.After(dxpedInterval):
			}
		}
	}()
}

func (s *Service) updateDXpeds(ctx context.Context) {
	adxoPath, ownPath := s.dxpedPaths()
	now := time.Now()
	changed := false
	if dxped.Stale(adxoPath, adxoMaxAge, now) {
		_, err := dxped.Fetch(ctx, nil, dxped.ADXOURL, adxoPath, func(b []byte) error {
			l, err := dxped.ParseADXO(bytes.NewReader(b))
			if err == nil && len(l) == 0 {
				err = errors.New("no entries")
			}
			return err
		})
		if err != nil {
			s.emit(EventRadioStatus, "DXpeditions (NG3K): "+err.Error())
		} else {
			changed = true
		}
	}
	if dxped.Stale(ownPath, dxJSONMaxAge, now) {
		// Expected to fail while the repository is private; the embedded
		// list is used then, so only log other problems.
		_, err := dxped.Fetch(ctx, nil, dxped.JSONURL, ownPath, func(b []byte) error {
			_, err := dxped.ParseJSON(b)
			return err
		})
		if err == nil {
			changed = true
		} else if !strings.Contains(err.Error(), "HTTP 404") {
			s.emit(EventRadioStatus, fmt.Sprintf("DXpeditions (list): %v", err))
		}
	}
	if changed {
		s.loadDXpeds()
	}
}

// TuneFreq tunes a slice to a dial frequency in MHz (e.g. a DXpedition
// frequency) and sets DIGU. A transmission on the slice is stopped first.
func (s *Service) TuneFreq(letter string, mhz float64) error {
	if mhz < 1.8 || mhz > 148 {
		return fmt.Errorf("frequency %.4f MHz out of range", mhz)
	}
	sl, ok := s.sliceByLetter(letter)
	if !ok {
		return fmt.Errorf("slice %s not found", letter)
	}
	return s.tuneSlice(sl, mhz)
}
