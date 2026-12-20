package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/contest"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/qso"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
)

// EventContest carries a ContestView whenever the contest log changes.
const EventContest = "contest:state"

// ContestInfo describes a supported contest for the UI.
type ContestInfo struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Cabrillo string   `json:"cabrillo"`
	CQ       string   `json:"cq"`       // "TEST", "WW" or "" (plain CQ)
	Exchange string   `json:"exchange"` // "grid" or "report"
	Mults    bool     `json:"mults"`
	Bands    []string `json:"bands"`
	Modes    []string `json:"modes"`
	Rules    string   `json:"rules"`
	Daily    bool     `json:"daily"` // dupes per UTC day
	NoLog    bool     `json:"noLog"` // no log to send in (no Cabrillo)
}

// ContestQSO is a contact of the contest log for the UI.
type ContestQSO struct {
	contest.QSO
	Points int  `json:"pts"`
	Mult   bool `json:"mult"` // brought a new multiplier
}

// ContestView is the state of the running contest.
type ContestView struct {
	Active bool          `json:"active"`
	Info   ContestInfo   `json:"info"`
	Score  contest.Score `json:"score"`
	Recent []ContestQSO  `json:"recent"` // newest first, at most 50
	WWA    *WWAState     `json:"wwa,omitempty"`
}

// contestState is the running contest. Guarded by Service.contestMu.
type contestState struct {
	def contest.Def
	log *contest.Log
}

func contestInfo(d contest.Def) ContestInfo {
	ex := "grid"
	if d.Exchange == contest.ExchReport {
		ex = "report"
	}
	return ContestInfo{ID: d.ID, Name: d.Name, Cabrillo: d.Cabrillo, CQ: d.CQ, Exchange: ex,
		Mults: d.HasMults(), Bands: d.Bands, Modes: d.Modes, Rules: d.Rules, Daily: d.Daily, NoLog: d.NoLog}
}

// Contests lists the supported contests.
func (s *Service) Contests() []ContestInfo {
	out := make([]ContestInfo, 0, len(contest.Defs))
	for _, d := range contest.Defs {
		out = append(out, contestInfo(d))
	}
	return out
}

func (s *Service) contestFile(id string) string {
	return s.settingsFile("contest-" + id + ".json")
}

// loadContest reads the contest log of the configured contest.
func (s *Service) loadContest() {
	id := s.GetConfig().Contest.ID
	var st *contestState
	if d, ok := contest.ByID(id); ok {
		l := contest.NewLog(d)
		if data, err := os.ReadFile(s.contestFile(id)); err == nil {
			var qs []contest.QSO
			if json.Unmarshal(data, &qs) == nil {
				for _, q := range qs {
					l.Add(q)
				}
			}
		}
		s.setupWWALog(l)
		st = &contestState{def: d, log: l}
	}
	s.contestMu.Lock()
	s.contest = st
	s.contestMu.Unlock()
}

// saveContestLocked writes the contest log. s.contestMu must be held.
func (s *Service) saveContestLocked() error {
	if s.contest == nil {
		return nil
	}
	qs := s.contest.log.QSOs
	if qs == nil {
		qs = []contest.QSO{}
	}
	data, err := json.MarshalIndent(qs, "", " ")
	if err != nil {
		return err
	}
	path := s.contestFile(s.contest.def.ID)
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ContestState returns the running contest and its score.
func (s *Service) ContestState() ContestView {
	s.contestMu.Lock()
	defer s.contestMu.Unlock()
	return s.contestViewLocked()
}

func (s *Service) contestViewLocked() ContestView {
	st := s.contest
	if st == nil {
		return ContestView{Recent: []ContestQSO{}}
	}
	v := ContestView{Active: true, Info: contestInfo(st.def), Score: st.log.Score()}
	// Replay the log to mark which contact brought a new multiplier.
	replay := contest.NewLog(st.def)
	replay.Counts, replay.PerQSO, replay.Now = st.log.Counts, st.log.PerQSO, st.log.Now
	all := make([]ContestQSO, 0, len(st.log.QSOs))
	for _, q := range st.log.QSOs {
		_, nm := replay.Value(q)
		replay.Add(q)
		all = append(all, ContestQSO{QSO: q, Points: st.log.Points(q), Mult: nm})
	}
	v.Recent = make([]ContestQSO, 0, 50)
	for i := len(all) - 1; i >= 0 && len(v.Recent) < 50; i-- {
		v.Recent = append(v.Recent, all[i])
	}
	if st.def.ID == "wwa" {
		w := s.WWAState()
		v.WWA = &w
	}
	return v
}

func (s *Service) emitContest() {
	v := s.ContestState()
	s.mu.Lock()
	emit := s.emit
	s.mu.Unlock()
	emit(EventContest, v)
}

// SetContest selects the contest ("" ends contest operation), saves it and
// applies the CQ and exchange to an idle or calling sequence.
func (s *Service) SetContest(id string) (ContestView, error) {
	if id != "" {
		if _, ok := contest.ByID(id); !ok {
			return ContestView{}, fmt.Errorf("unknown contest %q", id)
		}
	}
	cfg := s.GetConfig()
	cfg.Contest.ID = id
	if err := s.SaveConfig(cfg); err != nil {
		return ContestView{}, err
	}
	s.loadContest()
	s.seqMu.Lock()
	if s.seq != nil {
		s.applyContest(s.seq.q)
		if s.seq.aux != nil {
			s.applyContest(s.seq.aux)
		}
	}
	s.seqMu.Unlock()
	s.emitContest()
	return s.ContestState(), nil
}

// SetContestHeader saves the Cabrillo header and the dupe setting.
func (s *Service) SetContestHeader(h ContestHeader) error {
	cfg := s.GetConfig()
	id := cfg.Contest.ID
	cfg.Contest = h.config()
	cfg.Contest.ID = id
	return s.SaveConfig(cfg)
}

// ContestHeader is the editable part of the contest settings.
type ContestHeader struct {
	AnswerDupes bool   `json:"answerDupes"`
	Location    string `json:"location"`
	CatOperator string `json:"catOperator"`
	CatAssisted string `json:"catAssisted"`
	CatBand     string `json:"catBand"`
	CatPower    string `json:"catPower"`
	CatStation  string `json:"catStation"`
	CatTX       string `json:"catTX"`
	Operators   string `json:"operators"`
	Club        string `json:"club"`
	Name        string `json:"name"`
	Email       string `json:"email"`
	Address     string `json:"address"`
	Soapbox     string `json:"soapbox"`
}

func (h ContestHeader) config() (c config.Contest) {
	c.AnswerDupes, c.Location, c.CatOperator, c.CatAssisted = h.AnswerDupes, h.Location, h.CatOperator, h.CatAssisted
	c.CatBand, c.CatPower, c.CatStation, c.CatTX = h.CatBand, h.CatPower, h.CatStation, h.CatTX
	c.Operators, c.Club, c.Name, c.Email, c.Address, c.Soapbox = h.Operators, h.Club, h.Name, h.Email, h.Address, h.Soapbox
	return c
}

// GetContestHeader returns the saved header.
func (s *Service) GetContestHeader() ContestHeader {
	c := s.GetConfig().Contest
	return ContestHeader{AnswerDupes: c.AnswerDupes, Location: c.Location, CatOperator: c.CatOperator,
		CatAssisted: c.CatAssisted, CatBand: c.CatBand, CatPower: c.CatPower, CatStation: c.CatStation,
		CatTX: c.CatTX, Operators: c.Operators, Club: c.Club, Name: c.Name, Email: c.Email,
		Address: c.Address, Soapbox: c.Soapbox}
}

// ContestNewLog keeps the current contest log under a dated name and
// starts an empty one.
func (s *Service) ContestNewLog() (ContestView, error) {
	s.contestMu.Lock()
	st := s.contest
	if st == nil {
		s.contestMu.Unlock()
		return ContestView{}, errors.New("no contest selected")
	}
	path := s.contestFile(st.def.ID)
	if len(st.log.QSOs) > 0 {
		old := strings.TrimSuffix(path, ".json") + "-" + s.clock().UTC().Format("20060102-1504") + ".json"
		if err := os.Rename(path, old); err != nil && !os.IsNotExist(err) {
			s.contestMu.Unlock()
			return ContestView{}, err
		}
	}
	nl := contest.NewLog(st.def)
	s.setupWWALog(nl)
	s.contest = &contestState{def: st.def, log: nl}
	err := s.saveContestLocked()
	s.contestMu.Unlock()
	s.emitContest()
	return s.ContestState(), err
}

// ContestDeleteQSO removes a contact from the contest log (not from the
// station log).
func (s *Service) ContestDeleteQSO(call, band string, t int64) (ContestView, error) {
	s.contestMu.Lock()
	st := s.contest
	if st == nil {
		s.contestMu.Unlock()
		return ContestView{}, errors.New("no contest selected")
	}
	l := contest.NewLog(st.def)
	s.setupWWALog(l)
	found := false
	for _, q := range st.log.QSOs {
		if !found && strings.EqualFold(q.Call, call) && q.Band == strings.ToLower(band) && q.Time == t {
			found = true
			continue
		}
		l.Add(q)
	}
	st.log = l
	err := s.saveContestLocked()
	s.contestMu.Unlock()
	s.emitContest()
	if !found {
		return s.ContestState(), errors.New("QSO not found")
	}
	return s.ContestState(), err
}

// ExportCabrillo asks for a file name and writes the contest log.
func (s *Service) ExportCabrillo() (ExportResult, error) {
	s.contestMu.Lock()
	st := s.contest
	var text strings.Builder
	var n int
	var err error
	var id string
	if st != nil {
		id = st.def.ID
		n = len(st.log.QSOs)
		err = st.log.Cabrillo(&text, s.cabrilloHeader(), "OctoDeck "+Version)
	}
	s.contestMu.Unlock()
	if st == nil {
		return ExportResult{}, errors.New("no contest selected")
	}
	if st.def.NoLog {
		return ExportResult{}, errors.New("no log is sent in for this event")
	}
	if err != nil {
		return ExportResult{}, err
	}
	if n == 0 {
		return ExportResult{}, errors.New("no QSOs to export")
	}
	s.mu.Lock()
	d := s.dialogs
	s.mu.Unlock()
	if d == nil {
		return ExportResult{}, errNoDialogs
	}
	cfg := s.GetConfig()
	name := strings.ReplaceAll(strings.ToUpper(cfg.Station.Callsign), "/", "-") + "-" + id + ".log"
	path, err := d.SaveFile("Cabrillo", name)
	if err != nil || path == "" {
		return ExportResult{}, err
	}
	if err := os.WriteFile(path, []byte(text.String()), 0o644); err != nil {
		return ExportResult{}, err
	}
	return ExportResult{File: path, QSOs: n}, nil
}

func (s *Service) cabrilloHeader() contest.Header {
	cfg := s.GetConfig()
	c := cfg.Contest
	ops := c.Operators
	if strings.TrimSpace(ops) == "" {
		ops = cfg.Station.Operator
		if ops == "" {
			ops = cfg.Station.Callsign
		}
	}
	return contest.Header{
		Callsign: cfg.Station.Callsign, Operators: ops, Location: c.Location,
		CatOperator: c.CatOperator, CatAssisted: c.CatAssisted, CatBand: c.CatBand,
		CatPower: c.CatPower, CatStation: c.CatStation, CatTX: c.CatTX,
		Club: c.Club, Name: c.Name, Email: c.Email, Address: c.Address, Soapbox: c.Soapbox,
		Grid: cfg.Station.Grid,
	}
}

// applyContest sets the contest CQ and exchange on a sequence.
func (s *Service) applyContest(q *qso.Seq) {
	s.contestMu.Lock()
	st := s.contest
	s.contestMu.Unlock()
	if st == nil {
		q.CQWord, q.GridExchange = "", false
		return
	}
	q.CQWord = st.def.CQ
	if q.CQWord != "" {
		q.CQTarget = "" // "CQ TEST" replaces "CQ DX"/"CQ EU"
	}
	q.GridExchange = st.def.Exchange == contest.ExchGrid
	if q.GridExchange {
		q.Special = false // the special message carries a report
	}
}

// contestEntity returns the DXCC prefix of a call ("" if unknown).
func (s *Service) contestEntity(call string) string {
	if db := s.cty.Load(); db != nil {
		if e, ok := db.Lookup(call); ok {
			return e.Prefix
		}
	}
	return ""
}

// contestQSO builds the contest contact of a logged QSO.
func (s *Service) contestQSO(l qso.Logged, freq int64) contest.QSO {
	my := l.MyGrid
	if my == "" {
		my = s.GetConfig().Station.Grid
	}
	return contest.QSO{
		Time: l.TimeOff.UTC().Unix(), FreqHz: freq, Band: wavelog.BandForHz(freq), Mode: string(l.Mode),
		Call: strings.ToUpper(l.Call), SentRST: l.RSTSent, RcvdRST: l.RSTRcvd,
		SentGrid: grid4(my), RcvdGrid: grid4(l.Grid), DXCC: s.contestEntity(l.Call),
	}
}

func grid4(g string) string {
	g = strings.ToUpper(strings.TrimSpace(g))
	if len(g) > 4 {
		g = g[:4]
	}
	return g
}

// contestLogged adds a logged QSO to the contest log and fills the ADIF
// contest fields. It returns false when no contest runs.
func (s *Service) contestLogged(l qso.Logged, q *wavelog.QSO) bool {
	s.contestMu.Lock()
	st := s.contest
	if st == nil {
		s.contestMu.Unlock()
		return false
	}
	c := s.contestQSO(l, q.FreqHz)
	if !st.def.NoLog {
		q.ContestID = st.def.Cabrillo
	}
	if st.def.Exchange == contest.ExchGrid {
		q.STXString, q.SRXString = c.SentGrid, c.RcvdGrid
	}
	added := st.log.Add(c)
	var err error
	if added {
		err = s.saveContestLocked()
	}
	s.contestMu.Unlock()
	if err != nil {
		s.logf("contest log: %v", err)
	}
	s.emitContest()
	return true
}

// contestIsDupe reports whether a call was worked on the band in the
// running contest.
func (s *Service) contestIsDupe(call, band string) bool {
	s.contestMu.Lock()
	defer s.contestMu.Unlock()
	return s.contest != nil && s.contest.log.IsDupe(call, band)
}

// markContest sets Dupe, Pts and Mult on decodes with a sender while a
// contest runs. Band must already be set (markWorked).
func (s *Service) markContest(res []decoder.Decode) {
	s.contestMu.Lock()
	defer s.contestMu.Unlock()
	st := s.contest
	if st == nil {
		return
	}
	my := grid4(s.GetConfig().Station.Grid)
	for i := range res {
		p, ok := qso.Parse(res[i].Message)
		if !ok || p.From == "" || strings.HasPrefix(p.From, "<") || strings.HasPrefix(p.From, "...") {
			continue
		}
		q := contest.QSO{Call: p.From, Band: res[i].Band, SentGrid: my, DXCC: s.contestEntity(p.From)}
		if qso.IsGrid(p.Extra) {
			q.RcvdGrid = p.Extra
		} else if strings.HasPrefix(p.Extra, "R ") {
			q.RcvdGrid = p.Extra[2:]
		}
		if !st.def.BandAllowed(q.Band) {
			continue
		}
		if p.CQ && st.def.CQ != "" {
			// "CQ TEST" / "CQ WW" invites everyone in the contest.
			if f := strings.Fields(strings.ToUpper(res[i].Message)); len(f) > 2 && f[1] == st.def.CQ {
				res[i].NotForMe = false
			}
		}
		res[i].Dupe = st.log.IsDupe(q.Call, q.Band)
		if !res[i].Dupe {
			res[i].Pts, res[i].Mult = st.log.Value(q)
		}
	}
}

// txBand is the band of the TX slice ("" when TX is off).
func (s *Service) txBand() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tx == nil {
		return ""
	}
	sl, ok := s.slices[s.tx.index]
	if !ok {
		return ""
	}
	return wavelog.BandForHz(int64(sl.FreqMHz*1e6) + 1500)
}

// contestActive reports whether a contest runs.
func (s *Service) contestActive() bool {
	s.contestMu.Lock()
	defer s.contestMu.Unlock()
	return s.contest != nil
}

// setupWWALog makes a WWA log count hunter or activator QSOs: as a hunter
// (our call is no team station) only team stations count, 2 points each;
// as an activator every QSO counts 1.
func (s *Service) setupWWALog(l *contest.Log) {
	if l.Def.ID != "wwa" {
		return
	}
	l.Now = s.clock
	l.Counts = func(call string) bool { return s.wwaActivator() || s.wwaTeam(call) }
	l.PerQSO = func() int {
		if s.wwaActivator() {
			return 1
		}
		return 0
	}
}
