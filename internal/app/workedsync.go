package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/worked"
)

// EventWorkedState carries a WorkedState whenever the worked-before data
// changes.
const EventWorkedState = "worked:state"

// WorkedState tells the UI where the worked-before data comes from.
type WorkedState struct {
	QSOs         int       `json:"qsos"`         // QSOs in the worked-before data
	WavelogQSOs  int       `json:"wavelogQsos"`  // of these, from Wavelog
	ImportedQSOs int       `json:"importedQsos"` // of these, from ADIF imports
	LocalQSOs    int       `json:"localQsos"`    // of these, logged by OctoDeck itself
	LastSync     time.Time `json:"lastSync"`     // last successful Wavelog sync
	Syncing      bool      `json:"syncing"`
	Error        string    `json:"error,omitempty"`
	Year         int       `json:"year"` // year used for the "new this year" checks
	YearFixed    bool      `json:"yearFixed,omitempty"` // set in the settings (else the current year)
}

const (
	wavelogPageSize    = 5000
	wavelogFullEvery   = 24 * time.Hour   // full reload (catches edits and deletions)
	wavelogSyncEvery   = 10 * time.Minute // incremental sync
	wavelogCacheFile   = "wavelog-qsos.json"
	wavelogSyncTimeout = 5 * time.Minute
)

// A page of 5000 QSOs as ADIF is a few MB; allow for slow servers.
var httpClientLong = http.Client{Timeout: 2 * time.Minute}

// logQSO is a QSO from the local ADIF file or from Wavelog.
type logQSO struct {
	Call      string `json:"c"`
	Band      string `json:"b"`
	Mode      string `json:"m"`
	Year      int    `json:"y,omitempty"`
	DXCC      int    `json:"d,omitempty"` // ADIF DXCC entity code
	CQZ       int    `json:"z,omitempty"`
	Confirmed bool   `json:"q,omitempty"`
}

func logQSOFromADIF(f map[string]string) logQSO {
	band := strings.ToLower(f["band"])
	if band == "" {
		if mhz, err := strconv.ParseFloat(f["freq"], 64); err == nil {
			band = wavelog.BandForHz(int64(mhz * 1e6))
		}
	}
	q := logQSO{Call: strings.ToUpper(f["call"]), Band: band, Mode: adifRecordMode(f)}
	if d := f["qso_date"]; len(d) >= 4 {
		q.Year, _ = strconv.Atoi(d[:4])
	}
	q.DXCC, _ = strconv.Atoi(strings.TrimSpace(f["dxcc"]))
	q.CQZ, _ = strconv.Atoi(strings.TrimSpace(f["cqz"]))
	q.Confirmed = strings.EqualFold(f["lotw_qsl_rcvd"], "Y") || strings.EqualFold(f["qsl_rcvd"], "Y")
	return q
}

// wavelogCache is the copy of the Wavelog QSOs kept on disk, so a start does
// not reload the whole log.
type wavelogCache struct {
	URL      string    `json:"url"`
	Stations []int     `json:"stations"`
	LastID   int       `json:"lastId"`
	FullSync time.Time `json:"fullSync"`
	LastSync time.Time `json:"lastSync"`
	QSOs     []logQSO  `json:"qsos"`
}

type workedData struct {
	local    []logQSO // from octodeck.adi and QSOs logged since
	imported []logQSO // from imported.adi (ADIF import)
	peer     []logQSO // QSOs of other instances of the station group
	wavelog  wavelogCache
	state    WorkedState
}

func (s *Service) workedCachePath() string {
	return filepath.Join(filepath.Dir(s.configPath), wavelogCacheFile)
}

// loadWorked reads the local ADIF log and the Wavelog cache.
func (s *Service) loadWorked() {
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(s.configPath), "octodeck.adi")); err == nil {
		for _, f := range parseADIFRecords(string(data)) {
			s.wd.local = append(s.wd.local, logQSOFromADIF(f))
		}
	}
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(s.configPath), importedLogFile)); err == nil {
		for _, f := range parseADIFRecords(string(data)) {
			s.wd.imported = append(s.wd.imported, logQSOFromADIF(f))
		}
	}
	s.wd.peer = s.peerQSOsForWorked()
	if data, err := os.ReadFile(s.workedCachePath()); err == nil {
		var c wavelogCache
		if json.Unmarshal(data, &c) == nil {
			s.wd.wavelog = c
			s.wd.state.LastSync = c.LastSync
		}
	}
	s.rebuildWorked()
}

// wavelogStations returns the station location IDs used for worked-before.
func wavelogStations(c config.Wavelog) []int {
	list := c.WorkedStationIDs
	if strings.TrimSpace(list) == "" {
		list = c.StationProfileID
	}
	var ids []int
	for _, f := range strings.FieldsFunc(list, func(r rune) bool { return r == ',' || r == ' ' || r == ';' }) {
		if id, err := strconv.Atoi(f); err == nil && id > 0 {
			ids = append(ids, id)
		}
	}
	return ids
}

func sameInts(a, b []int) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// workedYear returns the year for the "new this year" checks.
func (s *Service) workedYear() int {
	s.mu.Lock()
	y := s.cfg.Display.WorkedYear
	s.mu.Unlock()
	if y <= 0 {
		y = time.Now().UTC().Year()
	}
	return y
}

// rebuildWorked builds the worked-before sets from the local, imported and
// Wavelog QSOs. The DXCC code of a QSO (from Wavelog or the DXCC field of an
// imported ADIF) wins over a prefix lookup of the call: the code is mapped
// to the cty.dat entity that most calls with that code resolve to. So
// special calls (e.g. II2XMAS, 4U1A, portable calls) count for the right
// entity also without Wavelog.
func (s *Service) rebuildWorked() {
	s.mu.Lock()
	confirmedOnly := s.cfg.Display.WorkedConfirmedOnly
	wlURL := s.cfg.Wavelog.URL
	stations := wavelogStations(s.cfg.Wavelog)
	s.mu.Unlock()
	db := s.cty.Load()
	year := s.workedYear()

	s.workedMu.Lock()
	wl := s.wd.wavelog.QSOs
	if s.wd.wavelog.URL != wlURL || !sameInts(s.wd.wavelog.Stations, stations) {
		wl = nil // cache of another log; replaced by the next sync
	}
	local := s.wd.local
	imported := s.wd.imported
	peers := s.wd.peer
	s.workedMu.Unlock()

	votes := map[int]map[string]int{}
	vote := func(qs []logQSO) {
		for _, q := range qs {
			if q.DXCC <= 0 || db == nil {
				continue
			}
			if e, ok := db.Lookup(q.Call); ok {
				if votes[q.DXCC] == nil {
					votes[q.DXCC] = map[string]int{}
				}
				votes[q.DXCC][e.Prefix]++
			}
		}
	}
	vote(wl)
	vote(imported)
	entityOf := map[int]string{}
	for code, v := range votes {
		best, n := "", 0
		for p, c := range v {
			if c > n || (c == n && p < best) {
				best, n = p, c
			}
		}
		entityOf[code] = best
	}

	l := &worked.Log{ConfirmedOnly: confirmedOnly}
	marks := newDXCCMarks()
	add := func(q logQSO) {
		w := worked.QSO{Call: q.Call, Band: q.Band, Mode: q.Mode, Year: q.Year, Zone: q.CQZ, Confirmed: q.Confirmed}
		if e, ok := entityOf[q.DXCC]; ok && q.DXCC > 0 {
			w.Entity = e
		}
		if db != nil && (w.Entity == "" || w.Zone == 0) {
			if e, ok := db.Lookup(q.Call); ok {
				if w.Entity == "" {
					w.Entity = e.Prefix
				}
				if w.Zone == 0 {
					w.Zone = e.CQZone
				}
			}
		}
		l.Add(w)
		marks.add(w)
	}
	for _, q := range wl {
		add(q)
	}
	for _, q := range local {
		add(q)
	}
	for _, q := range imported {
		add(q)
	}
	for _, q := range peers {
		add(q)
	}
	s.wlog.Store(l)
	s.dxcc.Store(marks)
	s.workedMu.Lock()
	s.wd.state.QSOs = l.Len()
	s.wd.state.WavelogQSOs = len(wl)
	s.wd.state.ImportedQSOs = len(imported)
	s.wd.state.LocalQSOs = len(local)
	s.wd.state.Year = year
	s.mu.Lock()
	s.wd.state.YearFixed = s.cfg.Display.WorkedYear > 0
	s.mu.Unlock()
	st := s.wd.state
	s.workedMu.Unlock()
	s.emitWorked(st)
}

func (s *Service) emitWorked(st WorkedState) {
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventWorkedState, st)
}

// WorkedState returns where the worked-before data comes from.
func (s *Service) WorkedState() WorkedState {
	s.workedMu.Lock()
	st := s.wd.state
	s.workedMu.Unlock()
	if !st.YearFixed {
		st.Year = s.workedYear() // follows New Year without a rebuild
	}
	return st
}

// addWorked records a QSO OctoDeck just logged.
func (s *Service) addWorked(call, band, mode string) {
	s.wwaWorked.Add(call, band, s.clock())
	s.addWorkedFrom(logQSO{Call: strings.ToUpper(call), Band: band, Mode: mode, Year: time.Now().UTC().Year()}, false)
}

// addWorkedFrom records a QSO of this instance or (fromPeer) of another
// instance of the station group.
func (s *Service) addWorkedFrom(q logQSO, fromPeer bool) {
	call := q.Call
	s.workedMu.Lock()
	if fromPeer {
		s.wd.peer = append(s.wd.peer, q)
	} else {
		s.wd.local = append(s.wd.local, q)
	}
	s.workedMu.Unlock()
	l := s.wlog.Load()
	if l != nil {
		w := worked.QSO{Call: q.Call, Band: q.Band, Mode: q.Mode, Year: q.Year}
		if db := s.cty.Load(); db != nil {
			if e, ok := db.Lookup(call); ok {
				w.Entity, w.Zone = e.Prefix, e.CQZone
			}
		}
		l.Add(w)
		if d := s.dxcc.Load(); d != nil {
			d.add(w)
		}
	}
	s.workedMu.Lock()
	s.wd.state.LocalQSOs = len(s.wd.local)
	if l != nil {
		s.wd.state.QSOs = l.Len()
	}
	st := s.wd.state
	s.workedMu.Unlock()
	s.emitWorked(st)
}

// markWorked sets Worked and New on decodes with a caller (CQ, or the end
// of a QSO: 73/RR73), using the slice's band.
func (s *Service) markWorked(res []decoder.Decode, dialMHz float64) {
	band := wavelog.BandForHz(int64(dialMHz*1e6) + 1500)
	for i := range res {
		res[i].Band = band
	}
	l := s.wlog.Load()
	if l == nil {
		return
	}
	db := s.cty.Load()
	year := s.workedYear()
	for i := range res {
		p, ok := qso.Parse(res[i].Message)
		if !ok || !(p.CQ || p.Extra == "73" || p.Extra == "RR73") {
			continue
		}
		q := worked.Query{Call: p.From, Band: band, Mode: string(res[i].Mode), Year: year}
		if db != nil {
			if e, ok := db.Lookup(p.From); ok {
				q.Entity, q.Zone = e.Prefix, e.CQZone
			} else {
				continue // /MM, unknown prefix: nothing sensible to say
			}
		}
		st := l.Check(q)
		res[i].Worked = band != "" && st.Worked
		if !res[i].NotForMe { // a CQ we may not answer is not "needed"
			res[i].New = st.New
		}
	}
}

// StartWorkedSync loads the QSOs from Wavelog in the background: in full
// once a day, otherwise only new ones every 10 minutes. It is a function,
// not a method, so it is not exposed to the UI.
func StartWorkedSync(s *Service) {
	go func() {
		t := time.NewTicker(wavelogSyncEvery)
		defer t.Stop()
		for {
			s.syncWavelog(s.bg)
			select {
			case <-s.bg.Done():
				return
			case <-t.C:
			case <-s.workedKick:
			}
		}
	}()
}

// kickWorkedSync asks the sync loop to run now (after a settings change).
func (s *Service) kickWorkedSync() {
	select {
	case s.workedKick <- struct{}{}:
	default:
	}
}

// syncWavelog fetches new (or all) QSOs from Wavelog.
func (s *Service) syncWavelog(parent context.Context) {
	s.mu.Lock()
	wc := s.cfg.Wavelog
	s.mu.Unlock()
	stations := wavelogStations(wc)
	if wc.URL == "" || wc.APIKey == "" || len(stations) == 0 {
		s.rebuildWorked()
		return
	}
	s.workedMu.Lock()
	cache := s.wd.wavelog
	s.wd.state.Syncing = true
	st := s.wd.state
	s.workedMu.Unlock()
	s.emitWorked(st)

	now := time.Now()
	full := cache.URL != wc.URL || !sameInts(cache.Stations, stations) || now.Sub(cache.FullSync) > wavelogFullEvery
	if full {
		cache = wavelogCache{URL: wc.URL, Stations: stations}
	}
	ctx, cancel := context.WithTimeout(parent, wavelogSyncTimeout)
	defer cancel()
	c := &wavelog.Client{BaseURL: wc.URL, APIKey: wc.APIKey, HTTP: &httpClientLong}
	var syncErr error
	for {
		p, err := c.ContactsADIF(ctx, stations, cache.LastID, wavelogPageSize)
		if err != nil {
			syncErr = err
			break
		}
		for _, f := range parseADIFRecords(p.ADIF) {
			cache.QSOs = append(cache.QSOs, logQSOFromADIF(f))
		}
		if p.LastID > cache.LastID {
			cache.LastID = p.LastID
		}
		if p.Count < wavelogPageSize || p.LastID <= 0 {
			break
		}
	}

	s.workedMu.Lock()
	s.wd.state.Syncing = false
	if syncErr != nil {
		s.wd.state.Error = syncErr.Error()
		st = s.wd.state
		s.workedMu.Unlock()
		s.emitWorked(st)
		return
	}
	if full {
		cache.FullSync = now
	}
	cache.LastSync = now
	s.wd.wavelog = cache
	s.wd.state.Error = ""
	s.wd.state.LastSync = now
	s.workedMu.Unlock()

	if data, err := json.Marshal(cache); err == nil {
		tmp := s.workedCachePath() + ".tmp"
		if os.WriteFile(tmp, data, 0o600) == nil {
			_ = os.Rename(tmp, s.workedCachePath())
		}
	}
	s.rebuildWorked()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventRadioStatus, fmt.Sprintf("Wavelog: %d QSOs for worked-before", len(cache.QSOs)))
}
