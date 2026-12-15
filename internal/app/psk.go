package app

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/pskreporter"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// PSK Reporter: decoded stations are reported every five minutes; the
// PSK Reporter view asks where our own call was heard.

// pskQueryMin is the shortest interval between two queries (PSK Reporter
// asks for at most one every five minutes).
const pskQueryMin = 5 * time.Minute

type pskHeardCache struct {
	at      time.Time
	minutes int
	reports []pskreporter.Report
}

// StartPSKReporter starts the reporter (not a binding). It runs until the
// service closes and sends the rest then.
func StartPSKReporter(s *Service) {
	r := pskreporter.New("")
	s.mu.Lock()
	s.psk = r
	ctx := s.bg
	s.mu.Unlock()
	go r.Run(ctx)
}

// reportSpots queues the senders of a slot's decodes for PSK Reporter.
func (s *Service) reportSpots(res []decoder.Decode, dialMHz float64) {
	cfg := s.GetConfig()
	s.mu.Lock()
	r := s.psk
	s.mu.Unlock()
	if r == nil || !cfg.PSK.Enabled || cfg.Station.Callsign == "" || dialMHz <= 0 {
		return
	}
	r.SetReceiver(pskreporter.Receiver{
		Call: strings.ToUpper(cfg.Station.Callsign), Locator: strings.ToUpper(cfg.Station.Grid),
		Software: "OctoDeck " + Version, Antenna: cfg.PSK.Antenna,
	})
	for _, d := range res {
		for _, p := range qso.ParseAll(d.Message) {
			if p.From == "" || strings.EqualFold(p.From, cfg.Station.Callsign) {
				continue
			}
			loc := ""
			if qso.IsGrid(p.Extra) {
				loc = p.Extra
			}
			r.Add(pskreporter.Spot{
				Call: p.From, Locator: loc, FreqHz: int64(math.Round(dialMHz*1e6 + d.FreqHz)),
				SNR: d.SNR, Mode: string(d.Mode), Time: d.Slot,
			})
		}
	}
}

// HeardEntry is one PSK Reporter reception of our signal for the UI.
type HeardEntry struct {
	Time     string  `json:"time"` // RFC 3339
	Receiver string  `json:"receiver"`
	Locator  string  `json:"locator"`
	DistKm   float64 `json:"distKm"`
	Lat      float64 `json:"lat"`
	Lon      float64 `json:"lon"`
	HasPos   bool    `json:"hasPos"` // lat/lon from the locator
	Band     string  `json:"band"`
	FreqMHz  float64 `json:"freqMHz"`
	Mode     string  `json:"mode"`
	SNR      *int    `json:"snr,omitempty"`
}

// HeardState is the answer of PSKHeard.
type HeardState struct {
	Reports  []HeardEntry `json:"reports"`
	Fetched  string       `json:"fetched"`  // RFC 3339 of the query
	Cached   bool         `json:"cached"`   // older query (5-min limit)
	Sent     int          `json:"sent"`     // our spots sent this session
	SendErr  string       `json:"sendErr"`  // last upload error
	Enabled  bool         `json:"enabled"`  // uploading is on
	Callsign string       `json:"callsign"` // whose reports
	MyLat    float64      `json:"myLat"`    // our position from the grid
	MyLon    float64      `json:"myLon"`
	MyPos    bool         `json:"myPos"`
	Live     bool         `json:"live"`     // live feed reports included
	LiveOnly bool         `json:"liveOnly"` // short period: live feed only, no query
}

// PSKHeard returns where our call was heard in the last minutes (1–1440).
// Reports from the live feed (MQTT) are merged in; periods up to 15
// minutes come from the live feed alone, longer ones also ask PSK Reporter
// (at most once every five minutes).
func (s *Service) PSKHeard(minutes int) (HeardState, error) {
	cfg := s.GetConfig()
	call := strings.ToUpper(strings.TrimSpace(cfg.Station.Callsign))
	st := HeardState{Enabled: cfg.PSK.Enabled, Callsign: call}
	s.mu.Lock()
	r := s.psk
	s.mu.Unlock()
	if r != nil {
		var err error
		st.Sent, err = r.Status()
		if err != nil {
			st.SendErr = err.Error()
		}
	}
	if call == "" {
		return st, fmt.Errorf("own callsign is not set")
	}
	if minutes < 1 {
		minutes = 1
	} else if minutes > 1440 {
		minutes = 1440
	}
	s.mu.Lock()
	c := s.pskHeard
	dxs := s.dxs
	s.mu.Unlock()
	reports := c.reports
	fetched := c.at
	var live []pskreporter.Report
	if dxs != nil && cfg.PSK.Live {
		live = dxs.liveReports(call, time.Now().Add(-time.Duration(minutes)*time.Minute))
		st.Live = true
	}
	if st.Live && minutes <= 15 {
		st.LiveOnly = true
		reports, fetched = nil, time.Now()
	} else if c.at.IsZero() || time.Since(c.at) >= pskQueryMin || c.minutes < minutes {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		got, err := pskreporter.Heard(ctx, nil, "", call, time.Duration(minutes)*time.Minute)
		if err != nil {
			return st, err
		}
		reports, fetched = got, time.Now()
		s.mu.Lock()
		s.pskHeard = pskHeardCache{at: fetched, minutes: minutes, reports: got}
		s.mu.Unlock()
	} else {
		st.Cached = true
	}
	// Live reports: newer than the query, or a receiver the query lacks.
	if len(live) > 0 {
		have := map[string]bool{}
		for _, r := range reports {
			have[r.Receiver+"|"+wavelog.BandForHz(r.FreqHz)+"|"+r.Time.UTC().Format(time.RFC3339)] = true
		}
		for _, r := range live {
			if !have[r.Receiver+"|"+wavelog.BandForHz(r.FreqHz)+"|"+r.Time.UTC().Format(time.RFC3339)] {
				reports = append(reports, r)
			}
		}
	}
	st.Fetched = fetched.UTC().Format(time.RFC3339)
	since := time.Now().Add(-time.Duration(minutes) * time.Minute)
	myLat, myLon, myOK := qso.GridLatLon(cfg.Station.Grid)
	st.MyLat, st.MyLon, st.MyPos = myLat, myLon, myOK
	for _, rep := range reports {
		if rep.Time.Before(since) {
			continue
		}
		e := HeardEntry{
			Time: rep.Time.UTC().Format(time.RFC3339), Receiver: rep.Receiver, Locator: rep.Locator,
			Band: wavelog.BandForHz(rep.FreqHz), FreqMHz: float64(rep.FreqHz) / 1e6, Mode: rep.Mode, SNR: rep.SNR,
		}
		if lat, lon, ok := qso.GridLatLon(rep.Locator); ok {
			e.Lat, e.Lon, e.HasPos = lat, lon, true
			if myOK {
				e.DistKm = math.Round(qso.DistanceKm(myLat, myLon, lat, lon))
			}
		}
		st.Reports = append(st.Reports, e)
	}
	sort.SliceStable(st.Reports, func(i, j int) bool { return st.Reports[i].Time > st.Reports[j].Time })
	return st, nil
}
