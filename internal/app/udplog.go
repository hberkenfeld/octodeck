package app

import (
	"github.com/hberkenfeld/octodeck/internal/udplog"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// sendUDPLog sends a logged QSO to the UDP receivers from the settings
// (N1MM+/DXLog XML, plain ADIF or WSJT-X "Logged ADIF"), next to Wavelog.
func (s *Service) sendUDPLog(q wavelog.QSO) {
	cfg := s.GetConfig()
	targets, err := udplog.ParseTargets(cfg.UDPLog)
	if err != nil {
		s.emit(EventRadioStatus, "UDP log: "+err.Error())
		return
	}
	if len(targets) == 0 {
		return
	}
	if q.StationCallsign == "" {
		q.StationCallsign = cfg.Station.Callsign
	}
	if q.Operator == "" {
		q.Operator = cfg.Station.Operator
	}
	if q.MyGridsquare == "" {
		q.MyGridsquare = cfg.Station.Grid
	}
	var x udplog.Extra
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(q.Call); ok {
			x = udplog.Extra{Country: e.Prefix, Continent: e.Continent, CQZone: e.CQZone}
		}
	}
	for _, err := range udplog.Send(targets, q, x) {
		s.emit(EventRadioStatus, "UDP log: "+err.Error())
	}
}

// TestUDPLog checks the UDP log targets and sends a test QSO to them.
func (s *Service) TestUDPLog(targets string) error {
	list, err := udplog.ParseTargets(targets)
	if err != nil {
		return err
	}
	cfg := s.GetConfig()
	q := wavelog.QSO{Call: "TEST", Mode: "FT8", FreqHz: 14_075_000, StationCallsign: cfg.Station.Callsign,
		MyGridsquare: cfg.Station.Grid, RSTSent: "-10", RSTRcvd: "-12", Comment: "OctoDeck UDP test"}
	q.TimeOn = s.clock()
	q.TimeOff = q.TimeOn
	if errs := udplog.Send(list, q, udplog.Extra{}); len(errs) > 0 {
		return errs[0]
	}
	return nil
}
