package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wwa"
)

// EventWWA carries a WWAState when the team list changes.
const EventWWA = "wwa:state"

const (
	wwaTeamsFile  = "wwa-teams.json"
	wwaRefresh    = 6 * time.Hour
	wwaNeedReason = "wwa" // reason in Decode.New: team station needed today on this band
)

// WWAState is the World Wide Award state for the UI.
type WWAState struct {
	// Active: the WWA Needed list can be used (January or the July week,
	// or a test build).
	Active  bool      `json:"active"`
	Window  bool      `json:"window"` // a WWA event runs (UTC)
	Teams   int       `json:"teams"`
	Updated time.Time `json:"updated"`
	Error   string    `json:"error,omitempty"`
	// Role in the WWA contest: "activator" if our station call is a team
	// station, else "hunter".
	Role string `json:"role"`
}

// wwaData is guarded by Service.wwaMu.
type wwaData struct {
	teams   wwa.Set
	updated time.Time
	err     string
}

func (s *Service) wwaTestBuild() bool {
	return strings.Contains(Version, "-dev") || os.Getenv("OCTODECK_WWA") == "1"
}

// wwaActive reports whether the WWA Needed list is available.
func (s *Service) wwaActive() bool {
	return wwa.InWindow(s.clock()) || s.wwaTestBuild()
}

// loadWWA reads the stored team list and the recent QSOs (own log,
// imported log, station network) for "worked today".
func (s *Service) loadWWA() {
	t, _ := wwa.Load(s.settingsFile(wwaTeamsFile))
	s.wwaMu.Lock()
	s.wwa.teams, s.wwa.updated = wwa.NewSet(t.Calls), t.Updated
	s.wwaMu.Unlock()
	since := s.clock().Add(-40 * 24 * time.Hour)
	for _, name := range []string{"octodeck.adi", importedLogFile} {
		data, err := os.ReadFile(filepath.Join(filepath.Dir(s.configPath), name))
		if err != nil {
			continue
		}
		for _, f := range parseADIFRecords(string(data)) {
			tm, err := time.Parse("20060102150405", f["qso_date"]+pad6(f["time_on"]))
			if err != nil || tm.Before(since) || f["call"] == "" {
				continue
			}
			s.wwaWorked.Add(f["call"], strings.ToLower(f["band"]), tm)
		}
	}
	s.peerMu.Lock()
	st := s.peerStore
	s.peerMu.Unlock()
	if st != nil {
		for _, q := range st.All() {
			if t := time.Unix(q.Time, 0); t.After(since) {
				s.wwaWorked.Add(q.Call, q.Band, t)
			}
		}
	}
}

func pad6(t string) string {
	for len(t) < 6 {
		t += "0"
	}
	return t[:6]
}

// StartWWA reads the team list now and every 6 hours. It is a function,
// not a method, so it is not exposed to the UI.
func StartWWA(s *Service) {
	go func() {
		for {
			s.refreshWWA()
			select {
			case <-s.bg.Done():
				return
			case <-time.After(wwaRefresh):
			}
		}
	}()
}

func (s *Service) refreshWWA() {
	ctx, cancel := context.WithTimeout(s.bg, 30*time.Second)
	defer cancel()
	calls, err := wwa.Fetch(ctx, nil, wwa.TeamsURL, "OctoDeck/"+Version+" (+https://hberkenfeld.github.io/octodeck/)")
	s.wwaMu.Lock()
	if err != nil {
		s.wwa.err = err.Error()
	} else {
		s.wwa.teams, s.wwa.updated, s.wwa.err = wwa.NewSet(calls), s.clock().UTC(), ""
	}
	t := wwa.Teams{Updated: s.wwa.updated}
	for c := range s.wwa.teams {
		t.Calls = append(t.Calls, c)
	}
	s.wwaMu.Unlock()
	if err == nil {
		if werr := wwa.Save(s.settingsFile(wwaTeamsFile), t); werr != nil {
			s.logf("wwa: %v", werr)
		}
	} else {
		s.logf("wwa team list: %v", err)
	}
	s.emitWWA()
	s.emitContest() // role and points may change with the list
}

func (s *Service) wwaTeam(call string) bool {
	s.wwaMu.Lock()
	defer s.wwaMu.Unlock()
	return s.wwa.teams.Has(call)
}

// wwaActivator reports whether our station call is a WWA team station.
func (s *Service) wwaActivator() bool { return s.wwaTeam(s.GetConfig().Station.Callsign) }

// WWAState returns the World Wide Award state.
func (s *Service) WWAState() WWAState {
	s.wwaMu.Lock()
	st := WWAState{Teams: len(s.wwa.teams), Updated: s.wwa.updated, Error: s.wwa.err}
	s.wwaMu.Unlock()
	st.Window = wwa.InWindow(s.clock())
	st.Active = st.Window || s.wwaTestBuild()
	st.Role = "hunter"
	if s.wwaActivator() {
		st.Role = "activator"
	}
	return st
}

// RefreshWWA reads the team list again.
func (s *Service) RefreshWWA() WWAState {
	s.refreshWWA()
	return s.WWAState()
}

func (s *Service) emitWWA() {
	st := s.WWAState()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventWWA, st)
}

// markWWA adds the reason "wwa" to calls of team stations (CQ or the end of
// a QSO) not yet worked today (UTC) on this band. Band must be set.
func (s *Service) markWWA(res []decoder.Decode) {
	if !s.wwaActive() {
		return
	}
	s.wwaMu.Lock()
	teams := s.wwa.teams
	s.wwaMu.Unlock()
	// An empty list (not read yet) still knows calls ending in WWA.
	now := s.clock()
	for i := range res {
		d := &res[i]
		if !wwa.Band(d.Band) || d.NotForMe || d.Blocked {
			continue
		}
		p, ok := qso.Parse(d.Message)
		if !ok || !(p.CQ || p.Extra == "73" || p.Extra == "RR73") || !teams.Has(p.From) {
			continue
		}
		if !s.wwaWorked.Has(p.From, d.Band, now) {
			d.New = append(d.New, wwaNeedReason)
		}
	}
}
