// Package app holds the OctoDeck backend service that the UI calls.
// It does not import Wails, so it can be tested on its own; main.go
// registers it as a Wails service and passes in an event emitter.
package app

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/hberkenfeld/octodeck/internal/clock"
	"github.com/hberkenfeld/octodeck/internal/config"
	"github.com/hberkenfeld/octodeck/internal/cty"
	"github.com/hberkenfeld/octodeck/internal/decodelog"
	"github.com/hberkenfeld/octodeck/internal/decoder"
	"github.com/hberkenfeld/octodeck/internal/flex"
	"github.com/hberkenfeld/octodeck/internal/lotw"
	"github.com/hberkenfeld/octodeck/internal/peer"
	"github.com/hberkenfeld/octodeck/internal/pskreporter"
	"github.com/hberkenfeld/octodeck/internal/smartlink"
	"github.com/hberkenfeld/octodeck/internal/wavelog"
	"github.com/hberkenfeld/octodeck/internal/wavrec"
	"github.com/hberkenfeld/octodeck/internal/worked"
	"github.com/hberkenfeld/octodeck/internal/wwa"
)

// Event names sent to the UI.
const (
	EventRadioState  = "radio:state"  // RadioState
	EventRadioStatus = "radio:status" // string: raw status line (debug view)
	EventDecode      = "decode"       // decoder.Decode
)

// Emitter sends an event to the UI.
type Emitter func(name string, data any)

// RadioState is the connection state shown in the UI.
type RadioState struct {
	Connected bool   `json:"connected"`
	Host      string `json:"host"`
	Version   string `json:"version"`
	Error     string `json:"error"`
	// Standalone: no SmartSDR/Maestro was running, OctoDeck is the GUI
	// client of the radio.
	Standalone bool `json:"standalone"`
	// Connecting: a SmartLink connection is being set up.
	Connecting bool `json:"connecting,omitempty"`
	// Reconnecting: the connection was lost; OctoDeck tries again until
	// ReconnectUntil (attempt Attempt).
	Reconnecting   bool      `json:"reconnecting,omitempty"`
	ReconnectUntil time.Time `json:"reconnectUntil,omitzero"`
	Attempt        int       `json:"attempt,omitempty"`
}

// ClockStatus is the result of a clock check, in milliseconds for the UI.
type ClockStatus struct {
	Server   string  `json:"server"`
	OffsetMs float64 `json:"offsetMs"`
	RTTMs    float64 `json:"rttMs"`
	Warn     bool    `json:"warn"`
}

// Service is the backend facade bound to the UI.
type Service struct {
	emit        Emitter
	configPath  string
	profile     string       // --profile, "" = default
	profileBusy bool         // the profile is open in another window: read-only
	quit        func()       // ends the program (profile switch)
	setTitle    func(string) // window title (profile rename)
	cqTarget    string       // "", "DX", "EU", … (CQ direction, until changed)
	dxs         *dxSpots     // PSK Reporter live feed (nil until started)

	mu         sync.Mutex
	cfg        config.Config
	radio      *flex.Client
	slServer   *smartlink.Server // SmartLink session while connected over SmartLink
	udpCancel  context.CancelFunc
	state      RadioState
	slices     map[int]SliceInfo
	clients    map[string]map[string]string // client handle (hex, upper) → status
	boundTo    string                       // handle of the GUI client we are bound to
	gui        bool                         // OctoDeck registered as GUI client (standalone)
	slowPans   map[string]bool              // own panadapters set to a low frame rate
	persistT   *time.Timer                  // pending save of the decoded slices
	atu        map[string]string            // last "atu" status values
	interlock  map[string]string            // last "interlock" status values
	pans       map[string]map[string]string // panadapter ID → status
	waterfalls map[string]map[string]string // waterfall ID → status
	amps       map[string]map[string]string // amplifier handle (hex, upper) → status
	tuneT      *time.Timer                  // switches Tune off
	meters     meterTable                   // TX meters, read by the UDP goroutine
	rx         map[int]*rxSlice             // slice index → decoder state
	tx         *txCtl                       // transmit set-up, nil when TX is off
	reconnGen  int                          // automatic reconnect generation (s.mu)
	transmit   map[string]string            // last "transmit" status values
	daxTX      map[uint32]daxTXStream       // DAX TX streams of all clients
	dialogs    FileDialogs                  // native file dialogs (set by main)
	psk        *pskreporter.Reporter        // PSK Reporter uploads (nil = not started)
	pskHeard   pskHeardCache                // last "where am I heard" query
	txFiltOrig string                       // user's TX filter "lo,hi" before narrowing
	txFiltLast string                       // last narrow filter OctoDeck set

	streams streamTable // DAX stream ID → slice, read by the UDP goroutine

	seqMu sync.Mutex
	seq   *seqState // auto-sequence, nil when off

	contestMu sync.Mutex
	contest   *contestState // running contest, nil when off

	peerMu    sync.Mutex
	peer      *peerCtl      // station group connection, nil when off
	peerStore *peer.Store   // QSOs shared in the group
	txBandFn  func() string // test hook for the TX band

	wwaMu     sync.Mutex
	wwa       wwaData
	wwaWorked wwa.Worked // stations worked per UTC day and band

	adifMu    sync.Mutex           // local ADIF log, recentLog
	recentLog map[string]time.Time // last log time per call|band|mode

	workedMu   sync.Mutex
	wd         workedData                 // QSOs for worked-before, sync state
	wlog       atomic.Pointer[worked.Log] // worked-before sets
	dxcc       atomic.Pointer[dxccMarks]  // DXCC map marks
	workedKick chan struct{}
	hunt       huntCtl
	lateMu     sync.Mutex
	late       lateReply                  // S&P call given up on, for a late answer
	dx         atomic.Pointer[dxpedState] // DXpedition list
	foxes      foxTable                   // stations seen as Fox (Fox/Hound)
	huntCallFn func(decoder.Decode) error // replaces huntCall in tests
	bg         context.Context            // cancelled by Close
	bgCancel   context.CancelFunc

	cty        atomic.Pointer[cty.DB]     // country file
	lotwUsers  atomic.Pointer[lotw.Users] // LoTW user activity list
	timeCorr   atomic.Int64               // automatic DT correction (ns), added to the PC clock
	timeCorrAt time.Time                  // last change of timeCorr (s.mu)

	now func() time.Time // wall clock; replaced in tests

	decLog *decodelog.Logger
	wavRec *wavrec.Recorder
}

func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now().Add(time.Duration(s.timeCorr.Load()))
}

// New loads the settings from configPath and returns the service.
func New(configPath string, emit Emitter) (*Service, error) {
	if emit == nil {
		emit = func(string, any) {}
	}
	cfg, err := config.Load(configPath)
	if err != nil {
		return nil, err
	}
	s := &Service{emit: emit, configPath: configPath, cfg: cfg,
		decLog: &decodelog.Logger{Dir: filepath.Join(filepath.Dir(configPath), "decodes")},
		wavRec: &wavrec.Recorder{Dir: filepath.Join(filepath.Dir(configPath), "wav")}}
	s.resetRadioLocked()
	s.bg, s.bgCancel = context.WithCancel(context.Background())
	s.workedKick = make(chan struct{}, 1)
	s.loadCty()
	s.loadPeers()
	s.loadWorked()
	s.loadWWA()
	s.loadDXpeds()
	s.loadContest()
	return s, nil
}

// Close stops decoding, disconnects and closes the decode log. It is a
// function, not a method, so it is not exposed to the UI.
func Close(s *Service) {
	s.bgCancel()
	s.cancelReconnect()
	s.disconnect()
	s.decLog.Close()
}

// SetEmitter replaces the service's event emitter (used once the Wails app
// exists). It is a function, not a method, so it is not exposed to the UI.
func SetEmitter(s *Service, emit Emitter) {
	s.mu.Lock()
	s.emit = emit
	s.mu.Unlock()
}

// GetConfig returns the current settings.
func (s *Service) GetConfig() config.Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.cfg
}

// SaveConfig stores new settings.
func (s *Service) SaveConfig(cfg config.Config) error {
	if s.ProfileBusy() {
		return errProfileBusy
	}
	if cfg.Language != "de" && cfg.Language != "en" {
		cfg.Language = "en"
	}
	// Fields OctoDeck keeps itself; the settings dialog may hold old values.
	s.mu.Lock()
	cfg.Radio.ClientID = s.cfg.Radio.ClientID
	cfg.Radio.ClientHost = s.cfg.Radio.ClientHost
	cfg.Radio.Slices = s.cfg.Radio.Slices
	cfg.ProfileName = s.cfg.ProfileName
	s.mu.Unlock()
	if err := config.Save(s.configPath, cfg); err != nil {
		return err
	}
	s.mu.Lock()
	old := s.cfg
	s.cfg = cfg
	s.mu.Unlock()
	if old.TX.SpecialMessages != cfg.TX.SpecialMessages {
		s.seqMu.Lock()
		if s.seq != nil {
			s.seq.q.Special = cfg.TX.SpecialMessages
		}
		s.seqMu.Unlock()
	}
	if old.Peers != cfg.Peers {
		go s.restartPeers()
	}
	if old.Wavelog != cfg.Wavelog {
		s.kickWorkedSync()
	} else if old.Display.WorkedYear != cfg.Display.WorkedYear || old.Display.WorkedConfirmedOnly != cfg.Display.WorkedConfirmedOnly {
		s.rebuildWorked()
	}
	return nil
}

// CheckClock measures the system clock offset against the NTP server.
func (s *Service) CheckClock() (ClockStatus, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r, err := clock.Query(ctx, s.GetConfig().Clock.NTPServer)
	if err != nil {
		return ClockStatus{}, err
	}
	abs := r.Offset
	if abs < 0 {
		abs = -abs
	}
	return ClockStatus{
		Server:   r.Server,
		OffsetMs: float64(r.Offset) / float64(time.Millisecond),
		RTTMs:    float64(r.RTT) / float64(time.Millisecond),
		Warn:     abs > clock.WarnThreshold,
	}, nil
}

func (s *Service) wavelogClient() *wavelog.Client {
	w := s.GetConfig().Wavelog
	return &wavelog.Client{BaseURL: w.URL, APIKey: w.APIKey, StationProfileID: w.StationProfileID}
}

// TestWavelog checks URL and API key and returns the Wavelog version.
func (s *Service) TestWavelog() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.wavelogClient().Version(ctx)
}

// LogQSO sends a QSO to Wavelog.
func (s *Service) LogQSO(q wavelog.QSO) error {
	cfg := s.GetConfig()
	if q.StationCallsign == "" {
		q.StationCallsign = cfg.Station.Callsign
	}
	if q.Operator == "" {
		q.Operator = cfg.Station.Operator
	}
	if q.MyGridsquare == "" {
		q.MyGridsquare = cfg.Station.Grid
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	return s.wavelogClient().AddQSO(ctx, q)
}

// RadioState returns the current connection state.
func (s *Service) RadioState() RadioState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state
}

func (s *Service) setState(st RadioState) {
	s.mu.Lock()
	s.state = st
	emit := s.emit
	s.mu.Unlock()
	emit(EventRadioState, st)
}

// Connect opens the command connection to the radio configured in the
// settings and subscribes to slice status.
func (s *Service) Connect() error {
	s.cancelReconnect()
	return s.connect()
}

func (s *Service) connect() error {
	if s.ProfileBusy() {
		return errProfileBusy
	}
	rc := s.GetConfig().Radio
	wan := rc.Mode == "smartlink"
	host := rc.Host
	if !wan && host == "" {
		return errors.New("no radio host configured")
	}
	if wan {
		// Shown in the status bar; also the key for the radio's saved GUI
		// client ID.
		host = "SmartLink · " + firstNonEmpty(rc.SmartLink.Name, rc.SmartLink.Serial)
	}
	s.disconnect()

	timeout := 10 * time.Second
	if wan {
		timeout = 45 * time.Second // login, server, radio connect
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var c *flex.Client
	var err error
	if wan {
		s.setState(RadioState{Host: host, Connecting: true})
		var srv *smartlink.Server
		c, srv, _, err = s.dialSmartLink(ctx, rc.SmartLink)
		if err == nil {
			s.mu.Lock()
			s.slServer = srv
			s.mu.Unlock()
		}
	} else {
		c, err = flex.Dial(ctx, host)
	}
	if err != nil {
		s.setState(RadioState{Host: host, Error: err.Error()})
		return err
	}
	for _, sub := range []string{"sub client all", "sub slice all"} {
		if _, err := c.Command(ctx, sub); err != nil {
			c.Close()
			s.setState(RadioState{Host: host, Error: err.Error()})
			return err
		}
	}
	// Transmit status (for the DAX TX audio source); not essential.
	_, _ = c.Command(ctx, "sub tx all")
	// DAX stream status: which DAX TX stream the radio transmits from.
	_, _ = c.Command(ctx, "sub dax all")
	// ATU, panadapters (RF gain) and meters (power, SWR, PA temperature).
	_, _ = c.Command(ctx, "sub atu all")
	_, _ = c.Command(ctx, "sub pan all")
	_, _ = c.Command(ctx, "sub meter all")
	// Power Genius XL and Tuner Genius XL, relayed by the radio.
	_, _ = c.Command(ctx, "sub amplifier all")
	// Safety: the radio drops OctoDeck (and any transmission it keyed) if
	// the pings stop for 15 s, e.g. when this computer hangs or the network
	// fails.
	if err := c.StartKeepalive(ctx); err != nil {
		c.Close()
		s.setState(RadioState{Host: host, Error: err.Error()})
		return err
	}
	// DAX audio as 24 kHz 16-bit mono instead of 48 kHz float stereo.
	_, _ = c.Command(ctx, "client set send_reduced_bw_dax=true")

	udpCtx, udpCancel := context.WithCancel(context.Background())
	if err := c.StartUDP(udpCtx, s.handleVita); err != nil {
		udpCancel()
		c.Close()
		s.setState(RadioState{Host: host, Error: err.Error()})
		return err
	}

	s.mu.Lock()
	s.radio = c
	s.udpCancel = udpCancel
	s.mu.Unlock()
	s.setState(RadioState{Connected: true, Host: host, Version: c.Version()})

	go s.forwardStatus(c, host)
	// Without SmartSDR/Maestro OctoDeck becomes the GUI client itself.
	go s.afterConnect(c, host)
	go s.checkUDP(c)
	go s.recoverTXFilter(c)
	return nil
}

func (s *Service) forwardStatus(c *flex.Client, host string) {
	own := handleKey(c.Handle())
	for l := range c.Status() {
		// Meter definitions: many long lines at the start, not shown in
		// the radio log.
		if s.meters.applyMeterStatus(l.Text) {
			continue
		}
		s.mu.Lock()
		emit := s.emit
		guiBefore := s.otherGUIClientsLocked(own)
		s.applyClientStatusLocked(l.Text)
		lastGUILeft := !s.gui && guiBefore > 0 && s.otherGUIClientsLocked(own) == 0
		s.slowPanLocked(c, own, l.Text)
		retuned := s.decodedSliceRetunedLocked(l.Text)
		rigChanged := s.applyRigStatusLocked(l.Text)
		s.applyDAXTXStatusLocked(l.Text)
		if obj, kv := flex.ParseStatus(l.Text); len(obj) == 1 && obj[0] == "transmit" {
			for k, v := range kv {
				s.transmit[k] = v
			}
		}
		si, isSlice := applySliceStatus(l.Text, s.slices)
		var stop string
		if isSlice {
			if r := s.rx[si.Index]; r != nil && !si.InUse {
				stop = r.letter
			}
			si = s.sliceViewLocked(si)
		}
		s.mu.Unlock()
		emit(EventRadioStatus, l.Text)
		if isSlice {
			emit(EventSliceUpdate, si)
		}
		if stop != "" {
			go s.stopDecode(stop)
		}
		if retuned {
			s.persistSlicesSoon()
		}
		if rigChanged {
			s.emitRig()
		}
		if lastGUILeft {
			go s.goStandalone(c)
		}
	}
	// What ran before the loss, to resume it after reconnecting. Taken
	// before the reset: the reset ends the transmission and the sequence.
	resume := s.resumeSnapshot()
	s.mu.Lock()
	current := s.radio == c
	if current {
		resume.fromLocked(s)
		s.radio = nil
		s.resetRadioLocked()
	}
	s.mu.Unlock()
	if current {
		st := RadioState{Host: host}
		if err := c.Err(); err != nil {
			st.Error = err.Error()
		}
		s.setState(st)
		// Not closed by the user (Disconnect clears s.radio first).
		go s.autoReconnect(host, resume)
	}
}

// resetRadioLocked forgets all per-connection state. s.mu must be held.
func (s *Service) resetRadioLocked() {
	for _, r := range s.rx {
		s.streams.set(r.streamID, nil)
	}
	s.rx = map[int]*rxSlice{}
	s.slices = map[int]SliceInfo{}
	s.clients = map[string]map[string]string{}
	s.transmit = map[string]string{}
	s.daxTX = map[uint32]daxTXStream{}
	s.txFiltOrig, s.txFiltLast = "", ""
	s.boundTo = ""
	s.gui = false
	s.slowPans = map[string]bool{}
	s.atu = map[string]string{}
	s.interlock = map[string]string{}
	s.pans = map[string]map[string]string{}
	s.waterfalls = map[string]map[string]string{}
	s.amps = map[string]map[string]string{}
	if s.tuneT != nil {
		s.tuneT.Stop()
		s.tuneT = nil
	}
	s.meters.mu.Lock()
	s.meters.defs = map[uint16]meterDef{}
	s.meters.fwdW, s.meters.swr, s.meters.seen = 0, 0, false
	s.meters.ampHandle, s.meters.ampSeen = "", false
	s.meters.tunHandle, s.meters.tunSeen = "", false
	s.meters.mu.Unlock()
	if s.persistT != nil {
		s.persistT.Stop() // the slices are gone, not stopped by the user
		s.persistT = nil
	}
	if s.tx != nil && s.tx.cancel != nil {
		s.tx.cancel()
	}
	s.tx = nil
	if s.udpCancel != nil {
		s.udpCancel()
		s.udpCancel = nil
	}
}

// Disconnect stops all decoding and closes the radio connection, if any.
// It also ends an automatic reconnect.
func (s *Service) Disconnect() {
	s.cancelReconnect()
	s.disconnect()
}

func (s *Service) disconnect() {
	s.DisableTX()
	s.mu.Lock()
	var letters []string
	for _, r := range s.rx {
		letters = append(letters, r.letter)
	}
	s.mu.Unlock()
	for _, l := range letters {
		s.stopDecode(l) // removes streams and restores DAX channels
	}

	s.mu.Lock()
	c := s.radio
	s.radio = nil
	srv := s.slServer
	s.slServer = nil
	s.resetRadioLocked()
	s.mu.Unlock()
	if srv != nil {
		srv.Close()
	}
	if c != nil {
		c.Close()
		s.setState(RadioState{})
	}
}

// DiscoverRadios listens three seconds for FlexRadio discovery broadcasts
// on the local network (setup wizard, settings).
func (s *Service) DiscoverRadios() ([]flex.FoundRadio, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return flex.Discover(ctx, 3*time.Second)
}

// checkUDP warns when no VITA packet (meters, audio) has arrived 15 s after
// connecting: TCP works, but UDP from the radio is blocked (firewall, VPN
// or NAT gateway). Then nothing is decoded and no meters move.
func (s *Service) checkUDP(c *flex.Client) {
	if !s.sleepConn(c, 15*time.Second) {
		return
	}
	if c.UDPReceived() == 0 {
		s.logf("No UDP data from the radio (VITA from %s port 4993): nothing can be decoded. A firewall or VPN/NAT gateway between PC and radio drops UDP – allow UDP from the radio to this PC, or route the VPN without NAT.", c.RemoteHost())
	}
}
